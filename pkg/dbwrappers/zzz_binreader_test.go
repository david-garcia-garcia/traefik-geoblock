package dbwrappers

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

// TestBINReader_MatchesFile compares every mode with os.File around block edges and EOF.
func TestBINReader_MatchesFile(t *testing.T) {
	content := make([]byte, 5*fileutils.DirectBlockSize+123)
	for i := range content {
		content[i] = byte(i*7 + i/251)
	}
	path := filepath.Join(t.TempDir(), "file.BIN")
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	size := int64(len(content))
	for _, mode := range []string{AccessCached, AccessMemory, AccessDirect} {
		r, err := openBINReader(path, mode)
		if err != nil {
			if mode == AccessDirect {
				t.Logf("direct I/O not available here: %v", err)
				continue
			}
			t.Fatalf("%s: %v", mode, err)
		}
		for _, off := range []int64{0, 1, 4000, 4095, 4096, 8191, size - 256, size - 255, size - 1, size, size + 10} {
			for _, length := range []int{1, 8, 256, 4096, 9000} {
				want := make([]byte, length)
				wantN, wantErr := bytes.NewReader(content).ReadAt(want, off)
				got := make([]byte, length)
				n, err := r.ReadAt(got, off)
				if n != wantN || (err == io.EOF) != (wantErr == io.EOF) || !bytes.Equal(got[:n], want[:wantN]) {
					t.Errorf("%s: ReadAt(%d bytes, %d) = %d, %v; want %d, %v", mode, length, off, n, err, wantN, wantErr)
				}
			}
		}
		if err := r.Close(); err != nil {
			t.Errorf("%s: Close: %v", mode, err)
		}
	}
}

// TestNewBIN_AccessModes opens a dated BIN and hot-swaps it in each mode.
func TestNewBIN_AccessModes(t *testing.T) {
	content, err := os.ReadFile(testBIN)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dated := filepath.Join(dir, "20990101_access.BIN")
	if err := os.WriteFile(dated, content, 0600); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"", AccessCached, AccessMemory, AccessDirect} {
		w, err := newBIN(BINConfig{
			Dir:        dir,
			AccessMode: mode,
			Source:     dbsource.Config{Key: "access", DatabaseType: dbsource.TypeBIN},
		}, testLogger())
		if err != nil {
			t.Fatalf("%q: newBIN: %v", mode, err)
		}
		if rec := testBINRecord(t, w); rec.Country != "US" {
			t.Errorf("%q: lookup %+v", mode, rec)
		}
		// Only memory needs no temp copy.
		if inPlace := w.Path() == dated; inPlace != (mode == AccessMemory) {
			t.Errorf("%q: path %q, dated %q", mode, w.Path(), dated)
		}
		if err := w.life.hotSwap(dated, dbsource.TriggerPromote); err != nil {
			t.Errorf("%q: hotSwap: %v", mode, err)
		}
		if rec := testBINRecord(t, w); rec.Country != "US" {
			t.Errorf("%q: lookup after swap %+v", mode, rec)
		}
		w.Close()
	}
}

func TestNormalizeAccessMode(t *testing.T) {
	for in, want := range map[string]string{"": AccessCached, " Memory ": AccessMemory, "DIRECT": AccessDirect, "cached": AccessCached} {
		if got, err := NormalizeAccessMode(in); err != nil || got != want {
			t.Errorf("%q: got %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeAccessMode("mmap"); err == nil {
		t.Error("expected an error for an unknown mode")
	}
}
