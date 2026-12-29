package geoblock

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// These cases come from failures reported by users of another GeoIP plugin that depends on an HTTP service.

// swissOnlyConfig allows CH only and has rows as its only sources.
func swissOnlyConfig(rows map[string]DatabaseSource) *Config {
	sources := map[string]DatabaseSource{DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false)}}
	for key, row := range rows {
		sources[key] = row
	}
	return &Config{
		Mode:                 ModeEnrichAndBlock,
		DatabaseSources:      sources,
		AllowedCountries:     []string{"CH"},
		BanIfError:           true,
		DisallowedStatusCode: http.StatusForbidden,
		IPHeaders:            []string{"x-forwarded-for"},
		IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		CountryHeader:        "X-Country",
	}
}

// textRow is an http row whose whole response body is the country.
func textRow(rowURL string) DatabaseSource {
	row := httpRow(rowURL, 0)
	row.Fields = map[string]any{"$body": "country"}
	return row
}

// serveForwarded sends one request with X-Forwarded-For and returns the response status.
func serveForwarded(handler http.Handler, forwardedFor string) int {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", forwardedFor)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr.Code
}

// A blocked request must not reach the backend: a 403 status can still carry the backend's page.
func TestHTTPSource_BlockedRequestNeverReachesBackend(t *testing.T) {
	denied, _ := newGeoService(t, http.StatusOK, "US")
	down, _ := newGeoService(t, http.StatusBadGateway, "")
	for name, rowURL := range map[string]string{"country not allowed": denied, "service down": down} {
		t.Run(name, func(t *testing.T) {
			backendCalls := 0
			backend := http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				backendCalls++
				_, _ = rw.Write([]byte("private page"))
			})
			handler, err := newRoute(holdCtx(t), backend, swissOnlyConfig(map[string]DatabaseSource{"api": textRow(rowURL)}), pluginName)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-Forwarded-For", "8.8.8.8")
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != http.StatusForbidden || backendCalls != 0 || strings.Contains(rr.Body.String(), "private page") {
				t.Errorf("status %d, backend calls %d, body %q", rr.Code, backendCalls, rr.Body.String())
			}
		})
	}
}

// A second service answers while the first one is down, slow, or returns an error page with status 200.
func TestHTTPSource_FailsOverToAnotherService(t *testing.T) {
	works, _ := newGeoService(t, http.StatusOK, "CH\n")
	down, _ := newGeoService(t, http.StatusServiceUnavailable, "")
	page, _ := newGeoService(t, http.StatusOK, "<html>maintenance</html>")
	slow := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = rw.Write([]byte("US"))
	}))
	t.Cleanup(slow.Close)
	for name, firstURL := range map[string]string{"down": down, "error page": page, "slow": slow.URL + "/{ip}"} {
		t.Run(name, func(t *testing.T) {
			first := textRow(firstURL)
			first.Priority = 10
			if name == "slow" {
				first.HTTP.Timeout = "50ms"
			}
			handler, err := newRoute(holdCtx(t), &noopHandler{},
				swissOnlyConfig(map[string]DatabaseSource{"first": first, "second": textRow(works)}), pluginName)
			if err != nil {
				t.Fatal(err)
			}
			if got := serveForwarded(handler, "8.8.8.8"); got != http.StatusTeapot {
				t.Errorf("status: got %d want %d", got, http.StatusTeapot)
			}
		})
	}
}

// With banIfError false an outage does not block, and the country policy still applies.
func TestHTTPSource_OutageWithBanIfErrorFalse(t *testing.T) {
	down, _ := newGeoService(t, http.StatusInternalServerError, "")
	for defaultAllow, want := range map[bool]int{true: http.StatusTeapot, false: http.StatusForbidden} {
		cfg := swissOnlyConfig(map[string]DatabaseSource{"api": textRow(down)})
		cfg.BanIfError = false
		cfg.DefaultAllow = defaultAllow
		handler, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Fatal(err)
		}
		if got := serveForwarded(handler, "8.8.8.8"); got != want {
			t.Errorf("defaultAllow %v: got %d want %d", defaultAllow, got, want)
		}
	}
}

