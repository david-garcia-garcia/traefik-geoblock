package geoblock

import (
	"context"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/logging"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/iplookup"
)

const (
	PrivateIpCountryAlias = "PRIVATE"
	EnrichNullAlias       = "null"
	// UnknownCountryAlias is a public IP no source resolved. ISO 3166-1 user-assigned.
	UnknownCountryAlias = "XX"
)

// Log status constants for observability headers
const (
	LogStatusPass  = "pass"
	LogStatusBlock = "block"
)

// Phase constants for logging and testing
const (
	PhaseNone             = "none" // No specific rule matched after hops were evaluated
	PhaseAllowPrivate     = "allow_private"
	PhaseBlockedIPBlock   = "blocked_ip_block"
	PhaseAllowedIPBlock   = "allowed_ip_block"
	PhaseAllowedCountry   = "allowed_country"
	PhaseBlockedCountry   = "blocked_country"
	PhaseDefaultAllow     = "default_allow"
	PhaseIgnoreVerb       = "ignore_verb"
	PhaseExcludedRegex    = "excluded_regex"
	PhaseNotIncludedRegex = "not_included_regex"
	PhaseBypassHeader     = "bypass_header"
	PhaseTooManyIPs       = "too_many_ips"
)

// statusClientClosedRequest is the non-standard status nginx and Traefik log when the client left.
const statusClientClosedRequest = 499

// Plugin is the shared policy for one middleware name and config, including catalog lookup.
type Plugin struct {
	name                  string
	db                    dbprovider.Provider
	maxLookupIPs          int // Lowest http.maxIPsPerRequest of the open rows; 0 without http rows
	lifeCancel            context.CancelFunc
	closeOnce             *sync.Once
	mode                  string
	countryHeader         string
	allowedCountries      map[string]struct{} // Instead of []string to improve lookup performance
	blockedCountries      map[string]struct{} // Instead of []string to improve lookup performance
	defaultAllow          bool
	allowPrivate          bool
	banIfError            bool
	disallowedStatusCode  int
	allowedIPBlocks       *iplookup.Helper
	blockedIPBlocks       *iplookup.Helper
	banHtmlContent        string // Changed from banHtmlTemplate
	logger                *slog.Logger
	bypassHeaders         map[string]string
	ipHeaders             []string            // List of headers to check for client IP addresses
	ipHeaderStrategy      string              // Strategy for processing multiple IP addresses
	trustedProxies        *iplookup.Helper    // CIDR membership for RightmostUntrusted hops
	ignoreVerbs           map[string]struct{} // Set of HTTP verbs to ignore for blocking
	includedPathsRegex    *regexp.Regexp      // When set, only matching {host}{path} may be blocked
	excludedPathsRegex    *regexp.Regexp      // Matching {host}{path} skip blocking (after include)
	logStatusDetailHeader string
	requestHeaderEnrich   map[string]string // header name -> metadata key
}

var (
	testPluginLoggerMu sync.Mutex
	testPluginLogger   *slog.Logger
)

// SetTestPluginLogger makes PluginLogger return logger until SetTestPluginLogger(nil). Tests only.
func SetTestPluginLogger(logger *slog.Logger) {
	testPluginLoggerMu.Lock()
	// Yaegi recovers panics without exiting the process; a trailing Unlock would not run.
	defer testPluginLoggerMu.Unlock()
	testPluginLogger = logger
}

// testPluginLoggerOverride is the logger SetTestPluginLogger installed, or nil.
func testPluginLoggerOverride() *slog.Logger {
	testPluginLoggerMu.Lock()
	// Yaegi recovers panics without exiting the process; a trailing Unlock would not run.
	defer testPluginLoggerMu.Unlock()
	return testPluginLogger
}

// PluginLogger is the slog logger for this middleware name and config.
func PluginLogger(name string, cfg *Config) *slog.Logger {
	if override := testPluginLoggerOverride(); override != nil {
		return override
	}
	bootstrap := logging.NewBootstrap(name, cfg.LogLevel, cfg.LogFormat)
	return logging.New(name, cfg.LogLevel, cfg.LogFormat, bootstrap)
}

// pluginLogger is PluginLogger for call sites inside this package.
func pluginLogger(name string, cfg *Config) *slog.Logger {
	return PluginLogger(name, cfg)
}

