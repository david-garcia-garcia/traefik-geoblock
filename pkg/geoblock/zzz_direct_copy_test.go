package geoblock

import (
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

// TestCatalogSource_DirectCopyOptions carries both settings to the source, off by default.
func TestCatalogSource_DirectCopyOptions(t *testing.T) {
	cfg := CreateConfig()
	if got := catalogSource(cfg, "any", dbsource.TypeBIN).Copy; got.Enabled() {
		t.Fatalf("default %+v, want both off", got)
	}
	cfg.DatabaseCopyDirectRead = true
	if got, want := catalogSource(cfg, "any", dbsource.TypeBIN).Copy, (fileutils.CopyOptions{DirectRead: true}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	cfg.DatabaseCopyDirectRead, cfg.DatabaseCopyDirectWrite = false, true
	if got, want := catalogSource(cfg, "any", dbsource.TypeBIN).Copy, (fileutils.CopyOptions{DirectWrite: true}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
