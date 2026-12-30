package geoblock

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

const (
	// DefaultIP2LocationCatalogKey is the reserved enabled geo LITE ZIP + seed.
	DefaultIP2LocationCatalogKey = "default_ip2location"
	// DefaultIPinfoCatalogKey is the reserved disabled IPinfo Lite seed.
	DefaultIPinfoCatalogKey = "default_ipinfo"
	// DefaultMaxmindCatalogKey is the reserved disabled dummy Country seed.
	DefaultMaxmindCatalogKey = "default_maxmind"
	// DefaultGeoliteCatalogKey is the reserved disabled unofficial Country GET.
	DefaultGeoliteCatalogKey = "default_geolite"
	defaultAutoUpdateDirName = "traefik-geoblock"

	// DefaultIP2LocationLiteURL is the official free IP2Location geo LITE ZIP (no token).
	DefaultIP2LocationLiteURL = "https://download.ip2location.com/lite/IP2LOCATION-LITE-DB1.IPV6.BIN.ZIP"
	// DefaultIP2LocationGeoFile is the committed country LITE BIN under seeds/.
	DefaultIP2LocationGeoFile = "IP2LOCATION-LITE-DB1.IPV6.BIN"
	// DefaultIPinfoFile is the committed Lite snapshot under seeds/.
	DefaultIPinfoFile = "ipinfo_lite.mmdb"
	// DefaultMaxMindSeedFile is MaxMind's official dummy Country fixture under seeds/.
	DefaultMaxMindSeedFile = "GeoIP2-Country-Test.mmdb"
	// DefaultGeoliteURL is the unofficial P3TERX Country MMDB on the download branch.
	DefaultGeoliteURL = "https://github.com/P3TERX/GeoLite.mmdb/raw/download/GeoLite2-Country.mmdb"
)

// IP header strategy constants
const (
	IPHeaderStrategyCheckAll              = "CheckAll"
	IPHeaderStrategyCheckFirst            = "CheckFirst"
	IPHeaderStrategyCheckFirstNonePrivate = "CheckFirstNonePrivate"
	IPHeaderStrategyRightmostUntrusted    = "RightmostUntrusted"

	// remoteAddressHeader is the synthetic ipHeaders name for req.RemoteAddr.
	remoteAddressHeader = "remoteAddress"
)

// Mode is the Traefik Config field that selects lookup, block, both, or pass-through.
const (
	ModeDisabled       = "disabled"
	ModeEnrich         = "enrich"
	ModeBlock          = "block"
	ModeEnrichAndBlock = "enrichandblock"

	// DefaultCountryHeader is used when countryHeader is omitted.
	DefaultCountryHeader = "X-IPCountry"
)

