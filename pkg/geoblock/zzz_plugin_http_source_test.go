package geoblock

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// newGeoService answers every lookup with status and body and counts the requests.
func newGeoService(t *testing.T, status int, body string) (rowURL string, calls *int32) {
	t.Helper()
	calls = new(int32)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(calls, 1)
		rw.WriteHeader(status)
		_, _ = rw.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL + "/{ip}", calls
}

// httpRow is an http catalog row that maps country and city.
func httpRow(rowURL string, priority int) DatabaseSource {
	return DatabaseSource{
		DatabaseType: "http",
		URL:          rowURL,
		Priority:     priority,
		Fields:       map[string]any{"country": "country", "city": "city"},
	}
}

func TestHTTPSource_InPlugin(t *testing.T) {
	const publicIP = "8.8.8.8" // US in the bundled LITE BIN
	tests := []struct {
		name        string
		localSource bool
		priority    int
		enrichCity  bool
		status      int
		body        string
		wantStatus  int
		wantCountry string
		wantCalls   int32
	}{
		{name: "only source", status: 200, body: `{"country":"ES"}`, wantStatus: http.StatusTeapot, wantCountry: "ES", wantCalls: 1},
		{name: "only source down is banned", status: 500, wantStatus: http.StatusForbidden, wantCountry: UnknownCountryAlias, wantCalls: 1},
		{name: "same priority goes by key", localSource: true, status: 200, body: `{"country":"ES"}`, wantStatus: http.StatusTeapot, wantCountry: "ES", wantCalls: 1},
		{name: "lower priority is not asked", localSource: true, priority: -1, status: 200, body: `{"country":"ES"}`, wantStatus: http.StatusTeapot, wantCountry: "US", wantCalls: 0},
		{name: "asked for a used key local lacks", localSource: true, priority: -1, enrichCity: true, status: 200, body: `{"country":"ES","city":"Madrid"}`, wantStatus: http.StatusTeapot, wantCountry: "US", wantCalls: 1},
		{name: "higher priority goes first", localSource: true, priority: 10, status: 200, body: `{"country":"ES"}`, wantStatus: http.StatusTeapot, wantCountry: "ES", wantCalls: 1},
		{name: "local answers when it is down", localSource: true, priority: 10, status: 500, wantStatus: http.StatusTeapot, wantCountry: "US", wantCalls: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rowURL, calls := newGeoService(t, tt.status, tt.body)
			sources := map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false)},
				"api":                        httpRow(rowURL, tt.priority),
			}
			if tt.localSource {
				sources = seedCatalog(dbFilePath)
				sources["api"] = httpRow(rowURL, tt.priority)
			}
			enrich := map[string]string{"X-Country": "country"}
			if tt.enrichCity {
				enrich["X-City"] = "city"
			}
			handler, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
				Mode:                 ModeEnrichAndBlock,
				DatabaseSources:      sources,
				DefaultAllow:         true,
				BanIfError:           true,
				DisallowedStatusCode: http.StatusForbidden,
				IPHeaders:            []string{"x-real-ip"},
				IPHeaderStrategy:     IPHeaderStrategyCheckFirst,
				CountryHeader:        "X-Country",
				RequestHeaderEnrich:  enrich,
			}, pluginName)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("X-Real-IP", publicIP)
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, req)
			if rr.Code != tt.wantStatus {
				t.Errorf("status: got %d want %d", rr.Code, tt.wantStatus)
			}
			if got := req.Header.Get("X-Country"); got != tt.wantCountry {
				t.Errorf("country: got %q want %q", got, tt.wantCountry)
			}
			if got := atomic.LoadInt32(calls); got != tt.wantCalls {
				t.Errorf("service calls: got %d want %d", got, tt.wantCalls)
			}
			if tt.enrichCity && req.Header.Get("X-City") != "Madrid" {
				t.Errorf("city: got %q", req.Header.Get("X-City"))
			}
		})
	}
}

// TestHTTPSource_RowSettingsReachTheRequest proves headers and http.timeout go from the row to the lookup.
func TestHTTPSource_RowSettingsReachTheRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/slow/8.8.8.8" {
			// Longer than the row timeout, shorter than the default one.
			time.Sleep(400 * time.Millisecond)
		}
		if req.Header.Get("Authorization") != "Bearer k" {
			rw.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = rw.Write([]byte(`{"country":"ES"}`))
	}))
	defer srv.Close()
	for path, wantErr := range map[string]bool{"/fast/{ip}": false, "/slow/{ip}": true} {
		row := httpRow(srv.URL+path, 0)
		row.Headers = map[string]string{"Authorization": "Bearer k"}
		if wantErr {
			row.HTTP.Timeout = "50ms"
		}
		plugin, err := newTestPlugin(holdCtx(t), &Config{
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckFirst,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false)},
				"api":                        row,
			},
		}, pluginName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := plugin.Lookup("8.8.8.8"); (err != nil) != wantErr {
			t.Errorf("%s: err = %v, want error %v", path, err, wantErr)
		}
	}
}

