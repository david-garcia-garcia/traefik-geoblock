package fileutils

import (
	"fmt"
	"os"
)

const (
	// directBufferSize is one direct transfer. Go page-aligns an allocation this large,
	// and the kernel needs an aligned buffer. If that ever stops being true the kernel
	// answers EINVAL and the caller falls back to the page cache.
	directBufferSize = 1 << 20
	// directBlockSize is the length, offset, and buffer alignment of a direct transfer.
	// It covers devices with 512-byte and 4 KiB logical blocks.
	directBlockSize = 4096
)

// openDirectRead opens path read-only with O_DIRECT, so reads skip the kernel page cache.
// It fails where the platform or filesystem has no such flag. posix_fadvise is not an
// alternative: Yaegi v2 refuses that system call even with useUnsafe.
func openDirectRead(path string) (*os.File, error) {
	return openDirectFile(path, os.O_RDONLY)
}

func openDirectFile(path string, flag int) (*os.File, error) {
	if openDirect == 0 {
		return nil, fmt.Errorf("direct I/O is not available on this platform")
	}
	return os.OpenFile(path, flag|openDirect, 0644)
}

// CopyUncached is Copy without leaving either file in the page cache. It is best effort:
// when the platform or filesystem refuses, the copy is an ordinary one and direct is false.
func (fu *FileUtils) CopyUncached(src, dst string, overwrite bool) (direct bool, err error) {
	if !overwrite && fu.ExistsAndIsFile(dst) {
		return false, fmt.Errorf("destination file already exists: %s", dst)
	}
	if copyDirect(src, dst) == nil {
		return true, nil
	}
	// The direct attempt may have left a partial dst, so this one always overwrites.
	return false, fu.Copy(src, dst, true)
}

// copyDirect copies src over dst with direct I/O on both sides and syncs it.
func copyDirect(src, dst string) error {
	source, err := openDirectRead(src)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	dest, err := openDirectFile(dst, os.O_RDWR|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	defer dest.Close()

	buf := make([]byte, directBufferSize)
	for done := int64(0); done < info.Size(); {
		n, err := readBlock(source, buf, info.Size()-done)
		if err != nil {
			return err
		}
		// The last write is padded to a whole block; Truncate removes the padding.
		padded := alignUp(n)
		for i := n; i < padded; i++ {
			buf[i] = 0
		}
		if _, err := dest.Write(buf[:padded]); err != nil {
			return err
		}
		done += int64(n)
	}
	if err := dest.Truncate(info.Size()); err != nil {
		return err
	}
	return dest.Sync()
}

// ReadFileUncached is os.ReadFile without leaving the file in the page cache, or plain
// os.ReadFile when direct I/O is refused.
func ReadFileUncached(path string) ([]byte, error) {
	if content, err := readDirect(path); err == nil {
		return content, nil
	}
	return os.ReadFile(path)
}

func readDirect(path string) ([]byte, error) {
	source, err := openDirectRead(path)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return nil, err
	}
	size := int(info.Size())
	content := make([]byte, alignUp(size))
	for done := 0; done < size; {
		end := done + directBufferSize
		if end > len(content) {
			end = len(content)
		}
		n, err := readBlock(source, content[done:end], int64(size-done))
		if err != nil {
			return nil, err
		}
		done += n
	}
	return content[:size], nil
}

// readBlock fills buf, or reads the remaining bytes when fewer are left. It is one Read,
// not io.ReadFull: a retry would start at an unaligned offset.
func readBlock(source *os.File, buf []byte, remaining int64) (int, error) {
	want := len(buf)
	if remaining < int64(want) {
		want = int(remaining)
	}
	n, err := source.Read(buf)
	if err != nil {
		return 0, err
	}
	if n < want {
		return 0, fmt.Errorf("short read: %d of %d bytes", n, want)
	}
	return want, nil
}

// alignUp rounds n up to a whole direct block.
func alignUp(n int) int {
	return (n + directBlockSize - 1) / directBlockSize * directBlockSize
}

// CopyUncached copies src to dst using Default.
func CopyUncached(src, dst string, overwrite bool) (bool, error) {
	return Default.CopyUncached(src, dst, overwrite)
}