// Config defines the plugin configuration.
type Config struct {
	// Mode is disabled, enrich, block, or enrichandblock. Empty is enrichandblock.
	Mode         string `json:"mode,omitempty" mapstructure:"mode"`
	DefaultAllow bool   // Default behavior when IP matches no rules
	AllowPrivate bool   // Allow requests from private/internal networks
	BanIfError   bool   // Ban on lookup failure / empty country. Default true. false is fail-open on lookup only.

	// DatabaseSources is the catalog of lookup sources (path, URL, databaseType, defaultFile, fields, priority, enabled).
	DatabaseSources map[string]DatabaseSource `json:"databaseSources,omitempty" mapstructure:"databaseSources"`
	// DatabaseAutoUpdateDir is the shared dir for dated files. Empty with an enabled URL uses a temp dir.
	DatabaseAutoUpdateDir string `json:"databaseAutoUpdateDir,omitempty" mapstructure:"databaseAutoUpdateDir"`

	// Country-based rules (ISO 3166-1 alpha-2 format)
	AllowedCountries []string // Whitelist of countries to allow
	BlockedCountries []string // Blocklist of countries to block

	// IP-based rules
	AllowedIPBlocks    []string // Whitelist of CIDR blocks
	BlockedIPBlocks    []string // Blocklist of CIDR blocks
	AllowedIPBlocksDir string   // Path to directory containing allowed CIDR block files (.txt)
	BlockedIPBlocksDir string   // Path to directory containing blocked CIDR block files (.txt)

	// Response settings
	DisallowedStatusCode  int    // HTTP status code for blocked requests
	BanHtmlFilePath       string // Custom HTML template for blocked requests
	CountryHeader         string // Lookup writes; block reads. Empty becomes DefaultCountryHeader.
	LogStatusDetailHeader string // Header to write detailed status to (on REQUEST): "pass:{reason}" or "block:{reason}"

	// RequestHeaderEnrich maps request header names to metadata keys
	// (country, country_name, continent, continent_code, region, city, latitude, longitude, isp, domain, asn).
	// Empty or unavailable fields are written as EnrichNullAlias ("null").
	RequestHeaderEnrich map[string]string `json:"requestHeaderEnrich,omitempty" mapstructure:"requestHeaderEnrich"`

	// Logging configuration
	LogLevel  string // Log level: "trace", "debug", "info", "warn", "error"
	LogFormat string // Log format: "json" or "text"

	// BypassHeaders is a map of header names to values that, when matched,
	// skip the geoblocking check. Values cannot be empty.
	BypassHeaders map[string]string

	// IP extraction settings
	IPHeaders        []string // List of headers to check for client IP addresses (cannot be empty)
	IPHeaderStrategy string   // Strategy for processing multiple IP addresses: "CheckAll", "CheckFirst", "CheckFirstNonePrivate", "RightmostUntrusted"
	TrustedProxies   []string `json:"trustedProxies,omitempty" mapstructure:"trustedProxies"` // CIDRs skipped by RightmostUntrusted; rejected with other strategies

	// HTTP verb filtering
	IgnoreVerbs []string // List of HTTP verbs to ignore for blocking (still enriched with GeoIP)

	// Path inclusion / exclusion. Both match "{host}{path}" (e.g. example.com/api/users).
	// IncludedPathsRegex: when set, only matching requests are candidates for blocking.
	// ExcludedPathsRegex: matching requests skip blocking. Runs after include.
	IncludedPathsRegex string
	ExcludedPathsRegex string
}

// HTTPLookup is the http block of a databaseType http row.
type HTTPLookup struct {
	// Timeout bounds one lookup request, as a Go duration (750ms, 2s). Empty is dbwrappers.DefaultHTTPTimeout.
	Timeout string `json:"timeout,omitempty" mapstructure:"timeout"`
	// MaxIPsPerRequest denies a request with more client IPs to evaluate. 0 is dbwrappers.DefaultHTTPMaxIPs.
	MaxIPsPerRequest int `json:"maxIPsPerRequest,omitempty" mapstructure:"maxIPsPerRequest"`
	// CacheTTL is how long an answer is kept, as a Go duration. Empty is dbwrappers.DefaultHTTPCacheTTL; 0 turns the cache off.
	CacheTTL string `json:"cacheTTL,omitempty" mapstructure:"cacheTTL"`
	// CacheMaxEntries caps the IPs kept in memory. 0 is dbwrappers.DefaultHTTPCacheMaxEntries.
	CacheMaxEntries int `json:"cacheMaxEntries,omitempty" mapstructure:"cacheMaxEntries"`
	// Redis is an optional second cache layer, shared by every Traefik instance that uses it.
	Redis HTTPRedis `json:"redis,omitempty" mapstructure:"redis"`
}

// HTTPRedis is the http.redis block. An empty Address means no Redis.
type HTTPRedis struct {
	// Address is host:port.
	Address  string `json:"address,omitempty" mapstructure:"address"`
	Username string `json:"username,omitempty" mapstructure:"username"`
	Password string `json:"password,omitempty" mapstructure:"password"`
	Database int    `json:"database,omitempty" mapstructure:"database"`
	// TLS connects with TLS and checks the certificate against the system roots.
	TLS bool `json:"tls,omitempty" mapstructure:"tls"`
}

