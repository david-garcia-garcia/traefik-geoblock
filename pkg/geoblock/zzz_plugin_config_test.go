package geoblock

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

// pluginRootDir is the module root so New tests can set PluginPathEnv for seed lookup.
func pluginRootDir(t *testing.T) string {
	t.Helper()
	root := moduleRoot()
	if root == "." {
		t.Fatal("go.mod not found")
	}
	return root
}

func TestNew(t *testing.T) {
	t.Setenv(fileutils.PluginPathEnv, pluginRootDir(t))
	t.Cleanup(dbwrappers.Reset)
	t.Run("Disabled", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{Mode: ModeDisabled, IPHeaders: []string{"x-real-ip"}, IPHeaderStrategy: IPHeaderStrategyCheckAll}, pluginName)
		if err != nil {
			t.Errorf("expected no error, but got: %v", err)
		}

		req := httptest.NewRequest(http.MethodGet, "/foobar", nil)

		rr := httptest.NewRecorder()
		plugin.ServeHTTP(rr, req)

		if rr.Code != http.StatusTeapot {
			t.Errorf("expected status code %d, but got: %d", http.StatusTeapot, rr.Code)
		}
	})

	t.Run("NoNextHandler", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), nil, &Config{Mode: ModeEnrichAndBlock, IPHeaders: []string{"x-real-ip"}, IPHeaderStrategy: IPHeaderStrategyCheckAll}, pluginName)
		if err == nil {
			t.Errorf("expected error, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
	})

	t.Run("Nogeoblock.Config", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, nil, pluginName)
		if err == nil {
			t.Errorf("expected error, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
	})

	t.Run("InvalidDisallowedStatusCode", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{Mode: ModeEnrichAndBlock, DisallowedStatusCode: -1, IPHeaders: []string{"x-real-ip"}, IPHeaderStrategy: IPHeaderStrategyCheckAll}, pluginName)
		if err == nil {
			t.Errorf("expected error, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
	})

	t.Run("UnableToFindDatabase", func(t *testing.T) {
		wd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chdir(t.TempDir()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chdir(wd) })
		t.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", "")
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{Mode: ModeEnrichAndBlock, DisallowedStatusCode: http.StatusForbidden, DatabaseSources: seedCatalog(""), IPHeaders: []string{"x-real-ip"}}, pluginName)
		if err == nil {
			t.Errorf("expected error, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
	})

	t.Run("InvalidDatabaseVersion", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "not-a-bin.BIN")
		if err := os.WriteFile(bad, []byte("not a bin"), 0600); err != nil {
			t.Fatal(err)
		}
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:            ModeEnrichAndBlock,
			DatabaseSources: seedCatalog(bad),
			IPHeaders:       []string{"x-real-ip"},
		}, pluginName)
		if err == nil {
			t.Errorf("expected error about invalid database version, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
	})

	t.Run("EmptyDatabaseTypeFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed":                       {Path: dbFilePath},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Errorf("expected error about empty databaseType, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
		if err != nil && !strings.Contains(err.Error(), "databaseType") {
			t.Errorf("expected databaseType error, got: %v", err)
		}
	})

	t.Run("UnknownFieldsFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed":                       {Path: dbFilePath, DatabaseType: dbsource.TypeBIN, Fields: map[string]any{"country_short": "not-a-meta"}},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Errorf("expected error about unknown fields, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
		if err != nil && !strings.Contains(err.Error(), "fields") {
			t.Errorf("expected fields error, got: %v", err)
		}
	})

	t.Run("UnknownFieldTypeFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed": {
					Path:         dbFilePath,
					DatabaseType: dbsource.TypeBIN,
					Fields: map[string]any{
						"country_short": map[string]any{"key": dbprovider.MetaCountry, "type": "int32"},
					},
				},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected error about unknown field type")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if !strings.Contains(err.Error(), "field type") {
			t.Errorf("expected field type error, got: %v", err)
		}
	})

	t.Run("FieldsAndPresetTogetherFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed": {
					Path:                dbFilePath,
					DatabaseType:        dbsource.TypeBIN,
					Fields:              map[string]any{"country_short": dbprovider.MetaCountry},
					FieldsPreconfigured: dbwrappers.PresetIP2LocationLite,
				},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected error when fields and fieldsPreconfigured are both set")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if !strings.Contains(err.Error(), "not both") {
			t.Errorf("expected combine error, got: %v", err)
		}
	})

	t.Run("NeitherFieldsNorPresetFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed":                       {Path: dbFilePath, DatabaseType: dbsource.TypeBIN},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected error when fields and fieldsPreconfigured are both empty")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if !strings.Contains(err.Error(), "set fields or fieldsPreconfigured") {
			t.Errorf("expected cause, got: %v", err)
		}
		if !strings.Contains(err.Error(), "plugin does not start") {
			t.Errorf("expected start implication, got: %v", err)
		}
		if !strings.Contains(err.Error(), "this middleware is not applied") {
			t.Errorf("expected apply implication, got: %v", err)
		}
	})

	t.Run("UnknownPresetFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed":                       {Path: dbFilePath, DatabaseType: dbsource.TypeBIN, FieldsPreconfigured: "not-a-preset"},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected error for unknown fieldsPreconfigured")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if !strings.Contains(err.Error(), "fieldsPreconfigured") {
			t.Errorf("expected preset error, got: %v", err)
		}
	})

	t.Run("PresetFormatMismatchFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed":                       {Path: dbFilePath, DatabaseType: dbsource.TypeBIN, FieldsPreconfigured: dbwrappers.PresetIPinfoLite},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected error when preset format does not match databaseType")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if !strings.Contains(err.Error(), "fieldsPreconfigured") {
			t.Errorf("expected format mismatch error, got: %v", err)
		}
	})

	t.Run("ExplicitMaxMindCatalog", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			DatabaseSources:      shippedMaxMindOnly(maxmindFilePath),
		}, pluginName)
		if err != nil {
			t.Errorf("expected no error with maxmind catalog row, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("ExplicitIPinfoCatalog", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			DatabaseSources:      shippedIPinfoOnly(),
		}, pluginName)
		if err != nil {
			t.Errorf("expected no error with ipinfo catalog row, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("IPinfoEmptyPathUsesBundledMMDB", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			CountryHeader:        "x-country-code",
			DatabaseSources:      shippedIPinfoOnly(),
		}, pluginName)
		if err != nil {
			t.Fatalf("empty ipinfo path should use bundled MMDB: %v", err)
		}
		req := httptest.NewRequest(http.MethodGet, "/foobar", nil)
		req.Header.Set("X-Real-IP", "8.8.8.8")
		rr := httptest.NewRecorder()
		plugin.ServeHTTP(rr, req)
		if got := req.Header.Get("x-country-code"); got != "US" {
			t.Errorf("country: got %q want US", got)
		}
	})

	t.Run("IPinfoURLWithoutDirUsesTemp", func(t *testing.T) {
		cfg := &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"lite":                       {URL: "https://example.com/geo.mmdb", DatabaseType: dbsource.TypeMMDB, Archive: dbsource.ArchiveNone, DefaultFile: "ipinfo_lite.mmdb", FieldsPreconfigured: dbwrappers.PresetIPinfoLite},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Fatalf("empty dir should WARN and use temp: %v", err)
		}
		if plugin == nil {
			t.Fatal("expected plugin")
		}
		if !strings.Contains(cfg.DatabaseAutoUpdateDir, defaultAutoUpdateDirName) {
			t.Errorf("temp dir: got %q", cfg.DatabaseAutoUpdateDir)
		}
	})

	t.Run("IPinfoEmptyMapUsesSeed", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DatabaseSources:      shippedIPinfoOnly(),
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Errorf("empty download map must use seed, got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("FreeCatalogKeySucceeds", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				"city":                       {URL: "https://example.com/city.BIN", DatabaseType: dbsource.TypeBIN, Archive: "none", Enabled: boolPtr(false)},
				DefaultIP2LocationCatalogKey: {Path: dbFilePath, DatabaseType: dbsource.TypeBIN, FieldsPreconfigured: dbwrappers.PresetIP2LocationLite},
			},
			DatabaseAutoUpdateDir: t.TempDir(),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Fatalf("unused catalog key must not fail New: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("DefaultCatalogInserted", func(t *testing.T) {
		cfg := &Config{DatabaseSources: map[string]DatabaseSource{}}
		insertReservedCatalog(cfg)
		row, ok := cfg.DatabaseSources[DefaultIP2LocationCatalogKey]
		if !ok {
			t.Fatal("expected default_ip2location catalog row")
		}
		if row.URL != DefaultIP2LocationLiteURL {
			t.Errorf("default URL: got %q", row.URL)
		}
		if row.DatabaseType != dbsource.TypeBIN || row.Archive != dbsource.ArchiveZIP {
			t.Errorf("default type/archive: got %q %q", row.DatabaseType, row.Archive)
		}
		if row.DefaultFile != DefaultIP2LocationGeoFile {
			t.Errorf("defaultFile: got %q", row.DefaultFile)
		}
		if row.FieldsPreconfigured != dbwrappers.PresetIP2LocationLite {
			t.Errorf("default preset: got %q", row.FieldsPreconfigured)
		}
		if _, ok := cfg.DatabaseSources[DefaultIPinfoCatalogKey]; !ok {
			t.Error("expected default_ipinfo")
		}
		if _, ok := cfg.DatabaseSources[DefaultMaxmindCatalogKey]; !ok {
			t.Error("expected default_maxmind")
		}
	})

	t.Run("OperatorDefaultCatalogKept", func(t *testing.T) {
		custom := "https://example.com/custom.BIN.ZIP"
		cfg := &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {URL: custom, DatabaseType: dbsource.TypeBIN, Archive: "zip", Path: dbFilePath, FieldsPreconfigured: dbwrappers.PresetIP2LocationLite},
			},
		}
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if plugin == nil {
			t.Fatal("expected plugin")
		}
		if got := cfg.DatabaseSources[DefaultIP2LocationCatalogKey].URL; got != custom {
			t.Errorf("operator row replaced: got %q", got)
		}
	})

	t.Run("DefaultGeoliteCatalogInserted", func(t *testing.T) {
		cfg := &Config{DatabaseSources: map[string]DatabaseSource{}}
		insertReservedCatalog(cfg)
		row, ok := cfg.DatabaseSources[DefaultGeoliteCatalogKey]
		if !ok {
			t.Fatal("expected default_geolite catalog row")
		}
		if row.URL != DefaultGeoliteURL {
			t.Errorf("default URL: got %q", row.URL)
		}
		if row.DatabaseType != dbsource.TypeMMDB || row.Archive != dbsource.ArchiveNone {
			t.Errorf("default type/archive: got %q %q", row.DatabaseType, row.Archive)
		}
		if sourceEnabled(row) {
			t.Error("default_geolite must be disabled")
		}
	})

	t.Run("OperatorDefaultGeoliteKept", func(t *testing.T) {
		custom := "https://example.com/custom.mmdb"
		cfg := &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				DefaultGeoliteCatalogKey:     {URL: custom, DatabaseType: dbsource.TypeMMDB, Archive: dbsource.ArchiveNone, Path: maxmindFilePath, FieldsPreconfigured: dbwrappers.PresetMaxMindCountry},
			},
		}
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if plugin == nil {
			t.Fatal("expected plugin")
		}
		if got := cfg.DatabaseSources[DefaultGeoliteCatalogKey].URL; got != custom {
			t.Errorf("operator row replaced: got %q", got)
		}
	})

	t.Run("UnknownDatabaseTypeFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				"litezip": {URL: "https://example.com/db.zip", DatabaseType: "csv", Archive: "zip"},
			},
			DatabaseAutoUpdateDir: t.TempDir(),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected New to fail for unknown databaseType")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
	})

	t.Run("UnknownArchiveFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				"litezip": {URL: "https://example.com/db.zip", DatabaseType: dbsource.TypeBIN, Archive: "rar"},
			},
			DatabaseAutoUpdateDir: t.TempDir(),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected New to fail for unknown archive")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
	})

	t.Run("ExtensionlessURLWithoutArchiveFails", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				"tok": {URL: "https://example.com/download", DatabaseType: dbsource.TypeBIN},
			},
			DatabaseAutoUpdateDir: t.TempDir(),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Fatal("expected New to fail when archive is empty and the URL has no extension")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if strings.Contains(err.Error(), "example.com") {
			t.Errorf("error leaked URL: %v", err)
		}
	})

	t.Run("GeoNamedKeyIsOrdinary", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				// Path only: a URL would GET into t.TempDir() and fail Linux cleanup.
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"geo":                        {Path: dbFilePath, DatabaseType: dbsource.TypeBIN, FieldsPreconfigured: dbwrappers.PresetIP2LocationLite},
			},
			DatabaseAutoUpdateDir: t.TempDir(),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Fatalf("geo catalog key is ordinary: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("DefaultIP2LocationCatalog", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                  ModeEnrichAndBlock,
			DatabaseAutoUpdateDir: leakUpdateDir(t),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Errorf("expected no error with default catalog, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("EmptyMapLeavesASNEmpty", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                  ModeEnrichAndBlock,
			DatabaseSources:       map[string]DatabaseSource{},
			DatabaseAutoUpdateDir: leakUpdateDir(t),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Errorf("empty download map must not fail New, got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
		rec, err := plugin.(*Route).Lookup("8.8.8.8")
		if err != nil {
			t.Errorf("Lookup: %v", err)
		}
		if rec.Asn != "" {
			t.Errorf("expected empty ASN without asn URL or path, got %q", rec.Asn)
		}
	})

	t.Run("RequestHeaderEnrichIspDomainKeysAllowed", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			RequestHeaderEnrich: map[string]string{
				"X-Geo-Isp":    "isp",
				"X-Geo-Domain": "domain",
			},
		}, pluginName)
		if err != nil {
			t.Errorf("expected isp/domain enrich keys to be allowed, got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("RequestHeaderEnrichAsnKeyAllowed", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			RequestHeaderEnrich:  map[string]string{"X-Geo-Asn": "asn"},
		}, pluginName)
		if err != nil {
			t.Errorf("expected asn enrich key to be allowed, got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil")
		}
	})

	t.Run("CountryHeaderFoldsIntoRequestHeaderEnrich", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			CountryHeader:        "X-IPCountry",
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		p := plugin.(*Route)
		if got := p.requestHeaderEnrich[http.CanonicalHeaderKey("X-IPCountry")]; got != dbprovider.MetaCountry {
			t.Errorf("folded countryHeader: got %q want %s", got, dbprovider.MetaCountry)
		}
	})

	t.Run("RequestHeaderEnrichWinsOverCountryHeader", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			CountryHeader:        "X-Geo-Country",
			RequestHeaderEnrich:  map[string]string{"X-Geo-Country": "city"},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		p := plugin.(*Route)
		if got := p.requestHeaderEnrich[http.CanonicalHeaderKey("X-Geo-Country")]; got != dbprovider.MetaCity {
			t.Errorf("explicit enrich should win: got %q want %s", got, dbprovider.MetaCity)
		}
	})

	t.Run("CountryHeaderNonCountryMappingWarns", func(t *testing.T) {
		var buf strings.Builder
		SetTestPluginLogger(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn})))
		t.Cleanup(func() { SetTestPluginLogger(nil) })
		_, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			CountryHeader:        "X-IPCountry",
			RequestHeaderEnrich:  map[string]string{"X-IPCountry": "city"},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if !strings.Contains(buf.String(), "non-country enrich value") {
			t.Fatalf("want non-country warning, got %q", buf.String())
		}
	})

	t.Run("UnknownRequestHeaderEnrichKey", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			RequestHeaderEnrich:  map[string]string{"X-Geo-Asn": "not-a-key"},
		}, pluginName)
		if err == nil {
			t.Error("expected error for unknown requestHeaderEnrich key")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
		if err != nil && !strings.Contains(err.Error(), "unknown requestHeaderEnrich") {
			t.Errorf("expected unknown key error, got: %v", err)
		}
	})

	t.Run("EmptyIPHeaders", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{}, // Empty slice should be rejected
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Errorf("expected error about empty IPHeaders, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
	})

	t.Run("EmptyBypassHeaderValue", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			BypassHeaders:        map[string]string{"X-Bypass": ""},
		}, pluginName)
		if err == nil {
			t.Errorf("expected error about empty BypassHeaders value, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
		if err != nil && !strings.Contains(err.Error(), "BypassHeaders") {
			t.Errorf("expected BypassHeaders error, got: %v", err)
		}
	})

	t.Run("WhitespaceOnlyBypassHeaderValue", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			BypassHeaders:        map[string]string{"X-Bypass": "   "},
		}, pluginName)
		if err == nil {
			t.Errorf("expected error about whitespace-only BypassHeaders value, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil, but is not")
		}
		if err != nil && !strings.Contains(err.Error(), "BypassHeaders") {
			t.Errorf("expected BypassHeaders error, got: %v", err)
		}
	})

	t.Run("EmptyBypassHeadersMap", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			BypassHeaders:        map[string]string{},
		}, pluginName)
		if err != nil {
			t.Errorf("expected no error for empty BypassHeaders map, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin to not be nil")
		}
	})

	t.Run("DisabledEmptyBypassHeaderValue", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeDisabled,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			BypassHeaders:        map[string]string{"X-Bypass": ""},
		}, pluginName)
		if err != nil {
			t.Errorf("expected no error in disabled mode, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin to not be nil")
		}
	})

	t.Run("CustomIPHeaders", func(t *testing.T) {
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"custom-ip-header", "another-ip-header"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
			AllowedCountries:     []string{"AU"},
		}, pluginName)
		if err != nil {
			t.Errorf("expected no error, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin to not be nil")
		}

		// Test that custom headers are used for IP extraction
		req := httptest.NewRequest(http.MethodGet, "/foobar", nil)
		req.Header.Set("custom-ip-header", "1.1.1.1") // Cloudflare DNS (AU)

		rr := httptest.NewRecorder()
		plugin.ServeHTTP(rr, req)

		if rr.Code != http.StatusTeapot {
			t.Errorf("expected status code %d for allowed AU IP, but got: %d", http.StatusTeapot, rr.Code)
		}

		// Test that default headers are NOT used when custom headers are configured
		req2 := httptest.NewRequest(http.MethodGet, "/foobar", nil)
		req2.Header.Set("x-real-ip", "1.1.1.1")       // This should be ignored
		req2.Header.Set("x-forwarded-for", "1.1.1.1") // This should be ignored

		rr2 := httptest.NewRecorder()
		plugin.ServeHTTP(rr2, req2)

		// Should get localhost behavior (allowed due to private IP) since custom headers are not set
		if rr2.Code != http.StatusTeapot {
			t.Errorf("expected status code %d when custom headers not present, but got: %d", http.StatusTeapot, rr2.Code)
		}
	})

	// NEW: Test environment variable fallback when no filepath is provided
	t.Run("EnvironmentVariableFallback_NoFilePath", func(t *testing.T) {
		// Cleanup any existing factories to avoid conflicts
		dbwrappers.Reset()
		defer dbwrappers.Reset()

		// Create a temporary directory and database file for the environment variable
		envDir := t.TempDir()
		envDBPath := filepath.Join(envDir, "IP2LOCATION-LITE-DB1.IPV6.BIN")

		// Copy the existing database to the environment directory
		dbContent, err := os.ReadFile(dbFilePath)
		if err != nil {
			t.Fatalf("failed to read source database: %v", err)
		}
		if err := os.WriteFile(envDBPath, dbContent, 0600); err != nil {
			t.Fatalf("failed to create env database: %v", err)
		}

		// Set the environment variable
		originalEnv := os.Getenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH")
		os.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", envDir)
		defer func() {
			if originalEnv != "" {
				os.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", originalEnv)
			} else {
				os.Unsetenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH")
			}
		}()

		// Try to create plugin with empty DatabaseFilePath - should use environment variable
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)

		if err != nil {
			t.Errorf("expected no error when using environment variable fallback, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil when using environment variable fallback")
		}

		// Verify the plugin works by testing a lookup
		if plugin != nil {
			rec, err := plugin.(*Route).Lookup("8.8.8.8")
			if err != nil {
				t.Errorf("expected successful lookup with env var database, but got: %v", err)
			}
			if rec.Country != "US" {
				t.Errorf("expected country US for 8.8.8.8, got %s", rec.Country)
			}
		}
	})

	// NEW: Test environment variable fallback when bad filepath is provided
	t.Run("BadFilePath_FallbackToEnvironmentVariable", func(t *testing.T) {
		// Cleanup any existing factories to avoid conflicts
		dbwrappers.Reset()
		defer dbwrappers.Reset()

		// Create a temporary directory and database file for the environment variable
		envDir := t.TempDir()
		envDBPath := filepath.Join(envDir, "IP2LOCATION-LITE-DB1.IPV6.BIN")

		// Copy the existing database to the environment directory
		dbContent, err := os.ReadFile(dbFilePath)
		if err != nil {
			t.Fatalf("failed to read source database: %v", err)
		}
		if err := os.WriteFile(envDBPath, dbContent, 0600); err != nil {
			t.Fatalf("failed to create env database: %v", err)
		}

		// Set the environment variable
		originalEnv := os.Getenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH")
		os.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", envDir)
		defer func() {
			if originalEnv != "" {
				os.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", originalEnv)
			} else {
				os.Unsetenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH")
			}
		}()

		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DatabaseSources:      seedCatalog("/nonexistent/path/bad-database.bin"),
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)

		if err != nil {
			t.Errorf("expected no error when environment variable is valid, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin not to be nil when environment variable is valid")
		}

		if plugin != nil {
			rec, err := plugin.(*Route).Lookup("8.8.8.8")
			if err != nil {
				t.Errorf("expected successful lookup with env var database, but got: %v", err)
			}
			if rec.Country != "US" {
				t.Errorf("expected country US for 8.8.8.8, got %s", rec.Country)
			}
		}
	})

	// NEW: Test error when both filepath and environment variable are bad
	t.Run("BadFilePath_BadEnvironmentVariable_ShouldError", func(t *testing.T) {
		// Cleanup any existing factories to avoid conflicts
		dbwrappers.Reset()
		defer dbwrappers.Reset()

		// Set a bad environment variable
		originalEnv := os.Getenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH")
		os.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", "/nonexistent/env/path")
		defer func() {
			if originalEnv != "" {
				os.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", originalEnv)
			} else {
				os.Unsetenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH")
			}
		}()

		bad := filepath.Join(t.TempDir(), "not-a-bin.BIN")
		if err := os.WriteFile(bad, []byte("not a bin"), 0600); err != nil {
			t.Fatal(err)
		}
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                 ModeEnrichAndBlock,
			DatabaseSources:      seedCatalog(bad),
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, pluginName)

		if err == nil {
			t.Error("expected error when catalog path is an invalid BIN, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil when catalog path is an invalid BIN")
		}
	})

	t.Run("BIN_URL_MissingDefaultFile_Starts", func(t *testing.T) {
		dbwrappers.Reset()
		t.Setenv(fileutils.PluginPathEnv, t.TempDir())
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "missing", http.StatusNotFound)
		}))
		t.Cleanup(srv.Close)
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"lite": {
					URL:                 srv.URL + "/db.BIN",
					DatabaseType:        dbsource.TypeBIN,
					Archive:             dbsource.ArchiveNone,
					DefaultFile:         DefaultIP2LocationGeoFile,
					FieldsPreconfigured: dbwrappers.PresetIP2LocationLite,
				},
			},
			DatabaseAutoUpdateDir: leakUpdateDir(t),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		t.Cleanup(dbwrappers.Reset)
		if err != nil {
			t.Fatalf("BIN URL + missing defaultFile should start: %v", err)
		}
		if plugin == nil {
			t.Fatal("expected plugin")
		}
	})

	t.Run("MMDB_URL_MissingDefaultFile_Starts", func(t *testing.T) {
		dbwrappers.Reset()
		t.Setenv(fileutils.PluginPathEnv, t.TempDir())
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "missing", http.StatusNotFound)
		}))
		t.Cleanup(srv.Close)
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"geolite": {
					URL:                 srv.URL + "/db.mmdb",
					DatabaseType:        dbsource.TypeMMDB,
					Archive:             dbsource.ArchiveNone,
					DefaultFile:         "GeoLite2-Country.mmdb",
					FieldsPreconfigured: dbwrappers.PresetMaxMindCountry,
				},
			},
			DatabaseAutoUpdateDir: leakUpdateDir(t),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		t.Cleanup(dbwrappers.Reset)
		if err != nil {
			t.Fatalf("MMDB URL + missing defaultFile should start: %v", err)
		}
		if plugin == nil {
			t.Fatal("expected plugin")
		}
	})

	t.Run("MissingDefaultFile_NoURL_ShouldError", func(t *testing.T) {
		dbwrappers.Reset()
		t.Cleanup(dbwrappers.Reset)
		t.Setenv(fileutils.PluginPathEnv, t.TempDir())
		plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                  ModeEnrichAndBlock,
			DatabaseAutoUpdateDir: t.TempDir(),
			DatabaseSources:       seedCatalog(""),
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}, pluginName)
		if err == nil {
			t.Error("expected error when defaultFile is missing and the row has no URL")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
	})
}

