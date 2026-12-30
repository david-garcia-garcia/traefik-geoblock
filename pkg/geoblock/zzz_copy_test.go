package geoblock

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
)

// openedBINLine creates a middleware whose only source is a dated BIN with that copy mode, and
// returns its first "BIN opened" log line.
func openedBINLine(t *testing.T, dir, copyMode, owner string) string {
	t.Helper()
	dbwrappers.Reset()
	t.Cleanup(dbwrappers.Reset)
	content, err := os.ReadFile(dbFilePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "20260831_paid.BIN"), content, 0600); err != nil {
		t.Fatal(err)
	}
	output := capturePluginStdout(t, func() {
		_, err := newRoute(holdCtx(t), &noopHandler{}, &Config{
			Mode:                  ModeEnrich,
			LogLevel:              "info",
			LogFormat:             "json",
			DatabaseAutoUpdateDir: dir,
			DatabaseSources: map[string]DatabaseSource{
				DefaultIP2LocationCatalogKey: {Enabled: boolPtr(false), DatabaseType: dbsource.TypeBIN},
				"paid": {
					DatabaseType:        dbsource.TypeBIN,
					Copy:                copyMode,
					FieldsPreconfigured: dbwrappers.PresetIP2LocationLite,
				},
			},
			DisallowedStatusCode: http.StatusForbidden,
			IPHeaders:            []string{"x-real-ip"},
			IPHeaderStrategy:     IPHeaderStrategyCheckAll,
		}, owner)
		if err != nil {
			t.Errorf("New: %v", err)
		}
	})
	for _, line := range strings.Split(output, "\n") {
		if strings.Contains(line, owner) && strings.Contains(line, "BIN opened") {
			return line
		}
	}
	t.Fatalf("no BIN opened line: %s", output)
	return ""
}

// storedBINDir is a directory for dated BINs whose replaced handle stays open for the read
// grace. Windows cannot delete such a file before that, so the removal waits for it.
func storedBINDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "stored-bin-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		deadline := time.Now().Add(15 * time.Second)
		err := os.RemoveAll(dir)
		for err != nil && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
			err = os.RemoveAll(dir)
		}
		if err != nil {
			t.Errorf("stored files are still held: %v", err)
		}
	})
	return dir
}

// TestNew_Copy checks which file the row setting opens first.
func TestNew_Copy(t *testing.T) {
	cases := []struct {
		name     string
		copyMode string
		wantCopy bool
	}{
		{"omitted", "", false},
		{"none", "none", false},
		{"copy", "copy", true},
		{"deferred", "deferred", false},
	}
	// One directory for every case, so the wait for the read grace happens once.
	stored := storedBINDir(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(stored, tc.name)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			// The first line: deferred logs its copy on a later one.
			line := openedBINLine(t, dir, tc.copyMode, "copy-"+tc.name+"@test")
			// Only the temp copy is named bin_<key>_<unixNano>.BIN.
			if copied := strings.Contains(line, "bin_paid_"); copied != tc.wantCopy {
				t.Errorf("copied=%v want %v: %s", copied, tc.wantCopy, line)
			}
		})
	}
}

// TestPrepare_Copy accepts copy on bin rows only, and only its three values.
func TestPrepare_Copy(t *testing.T) {
	bin := DatabaseSource{DatabaseType: dbsource.TypeBIN, Path: dbFilePath, FieldsPreconfigured: dbwrappers.PresetIP2LocationLite}
	mmdb := DatabaseSource{DatabaseType: dbsource.TypeMMDB, Path: ipinfoFilePath, FieldsPreconfigured: dbwrappers.PresetIPinfoLite}
	httpRow := DatabaseSource{DatabaseType: dbwrappers.TypeHTTP, URL: "http://geo.test/{ip}", Fields: map[string]any{"country": "country"}}
	cases := []struct {
		name     string
		row      DatabaseSource
		copyMode string
		valid    bool
	}{
		{"bin omitted", bin, "", true},
		{"bin none", bin, "none", true},
		{"bin copy", bin, "copy", true},
		{"bin deferred", bin, "deferred", true},
		{"bin unknown", bin, "false", false},
		{"mmdb", mmdb, "none", false},
		{"http", httpRow, "none", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.row.Copy = tc.copyMode
			err := validateDatabaseSources(&Config{DatabaseSources: map[string]DatabaseSource{"row": tc.row}})
			if tc.valid && err != nil {
				t.Fatalf("got %v", err)
			}
			if !tc.valid && (err == nil || !strings.Contains(err.Error(), "copy")) {
				t.Fatalf("got %v, want an error naming copy", err)
			}
		})
	}
}