// DatabaseSource is one catalog row: file or service location, format, column map, order, and enabled.
type DatabaseSource struct {
	// URL is a file download for bin / mmdb, or the lookup address with {ip} for http.
	URL          string            `json:"url,omitempty" mapstructure:"url"`
	Headers      map[string]string `json:"headers,omitempty" mapstructure:"headers"`
	DatabaseType string            `json:"databaseType,omitempty" mapstructure:"databaseType"`
	Archive      string            `json:"archive,omitempty" mapstructure:"archive"`
	Path         string            `json:"path,omitempty" mapstructure:"path"`
	DefaultFile  string            `json:"defaultFile,omitempty" mapstructure:"defaultFile"`
	Enabled      *bool             `json:"enabled,omitempty" mapstructure:"enabled"`
	// Copy is none, copy or deferred: when a bin is copied to the temp directory. Omitted is
	// deferred for a download, and no copy for Path.
	Copy string `json:"copy,omitempty" mapstructure:"copy"`
	// CacheMaxEntries caps the lookups of a bin kept in memory, by IP. 0 is no cache.
	CacheMaxEntries int `json:"cacheMaxEntries,omitempty" mapstructure:"cacheMaxEntries"`
	// Priority orders sources: higher first, ties by catalog key. Omitted is 0 for every type.
	Priority int        `json:"priority,omitempty" mapstructure:"priority"`
	HTTP     HTTPLookup `json:"http,omitempty" mapstructure:"http"`
	// Fields maps on-disk path (or JSON path) → Record key string, or {key, type}. Do not set with FieldsPreconfigured.
	Fields map[string]any `json:"fields,omitempty" mapstructure:"fields"`
	// bound is the resolved FieldMap after Prepare.
	bound dbwrappers.FieldMap
	// FieldsPreconfigured is a named vendor map (ip2location_db8, ipinfo_lite, …).
	FieldsPreconfigured string `json:"fieldsPreconfigured,omitempty" mapstructure:"fieldsPreconfigured"`
}

// CreateConfig creates the default plugin configuration.
func CreateConfig() *Config {
	return &Config{
		Mode:                 ModeEnrichAndBlock,
		DisallowedStatusCode: http.StatusForbidden,
		LogLevel:             "info",                  // Default to info logging
		LogFormat:            "text",                  // Default to text format
		BanIfError:           true,                    // Default to banning on errors
		BypassHeaders:        make(map[string]string), // Initialize empty map
		RequestHeaderEnrich:  make(map[string]string),
		IPHeaders:            []string{"x-forwarded-for", "x-real-ip"}, // Default IP headers
		IPHeaderStrategy:     IPHeaderStrategyCheckAll,                 // Default to checking all IPs
		CountryHeader:        DefaultCountryHeader,
		DatabaseSources:      make(map[string]DatabaseSource),
	}
}

// NormalizeMode is empty → enrichandblock, else lowercased trimmed mode.
func NormalizeMode(mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "" {
		return ModeEnrichAndBlock
	}
	return m
}

// ModeLooksUp reports whether this mode opens catalog sources and writes headers.
func ModeLooksUp(mode string) bool {
	return mode == ModeEnrich || mode == ModeEnrichAndBlock
}

// ModeBlocks reports whether this mode applies CIDR, private, and country rules.
func ModeBlocks(mode string) bool {
	return mode == ModeBlock || mode == ModeEnrichAndBlock
}

// validMode reports whether mode is one of the four allowed values.
func validMode(mode string) bool {
	switch mode {
	case ModeDisabled, ModeEnrich, ModeBlock, ModeEnrichAndBlock:
		return true
	default:
		return false
	}
}

// Prepare normalizes and validates cfg. Mutates cfg. Call before hashing or NewCore.
func Prepare(cfg *Config, name string) error {
	cfg.Mode = NormalizeMode(cfg.Mode)
	if cfg.Mode == ModeDisabled {
		return nil
	}
	if !validMode(cfg.Mode) {
		return fmt.Errorf("%s: invalid mode %q, must be one of: %s, %s, %s, %s",
			name, cfg.Mode, ModeDisabled, ModeEnrich, ModeBlock, ModeEnrichAndBlock)
	}
	logger := pluginLogger(name, cfg)
	if http.StatusText(cfg.DisallowedStatusCode) == "" {
		return fmt.Errorf("%s: %d is not a valid http status code", name, cfg.DisallowedStatusCode)
	}
	if len(cfg.IPHeaders) == 0 {
		return fmt.Errorf("%s: IPHeaders cannot be empty - at least one header must be specified for IP extraction", name)
	}
	// Empty bypass values match every omitted header; reject them at load like empty IPHeaders.
	for header, expectedValue := range cfg.BypassHeaders {
		if strings.TrimSpace(expectedValue) == "" {
			return fmt.Errorf("%s: BypassHeaders %q value cannot be empty", name, header)
		}
	}
	if err := prepareIPHeaderStrategy(cfg, name); err != nil {
		return err
	}
	if strings.TrimSpace(cfg.CountryHeader) == "" {
		cfg.CountryHeader = DefaultCountryHeader
	}

	if ModeLooksUp(cfg.Mode) {
		insertReservedCatalog(cfg)
		if err := validateDatabaseSources(cfg); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		applyTempAutoUpdateDir(cfg, logger)
	}

	if cfg.BanHtmlFilePath != "" {
		var err error
		cfg.BanHtmlFilePath, err = fileutils.Default.Search(cfg.BanHtmlFilePath, "geoblockban.html")
		if err != nil {
			return fmt.Errorf("%s: failed to find ban HTML file: %w", name, err)
		}
	}
	return nil
}

