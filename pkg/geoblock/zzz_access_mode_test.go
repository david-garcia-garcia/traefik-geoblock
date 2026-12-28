package geoblock

import (
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
)

func accessModeConfig(databaseType, preset, accessMode string) *Config {
	cfg := CreateConfig()
	cfg.DatabaseSources["src"] = DatabaseSource{DatabaseType: databaseType, FieldsPreconfigured: preset, AccessMode: accessMode}
	return cfg
}

// TestPrepare_SourceAccessMode normalizes accessMode per bin source and rejects what it cannot honor.
func TestPrepare_SourceAccessMode(t *testing.T) {
	for in, want := range map[string]string{"": dbwrappers.AccessCached, "Cached": dbwrappers.AccessCached, "DIRECT": dbwrappers.AccessDirect} {
		cfg := accessModeConfig(dbsource.TypeBIN, dbwrappers.PresetIP2LocationLite, in)
		if err := Prepare(cfg, "test"); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got := cfg.DatabaseSources["src"].AccessMode; got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
		if got := cfg.DatabaseSources[DefaultIP2LocationCatalogKey].AccessMode; got != dbwrappers.AccessCached {
			t.Errorf("%q: another source got %q, want cached", in, got)
		}
	}
	for _, mode := range []string{"mmap", "memory"} {
		if err := Prepare(accessModeConfig(dbsource.TypeBIN, dbwrappers.PresetIP2LocationLite, mode), "test"); err == nil {
			t.Errorf("%q: expected an error for an unknown mode", mode)
		}
	}
	for mode, ok := range map[string]bool{"": true, "cached": false, "direct": false} {
		err := Prepare(accessModeConfig(dbsource.TypeMMDB, dbwrappers.PresetIPinfoLite, mode), "test")
		if (err == nil) != ok {
			t.Errorf("mmdb %q: err %v, want ok %v", mode, err, ok)
		}
	}
}