func TestCreateConfig_DatabaseSources(t *testing.T) {
	cfg := CreateConfig()
	if cfg.DatabaseSources == nil {
		t.Fatal("CreateConfig must initialize DatabaseSources")
	}
	if len(cfg.DatabaseSources) != 0 {
		t.Errorf("expected empty map, got %d entries", len(cfg.DatabaseSources))
	}
	if cfg.Mode != ModeEnrichAndBlock {
		t.Errorf("CreateConfig.Mode %q want %q", cfg.Mode, ModeEnrichAndBlock)
	}
}

const filedGeoBlockPrefix = "INFO: GeoBlock:"

// capturePluginStdout runs fn while os.Stdout is a pipe and returns the bytes written.
func capturePluginStdout(t *testing.T, fn func()) string {
	t.Helper()
	var buf bytes.Buffer
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	os.Stdout = w
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(&buf, r)
		close(done)
	}()
	fn()
	_ = w.Close()
	os.Stdout = oldStdout
	<-done
	_ = r.Close()
	return buf.String()
}

func TestCreateConfig_DefaultLogFormatText(t *testing.T) {
	cfg := CreateConfig()
	if cfg.LogFormat != "text" {
		t.Errorf("CreateConfig.LogFormat %q want text", cfg.LogFormat)
	}
}