// prepareIPHeaderStrategy accepts the four strategies and the RightmostUntrusted gates.
func prepareIPHeaderStrategy(cfg *Config, name string) error {
	switch cfg.IPHeaderStrategy {
	case IPHeaderStrategyCheckAll, IPHeaderStrategyCheckFirst, IPHeaderStrategyCheckFirstNonePrivate:
		if trustedProxiesConfigured(cfg.TrustedProxies) {
			return fmt.Errorf("%s: trustedProxies is only valid with ipHeaderStrategy %s",
				name, IPHeaderStrategyRightmostUntrusted)
		}
		return nil
	case IPHeaderStrategyRightmostUntrusted:
		return validateRemoteAddressLast(name, cfg.IPHeaders)
	default:
		return fmt.Errorf("%s: invalid IPHeaderStrategy '%s', must be one of: %s, %s, %s, %s",
			name, cfg.IPHeaderStrategy,
			IPHeaderStrategyCheckAll, IPHeaderStrategyCheckFirst, IPHeaderStrategyCheckFirstNonePrivate,
			IPHeaderStrategyRightmostUntrusted)
	}
}

// trustedProxiesConfigured is true when any trustedProxies entry is non-empty after trim.
func trustedProxiesConfigured(entries []string) bool {
	for _, entry := range entries {
		if strings.TrimSpace(entry) != "" {
			return true
		}
	}
	return false
}

// validateRemoteAddressLast fails when remoteAddress is listed and is not last.
func validateRemoteAddressLast(name string, headers []string) error {
	idx := remoteAddressIndex(headers)
	if idx < 0 || idx == len(headers)-1 {
		return nil
	}
	return fmt.Errorf("%s: RightmostUntrusted needs remoteAddress as the last ipHeaders entry; got [%s]",
		name, strings.Join(headers, " "))
}

// remoteAddressIndex is the first remoteAddress slot, or -1.
func remoteAddressIndex(headers []string) int {
	for i, headerName := range headers {
		if headerName == remoteAddressHeader {
			return i
		}
	}
	return -1
}

// sourceEnabled is true when enabled is omitted or true.
func sourceEnabled(entry DatabaseSource) bool {
	return entry.Enabled == nil || *entry.Enabled
}

// sourceType is the row databaseType, trimmed and lowercased.
func sourceType(entry DatabaseSource) string {
	return strings.ToLower(strings.TrimSpace(entry.DatabaseType))
}

// boolPtr is a *bool for catalog Enabled literals.
func boolPtr(v bool) *bool {
	return &v
}

// enabledSourceKeys is enabled catalog keys in lexicographic order.
func enabledSourceKeys(cfg *Config) []string {
	if cfg.DatabaseSources == nil {
		return nil
	}
	var keys []string
	for name, entry := range cfg.DatabaseSources {
		if sourceEnabled(entry) {
			keys = append(keys, name)
		}
	}
	sort.Strings(keys)
	return keys
}

// catalogSource builds a dbsource.Config from one catalog key.
func catalogSource(cfg *Config, key, databaseType string) dbsource.Config {
	key = strings.TrimSpace(key)
	if key == "" {
		return dbsource.Config{}
	}
	var entry DatabaseSource
	if cfg.DatabaseSources != nil {
		entry = cfg.DatabaseSources[key]
	}
	return dbsource.Config{
		Key:             key,
		URL:             strings.TrimSpace(entry.URL),
		Path:            strings.TrimSpace(entry.Path),
		Headers:         entry.Headers,
		DatabaseType:    firstNonEmpty(entry.DatabaseType, databaseType),
		Archive:         entry.Archive,
		Dir:             strings.TrimSpace(cfg.DatabaseAutoUpdateDir),
		MinAge:          dbsource.DefaultMinAge,
		DefaultFileName: strings.TrimSpace(entry.DefaultFile),
	}
}