// NewCore builds the Plugin and opens catalog sources on this incarnation’s lifetime. cfg must already be Prepare'd.
func NewCore(name string, cfg *Config) (*Plugin, error) {
	logger := pluginLogger(name, cfg)
	logger.Debug("initializing plugin",
		"logLevel", cfg.LogLevel,
		"logFormat", cfg.LogFormat)
	mode := NormalizeMode(cfg.Mode)
	if mode == ModeDisabled {
		logger.Warn("plugin disabled")
		return &Plugin{name: name, mode: ModeDisabled, logger: logger, closeOnce: &sync.Once{}}, nil
	}

	requestHeaderEnrich, err := normalizeRequestHeaderEnrich(cfg.RequestHeaderEnrich)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if ModeLooksUp(mode) {
		requestHeaderEnrich = foldCountryHeader(cfg.CountryHeader, requestHeaderEnrich)
		warnCountryHeaderNonCountry(logger, cfg.CountryHeader, requestHeaderEnrich)
	}

	allowedIPHelper, err := loadIPBlockHelper(cfg.AllowedIPBlocks, cfg.AllowedIPBlocksDir, logger)
	if err != nil {
		return nil, fmt.Errorf("%s: failed loading allowed IP blocks: %w", name, err)
	}

	blockedIPHelper, err := loadIPBlockHelper(cfg.BlockedIPBlocks, cfg.BlockedIPBlocksDir, logger)
	if err != nil {
		return nil, fmt.Errorf("%s: failed loading blocked IP blocks: %w", name, err)
	}

	var banHtmlContent string
	if cfg.BanHtmlFilePath != "" {
		content, err := os.ReadFile(cfg.BanHtmlFilePath)
		if err != nil {
			return nil, fmt.Errorf("%s: failed to load ban HTML file %s: %w", name, cfg.BanHtmlFilePath, err)
		}
		banHtmlContent = string(content)
	}

	allowedCountries := make(map[string]struct{}, len(cfg.AllowedCountries))
	for _, c := range cfg.AllowedCountries {
		allowedCountries[c] = struct{}{}
	}

	blockedCountries := make(map[string]struct{}, len(cfg.BlockedCountries))
	for _, c := range cfg.BlockedCountries {
		blockedCountries[c] = struct{}{}
	}

	ignoreVerbs := make(map[string]struct{}, len(cfg.IgnoreVerbs))
	for _, verb := range cfg.IgnoreVerbs {
		ignoreVerbs[strings.ToUpper(verb)] = struct{}{}
	}

	includedPathsRegex, err := compilePathRegex(name, "includedPathsRegex", cfg.IncludedPathsRegex)
	if err != nil {
		return nil, err
	}
	if includedPathsRegex != nil {
		logger.Debug("compiled includedPathsRegex", "pattern", cfg.IncludedPathsRegex)
	}
	excludedPathsRegex, err := compilePathRegex(name, "excludedPathsRegex", cfg.ExcludedPathsRegex)
	if err != nil {
		return nil, err
	}
	if excludedPathsRegex != nil {
		logger.Debug("compiled excludedPathsRegex", "pattern", cfg.ExcludedPathsRegex)
	}

	life, lifeCancel := context.WithCancel(context.Background())
	pluginInstance := &Plugin{
		name:                  name,
		lifeCancel:            lifeCancel,
		closeOnce:             &sync.Once{},
		mode:                  mode,
		countryHeader:         http.CanonicalHeaderKey(strings.TrimSpace(cfg.CountryHeader)),
		allowedCountries:      allowedCountries,
		blockedCountries:      blockedCountries,
		defaultAllow:          cfg.DefaultAllow,
		allowPrivate:          cfg.AllowPrivate,
		banIfError:            cfg.BanIfError,
		disallowedStatusCode:  cfg.DisallowedStatusCode,
		allowedIPBlocks:       allowedIPHelper,
		blockedIPBlocks:       blockedIPHelper,
		banHtmlContent:        banHtmlContent,
		bypassHeaders:         cfg.BypassHeaders,
		ipHeaders:             canonicalIPHeaders(cfg.IPHeaders),
		ipHeaderStrategy:      cfg.IPHeaderStrategy,
		ignoreVerbs:           ignoreVerbs,
		includedPathsRegex:    includedPathsRegex,
		excludedPathsRegex:    excludedPathsRegex,
		logger:                logger,
		logStatusDetailHeader: cfg.LogStatusDetailHeader,
		requestHeaderEnrich:   requestHeaderEnrich,
	}
	if cfg.IPHeaderStrategy == IPHeaderStrategyRightmostUntrusted {
		helper, err := newTrustedProxyHelper(cfg.TrustedProxies)
		if err != nil {
			lifeCancel()
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		pluginInstance.trustedProxies = helper
		if remoteAddressIndex(pluginInstance.ipHeaders) < 0 {
			logger.Warn("RightmostUntrusted has no remoteAddress in ipHeaders; headers are trusted without checking the direct peer")
		}
	}
	if ModeLooksUp(mode) {
		if err := pluginInstance.bindDatabase(life, cfg); err != nil {
			lifeCancel()
			return nil, err
		}
	}
	return pluginInstance, nil
}

// Close ends this incarnation’s lifetime so format wrappers drop this holder.
func (p *Plugin) Close() {
	if p == nil {
		return
	}
	if p.closeOnce == nil {
		return
	}
	p.closeOnce.Do(func() {
		if p.lifeCancel != nil {
			p.lifeCancel()
		}
	})
}

// bindDatabase opens enabled catalog sources on this incarnation’s lifetime.
func (p *Plugin) bindDatabase(life context.Context, cfg *Config) error {
	if !ModeLooksUp(p.mode) {
		return nil
	}
	db, maxLookupIPs, err := openCatalogSources(life, cfg, p.name, p.requestHeaderEnrich, p.logger)
	if err != nil {
		return fmt.Errorf("%s: failed to open catalog sources: %w", p.name, err)
	}
	p.db = db
	p.maxLookupIPs = maxLookupIPs
	return nil
}

// openCatalogSources opens each enabled row and returns a Combined Lookup. enrich says which
// Record keys this middleware uses, so a row is asked only while one of those is empty.
// maxIPs is the lowest http.maxIPsPerRequest, or 0 when no http row is open.
func openCatalogSources(ctx context.Context, cfg *Config, ownerName string, enrich map[string]string, logger *slog.Logger) (db dbprovider.Provider, maxIPs int, err error) {
	var sources []dbprovider.Named
	for _, key := range enabledSourceKeys(cfg) {
		entry := cfg.DatabaseSources[key]
		source := dbprovider.Named{Key: key, Priority: entry.Priority, FillKeys: usedRecordKeys(entry.bound, enrich)}
		if sourceType(entry) == dbwrappers.TypeHTTP {
			if len(source.FillKeys) == 0 {
				logger.Warn("http source maps no field this middleware uses; it is not queried", "key", key)
				continue
			}
			switch cfg.IPHeaderStrategy {
			case IPHeaderStrategyCheckAll, IPHeaderStrategyCheckFirstNonePrivate:
				logger.Warn("http source with this ipHeaderStrategy may send one request per client IP listed in ipHeaders; prefer RightmostUntrusted",
					"key", key, "ipHeaderStrategy", cfg.IPHeaderStrategy, "maxIPsPerRequest", httpMaxIPs(entry))
			}
			if rowMax := httpMaxIPs(entry); maxIPs == 0 || rowMax < maxIPs {
				maxIPs = rowMax
			}
		}
		lookup, err := openCatalogRow(ctx, cfg, key, ownerName, logger)
		if err != nil {
			return nil, 0, err
		}
		source.Provider = lookup
		sources = append(sources, source)
	}
	if len(sources) == 0 {
		return nil, 0, fmt.Errorf("no usable databaseSources")
	}
	return dbprovider.NewCombined(sources), maxIPs, nil
}

// usedRecordKeys is the Record keys fields maps that enrich also writes to a header.
func usedRecordKeys(fields dbwrappers.FieldMap, enrich map[string]string) []string {
	// No enrich header is written for a Record without a country, so a row that has it is always useful.
	written := map[string]struct{}{dbprovider.MetaCountry: {}}
	for _, recordKey := range enrich {
		written[recordKey] = struct{}{}
	}
	var used []string
	for _, field := range fields {
		if _, ok := written[field.Key]; ok {
			used = append(used, field.Key)
		}
	}
	return used
}

// openCatalogRow opens one format wrapper Lookup for a catalog key.
func openCatalogRow(ctx context.Context, cfg *Config, key, ownerName string, logger *slog.Logger) (dbprovider.Provider, error) {
	entry := cfg.DatabaseSources[key]
	switch sourceType(entry) {
	case dbwrappers.TypeHTTP:
		httpCfg, err := httpSourceConfig(key, entry)
		if err != nil {
			return nil, err
		}
		httpCfg.OwnerPlugin = ownerName
		httpCfg.OwnerLevel = cfg.LogLevel
		httpCfg.OwnerFormat = cfg.LogFormat
		// Fields go in at open, not per lookup like BIN and MMDB: the cache keeps mapped Records.
		source, err := dbwrappers.OpenHTTP(ctx, httpCfg, entry.bound, logger)
		if err != nil {
			return nil, err
		}
		return dbprovider.Bind(source.LookupRecord), nil
	case dbsource.TypeBIN:
		src := catalogSource(cfg, key, dbsource.TypeBIN)
		binCfg := dbwrappers.BINConfig{
			Dir:             cfg.DatabaseAutoUpdateDir,
			Source:          src,
			DefaultFileName: src.DefaultFileName,
			AllowMissing:    catalogAllowsMissing(src),
			MinAge:          dbwrappers.DefaultBINMinAge,
			OpenInPlace:     entry.LocalCopy != nil && !*entry.LocalCopy,
			OwnerPlugin:     ownerName,
			OwnerLevel:      cfg.LogLevel,
			OwnerFormat:     cfg.LogFormat,
		}
		fields := entry.bound
		if entry.CacheMaxEntries > 0 {
			cached, err := dbwrappers.OpenCachedBIN(ctx, binCfg, fields, entry.CacheMaxEntries, logger)
			if err != nil {
				return nil, err
			}
			return dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
				return cached.LookupRecord(ip)
			}), nil
		}
		bin, err := dbwrappers.OpenBIN(ctx, binCfg, logger)
		if err != nil {
			return nil, err
		}
		return dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
			return bin.LookupRecord(ip, fields)
		}), nil
	case dbsource.TypeMMDB:
		src := catalogSource(cfg, key, dbsource.TypeMMDB)
		mmdb, err := dbwrappers.OpenMMDB(ctx, dbwrappers.MMDBConfig{
			Dir:             cfg.DatabaseAutoUpdateDir,
			Source:          src,
			DefaultFileName: src.DefaultFileName,
			AllowMissing:    catalogAllowsMissing(src),
			MinAge:          dbsource.DefaultMinAge,
			OwnerPlugin:     ownerName,
			OwnerLevel:      cfg.LogLevel,
			OwnerFormat:     cfg.LogFormat,
		}, logger)
		if err != nil {
			return nil, err
		}
		fields := entry.bound
		return dbprovider.Bind(func(_ context.Context, ip string) (dbprovider.Record, error) {
			return mmdb.LookupRecord(ip, fields)
		}), nil
	default:
		return nil, fmt.Errorf("unknown databaseType %q", entry.DatabaseType)
	}
}

