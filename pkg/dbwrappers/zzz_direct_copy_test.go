package dbwrappers

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

// TestNewBIN_DirectCopyServesDatedFile opens a dated BIN through each copy option.
func TestNewBIN_DirectCopyServesDatedFile(t *testing.T) {
	want, err := os.ReadFile(testBIN)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	dated := filepath.Join(dir, "20990101_direct.BIN")
	if err := os.WriteFile(dated, want, 0600); err != nil {
		t.Fatal(err)
	}
	for _, options := range []fileutils.CopyOptions{{}, {DirectRead: true}, {DirectWrite: true}, {DirectRead: true, DirectWrite: true}} {
		logs := &testLogBuf{}
		w, err := newBIN(BINConfig{
			Dir:    dir,
			Source: dbsource.Config{Key: "direct", DatabaseType: dbsource.TypeBIN, Copy: options},
		}, slog.New(slog.NewTextHandler(logs, nil)))
		if err != nil {
			t.Fatalf("%+v: newBIN: %v", options, err)
		}
		if w.SourcePath() != dated || w.Path() == dated {
			t.Errorf("%+v: path %q source %q, want a temp copy of the dated file", options, w.Path(), w.SourcePath())
		}
		if got, err := os.ReadFile(w.Path()); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%+v: the temp copy differs from the dated file (err %v)", options, err)
		}
		if rec := testBINRecord(t, w); rec.Country != "US" {
			t.Errorf("%+v: lookup %+v", options, rec)
		}
		if logged := strings.Contains(logs.String(), "BIN copied"); logged != options.Enabled() {
			t.Errorf("%+v: copy line logged = %v\n%s", options, logged, logs.String())
		}
		w.Close()
	}
}