// The service must receive a bare address however the proxy wrote it.
func TestHTTPSource_AddressFormsFromProxies(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		mu.Lock()
		asked = append(asked, strings.TrimPrefix(req.URL.Path, "/"))
		mu.Unlock()
		_, _ = rw.Write([]byte("CH"))
	}))
	t.Cleanup(srv.Close)
	row := textRow(srv.URL + "/{ip}")
	row.HTTP.CacheTTL = "0" // Several cases are the same address.
	handler, err := newRoute(holdCtx(t), &noopHandler{}, swissOnlyConfig(map[string]DatabaseSource{"api": row}), pluginName)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		forwardedFor string
		wantStatus   int
		wantAsked    string
	}{
		{"8.8.8.8:23200", http.StatusTeapot, "8.8.8.8"},
		{"[2001:4860:4860::8888]:23200", http.StatusTeapot, "2001:4860:4860::8888"},
		{"[2001:4860:4860::8888]", http.StatusTeapot, "2001:4860:4860::8888"},
		{"::ffff:8.8.8.8", http.StatusTeapot, "8.8.8.8"},
		{" 8.8.8.8 , 1.1.1.1 ", http.StatusTeapot, "8.8.8.8 1.1.1.1"},
		{"8.8.8.8,,", http.StatusTeapot, "8.8.8.8"},
		{"8.8.8.8, garbage", http.StatusForbidden, "8.8.8.8"},
		{"unknown", http.StatusForbidden, ""},
		{"100.106.100.77", http.StatusForbidden, ""}, // Tailscale and carrier-grade NAT
	} {
		asked = nil
		if got := serveForwarded(handler, tt.forwardedFor); got != tt.wantStatus {
			t.Errorf("%q: status %d want %d", tt.forwardedFor, got, tt.wantStatus)
		}
		if got := strings.Join(asked, " "); got != tt.wantAsked {
			t.Errorf("%q: service was asked %q want %q", tt.forwardedFor, got, tt.wantAsked)
		}
	}
}

// Simultaneous clients must not receive each other's country.
func TestHTTPSource_ConcurrentClientsKeepTheirCountry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		country := "CH"
		if strings.HasPrefix(req.URL.Path, "/8.8.4.") {
			country = "US"
		}
		_, _ = rw.Write([]byte(country))
	}))
	t.Cleanup(srv.Close)
	row := textRow(srv.URL + "/{ip}")
	row.HTTP.Timeout = "10s"
	handler, err := newRoute(holdCtx(t), &noopHandler{}, swissOnlyConfig(map[string]DatabaseSource{"api": row}), pluginName)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var wrong int32
	for i := 0; i < 50; i++ {
		for network, want := range map[string]int{"8.8.8": http.StatusTeapot, "8.8.4": http.StatusForbidden} {
			wg.Add(1)
			go func(ip string, want int) {
				defer wg.Done()
				if serveForwarded(handler, ip) != want {
					atomic.AddInt32(&wrong, 1)
				}
			}(fmt.Sprintf("%s.%d", network, i), want)
		}
	}
	wg.Wait()
	if wrong != 0 {
		t.Errorf("%d requests got another client's decision", wrong)
	}
}

// An untrusted certificate is a failure, and the error (which is logged) must not show the token in the url.
func TestHTTPSource_UntrustedCertificateIsAFailure(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = rw.Write([]byte("CH"))
	}))
	t.Cleanup(srv.Close)
	plugin, err := newTestPlugin(holdCtx(t), swissOnlyConfig(map[string]DatabaseSource{
		"api": textRow(srv.URL + "/{ip}?token=secret"),
	}), pluginName)
	if err != nil {
		t.Fatal(err)
	}
	_, err = plugin.Lookup("8.8.8.8")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("got %v", err)
	}
}

// ipList is n different public IPs as an X-Forwarded-For value.
func ipList(n int) string {
	ips := make([]string, n)
	for i := range ips {
		ips[i] = fmt.Sprintf("8.8.8.%d", i+1)
	}
	return strings.Join(ips, ", ")
}