func TestPluginLogger_CreateConfigDefaultLineShape(t *testing.T) {
	SetTestPluginLogger(nil)
	t.Cleanup(func() { SetTestPluginLogger(nil) })

	cfg := CreateConfig()
	output := capturePluginStdout(t, func() {
		PluginLogger("GeoBlock", cfg).Info("allow local IPs: true")
	})
	if strings.Contains(output, filedGeoBlockPrefix) {
		t.Errorf("stdout must not contain %q, got: %s", filedGeoBlockPrefix, output)
	}
	var sawLine bool
	for _, line := range strings.Split(output, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		sawLine = true
		if strings.HasPrefix(trimmed, "{") {
			t.Errorf("default logger line starts with '{': %s", line)
		}
		var object map[string]any
		if err := json.Unmarshal([]byte(trimmed), &object); err == nil {
			t.Errorf("default logger line unmarshaled as JSON: %s", line)
		}
	}
	if !sawLine {
		t.Fatal("expected at least one stdout line")
	}
}

func TestNew_AutoUpdate(t *testing.T) {
	// Create a temporary directory for test databases
	tmpDir, err := os.MkdirTemp("", "geoblock-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	// This is the default location for the internal temp copy
	tmpFile := filepath.Join(os.TempDir(), "IP2LOCATION-LITE-DB1.IPV6.BIN")
	_ = os.Remove(tmpFile)

	// Copy the test database to the temp directory with a versioned name
	versionedDbPath := filepath.Join(tmpDir, "20240301_geo.BIN")
	if err := fileutils.Copy(dbFilePath, versionedDbPath, true); err != nil {
		t.Fatalf("Failed to copy test database: %v", err)
	}

	t.Run("AutoUpdateEnabled", func(t *testing.T) {
		cfg := &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"geo":                        {DatabaseType: dbsource.TypeBIN, FieldsPreconfigured: dbwrappers.PresetIP2LocationLite},
			},
			DatabaseAutoUpdateDir: tmpDir,
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-forwarded-for", "x-real-ip"},
		}

		plugin, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err != nil {
			t.Errorf("expected no error, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin to not be nil")
		}

		// Verify that the database is working by testing a lookup
		p := plugin.(*Route)
		rec, err := p.Lookup("8.8.8.8")
		if err != nil {
			t.Errorf("expected database to be initialized and working, but lookup failed: %v", err)
		}
		if rec.Country != "US" {
			t.Errorf("expected lookup to return US for 8.8.8.8, but got: %s", rec.Country)
		}
	})

	t.Run("AutoUpdateEnabledNoDir", func(t *testing.T) {
		cfg := &Config{
			Mode: ModeEnrichAndBlock,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"litezip":                    {URL: "https://example.com/geo.ZIP", DatabaseType: dbsource.TypeBIN, Archive: "zip", FieldsPreconfigured: dbwrappers.PresetIP2LocationLite},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-forwarded-for", "x-real-ip"},
			// Deliberately omit DatabaseAutoUpdateDir AND DatabaseFilePath
		}

		plugin, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		if err == nil {
			t.Error("expected error about missing database path, but got none")
		}
		if plugin != nil {
			t.Error("expected plugin to be nil")
		}
	})

	t.Run("AutoUpdateEnabledEmptyDir", func(t *testing.T) {
		t.Setenv(fileutils.PluginPathEnv, pluginRootDir(t))
		emptyDir, err := os.MkdirTemp("", "geoblock-empty-*")
		if err != nil {
			t.Fatalf("Failed to create empty temp dir: %v", err)
		}
		t.Cleanup(func() { _ = os.RemoveAll(emptyDir) })

		cfg := &Config{
			Mode:                  ModeEnrichAndBlock,
			DatabaseAutoUpdateDir: emptyDir,
			DisallowedStatusCode:  http.StatusForbidden,
			IPHeaders:             []string{"x-forwarded-for", "x-real-ip"},
			IPHeaderStrategy:      IPHeaderStrategyCheckAll,
		}

		plugin, err := newRoute(holdCtx(t), &noopHandler{}, cfg, pluginName)
		t.Cleanup(dbwrappers.Reset)
		if err != nil {
			t.Errorf("expected no error when falling back to default database, but got: %v", err)
		}
		if plugin == nil {
			t.Error("expected plugin to not be nil when falling back to default database")
		}
	})
}