// catalogAllowsMissing is true when the row can start with no on-disk file: a URL
// to wait for, or empty path and empty defaultFile (ASN wait-without-file).
func catalogAllowsMissing(src dbsource.Config) bool {
	return src.URL != "" || (src.Path == "" && src.DefaultFileName == "")
}

// setDecisionLogHeader writes logStatusDetailHeader as "{status}:{reason}" when that header is configured.
func (p Plugin) setDecisionLogHeader(req *http.Request, status, reason string) {
	if p.logStatusDetailHeader != "" {
		req.Header.Set(p.logStatusDetailHeader, status+":"+reason)
	}
}

// ServeHTTP applies this Plugin’s policy, then calls next.
func (p Plugin) ServeHTTP(rw http.ResponseWriter, req *http.Request, next http.Handler) {
	if p.mode == ModeDisabled {
		logging.Trace(p.logger, "plugin disabled, passing request through")
		next.ServeHTTP(rw, req)
		return
	}

	remoteIPs, ipChain := p.clientHops(req)

	// 1. Enrich: look up and write countryHeader / requestHeaderEnrich. Does not ban.
	lookupFailed := false
	limitIndex := p.lookupLimitIndex(remoteIPs)
	tooManyIPs := limitIndex >= 0
	if tooManyIPs {
		p.logger.Warn("request lists too many client IPs",
			"count", len(remoteIPs), "maxIPsPerRequest", p.maxLookupIPs, "remote_addr", req.RemoteAddr)
	}
	switch {
	case tooManyIPs && ModeBlocks(p.mode):
		p.refuseLookup(req)
	case tooManyIPs:
		lookupFailed = p.enrichUpToLimit(req, remoteIPs[:limitIndex], ipChain)
	case ModeLooksUp(p.mode):
		lookupFailed = p.enrich(req, remoteIPs, ipChain)
	}
	if lookupFailed && errors.Is(req.Context().Err(), context.Canceled) {
		// The client left during the lookup, so its country is unknown and nobody reads the
		// answer. Calling next would let a client skip the country rules by disconnecting.
		rw.WriteHeader(statusClientClosedRequest)
		return
	}

	// 2. Block: CIDR, private, country from countryHeader.
	if !ModeBlocks(p.mode) {
		next.ServeHTTP(rw, req)
		return
	}
	skipBlock := p.blockSkipReason(req, ipChain)
	if skipBlock != PhaseNone {
		p.setDecisionLogHeader(req, LogStatusPass, skipBlock)
		next.ServeHTTP(rw, req)
		return
	}
	if tooManyIPs {
		// Not a lookup failure: banIfError false must not let a client in for listing more IPs.
		p.setDecisionLogHeader(req, LogStatusBlock, PhaseTooManyIPs)
		p.serveBanHtml(rw, firstIP(remoteIPs), "Unknown", req.Method)
		return
	}
	if lookupFailed && p.banIfError {
		p.setDecisionLogHeader(req, LogStatusBlock, "error")
		p.serveBanHtml(rw, firstIP(remoteIPs), "Unknown", req.Method)
		return
	}
	if p.blockFromHeader(rw, req, remoteIPs, ipChain) {
		return
	}
	next.ServeHTTP(rw, req)
}