// Listing many IPs must not turn one request into many lookups, nor get the client in.
func TestHTTPSource_LimitsIPsPerRequest(t *testing.T) {
	for _, tt := range []struct {
		name       string
		limit      int
		strategy   string
		ips        int
		wantStatus int
		wantCalls  int32
	}{
		{"at the default limit", 0, IPHeaderStrategyCheckAll, 10, http.StatusTeapot, 10},
		{"over the default limit", 0, IPHeaderStrategyCheckAll, 11, http.StatusForbidden, 0},
		{"over a configured limit", 2, IPHeaderStrategyCheckAll, 3, http.StatusForbidden, 0},
		{"raised limit", 20, IPHeaderStrategyCheckAll, 11, http.StatusTeapot, 11},
		{"first public IP", 2, IPHeaderStrategyCheckFirstNonePrivate, 3, http.StatusForbidden, 0},
		{"one evaluated IP has no limit", 2, IPHeaderStrategyCheckFirst, 50, http.StatusTeapot, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rowURL, calls := newGeoService(t, http.StatusOK, "CH")
			row := textRow(rowURL)
			row.HTTP.MaxIPsPerRequest = tt.limit
			cfg := swissOnlyConfig(map[string]DatabaseSource{"api": row})
			cfg.IPHeaderStrategy = tt.strategy
			// Fail-open settings: the limit still denies.
			cfg.BanIfError = false
			cfg.DefaultAllow = true
			handler, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
			if err != nil {
				t.Fatal(err)
			}
			if got := serveForwarded(handler, ipList(tt.ips)); got != tt.wantStatus {
				t.Errorf("status: got %d want %d", got, tt.wantStatus)
			}
			if got := atomic.LoadInt32(calls); got != tt.wantCalls {
				t.Errorf("service calls: got %d want %d", got, tt.wantCalls)
			}
		})
	}
}

// Only addresses that would be looked up count: private proxies in the chain are free.
func TestHTTPSource_LimitCountsOnlyPublicIPs(t *testing.T) {
	const proxies = "10.0.0.1, 10.0.0.2, 10.0.0.3, 10.0.0.4"
	for _, strategy := range []string{IPHeaderStrategyCheckAll, IPHeaderStrategyCheckFirstNonePrivate} {
		rowURL, calls := newGeoService(t, http.StatusOK, "CH")
		row := textRow(rowURL)
		row.HTTP.MaxIPsPerRequest = 1
		cfg := swissOnlyConfig(map[string]DatabaseSource{"api": row})
		cfg.IPHeaderStrategy = strategy
		cfg.AllowPrivate = true
		handler, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Fatal(err)
		}
		if got := serveForwarded(handler, proxies+", 8.8.8.8"); got != http.StatusTeapot || atomic.LoadInt32(calls) != 1 {
			t.Errorf("%s: status %d, service calls %d", strategy, got, atomic.LoadInt32(calls))
		}
	}
}

// enrich cannot deny, so over the limit it still reports the country of the first hops. A blocked
// client must not reach a fail-open block middleware as "unknown" by listing more IPs.
func TestHTTPSource_LimitInEnrichThenBlock(t *testing.T) {
	for _, tt := range []struct {
		name       string
		country    string
		banIfError bool
		wantStatus int
		wantHeader string
	}{
		{"blocked country, fail open", "RU", false, http.StatusForbidden, "RU"},
		{"allowed country", "CH", true, http.StatusTeapot, "CH"},
		{"unknown country, fail closed", "-", true, http.StatusForbidden, EnrichNullAlias},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rowURL, calls := newGeoService(t, http.StatusOK, tt.country)
			enrichCfg := swissOnlyConfig(map[string]DatabaseSource{"api": textRow(rowURL)})
			enrichCfg.Mode = ModeEnrich
			enrichCfg.IPHeaders = []string{"cf-connecting-ip", "x-forwarded-for"}
			blockCfg := swissOnlyConfig(nil)
			blockCfg.Mode = ModeBlock
			blockCfg.IPHeaders = enrichCfg.IPHeaders
			blockCfg.AllowedCountries = nil
			blockCfg.BlockedCountries = []string{"RU"}
			blockCfg.DefaultAllow = true
			blockCfg.BanIfError = tt.banIfError
			block, err := newRoute(holdCtx(t), &noopHandler{}, blockCfg, "block")
			if err != nil {
				t.Fatal(err)
			}
			enrich, err := newRoute(holdCtx(t), block, enrichCfg, "enrich")
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Cf-Connecting-Ip", "5.5.5.5")
			req.Header.Set("X-Forwarded-For", ipList(20))
			req.Header.Set("X-Country", "CH") // Set by the client
			rr := httptest.NewRecorder()
			enrich.ServeHTTP(rr, req)
			if rr.Code != tt.wantStatus || req.Header.Get("X-Country") != tt.wantHeader {
				t.Errorf("status %d country %q, want %d %q", rr.Code, req.Header.Get("X-Country"), tt.wantStatus, tt.wantHeader)
			}
			if got := atomic.LoadInt32(calls); got != 10 {
				t.Errorf("service calls: got %d want 10", got)
			}
		})
	}
}