// firstNonEmpty returns the first non-blank value.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// insertReservedCatalog adds shipped seed and download rows when the key is absent.
func insertReservedCatalog(cfg *Config) {
	if cfg.DatabaseSources == nil {
		cfg.DatabaseSources = make(map[string]DatabaseSource)
	}
	insertCatalogIfAbsent(cfg, DefaultIP2LocationCatalogKey, DatabaseSource{
		URL:                 DefaultIP2LocationLiteURL,
		DatabaseType:        dbsource.TypeBIN,
		Archive:             dbsource.ArchiveZIP,
		DefaultFile:         DefaultIP2LocationGeoFile,
		FieldsPreconfigured: dbwrappers.PresetIP2LocationLite,
	})
	insertCatalogIfAbsent(cfg, DefaultIPinfoCatalogKey, DatabaseSource{
		DatabaseType:        dbsource.TypeMMDB,
		DefaultFile:         DefaultIPinfoFile,
		Enabled:             boolPtr(false),
		FieldsPreconfigured: dbwrappers.PresetIPinfoLite,
	})
	insertCatalogIfAbsent(cfg, DefaultMaxmindCatalogKey, DatabaseSource{
		DatabaseType:        dbsource.TypeMMDB,
		DefaultFile:         DefaultMaxMindSeedFile,
		Enabled:             boolPtr(false),
		FieldsPreconfigured: dbwrappers.PresetMaxMindCountry,
	})
	insertCatalogIfAbsent(cfg, DefaultGeoliteCatalogKey, DatabaseSource{
		URL:                 DefaultGeoliteURL,
		DatabaseType:        dbsource.TypeMMDB,
		Archive:             dbsource.ArchiveNone,
		Enabled:             boolPtr(false),
		FieldsPreconfigured: dbwrappers.PresetMaxMindCountry,
	})
}

// insertCatalogIfAbsent writes row when name is not already in the catalog.
func insertCatalogIfAbsent(cfg *Config, name string, row DatabaseSource) {
	if _, ok := cfg.DatabaseSources[name]; ok {
		return
	}
	cfg.DatabaseSources[name] = row
}

