package geoblock

import (
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
)

// TestPrepare_DatabaseAccessMode normalizes the mode before hashing and rejects unknown values.
func TestPrepare_DatabaseAccessMode(t *testing.T) {
	for in, want := range map[string]string{"": dbwrappers.AccessCached, "Memory": dbwrappers.AccessMemory, "direct": dbwrappers.AccessDirect} {
		cfg := CreateConfig()
		cfg.DatabaseAccessMode = in
		if err := Prepare(cfg, "test"); err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if cfg.DatabaseAccessMode != want {
			t.Errorf("%q: got %q, want %q", in, cfg.DatabaseAccessMode, want)
		}
	}
	cfg := CreateConfig()
	cfg.DatabaseAccessMode = "mmap"
	if err := Prepare(cfg, "test"); err == nil {
		t.Error("expected an error for an unknown mode")
	}
}
