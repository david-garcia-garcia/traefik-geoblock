package dbwrappers

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
)

// writeDatedTestBIN stores a copy of the test BIN as dir/<date>_paid.BIN.
func writeDatedTestBIN(t *testing.T, dir, date string) string {
	t.Helper()
	content, err := os.ReadFile(testBIN)
	if err != nil {
		t.Fatal(err)
	}
	dated := filepath.Join(dir, date+"_paid.BIN")
	if err := os.WriteFile(dated, content, 0600); err != nil {
		t.Fatal(err)
	}
	return dated
}

// isolateTempDir points os.TempDir at an empty folder so a temp copy is visible in it.
func isolateTempDir(t *testing.T) string {
	t.Helper()
	tempDir := t.TempDir()
	for _, env := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(env, tempDir)
	}
	return tempDir
}

func requireLiveInPlace(t *testing.T, w *BIN, dated, tempDir string) {
	t.Helper()
	if w.Path() != dated || w.SourcePath() != dated {
		t.Fatalf("Path()=%s SourcePath()=%s, want both %s", w.Path(), w.SourcePath(), dated)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temp dir has %d files, want no copy", len(entries))
	}
	if rec := testBINRecord(t, w); rec.Country != "US" {
		t.Fatalf("lookup: %+v", rec)
	}
}

func TestBIN_OpenInPlaceAtStartup(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", moduleRoot)
	tempDir := isolateTempDir(t)
	dir := t.TempDir()
	dated := writeDatedTestBIN(t, dir, "20260831")

	// The bundled file exists, and still the dated one opens first.
	w, err := newBIN(BINConfig{
		Dir:             dir,
		Source:          dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
		DefaultFileName: "IP2LOCATION-LITE-DB1.IPV6.BIN",
		OpenInPlace:     true,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	requireLiveInPlace(t, w, dated, tempDir)
}

func TestBIN_OpenInPlaceAfterUpdate(t *testing.T) {
	tempDir := isolateTempDir(t)
	dir := t.TempDir()
	// Starts from path: Windows cannot delete a dated file its replaced handle still holds
	// for readGrace.
	w, err := newBIN(BINConfig{
		Dir:         dir,
		Source:      dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN, Path: testBIN},
		OpenInPlace: true,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	// Join the keep-current loop so the swap below is the only one.
	w.life.sleep()

	dated := writeDatedTestBIN(t, dir, "20260930")
	if err := w.life.hotSwap(dated, dbsource.TriggerDownload); err != nil {
		t.Fatalf("hotSwap: %v", err)
	}
	requireLiveInPlace(t, w, dated, tempDir)
	// The next swap and Close delete publishedCopy, so a stored file must never be in it.
	if w.life.publishedCopy != "" {
		t.Fatalf("publishedCopy=%s, want none", w.life.publishedCopy)
	}
	w.Close()
	if _, err := os.Stat(dated); err != nil {
		t.Fatalf("stored file is gone after Close: %v", err)
	}
}

// TestBIN_OpenInPlaceRotatesDownloadedFile replaces one stored BIN with a newer download
// through the keep-current loop.
func TestBIN_OpenInPlaceRotatesDownloadedFile(t *testing.T) {
	body, err := os.ReadFile(testBIN)
	if err != nil {
		t.Fatal(err)
	}
	tempDir := isolateTempDir(t)
	dir := t.TempDir()
	// Old enough for the loop to GET a newer one.
	replaced := writeDatedTestBIN(t, dir, "20200101")
	rawURL, held, release := holdDownload(t, body, "/db.BIN")
	w, err := newBIN(BINConfig{
		Dir: dir,
		Source: dbsource.Config{
			Key:          "paid",
			DatabaseType: dbsource.TypeBIN,
			URL:          rawURL,
			Archive:      dbsource.ArchiveNone,
		},
		OpenInPlace: true,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	// Runs before Close, which waits for the GET.
	t.Cleanup(release)
	waitHeld(t, held)
	requireLiveInPlace(t, w, replaced, tempDir)
	replacedHandle := w.db

	release()
	// Joins the loop once the GET it is in has been published.
	w.life.sleep()
	latest, err := dbsource.Latest(dir, "paid", dbsource.TypeBIN)
	if err != nil {
		t.Fatal(err)
	}
	if latest == replaced {
		t.Fatal("no newer file was stored")
	}
	requireLiveInPlace(t, w, latest, tempDir)

	// A lookup that already took the replaced handle still gets its answer.
	rec, err := replacedHandle.Get_all("8.8.8.8")
	if err != nil || rec.Country_short != "US" {
		t.Fatalf("lookup on the replaced handle: country=%q err=%v", rec.Country_short, err)
	}
	if _, err := os.Stat(replaced); err != nil {
		t.Fatalf("the swap removed the replaced stored file: %v", err)
	}

	// The operator may delete the replaced file. Windows allows it once readGrace has
	// passed and its handle is closed.
	deadline := time.Now().Add(readGrace + 5*time.Second)
	for err = os.Remove(replaced); err != nil && time.Now().Before(deadline); err = os.Remove(replaced) {
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("replaced file is still held: %v", err)
	}
	requireLiveInPlace(t, w, latest, tempDir)
}

func TestBIN_OpenInPlaceUnreadableDatedUsesBundledFile(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", moduleRoot)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "20990101_paid.BIN"), make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	const bundled = "IP2LOCATION-LITE-DB1.IPV6.BIN"
	w, err := newBIN(BINConfig{
		Dir:             dir,
		Source:          dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
		DefaultFileName: bundled,
		OpenInPlace:     true,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	if want := filepath.Join(moduleRoot, "seeds", bundled); w.SourcePath() != want {
		t.Fatalf("SourcePath()=%s, want %s", w.SourcePath(), want)
	}
}

func TestBIN_OpenInPlaceUnreadableDatedUsesPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "20990101_paid.BIN"), make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	w, err := newBIN(BINConfig{
		Dir:         dir,
		Source:      dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN, Path: testBIN},
		OpenInPlace: true,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	if w.SourcePath() != testBIN {
		t.Fatalf("SourcePath()=%s, want %s", w.SourcePath(), testBIN)
	}
}
