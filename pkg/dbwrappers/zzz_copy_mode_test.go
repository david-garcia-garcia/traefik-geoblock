package dbwrappers

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
)

// holdPendingCopy stops the first pending copy before it is written, until release.
func holdPendingCopy(t *testing.T) (held <-chan struct{}, release func()) {
	t.Helper()
	reached := make(chan struct{})
	gate := make(chan struct{})
	lifecycleTestHoldPendingCopy = func() {
		close(reached)
		<-gate
	}
	released := false
	unlock := func() {
		if !released {
			released = true
			close(gate)
		}
	}
	t.Cleanup(func() {
		lifecycleTestHoldPendingCopy = nil
		unlock()
	})
	return reached, unlock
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

// requireLiveCopy checks that w reads a temp copy of source, and that it is the only one.
func requireLiveCopy(t *testing.T, w *BIN, source, tempDir string) {
	t.Helper()
	if w.SourcePath() != source {
		t.Fatalf("SourcePath()=%s, want %s", w.SourcePath(), source)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || w.Path() != filepath.Join(tempDir, entries[0].Name()) {
		t.Fatalf("Path()=%s, want the only file of %s: %v", w.Path(), tempDir, entries)
	}
	if rec := testBINRecord(t, w); rec.Country != "US" {
		t.Fatalf("lookup: %+v", rec)
	}
}

// TestParseCopyMode accepts the three modes in any case, and empty, and nothing else.
func TestParseCopyMode(t *testing.T) {
	for value, want := range map[string]CopyMode{
		"": "", "none": CopyNone, " Copy ": CopyFirst, "DEFERRED": CopyDeferred,
	} {
		if got, err := ParseCopyMode(value); err != nil || got != want {
			t.Errorf("%q: got %q, %v", value, got, err)
		}
	}
	for _, value := range []string{"true", "false", "later"} {
		if _, err := ParseCopyMode(value); err == nil {
			t.Errorf("%q: want an error", value)
		}
	}
}

// TestBIN_DeferredCopy opens the stored file first, even with a bundled one, then its copy.
func TestBIN_DeferredCopy(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	// One directory for every case, so the wait for the read grace happens once.
	stored := storedBINDir(t)
	for _, mode := range []CopyMode{"", CopyDeferred} {
		t.Run("mode="+string(mode), func(t *testing.T) {
			t.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", moduleRoot)
			tempDir := isolateTempDir(t)
			dir := filepath.Join(stored, "mode-"+string(mode))
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			dated := writeDatedTestBIN(t, dir, "20260831")
			held, release := holdPendingCopy(t)
			var logs testLogBuf
			w, err := newBIN(BINConfig{
				Dir:             dir,
				Source:          dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
				DefaultFileName: "IP2LOCATION-LITE-DB1.IPV6.BIN",
				Copy:            mode,
			}, slog.New(slog.NewTextHandler(&logs, nil)))
			if err != nil {
				t.Fatalf("newBIN: %v", err)
			}
			t.Cleanup(w.Close)
			t.Cleanup(release)
			waitHeld(t, held)
			requireLiveInPlace(t, w, dated, tempDir)
			storedHandle := w.db

			release()
			// Joins the loop once its first pass, with the copy, is over.
			w.life.sleep()
			requireLiveCopy(t, w, dated, tempDir)
			if out := logs.String(); !strings.Contains(out, "reason=init") || !strings.Contains(out, "reason=copy") {
				t.Fatalf("want one line with reason=init and one with reason=copy: %s", out)
			}
			// A lookup that already took the replaced handle still gets its answer.
			if rec, err := storedHandle.Get_all("8.8.8.8"); err != nil || rec.Country_short != "US" {
				t.Fatalf("lookup on the replaced handle: country=%q err=%v", rec.Country_short, err)
			}

			// A later pass has nothing left to copy.
			live := w.Path()
			w.life.wake()
			w.life.sleep()
			if w.Path() != live {
				t.Fatalf("copied again: %s then %s", live, w.Path())
			}

			w.Close()
			if _, err := os.Stat(dated); err != nil {
				t.Fatalf("stored file is gone after Close: %v", err)
			}
			if entries, _ := os.ReadDir(tempDir); len(entries) != 0 {
				t.Fatalf("Close left %d copies", len(entries))
			}
		})
	}
}

// TestBIN_CopyOfPath has no Dir, so nothing but the copy starts the keep-current loop.
func TestBIN_CopyOfPath(t *testing.T) {
	cases := []struct {
		mode     CopyMode
		wantCopy bool
	}{
		{"", false},
		{CopyNone, false},
		{CopyFirst, true},
		{CopyDeferred, true},
	}
	for _, tc := range cases {
		t.Run("mode="+string(tc.mode), func(t *testing.T) {
			tempDir := isolateTempDir(t)
			w, err := newBIN(BINConfig{
				Source: dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN, Path: testBIN},
				Copy:   tc.mode,
			}, testLogger())
			if err != nil {
				t.Fatalf("newBIN: %v", err)
			}
			t.Cleanup(w.Close)
			w.life.sleep()
			if tc.wantCopy {
				requireLiveCopy(t, w, testBIN, tempDir)
				return
			}
			requireLiveInPlace(t, w, testBIN, tempDir)
		})
	}
}

// TestBIN_BundledFileIsNotCopied keeps the shipped file where it is in every mode.
func TestBIN_BundledFileIsNotCopied(t *testing.T) {
	moduleRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TRAEFIK_PLUGIN_GEOBLOCK_PATH", moduleRoot)
	const bundled = "IP2LOCATION-LITE-DB1.IPV6.BIN"
	for _, mode := range []CopyMode{"", CopyNone, CopyFirst, CopyDeferred} {
		tempDir := isolateTempDir(t)
		w, err := newBIN(BINConfig{
			Dir:             t.TempDir(),
			Source:          dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
			DefaultFileName: bundled,
			Copy:            mode,
		}, testLogger())
		if err != nil {
			t.Fatalf("newBIN: %v", err)
		}
		w.life.sleep()
		requireLiveInPlace(t, w, filepath.Join(moduleRoot, "seeds", bundled), tempDir)
		w.Close()
	}
}

// failCopies makes every temp copy fail after writing part of it, until restore.
func failCopies(t *testing.T) (restore func()) {
	t.Helper()
	working := copyDatabaseFile
	copyDatabaseFile = func(_, dst string, _ bool) (bool, error) {
		if err := os.WriteFile(dst, []byte("partial"), 0600); err != nil {
			return false, err
		}
		return false, errors.New("disk full")
	}
	restore = func() { copyDatabaseFile = working }
	t.Cleanup(restore)
	return restore
}

// TestBIN_FailedCopyIsRetried keeps the stored file live, with no partial copy left, until a
// later pass can copy it.
func TestBIN_FailedCopyIsRetried(t *testing.T) {
	stored := storedBINDir(t)
	for _, mode := range []CopyMode{CopyFirst, CopyDeferred} {
		t.Run(string(mode), func(t *testing.T) {
			tempDir := isolateTempDir(t)
			restoreCopies := failCopies(t)
			dir := filepath.Join(stored, string(mode))
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			dated := writeDatedTestBIN(t, dir, "20260831")
			var logs testLogBuf
			w, err := newBIN(BINConfig{
				Dir:    dir,
				Source: dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
				Copy:   mode,
			}, slog.New(slog.NewTextHandler(&logs, nil)))
			if err != nil {
				t.Fatalf("newBIN: %v", err)
			}
			t.Cleanup(w.Close)
			w.life.sleep()
			requireLiveInPlace(t, w, dated, tempDir)
			if !strings.Contains(logs.String(), "local copy failed, still reading the source") {
				t.Fatalf("no warning: %s", logs.String())
			}

			restoreCopies()
			w.life.wake()
			w.life.sleep()
			requireLiveCopy(t, w, dated, tempDir)
		})
	}
}

// TestBIN_CloseDuringDeferredCopy ends with no live handle and no copy left behind.
func TestBIN_CloseDuringDeferredCopy(t *testing.T) {
	tempDir := isolateTempDir(t)
	dir := t.TempDir()
	dated := writeDatedTestBIN(t, dir, "20260831")
	held, release := holdPendingCopy(t)
	w, err := newBIN(BINConfig{
		Dir:    dir,
		Source: dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
		Copy:   CopyDeferred,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	waitHeld(t, held)
	closeWhileHeld(t, w.Close, release)
	if _, err := w.LookupRecord("8.8.8.8", mustFields(t, PresetIP2LocationLite)); err == nil {
		t.Fatal("LookupRecord succeeded after Close")
	}
	if entries, _ := os.ReadDir(tempDir); len(entries) != 0 {
		t.Fatalf("Close left %d copies", len(entries))
	}
	if _, err := os.Stat(dated); err != nil {
		t.Fatalf("stored file is gone after Close: %v", err)
	}
}

// TestBIN_FirstDownloadOpensBeforeItsCopy has no file at first: the download must answer even
// when it cannot be copied, and be copied when it can.
func TestBIN_FirstDownloadOpensBeforeItsCopy(t *testing.T) {
	stored := storedBINDir(t)
	tempDir := isolateTempDir(t)
	restoreCopies := failCopies(t)
	w, err := newBIN(BINConfig{
		Dir:          stored,
		Source:       dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN},
		AllowMissing: true,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	w.life.sleep()
	dated := writeDatedTestBIN(t, stored, "20260831")
	w.life.wake()
	w.life.sleep()
	requireLiveInPlace(t, w, dated, tempDir)

	restoreCopies()
	w.life.wake()
	w.life.sleep()
	requireLiveCopy(t, w, dated, tempDir)
}

// TestBIN_UpdateThatCannotBeCopiedOpensInPlace replaces a live file with a newer stored one.
func TestBIN_UpdateThatCannotBeCopiedOpensInPlace(t *testing.T) {
	stored := storedBINDir(t)
	tempDir := isolateTempDir(t)
	w, err := newBIN(BINConfig{
		Dir:    stored,
		Source: dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN, Path: testBIN},
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	w.life.sleep()
	failCopies(t)
	dated := writeDatedTestBIN(t, stored, "20260831")
	w.life.wake()
	w.life.sleep()
	requireLiveInPlace(t, w, dated, tempDir)
}

// TestBIN_FallbackPathIsCopied has an unreadable dated file, so path is live and gets the copy.
func TestBIN_FallbackPathIsCopied(t *testing.T) {
	tempDir := isolateTempDir(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "20990101_paid.BIN"), make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	w, err := newBIN(BINConfig{
		Dir:    dir,
		Source: dbsource.Config{Key: "paid", DatabaseType: dbsource.TypeBIN, Path: testBIN},
		Copy:   CopyDeferred,
	}, testLogger())
	if err != nil {
		t.Fatalf("newBIN: %v", err)
	}
	t.Cleanup(w.Close)
	w.life.sleep()
	requireLiveCopy(t, w, testBIN, tempDir)
}
