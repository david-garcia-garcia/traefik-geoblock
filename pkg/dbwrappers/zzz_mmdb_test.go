package dbwrappers

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

func testLiteMMDB(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller")
	}
	p := filepath.Join(filepath.Dir(file), "..", "..", "seeds", "ipinfo_lite.mmdb")
	if !fileutils.Exists(p) {
		t.Fatal("missing seeds/ipinfo_lite.mmdb")
	}
	return p
}

func TestOpenMMDB_LookupAndSingleton(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	cfg := MMDBConfig{Source: dbsource.Config{Path: testLiteMMDB(t)}}
	a, err := OpenMMDB(holdCtx(t), cfg, testLogger())
	if err != nil {
		t.Fatalf("OpenMMDB: %v", err)
	}
	// The owner only names who logs, so another middleware still shares the reader.
	cfg.OwnerPlugin, cfg.OwnerLevel, cfg.OwnerFormat = "other@test", "debug", "json"
	b, err := OpenMMDB(holdCtx(t), cfg, testLogger())
	if err != nil {
		t.Fatalf("OpenMMDB 2: %v", err)
	}
	if a != b {
		t.Fatal("expected singleton")
	}
	var rec struct {
		CountryCode string `maxminddb:"country_code"`
	}
	if err := a.Lookup("8.8.8.8", &rec); err != nil {
		t.Fatalf("Lookup: %v", err)
	}
	if rec.CountryCode != "US" {
		t.Fatalf("country: %q", rec.CountryCode)
	}
}

func TestOpenMMDB_OpenIsHotSwap(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	path := testLiteMMDB(t)
	w, err := OpenMMDB(holdCtx(t), MMDBConfig{Source: dbsource.Config{Path: path}}, testLogger())
	if err != nil {
		t.Fatalf("OpenMMDB: %v", err)
	}
	if err := w.life.hotSwap(path, dbsource.TriggerPromote); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	var rec struct {
		CountryCode string `maxminddb:"country_code"`
	}
	if err := w.Lookup("8.8.8.8", &rec); err != nil || rec.CountryCode != "US" {
		t.Fatalf("after reopen: %+v %v", rec, err)
	}
}

func TestOpenMMDB_URLMissingDefaultFileStarts(t *testing.T) {
	Reset()
	t.Setenv(fileutils.PluginPathEnv, t.TempDir())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "missing", http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	w, err := OpenMMDB(holdCtx(t), MMDBConfig{
		AllowMissing:    true,
		DefaultFileName: "GeoLite2-Country.mmdb",
		Source: dbsource.Config{
			URL:             srv.URL + "/db.mmdb",
			Key:             "geolite",
			DatabaseType:    dbsource.TypeMMDB,
			Archive:         dbsource.ArchiveNone,
			DefaultFileName: "GeoLite2-Country.mmdb",
		},
	}, logger)
	t.Cleanup(Reset)
	if err != nil {
		t.Fatalf("URL + missing defaultFile: %v", err)
	}
	if !strings.Contains(buf.String(), "no database file yet") || !strings.Contains(buf.String(), "not found in plugin directory") {
		t.Fatalf("waiting should WARN with the reason: %s", buf.String())
	}
	if err := w.Lookup("8.8.8.8", &struct{}{}); err == nil ||
		!strings.Contains(err.Error(), "MMDB is not open") {
		t.Fatalf("nil handle: %v", err)
	}
}

func TestOpenMMDB_MissingDefaultFileNoURLFails(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	t.Setenv(fileutils.PluginPathEnv, t.TempDir())
	_, err := OpenMMDB(holdCtx(t), MMDBConfig{
		DefaultFileName: "GeoLite2-Country.mmdb",
		Source: dbsource.Config{
			Key:             "geolite",
			DatabaseType:    dbsource.TypeMMDB,
			DefaultFileName: "GeoLite2-Country.mmdb",
		},
	}, testLogger())
	if err == nil {
		t.Fatal("missing defaultFile with no URL must fail")
	}
}