// applyTempAutoUpdateDir sets a process temp dir when an enabled URL has no operator dir.
func applyTempAutoUpdateDir(cfg *Config, logger *slog.Logger) {
	if strings.TrimSpace(cfg.DatabaseAutoUpdateDir) != "" {
		return
	}
	if !enabledURLNeedsDir(cfg) {
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	dir := filepath.Join(os.TempDir(), defaultAutoUpdateDirName)
	logger.Warn("databaseAutoUpdateDir is empty; using temp dir", "dir", dir)
	cfg.DatabaseAutoUpdateDir = dir
}

// enabledURLNeedsDir reports whether an enabled catalog row downloads a file. An http row does not.
func enabledURLNeedsDir(cfg *Config) bool {
	for _, key := range enabledSourceKeys(cfg) {
		entry := cfg.DatabaseSources[key]
		if sourceType(entry) != dbwrappers.TypeHTTP && strings.TrimSpace(entry.URL) != "" {
			return true
		}
	}
	return false
}

// validateDatabaseSources normalizes rows and checks enabled format/fields.
func validateDatabaseSources(cfg *Config) error {
	for name, entry := range cfg.DatabaseSources {
		if sourceType(entry) == dbwrappers.TypeHTTP {
			if entry.Archive != "" || entry.Path != "" || entry.DefaultFile != "" {
				return fmt.Errorf("databaseSources.%s: archive, path and defaultFile are not valid with databaseType %s", name, dbwrappers.TypeHTTP)
			}
			// The rest is checked below, once the row is enabled.
			continue
		}
		if entry.HTTP != (HTTPLookup{}) {
			return fmt.Errorf("databaseSources.%s: the http settings (http.timeout, http.maxIPsPerRequest, http.cacheTTL, http.cacheMaxEntries, http.redis) are only valid with databaseType %s", name, dbwrappers.TypeHTTP)
		}
		c := dbsource.Config{
			Key:          name,
			URL:          entry.URL,
			DatabaseType: entry.DatabaseType,
			Archive:      entry.Archive,
		}
		if err := dbsource.Normalize(&c); err != nil {
			return fmt.Errorf("databaseSources.%s: %w", name, err)
		}
	}
	enabled := enabledSourceKeys(cfg)
	if len(enabled) == 0 {
		return fmt.Errorf("no enabled databaseSources")
	}
	for _, key := range enabled {
		entry := cfg.DatabaseSources[key]
		databaseType := sourceType(entry)
		switch databaseType {
		case dbsource.TypeBIN, dbsource.TypeMMDB, dbwrappers.TypeHTTP:
		default:
			return fmt.Errorf("databaseSources.%s: unknown or empty databaseType %q", key, entry.DatabaseType)
		}
		if strings.TrimSpace(entry.Copy) != "" && databaseType != dbsource.TypeBIN {
			return fmt.Errorf("databaseSources.%s: copy is only valid with databaseType %s", key, dbsource.TypeBIN)
		}
		if _, err := dbwrappers.ParseCopyMode(entry.Copy); err != nil {
			return fmt.Errorf("databaseSources.%s: %w", key, err)
		}
		if entry.CacheMaxEntries != 0 && databaseType != dbsource.TypeBIN {
			return fmt.Errorf("databaseSources.%s: cacheMaxEntries is only valid with databaseType %s; the cache of an http source is http.cacheMaxEntries", key, dbsource.TypeBIN)
		}
		if entry.CacheMaxEntries < 0 {
			return fmt.Errorf("databaseSources.%s: cacheMaxEntries must not be negative", key)
		}
		fields, err := resolveSourceFields(entry, databaseType)
		if err != nil {
			return fmt.Errorf("databaseSources.%s: %w", key, err)
		}
		if databaseType == dbwrappers.TypeHTTP {
			if err := validateHTTPSource(entry, fields); err != nil {
				return fmt.Errorf("databaseSources.%s: %w", key, err)
			}
		}
		// Expand the preset into Fields. Clear the name so a later Prepare is not both-set.
		entry.DatabaseType = databaseType
		entry.bound = fields
		entry.Fields = fields.CatalogYAML()
		entry.FieldsPreconfigured = ""
		cfg.DatabaseSources[key] = entry
	}
	return nil
}

// validateHTTPSource checks the URL, timeout, and paths of an enabled http row.
func validateHTTPSource(entry DatabaseSource, fields dbwrappers.FieldMap) error {
	if entry.HTTP.MaxIPsPerRequest < 0 {
		return fmt.Errorf("http.maxIPsPerRequest must be a positive number")
	}
	httpCfg, err := httpSourceConfig("", entry)
	if err != nil {
		return err
	}
	return dbwrappers.ValidateHTTP(httpCfg, fields)
}

// httpMaxIPs is the client IPs one request may have before an http row denies it.
func httpMaxIPs(entry DatabaseSource) int {
	if entry.HTTP.MaxIPsPerRequest == 0 {
		return dbwrappers.DefaultHTTPMaxIPs
	}
	return entry.HTTP.MaxIPsPerRequest
}

// httpSourceConfig builds the HTTP source settings of one catalog row.
func httpSourceConfig(key string, entry DatabaseSource) (dbwrappers.HTTPConfig, error) {
	timeout := dbwrappers.DefaultHTTPTimeout
	if raw := strings.TrimSpace(entry.HTTP.Timeout); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil || parsed <= 0 {
			return dbwrappers.HTTPConfig{}, fmt.Errorf("http.timeout %q is not a positive duration (for example 750ms)", raw)
		}
		timeout = parsed
	}
	cacheTTL := dbwrappers.DefaultHTTPCacheTTL
	if raw := strings.TrimSpace(entry.HTTP.CacheTTL); raw != "" {
		parsed, err := time.ParseDuration(raw)
		if err != nil {
			return dbwrappers.HTTPConfig{}, fmt.Errorf("http.cacheTTL %q is not a duration (for example 24h)", raw)
		}
		cacheTTL = parsed
	}
	cacheMaxEntries := entry.HTTP.CacheMaxEntries
	if cacheMaxEntries == 0 {
		cacheMaxEntries = dbwrappers.DefaultHTTPCacheMaxEntries
	}
	return dbwrappers.HTTPConfig{
		Key:     key,
		URL:     strings.TrimSpace(entry.URL),
		Headers: entry.Headers,
		Timeout: timeout,

		CacheTTL:        cacheTTL,
		CacheMaxEntries: cacheMaxEntries,
		Redis: dbwrappers.HTTPRedisConfig{
			Address:  strings.TrimSpace(entry.HTTP.Redis.Address),
			Username: entry.HTTP.Redis.Username,
			Password: entry.HTTP.Redis.Password,
			Database: entry.HTTP.Redis.Database,
			TLS:      entry.HTTP.Redis.TLS,
		},
	}, nil
}

