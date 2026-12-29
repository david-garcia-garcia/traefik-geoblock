package geoblock

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbwrappers"
)

// openedBINLine creates a middleware whose only source is a dated BIN with localCopy, and
// returns its first "BIN opened" log line.
func openedBINLine(t *testing.T, localCopy *bool, owner string) string {
	t.Helper()
	// Registered before Reset, so it is removed after Reset closes the BIN in it.
	dir := t.TempDir()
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
					LocalCopy:           localCopy,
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

func TestNew_LocalCopy(t *testing.T) {
	cases := []struct {
		name      string
		localCopy *bool
		wantCopy  bool
	}{
		{"omitted", nil, true},
		{"true", boolPtr(true), true},
		{"false", boolPtr(false), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := openedBINLine(t, tc.localCopy, "local-copy-"+tc.name+"@test")
			// Only the temp copy is named bin_<key>_<unixNano>.BIN.
			if copied := strings.Contains(line, "bin_paid_"); copied != tc.wantCopy {
				t.Errorf("copied=%v want %v: %s", copied, tc.wantCopy, line)
			}
		})
	}
}

func TestPrepare_LocalCopyOnlyOnBIN(t *testing.T) {
	rows := map[string]DatabaseSource{
		"mmdb": {DatabaseType: dbsource.TypeMMDB, Path: ipinfoFilePath, FieldsPreconfigured: dbwrappers.PresetIPinfoLite},
		"http": {DatabaseType: dbwrappers.TypeHTTP, URL: "http://geo.test/{ip}", Fields: map[string]any{"country": "country"}},
	}
	for name, row := range rows {
		for _, value := range []bool{true, false} {
			row.LocalCopy = boolPtr(value)
			err := validateDatabaseSources(&Config{DatabaseSources: map[string]DatabaseSource{"row": row}})
			if err == nil || !strings.Contains(err.Error(), "localCopy") {
				t.Errorf("%s localCopy=%v: got %v, want an error naming localCopy", name, value, err)
			}
		}
	}
}
