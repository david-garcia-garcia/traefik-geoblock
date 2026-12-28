package fileutils

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func patternBytes(size int) []byte {
	content := make([]byte, size)
	for i := range content {
		content[i] = byte(i*7 + i/251)
	}
	return content
}

// TestCopyWith_ContentMatches copies sizes around the block and buffer edges in every mode.
func TestCopyWith_ContentMatches(t *testing.T) {
	sizes := []int{0, 1, directBlockSize - 1, directBlockSize, directBlockSize + 1,
		directBufferSize, directBufferSize + 1, 2*directBufferSize + 12345}
	modes := []CopyOptions{{}, {DirectRead: true}, {DirectWrite: true}, {DirectRead: true, DirectWrite: true}}
	for _, size := range sizes {
		want := patternBytes(size)
		for _, mode := range modes {
			t.Run(fmt.Sprintf("%d_read=%v_write=%v", size, mode.DirectRead, mode.DirectWrite), func(t *testing.T) {
				dir := t.TempDir()
				src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
				if err := os.WriteFile(src, want, 0600); err != nil {
					t.Fatal(err)
				}
				used, err := CopyWith(src, dst, false, mode)
				if err != nil {
					t.Fatalf("CopyWith: %v", err)
				}
				if (used.DirectRead && !mode.DirectRead) || (used.DirectWrite && !mode.DirectWrite) {
					t.Fatalf("used %+v, asked %+v", used, mode)
				}
				got, err := os.ReadFile(dst)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(got, want) {
					t.Fatalf("content differs: got %d bytes, want %d", len(got), len(want))
				}
			})
		}
	}
}

// TestCopyWith_KeepsExistingDestination refuses to touch dst unless overwrite is set.
func TestCopyWith_KeepsExistingDestination(t *testing.T) {
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
	if err := os.WriteFile(src, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, []byte("a longer old file"), 0600); err != nil {
		t.Fatal(err)
	}
	both := CopyOptions{DirectRead: true, DirectWrite: true}
	if _, err := CopyWith(src, dst, false, both); err == nil {
		t.Fatal("expected an error for an existing destination")
	}
	if got, _ := os.ReadFile(dst); string(got) != "a longer old file" {
		t.Fatalf("destination changed: %q", got)
	}
	if _, err := CopyWith(src, dst, true, both); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dst); string(got) != "new" {
		t.Fatalf("overwrite: %q", got)
	}
}

// TestCopyWith_MissingSource reports the source error instead of an empty copy.
func TestCopyWith_MissingSource(t *testing.T) {
	dir := t.TempDir()
	if _, err := CopyWith(filepath.Join(dir, "none"), filepath.Join(dir, "dst"), false,
		CopyOptions{DirectRead: true, DirectWrite: true}); err == nil {
		t.Fatal("expected an error for a missing source")
	}
}