// resolveSourceFields expands a preset or validates an operator map. Both set is an error.
func resolveSourceFields(entry DatabaseSource, databaseType string) (dbwrappers.FieldMap, error) {
	preset := strings.ToLower(strings.TrimSpace(entry.FieldsPreconfigured))
	if len(entry.Fields) > 0 && preset != "" {
		return nil, fmt.Errorf("set fields or fieldsPreconfigured, not both")
	}
	if preset != "" {
		format, fields, ok := dbwrappers.Preset(preset)
		if !ok {
			return nil, fmt.Errorf("unknown fieldsPreconfigured %q (see dbwrappers.PresetNames)",
				entry.FieldsPreconfigured)
		}
		if format != databaseType {
			return nil, fmt.Errorf("fieldsPreconfigured %s is %s; row is %s", preset, format, databaseType)
		}
		return fields, nil
	}
	if len(entry.Fields) == 0 {
		return nil, fmt.Errorf("set fields or fieldsPreconfigured; plugin does not start; this middleware is not applied")
	}
	parsed, err := dbwrappers.ParseFields(entry.Fields)
	if err != nil {
		return nil, fmt.Errorf("fields: %w", err)
	}
	out := make(dbwrappers.FieldMap, len(parsed))
	for path, field := range parsed {
		path = strings.TrimSpace(path)
		key := strings.ToLower(strings.TrimSpace(field.Key))
		if path == "" {
			return nil, fmt.Errorf("fields has an empty path")
		}
		if !dbprovider.KnownMetaKey(key) {
			return nil, fmt.Errorf("unknown fields value %q for path %q (supported: %s)",
				field.Key, path, strings.Join(dbprovider.MetaKeys(), ", "))
		}
		out[path] = dbwrappers.Field{Key: key, Type: field.Type}
	}
	return out, nil
}

// normalizeRequestHeaderEnrich canonicalizes header names and checks metadata keys.
func normalizeRequestHeaderEnrich(in map[string]string) (map[string]string, error) {
	if len(in) == 0 {
		return map[string]string{}, nil
	}
	out := make(map[string]string, len(in))
	for header, key := range in {
		k := strings.ToLower(strings.TrimSpace(key))
		if !dbprovider.KnownMetaKey(k) {
			return nil, fmt.Errorf("unknown requestHeaderEnrich metadata key %q (supported: %s)",
				key, strings.Join(dbprovider.MetaKeys(), ", "))
		}
		out[http.CanonicalHeaderKey(header)] = k
	}
	return out, nil
}

// foldCountryHeader copies countryHeader into requestHeaderEnrich as key country
// so lookup writes the bridge header. A set enrich mapping for the same name wins.
func foldCountryHeader(countryHeader string, enrich map[string]string) map[string]string {
	h := strings.TrimSpace(countryHeader)
	if h == "" {
		return enrich
	}
	canon := http.CanonicalHeaderKey(h)
	if enrich == nil {
		enrich = map[string]string{}
	}
	if _, exists := enrich[canon]; !exists {
		enrich[canon] = dbprovider.MetaCountry
	}
	return enrich
}

// warnCountryHeaderNonCountry logs when countryHeader is mapped to a non-country enrich key.
func warnCountryHeaderNonCountry(logger *slog.Logger, countryHeader string, enrich map[string]string) {
	canon := http.CanonicalHeaderKey(strings.TrimSpace(countryHeader))
	key, ok := enrich[canon]
	if !ok || key == dbprovider.MetaCountry {
		return
	}
	logger.Warn("countryHeader is filled with a non-country enrich value",
		"header", canon, "key", key)
}