func TestNew_MergedBINAndIPinfo(t *testing.T) {
	dbwrappers.Reset()
	t.Cleanup(dbwrappers.Reset)

	plugin, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
		Mode:                 ModeEnrich,
		DatabaseSources:      shippedBINAndIPinfo(),
		DisallowedStatusCode: http.StatusForbidden,
		IPHeaders:            []string{"x-real-ip"},
		IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		// A source is asked only for fields that are written to a header.
		RequestHeaderEnrich: map[string]string{"X-Asn": "asn", "X-Continent": "continent"},
	}, pluginName)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	rec, err := plugin.(*Route).Lookup("8.8.8.8")
	if err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.Country != "US" {
		t.Errorf("country: got %q want US (BIN LITE)", rec.Country)
	}
	if rec.Asn != "AS15169" {
		t.Errorf("asn: got %q want AS15169 (IPinfo; BIN LITE cannot fill this)", rec.Asn)
	}
	if rec.Continent != "North America" {
		t.Errorf("continent: got %q want North America (IPinfo)", rec.Continent)
	}
}

func TestNew_JSONLogFormatReachesWrapperLogger(t *testing.T) {
	t.Run("BIN", func(t *testing.T) {
		checkWrapperOwnerLog(t, "BIN opened", DatabaseSource{
			Path:                dbFilePath,
			DatabaseType:        dbsource.TypeBIN,
			FieldsPreconfigured: dbwrappers.PresetIP2LocationLite,
		})
	})
	t.Run("MMDB", func(t *testing.T) {
		checkWrapperOwnerLog(t, "MMDB opened", DatabaseSource{
			Path:                ipinfoFilePath,
			DatabaseType:        dbsource.TypeMMDB,
			FieldsPreconfigured: dbwrappers.PresetIPinfoLite,
		})
	})
}

