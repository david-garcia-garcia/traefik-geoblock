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
	for in, want := range map[string]string{"": dbwrappers.AccessCached, "Memory": dbwrappers.AccessMemory, "direct": dbwrappers.AccessDirect} {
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
	if err := Prepare(accessModeConfig(dbsource.TypeBIN, dbwrappers.PresetIP2LocationLite, "mmap"), "test"); err == nil {
		t.Error("expected an error for an unknown mode")
	}
	for in, ok := range map[string]bool{"": true, "memory": true, "cached": false, "direct": false, "mmap": false} {
		cfg := accessModeConfig(dbsource.TypeMMDB, dbwrappers.PresetIPinfoLite, in)
		err := Prepare(cfg, "test")
		if (err == nil) != ok {
			t.Errorf("mmdb %q: err %v, want ok %v", in, err, ok)
		}
		if ok && cfg.DatabaseSources["src"].AccessMode != dbwrappers.AccessMemory {
			t.Errorf("mmdb %q: got %q, want memory", in, cfg.DatabaseSources["src"].AccessMode)
		}
	}
}
