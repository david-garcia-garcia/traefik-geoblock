package geoblock

import (
	"net/http"
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
)

func TestPrepare_CacheMaxEntries(t *testing.T) {
	bin := DatabaseSource{DatabaseType: dbsource.TypeBIN, Path: dbFilePath, FieldsPreconfigured: dbwrappers.PresetIP2LocationLite}
	mmdb := DatabaseSource{DatabaseType: dbsource.TypeMMDB, Path: ipinfoFilePath, FieldsPreconfigured: dbwrappers.PresetIPinfoLite}
	httpRow := DatabaseSource{DatabaseType: dbwrappers.TypeHTTP, URL: "http://geo.test/{ip}", Fields: map[string]any{"country": "country"}}
	cases := []struct {
		name    string
		row     DatabaseSource
		entries int
		valid   bool
	}{
		{"bin off", bin, 0, true},
		{"bin", bin, 100000, true},
		{"bin negative", bin, -1, false},
		{"mmdb", mmdb, 100000, false},
		{"http", httpRow, 100000, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.row.CacheMaxEntries = tc.entries
			err := validateDatabaseSources(&Config{DatabaseSources: map[string]DatabaseSource{"row": tc.row}})
			if tc.valid && err != nil {
				t.Fatalf("got %v", err)
			}
			if !tc.valid && (err == nil || !strings.Contains(err.Error(), "cacheMaxEntries")) {
				t.Fatalf("got %v, want an error naming cacheMaxEntries", err)
			}
		})
	}
}

// TestLookup_CacheMaxEntries reads the BIN once per IP: allocations tell the cache from the file.
func TestLookup_CacheMaxEntries(t *testing.T) {
	for _, entries := range []int{0, 100000} {
		sources := seedCatalog(dbFilePath)
		for key, row := range sources {
			if row.DatabaseType == dbsource.TypeBIN && row.Path != "" {
				row.CacheMaxEntries = entries
				sources[key] = row
			}
		}
		route, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrich,
			DatabaseSources:      sources,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckFirst,
			LogLevel:             "error",
			LogFormat:            "text",
		}, pluginName)
		if err != nil {
			t.Fatal(err)
		}
		plugin, ok := route.(*Route)
		if !ok {
			t.Fatalf("got %T", route)
		}
		lookup := func() {
			if rec, err := plugin.Lookup("8.8.8.8"); err != nil || rec.Country != "US" {
				t.Fatalf("country=%q err=%v", rec.Country, err)
			}
		}
		lookup()
		if allocs := testing.AllocsPerRun(100, lookup); (allocs == 0) != (entries > 0) {
			t.Errorf("cacheMaxEntries=%d: %v allocations per lookup", entries, allocs)
		}
	}
}