// lookupLimitIndex is the index of the first hop over maxLookupIPs, or -1. Only hops that would be
// looked up count, so private proxies in the chain do not use up the limit.
func (p Plugin) lookupLimitIndex(remoteIPs []string) int {
	// CheckFirst evaluates one hop however many are listed.
	if p.maxLookupIPs == 0 || len(remoteIPs) <= p.maxLookupIPs || p.ipHeaderStrategy == IPHeaderStrategyCheckFirst {
		return -1
	}
	lookups := 0
	for i, ip := range remoteIPs {
		if net.ParseIP(ip) == nil || privateOrLoopback(ip) {
			continue
		}
		lookups++
		if lookups > p.maxLookupIPs {
			return i
		}
	}
	return -1
}

// enrichUpToLimit enriches from the hops within the limit. A mode that cannot block still has to
// report their country: hiding it would let a blocked client in by listing more IPs. When they
// have none, the country is null, so a later block middleware applies banIfError.
func (p Plugin) enrichUpToLimit(req *http.Request, hops []string, ipChain string) (lookupFailed bool) {
	lookupFailed = p.enrich(req, hops, ipChain)
	for header, key := range p.requestHeaderEnrich {
		if key != dbprovider.MetaCountry {
			continue
		}
		if country := req.Header.Get(header); country == PrivateIpCountryAlias || country == UnknownCountryAlias {
			req.Header.Set(header, EnrichNullAlias)
		}
	}
	return lookupFailed
}

