package fileutils

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestUncached_ContentMatches copies and reads sizes around the block and buffer edges.
func TestUncached_ContentMatches(t *testing.T) {
	for _, size := range []int{0, 1, DirectBlockSize - 1, DirectBlockSize, DirectBlockSize + 1,
		directBufferSize, directBufferSize + 1, 2*directBufferSize + 12345} {
		want := make([]byte, size)
		for i := range want {
			want[i] = byte(i*7 + i/251)
		}
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
		if err := os.WriteFile(src, want, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := CopyUncached(src, dst, false); err != nil {
			t.Fatalf("%d: CopyUncached: %v", size, err)
		}
		if got, err := os.ReadFile(dst); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%d: the copy differs: %d bytes, err %v", size, len(got), err)
		}
		if got, err := ReadFileUncached(src); err != nil || !bytes.Equal(got, want) {
			t.Errorf("%d: ReadFileUncached differs: %d bytes, err %v", size, len(got), err)
		}
	}
}

// TestCopyUncached_KeepsExistingDestination refuses to touch dst unless overwrite is set.
func TestCopyUncached_KeepsExistingDestination(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("a longer old file"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CopyUncached(src, dst, false); err == nil {
		t.Fatal("expected an error for an existing destination")
	}
	if got, _ := os.ReadFile(dst); string(got) != "a longer old file" {
		t.Fatalf("destination changed: %q", got)
	}
	if _, err := CopyUncached(src, dst, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "new" {
		t.Fatalf("overwrite: %q", got)
	}
}

func TestCopyUncached_MissingSource(t *testing.T) {
	dir := t.TempDir()
	if _, err := CopyUncached(filepath.Join(dir, "none"), filepath.Join(dir, "dst"), false); err == nil {
		t.Fatal("expected an error for a missing source")
	}
}