// checkWrapperOwnerLog opens row and checks that its openedMsg line is JSON and names the
// middleware as owner_plugin, not plugin.
func checkWrapperOwnerLog(t *testing.T, openedMsg string, row DatabaseSource) {
	t.Helper()
	dbwrappers.Reset()
	t.Cleanup(dbwrappers.Reset)

	// Background updates from earlier tests may still write text lines to stdout, so only
	// lines naming this middleware are checked.
	const owner = "json-log-format@test"
	output := capturePluginStdout(t, func() {
		_, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:      ModeEnrich,
			LogLevel:  "info",
			LogFormat: "json",
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"seed":                       row,
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, owner)
		if err != nil {
			t.Errorf("New: %v", err)
		}
	})

	var sawOpened bool
	for _, line := range strings.Split(output, "\n") {
		if !strings.Contains(line, owner) {
			continue
		}
		var object map[string]any
		if err := json.Unmarshal([]byte(line), &object); err != nil {
			t.Errorf("line is not JSON: %v (%s)", err, line)
			continue
		}
		if object["msg"] == openedMsg {
			sawOpened = true
			if object["owner_plugin"] != owner {
				t.Errorf("owner_plugin: got %v want %s", object["owner_plugin"], owner)
			}
			if plugin, ok := object["plugin"]; ok {
				t.Errorf("unexpected plugin: %v", plugin)
			}
		}
	}
	if !sawOpened {
		t.Errorf("expected a %q line, got: %s", openedMsg, output)
	}
}