// The ban page prints the client address, which is a request header.
func TestBanPage_EscapesClientValues(t *testing.T) {
	rowURL, _ := newGeoService(t, http.StatusOK, "CH")
	cfg := swissOnlyConfig(map[string]DatabaseSource{"api": textRow(rowURL)})
	plugin, err := newTestPlugin(holdCtx(t), cfg, pluginName)
	if err != nil {
		t.Fatal(err)
	}
	plugin.banHtmlContent = "<p>{{.IP}} {{.Country}}</p>"
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "<script>alert(1)</script>")
	rr := httptest.NewRecorder()
	plugin.ServeHTTP(rr, req, &noopHandler{})
	if rr.Code != http.StatusForbidden || strings.Contains(rr.Body.String(), "<script>") {
		t.Errorf("status %d body %q", rr.Code, rr.Body.String())
	}
}

// Local databases cost nothing per IP, so they have no limit.
func TestLocalSource_HasNoIPLimit(t *testing.T) {
	cfg := swissOnlyConfig(nil)
	cfg.DatabaseSources = seedCatalog(dbFilePath)
	cfg.AllowedCountries = []string{"US"}
	handler, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
	if err != nil {
		t.Fatal(err)
	}
	if got := serveForwarded(handler, ipList(50)); got != http.StatusTeapot {
		t.Errorf("status: got %d want %d", got, http.StatusTeapot)
	}
}

// When the client leaves, the call ends at once and the backend is not reached, even fail-open.
func TestHTTPSource_ClientLeavesDuringLookup(t *testing.T) {
	asked := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		close(asked)
		<-release
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })
	row := textRow(srv.URL + "/{ip}")
	row.HTTP.Timeout = "30s"
	cfg := swissOnlyConfig(map[string]DatabaseSource{"api": row})
	// The second source answers without a country, which must not turn the disconnect into a success.
	other, _ := newGeoService(t, http.StatusOK, `{"city":"Bern"}`)
	cfg.DatabaseSources["other"] = httpRow(other, -1)
	cfg.RequestHeaderEnrich = map[string]string{"X-City": "city"}
	cfg.BanIfError = false
	cfg.DefaultAllow = true
	backendCalled := false
	backend := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { backendCalled = true })
	handler, err := newRoute(holdCtx(t), backend, cfg, pluginName)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-asked
		cancel()
	}()
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	req.Header.Set("X-Forwarded-For", "8.8.8.8, 1.1.1.1")
	rr := httptest.NewRecorder()
	start := time.Now()
	handler.ServeHTTP(rr, req)
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("the lookup went on for %v after the client left", elapsed)
	}
	if backendCalled || rr.Code != statusClientClosedRequest {
		t.Errorf("backend called %v, status %d", backendCalled, rr.Code)
	}
}

// The lowest limit of the http rows applies, a skip rule wins over it, and the reason is reported.
func TestHTTPSource_LimitAcrossRowsAndSkipRules(t *testing.T) {
	rowURL, calls := newGeoService(t, http.StatusOK, "CH")
	for _, limits := range [][2]int{{1, 5}, {5, 1}} {
		first, second := textRow(rowURL), textRow(rowURL)
		first.HTTP.MaxIPsPerRequest, second.HTTP.MaxIPsPerRequest = limits[0], limits[1]
		cfg := swissOnlyConfig(map[string]DatabaseSource{"a": first, "b": second})
		cfg.IPHeaderStrategy = IPHeaderStrategyCheckAll
		cfg.IgnoreVerbs = []string{http.MethodOptions}
		cfg.LogStatusDetailHeader = "X-Decision"
		handler, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Fatal(err)
		}
		for method, want := range map[string]int{http.MethodGet: http.StatusForbidden, http.MethodOptions: http.StatusTeapot} {
			req := httptest.NewRequest(method, "/", nil)
			req.Header.Set("X-Forwarded-For", "8.8.8.8, 1.1.1.1")
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != want {
				t.Errorf("limits %v %s: status %d want %d", limits, method, rr.Code, want)
			}
			if got := req.Header.Get("X-Decision"); method == http.MethodGet && got != "block:too_many_ips" {
				t.Errorf("reason: got %q", got)
			}
		}
	}
	if got := atomic.LoadInt32(calls); got != 0 {
		t.Errorf("service calls: got %d want 0", got)
	}
}