// refuseLookup writes null on every enrich header, so no value sent by the client survives.
func (p Plugin) refuseLookup(req *http.Request) {
	for header := range p.requestHeaderEnrich {
		req.Header.Set(header, EnrichNullAlias)
	}
}

// clientHops is the evaluated hop list and the chain string ServeHTTP passes to enrich / block / logs.
func (p Plugin) clientHops(req *http.Request) (remoteIPs []string, ipChain string) {
	if p.ipHeaderStrategy != IPHeaderStrategyRightmostUntrusted {
		remoteIPs = p.GetRemoteIPs(req)
		return remoteIPs, p.traceIPChain(remoteIPs)
	}
	hops := p.rightmostChain(req)
	remoteIPs = p.rightmostUntrusted(hops)
	// Same trace gate as the other strategies; error logs fall back to the evaluated hop.
	ipChain = p.traceIPChain(hops)
	if len(remoteIPs) > 0 {
		logging.Trace(p.logger, "rightmost untrusted hop selected",
			"ip", remoteIPs[0], "ip_chain", ipChain)
	}
	return remoteIPs, ipChain
}

// traceIPChain is the joined hop list when trace logging is on.
func (p Plugin) traceIPChain(remoteIPs []string) string {
	if !p.logger.Enabled(context.Background(), logging.LevelTrace) {
		return ""
	}
	return strings.Join(remoteIPs, ", ")
}

