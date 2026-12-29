package dbwrappers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
)

const (
	// DefaultHTTPMaxIPs is the client IPs one request may list when http.maxIPsPerRequest is omitted.
	DefaultHTTPMaxIPs = 10
	// TypeHTTP is the databaseType of a row that asks an HTTP service instead of a file.
	TypeHTTP = "http"
	// DefaultHTTPTimeout bounds one lookup when the row sets no http.timeout.
	DefaultHTTPTimeout = 750 * time.Millisecond

	// httpIPPlaceholder is replaced by the client IP in the row URL.
	httpIPPlaceholder = "{ip}"
	// httpBodyPath is the fields path that means the whole plain-text response.
	httpBodyPath = "$body"
	// httpMaxBodyBytes caps the response read for one lookup.
	httpMaxBodyBytes = 64 * 1024
	// httpMaxValueBytes caps one value: it becomes a request header.
	httpMaxValueBytes = 256
	// httpIdleConnsPerHost keeps connections open between lookups. Go's default is 2.
	httpIdleConnsPerHost = 32
	// unknownCountryDash is how some vendors say an IP has no country.
	unknownCountryDash = "-"
)

// HTTPConfig is one HTTP lookup service.
type HTTPConfig struct {
	Key     string
	URL     string
	Headers map[string]string
	Timeout time.Duration
	// CacheTTL is how long an answer is kept. 0 turns the cache off.
	CacheTTL        time.Duration
	CacheMaxEntries int
	// CoalesceLookups makes requests that miss the same IP together share one call.
	CoalesceLookups bool
	Redis           HTTPRedisConfig
	// OwnerPlugin, OwnerLevel and OwnerFormat name who logs for a shared source, like BINConfig.
	OwnerPlugin string
	OwnerLevel  string
	OwnerFormat string
}

// HTTPSource looks IPs up with one GET each. It keeps no state between lookups.
type HTTPSource struct {
	cfg    HTTPConfig
	client *http.Client
	logger *slog.Logger
}

// ValidateHTTP checks the URL template and the fields paths of an http row. Errors do not quote the URL.
func ValidateHTTP(cfg HTTPConfig, fields FieldMap) error {
	parsed, err := url.Parse(cfg.URL)
	if err != nil {
		return fmt.Errorf("url is not a valid URL")
	}
	if (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("url must be an http or https URL")
	}
	// The client must not choose which host the plugin calls.
	if strings.Contains(parsed.Host, httpIPPlaceholder) {
		return fmt.Errorf("url must not have %s in the host", httpIPPlaceholder)
	}
	// Only the path and the query reach the service; a fragment is never sent.
	// The raw URL is checked because that is where the IP is written: "%7Bip%7D" would never match.
	sent, _, _ := strings.Cut(cfg.URL, "#")
	if !strings.Contains(sent, httpIPPlaceholder) {
		return fmt.Errorf("url must contain %s in the path or query", httpIPPlaceholder)
	}
	if _, ok := fields[httpBodyPath]; ok && len(fields) > 1 {
		return fmt.Errorf("fields path %s cannot be combined with other paths", httpBodyPath)
	}
	for name, value := range cfg.Headers {
		if !validHeaderName(name) {
			return fmt.Errorf("headers has an invalid name %q", name)
		}
		// The value may be a token, so it is not quoted.
		if strings.IndexFunc(value, func(r rune) bool { return r != '\t' && unicode.IsControl(r) }) >= 0 {
			return fmt.Errorf("headers %s has a line break or control character in its value", name)
		}
	}
	return validateHTTPCache(cfg)
}

// validHeaderName reports whether name is an RFC 9110 token. net/http refuses to send anything else.
func validHeaderName(name string) bool {
	for _, r := range name {
		alphanumeric := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if !alphanumeric && !strings.ContainsRune("!#$%&'*+-.^_`|~", r) {
			return false
		}
	}
	return name != ""
}