func TestPrepare_HTTPRow(t *testing.T) {
	valid := func() DatabaseSource { return httpRow("https://geo.example/{ip}", 0) }
	tests := []struct {
		name    string
		change  func(row *DatabaseSource)
		wantErr string
	}{
		{"valid", func(*DatabaseSource) {}, ""},
		{"valid timeout", func(row *DatabaseSource) { row.HTTP.Timeout = "2s" }, ""},
		{"url without ip", func(row *DatabaseSource) { row.URL = "https://geo.example/" }, "{ip}"},
		{"timeout is not a duration", func(row *DatabaseSource) { row.HTTP.Timeout = "750" }, "http.timeout"},
		{"timeout is zero", func(row *DatabaseSource) { row.HTTP.Timeout = "0s" }, "http.timeout"},
		{"cache ttl is not a duration", func(row *DatabaseSource) { row.HTTP.CacheTTL = "1 day" }, "http.cacheTTL"},
		{"redis without the cache", func(row *DatabaseSource) {
			row.HTTP.CacheTTL = "0"
			row.HTTP.Redis.Address = "redis:6379"
		}, "http.redis"},
		{"negative limit", func(row *DatabaseSource) { row.HTTP.MaxIPsPerRequest = -1 }, "http.maxIPsPerRequest"},
		{"limit on a file row", func(row *DatabaseSource) {
			*row = seedCatalog(dbFilePath)["seed"]
			row.HTTP.MaxIPsPerRequest = 5
		}, "http.maxIPsPerRequest"},
		{"archive", func(row *DatabaseSource) { row.Archive = "zip" }, "archive"},
		{"path", func(row *DatabaseSource) { row.Path = "/data/x" }, "path"},
		{"defaultFile", func(row *DatabaseSource) { row.DefaultFile = "x.mmdb" }, "defaultFile"},
		{"archive on a disabled row", func(row *DatabaseSource) { row.Archive = "zip"; row.Enabled = boolPtr(false) }, "archive"},
		{"no fields", func(row *DatabaseSource) { row.Fields = nil }, "fields"},
		{"file preset", func(row *DatabaseSource) { row.Fields = nil; row.FieldsPreconfigured = "ipinfo_lite" }, "ipinfo_lite"},
		{"http block on a file row", func(row *DatabaseSource) {
			*row = seedCatalog(dbFilePath)["seed"]
			row.HTTP.Timeout = "1s"
		}, "http.timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			row := valid()
			tt.change(&row)
			cfg := CreateConfig()
			cfg.DatabaseSources = map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false)},
				"row":                        row,
			}
			err := Prepare(cfg, pluginName)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				// An http url is not a download, so no update dir is invented for it.
				if cfg.DatabaseAutoUpdateDir != "" {
					t.Errorf("databaseAutoUpdateDir = %q", cfg.DatabaseAutoUpdateDir)
				}
				// Prepare runs again on an already prepared config.
				if err := Prepare(cfg, pluginName); err != nil {
					t.Errorf("second Prepare: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("got %v, want an error naming %q", err, tt.wantErr)
			}
		})
	}
}

func TestOpenCatalogSources_UnusedHTTPRowIsNotOpened(t *testing.T) {
	rowURL, _ := newGeoService(t, http.StatusOK, `{}`)
	row := httpRow(rowURL, 0)
	row.Fields = map[string]any{"city": "city"}
	_, err := newTestPlugin(holdCtx(t), &Config{
		DisallowedStatusCode: http.StatusForbidden,
		IPHeaders:            []string{"x-real-ip"},
		IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		DatabaseSources: map[string]DatabaseSource{
			DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false)},
			"api":                        row,
		},
	}, pluginName)
	if err == nil || !strings.Contains(err.Error(), "no usable databaseSources") {
		t.Fatalf("got %v", err)
	}
}

// The cache is on by default, keeps the policy, and a rebuilt middleware does not ask the service again.
func TestHTTPSource_CachesByDefault(t *testing.T) {
	for cacheTTL, wantCalls := range map[string]int32{"": 1, "0": 4} {
		rowURL, calls := newGeoService(t, http.StatusOK, "US")
		row := textRow(rowURL)
		row.HTTP.CacheTTL = cacheTTL
		for range [2]int{} {
			ctx, cancel := context.WithCancel(context.Background())
			handler, err := newRoute(ctx, &noopHandler{}, swissOnlyConfig(map[string]DatabaseSource{"api": row}), pluginName)
			if err != nil {
				t.Fatal(err)
			}
			for range [2]int{} {
				if got := serveForwarded(handler, "8.8.8.8"); got != http.StatusForbidden {
					t.Errorf("status: got %d", got)
				}
			}
			cancel()
		}
		if got := atomic.LoadInt32(calls); got != wantCalls {
			t.Errorf("cacheTTL %q: service calls %d want %d", cacheTTL, got, wantCalls)
		}
	}
}

func TestHTTPSource_CoalesceLookupsIsOptIn(t *testing.T) {
	for _, want := range []bool{false, true} {
		row := httpRow("https://geo.example/{ip}", 0)
		row.HTTP.CoalesceLookups = want
		cfg, err := httpSourceConfig("api", row)
		if err != nil || cfg.CoalesceLookups != want {
			t.Errorf("got %v, %v; want %v", cfg.CoalesceLookups, err, want)
		}
	}
}