// blockSkipReason is a verb / path / bypass match that skips the block stage. Enrich still runs.
func (p Plugin) blockSkipReason(req *http.Request, ipChain string) string {
	if _, ignored := p.ignoreVerbs[strings.ToUpper(req.Method)]; ignored {
		logging.Trace(p.logger, "HTTP verb ignored for blocking",
			"method", req.Method, "remote_addr", req.RemoteAddr, "ip_chain", ipChain)
		return PhaseIgnoreVerb
	}
	if !p.isIncludedByRegex(req.Host, req.URL.Path) {
		logging.Trace(p.logger, "request not included for blocking by regex",
			"host", req.Host, "path", req.URL.Path, "remote_addr", req.RemoteAddr, "ip_chain", ipChain)
		return PhaseNotIncludedRegex
	}
	if p.isExcludedByRegex(req.Host, req.URL.Path) {
		logging.Trace(p.logger, "request excluded from blocking by regex",
			"host", req.Host, "path", req.URL.Path, "remote_addr", req.RemoteAddr, "ip_chain", ipChain)
		return PhaseExcludedRegex
	}
	for header, expectedValue := range p.bypassHeaders {
		// Presence first so an absent header cannot match a leftover empty expected value.
		if len(req.Header.Values(header)) == 0 {
			continue
		}
		if actualValue := req.Header.Get(header); actualValue == expectedValue {
			logging.Trace(p.logger, "bypassing geoblock due to bypass header match",
				"header", header, "value", logging.Redact(expectedValue),
				"remote_addr", req.RemoteAddr, "ip_chain", ipChain)
			return PhaseBypassHeader
		}
	}
	return PhaseNone
}

// enrich writes countryHeader and requestHeaderEnrich. It does not ban.
// Defaults go on first so mapped headers exist; the first public lookup replaces them.
func (p Plugin) enrich(req *http.Request, remoteIPs []string, ipChain string) (lookupFailed bool) {
	var foundPublicIP bool
	var publicCountryWritten bool
	// Defaults first so every mapped header exists if no public lookup wins.
	p.writeDefaultEnrichHeaders(req)
	for i, ip := range remoteIPs {
		if p.skipIP(i, ip, remoteIPs, &foundPublicIP) {
			continue
		}
		rec, err := p.recordForLookup(req.Context(), ip)
		if err != nil && errors.Is(req.Context().Err(), context.Canceled) {
			return true
		}
		if !publicCountryWritten {
			p.writePublicLookupHeaders(req, rec, &publicCountryWritten)
		}
		if err != nil {
			p.logLookupError(req, ip, ipChain, remoteIPs, err)
			lookupFailed = true
			continue
		}
		if p.ipHeaderStrategy == IPHeaderStrategyCheckFirstNonePrivate && rec.Country != PrivateIpCountryAlias {
			break
		}
	}
	return lookupFailed
}

// blockFromHeader runs CIDR / private / country using countryHeader. true means banned.
func (p Plugin) blockFromHeader(rw http.ResponseWriter, req *http.Request, remoteIPs []string, ipChain string) bool {
	if len(remoteIPs) == 0 {
		p.logger.Warn("no client IP extracted",
			"host", req.Host, "method", req.Method, "path", req.URL.Path,
			"remote_addr", req.RemoteAddr)
		if p.banIfError {
			p.setDecisionLogHeader(req, LogStatusBlock, "error")
			p.serveBanHtml(rw, "", "Unknown", req.Method)
			return true
		}
		p.setDecisionLogHeader(req, LogStatusPass, "error")
		return false
	}
	country := req.Header.Get(p.countryHeader)
	if country == "" || country == EnrichNullAlias {
		if p.banIfError {
			p.setDecisionLogHeader(req, LogStatusBlock, "error")
			p.serveBanHtml(rw, firstIP(remoteIPs), "Unknown", req.Method)
			return true
		}
	}
	var foundPublicIP bool
	// passReason is only the pass log reason; any selected hop may deny.
	passReason := PhaseNone
	for i, ip := range remoteIPs {
		if p.skipIP(i, ip, remoteIPs, &foundPublicIP) {
			continue
		}
		allowed, phase, err := p.decide(ip, country)
		if err != nil {
			p.logLookupError(req, ip, ipChain, remoteIPs, err)
			if p.banIfError {
				p.setDecisionLogHeader(req, LogStatusBlock, "error")
				p.serveBanHtml(rw, ip, "Unknown", req.Method)
				return true
			}
			if p.ipHeaderStrategy != IPHeaderStrategyRightmostUntrusted {
				continue
			}
			// RightmostUntrusted evaluates exactly this hop, so it cannot be skipped: defaultAllow decides it.
			allowed, phase = p.defaultAllow, PhaseDefaultAllow
		}
		if !allowed {
			p.setDecisionLogHeader(req, LogStatusBlock, phase)
			p.serveBanHtml(rw, ip, countryForBan(ip, country), req.Method)
			return true
		}
		if passReason == PhaseNone {
			passReason = phase
		}
		if p.ipHeaderStrategy == IPHeaderStrategyCheckFirstNonePrivate && !privateOrLoopback(ip) {
			break
		}
	}
	p.setDecisionLogHeader(req, LogStatusPass, passReason)
	return false
}