// NewHTTPSource returns a source for a config ValidateHTTP accepted.
func NewHTTPSource(cfg HTTPConfig, logger *slog.Logger) *HTTPSource {
	if logger == nil {
		logger = slog.Default()
	}
	client := &http.Client{
		Timeout: cfg.Timeout,
		// Row headers may carry credentials, and Go sends custom headers to the redirect target.
		// The parameters are named because Yaegi panics on this call when they are not.
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	if shared, ok := http.DefaultTransport.(*http.Transport); ok {
		transport := shared.Clone()
		transport.MaxIdleConnsPerHost = httpIdleConnsPerHost
		client.Transport = transport
	}
	return &HTTPSource{cfg: cfg, client: client, logger: logger}
}

// LookupRecord asks the service about ip and fills the mapped keys. A failure is logged here,
// because the merge drops it when another source answers. ctx is the client request: when the
// client leaves, the call ends.
func (s *HTTPSource) LookupRecord(ctx context.Context, ip string, fields FieldMap) (dbprovider.Record, error) {
	ipAddr, err := publicIP(ip)
	if err != nil || ipAddr == nil {
		return dbprovider.Record{}, err
	}
	rec, err := s.lookup(ctx, ipAddr, fields)
	if err != nil {
		level := slog.LevelWarn
		if errors.Is(err, context.Canceled) {
			// The client left; the service did not fail.
			level = slog.LevelDebug
		}
		s.logger.Log(ctx, level, "http source lookup failed", "key", s.cfg.Key, "ip", ipAddr.String(), "error", err)
		return dbprovider.Record{}, fmt.Errorf("http source %s: %w", s.cfg.Key, err)
	}
	return rec, nil
}

// publicIP parses ip. It is nil without an error for an address the service must not be asked about:
// none knows these, and they describe the operator's network.
func publicIP(ip string) (net.IP, error) {
	ipAddr := net.ParseIP(ip)
	if ipAddr == nil {
		return nil, fmt.Errorf("unable to parse IP address")
	}
	if !ipAddr.IsGlobalUnicast() || ipAddr.IsPrivate() || isCarrierNAT(ipAddr) {
		return nil, nil
	}
	return ipAddr, nil
}

// isCarrierNAT reports whether ipAddr is in 100.64.0.0/10, shared address space (RFC 6598).
func isCarrierNAT(ipAddr net.IP) bool {
	ipv4 := ipAddr.To4()
	return ipv4 != nil && ipv4[0] == 100 && ipv4[1]&0xc0 == 64
}

// lookup sends the request and maps the response.
func (s *HTTPSource) lookup(ctx context.Context, ipAddr net.IP, fields FieldMap) (dbprovider.Record, error) {
	body, err := s.get(ctx, ipAddr)
	if err != nil {
		return dbprovider.Record{}, err
	}
	value, err := httpValueReader(body, fields)
	if err != nil {
		return dbprovider.Record{}, err
	}
	var rec dbprovider.Record
	fields.apply(&rec, value)
	rec.Country, err = httpCountry(rec.Country)
	if err != nil {
		return dbprovider.Record{}, err
	}
	return rec, nil
}

// get returns the body of a 200 response. Errors omit the URL: it may hold a token.
func (s *HTTPSource) get(ctx context.Context, ipAddr net.IP) ([]byte, error) {
	target := strings.ReplaceAll(s.cfg.URL, httpIPPlaceholder, ipAddr.String())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("request could not be built")
	}
	for name, value := range s.cfg.Headers {
		// net/http sends req.Host and ignores a Host entry in the header map.
		if strings.EqualFold(name, "Host") {
			req.Host = value
			continue
		}
		req.Header.Set(name, value)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", withoutRequestURL(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		// The connection is reused only when the body was read to its end.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, httpMaxBodyBytes))
		return nil, fmt.Errorf("service answered status %d", resp.StatusCode)
	}
	// One byte over the cap tells a full body from a cut one.
	body, err := io.ReadAll(io.LimitReader(resp.Body, httpMaxBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("response could not be read: %w", withoutRequestURL(err))
	}
	if len(body) > httpMaxBodyBytes {
		return nil, fmt.Errorf("response is larger than %d bytes", httpMaxBodyBytes)
	}
	return body, nil
}

// withoutRequestURL drops the *url.Error wrapper, whose message quotes the full URL. An error about
// a malformed response quotes that response, which may echo the URL, so it becomes a fixed text.
func withoutRequestURL(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) && urlErr.Err != nil {
		err = urlErr.Err
	}
	var netErr net.Error
	message := err.Error()
	if errors.As(err, &netErr) || errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) ||
		strings.HasPrefix(message, "tls: ") || strings.HasPrefix(message, "x509: ") {
		return err
	}
	return fmt.Errorf("the service sent an invalid response")
}

// httpValueReader returns the function that reads one fields path from body.
func httpValueReader(body []byte, fields FieldMap) (func(path string) string, error) {
	if _, ok := fields[httpBodyPath]; ok {
		return func(path string) string { return httpValue(fields[path].Key, string(body)) }, nil
	}
	var document any
	if err := json.Unmarshal(body, &document); err != nil {
		return nil, fmt.Errorf("response is not JSON")
	}
	return func(path string) string {
		recordKey := fields[path].Key
		return httpValue(recordKey, stringifyMMDB(recordKey, jsonScalar(document, path)))
	}, nil
}

// jsonScalar walks a dotted path; a numeric part indexes an array. Missing values, objects, and arrays are nil.
func jsonScalar(document any, path string) any {
	current := document
	for _, part := range strings.Split(path, ".") {
		switch node := current.(type) {
		case map[string]any:
			current = node[part]
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(node) {
				return nil
			}
			current = node[index]
		default:
			return nil
		}
	}
	switch current.(type) {
	case string, float64, bool:
		return current
	default:
		return nil
	}
}

// httpValue trims a response value. One that is not safe as a request header is empty, except
// the country: httpCountry has to see a bad one to fail the lookup.
func httpValue(recordKey, raw string) string {
	value := strings.TrimSpace(raw)
	if recordKey == dbprovider.MetaCountry {
		return value
	}
	if len(value) > httpMaxValueBytes || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return ""
	}
	return value
}

// httpCountry is the uppercase two-letter code, or empty for an unknown country.
func httpCountry(raw string) (string, error) {
	if raw == "" || raw == unknownCountryDash {
		return "", nil
	}
	country := strings.ToUpper(raw)
	if len(country) != 2 || country[0] < 'A' || country[0] > 'Z' || country[1] < 'A' || country[1] > 'Z' {
		return "", fmt.Errorf("country in the response is not a two-letter code")
	}
	return country, nil
}
