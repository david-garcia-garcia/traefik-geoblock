package geoblock

import (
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
			first.HTTP.Timeout = "50ms"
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
	handler, err := newRoute(holdCtx(t), &noopHandler{},
		swissOnlyConfig(map[string]DatabaseSource{"api": textRow(srv.URL + "/{ip}")}), pluginName)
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