// skipIP reports whether this hop is skipped by ipHeaderStrategy.
func (p Plugin) skipIP(i int, ip string, remoteIPs []string, foundPublicIP *bool) bool {
	if p.ipHeaderStrategy == IPHeaderStrategyCheckFirst && i > 0 {
		return true
	}
	if p.ipHeaderStrategy != IPHeaderStrategyCheckFirstNonePrivate {
		return false
	}
	isPrivate := privateOrLoopback(ip)
	if isPrivate && !*foundPublicIP && i < len(remoteIPs)-1 {
		return true
	}
	if !isPrivate {
		*foundPublicIP = true
	}
	return false
}

// logLookupError writes the request-check failed log line.
func (p Plugin) logLookupError(req *http.Request, ip, ipChain string, remoteIPs []string, err error) {
	if ipChain == "" {
		ipChain = strings.Join(remoteIPs, ", ")
	}
	p.logger.Error("request check failed",
		"ip", ip, "ip_chain", ipChain, "host", req.Host,
		"method", req.Method, "path", req.URL.Path, "error", err,
		"remote_addr", req.RemoteAddr)
}

// CheckAllowed is private + CIDR + country from a lookup when catalog sources are bound.
// Request country rules use decide with countryHeader instead.
func (p Plugin) CheckAllowed(ip string) (allow bool, phase string, err error) {
	rec, err := p.recordForLookup(context.Background(), ip)
	if err != nil {
		return false, "", err
	}
	return p.decide(ip, rec.Country)
}

// recordForLookup is PRIVATE for private/loopback IPs, else catalog Lookup.
// Errors carry no country: enrich writes this record before it checks err, and ip is client-set.
func (p Plugin) recordForLookup(ctx context.Context, ip string) (dbprovider.Record, error) {
	ipAddr := net.ParseIP(ip)
	if ipAddr == nil {
		return dbprovider.Record{}, fmt.Errorf("unable to parse IP address from [%s]", ip)
	}
	if ipAddr.IsPrivate() || ipAddr.IsLoopback() {
		return dbprovider.Record{Country: PrivateIpCountryAlias}, nil
	}
	rec, err := p.lookup(ctx, ip)
	if err != nil {
		return dbprovider.Record{}, fmt.Errorf("lookup of %s failed: %w", ip, err)
	}
	return rec, nil
}

// decide applies private, CIDR, and country maps using country from countryHeader.
func (p Plugin) decide(ip, country string) (allow bool, phase string, err error) {
	ipAddr := net.ParseIP(ip)
	if ipAddr == nil {
		return false, "", fmt.Errorf("unable to parse IP address from [%s]", ip)
	}
	// Private hops follow allowPrivate, not the inbound country.
	if ipAddr.IsPrivate() || ipAddr.IsLoopback() {
		return p.allowPrivate, PhaseAllowPrivate, nil
	}

	blocked, blockedNetworkLength, err := p.isBlockedIPBlocks(ipAddr)
	if err != nil {
		return false, "", fmt.Errorf("failed to check if IP %q is blocked by IP block: %w", ip, err)
	}

	allowed, allowedNetworkLength, err := p.isAllowedIPBlocks(ipAddr)
	if err != nil {
		return false, "", fmt.Errorf("failed to check if IP %q is allowed by IP block: %w", ip, err)
	}

	if allowed && blocked {
		if blockedNetworkLength > allowedNetworkLength {
			return false, PhaseBlockedIPBlock, nil
		}
		return true, PhaseAllowedIPBlock, nil
	}
	if allowed {
		return true, PhaseAllowedIPBlock, nil
	}
	if blocked {
		return false, PhaseBlockedIPBlock, nil
	}

	if country == PrivateIpCountryAlias {
		return p.allowPrivate, PhaseAllowPrivate, nil
	}

	if _, ok := p.allowedCountries[country]; ok {
		return true, PhaseAllowedCountry, nil
	}
	if _, ok := p.blockedCountries[country]; ok {
		return false, PhaseBlockedCountry, nil
	}
	if p.defaultAllow {
		return true, PhaseDefaultAllow, nil
	}
	return false, PhaseDefaultAllow, nil
}

// countryForBan is PRIVATE for a private hop, else the countryHeader value.
func countryForBan(ip, country string) string {
	if privateOrLoopback(ip) {
		return PrivateIpCountryAlias
	}
	return country
}

// Lookup returns geo metadata for ip. Block mode has no catalog.
func (p Plugin) Lookup(ip string) (dbprovider.Record, error) {
	return p.lookup(context.Background(), ip)
}

// lookup is Lookup for a client request: it ends when ctx does.
func (p Plugin) lookup(ctx context.Context, ip string) (dbprovider.Record, error) {
	if p.db == nil {
		return dbprovider.Record{}, fmt.Errorf("catalog is not bound")
	}
	return p.db.Lookup(ctx, ip)
}

// writeDefaultEnrichHeaders puts a value on every requestHeaderEnrich mapping.
// Country is PRIVATE (not blank): a private-only chain still has a country for
// allowPrivate, and block will not treat the header as missing. Other keys are null.
func (p Plugin) writeDefaultEnrichHeaders(req *http.Request) {
	for header, key := range p.requestHeaderEnrich {
		if key == dbprovider.MetaCountry {
			req.Header.Set(header, PrivateIpCountryAlias)
			continue
		}
		req.Header.Set(header, EnrichNullAlias)
	}
}

// writePublicLookupHeaders copies rec onto the enrich headers. A private country is
// ignored so the defaults stay; an empty country writes UnknownCountryAlias without
// marking written. written becomes true so a later hop cannot replace the first
// public country.
func (p Plugin) writePublicLookupHeaders(req *http.Request, rec dbprovider.Record, written *bool) {
	if rec.Country == PrivateIpCountryAlias {
		return
	}
	// A public IP no source resolved must not keep the PRIVATE default: block reads
	// that back as the allowPrivate verdict.
	if rec.Country == "" {
		for header, key := range p.requestHeaderEnrich {
			if key == dbprovider.MetaCountry {
				req.Header.Set(header, UnknownCountryAlias)
			}
		}
		return
	}
	for header, key := range p.requestHeaderEnrich {
		value := rec.Field(key)
		if value == "" {
			value = EnrichNullAlias
		}
		req.Header.Set(header, value)
	}
	*written = true
}

// isAllowedIPBlocks checks if an IP is allowed based on the allowed CIDR blocks using fast radix tree lookup
func (p Plugin) isAllowedIPBlocks(ipAddr net.IP) (bool, int, error) {
	found, prefixLen, _, err := p.allowedIPBlocks.Contains(ipAddr)
	return found, prefixLen, err
}

// isBlockedIPBlocks checks if an IP is blocked based on the blocked CIDR blocks using fast radix tree lookup
func (p Plugin) isBlockedIPBlocks(ipAddr net.IP) (bool, int, error) {
	found, prefixLen, _, err := p.blockedIPBlocks.Contains(ipAddr)
	return found, prefixLen, err
}

// serveBanHtml writes the ban page. Both values can come from request headers, so they are escaped.
func (p Plugin) serveBanHtml(rw http.ResponseWriter, ip, country, requestMethod string) {
	if p.banHtmlContent != "" && requestMethod == http.MethodGet {
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		rw.WriteHeader(p.disallowedStatusCode)

		// Simple string replacements
		content := p.banHtmlContent
		content = strings.ReplaceAll(content, "{{.Country}}", html.EscapeString(country))
		content = strings.ReplaceAll(content, "{{.IP}}", html.EscapeString(ip))

		if _, err := rw.Write([]byte(content)); err != nil {
			p.logger.Warn("failed to write ban HTML response", "error", err)
		}
		return
	}
	rw.WriteHeader(p.disallowedStatusCode)
}
