package fileutils

import (
	"fmt"
	"os"
)

const (
	// directBufferSize is one direct transfer. Go page-aligns an allocation this large,
	// and the kernel needs an aligned buffer. If that ever stops being true the kernel
	// answers EINVAL and the copy falls back to the page cache.
	directBufferSize = 1 << 20
	// directBlockSize is the length and offset alignment of a direct transfer. It covers
	// devices with 512-byte and 4 KiB logical blocks.
	directBlockSize = 4096
)

// CopyOptions selects which sides of a copy skip the kernel page cache (O_DIRECT).
// posix_fadvise would drop the pages afterwards, but Yaegi v2 refuses that system call
// even with useUnsafe. The zero value is a plain buffered copy.
type CopyOptions struct {
	// DirectRead reads the source without leaving its pages cached.
	DirectRead bool
	// DirectWrite writes the destination without leaving its pages cached.
	DirectWrite bool
}

// Enabled reports whether any side asks to skip the page cache.
func (o CopyOptions) Enabled() bool {
	return o.DirectRead || o.DirectWrite
}

// CopyWith is Copy with a choice of page-cache use. Direct transfers are best effort: a
// side the platform or filesystem refuses goes through the page cache instead. It
// returns the options that were really used, so a caller can log a fallback.
func (fu *FileUtils) CopyWith(src, dst string, overwrite bool, options CopyOptions) (CopyOptions, error) {
	if !options.Enabled() || openDirect == 0 {
		return CopyOptions{}, fu.Copy(src, dst, overwrite)
	}
	if !overwrite && fu.ExistsAndIsFile(dst) {
		return CopyOptions{}, fmt.Errorf("destination file already exists: %s", dst)
	}
	used, err := copyDirect(src, dst, options)
	if err == nil && used.Enabled() {
		return used, nil
	}
	// The direct attempt may have left a partial dst, so this one always overwrites.
	return CopyOptions{}, fu.Copy(src, dst, true)
}

// copyDirect copies src over dst and syncs it. It returns the sides that were direct.
func copyDirect(src, dst string, options CopyOptions) (CopyOptions, error) {
	source, directRead, err := openMaybeDirect(src, os.O_RDONLY, options.DirectRead)
	if err != nil {
		return CopyOptions{}, err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return CopyOptions{}, err
	}
	dest, directWrite, err := openMaybeDirect(dst, os.O_RDWR|os.O_CREATE|os.O_TRUNC, options.DirectWrite)
	if err != nil {
		return CopyOptions{}, err
	}
	defer dest.Close()

	if err := copyBlocks(dest, source, info.Size()); err != nil {
		return CopyOptions{}, err
	}
	if err := dest.Sync(); err != nil {
		return CopyOptions{}, err
	}
	return CopyOptions{DirectRead: directRead, DirectWrite: directWrite}, nil
}

// openMaybeDirect opens path with O_DIRECT when direct is set, or buffered when the
// filesystem refuses that flag. The bool reports whether the handle is direct.
func openMaybeDirect(path string, flag int, direct bool) (*os.File, bool, error) {
	if direct {
		if f, err := os.OpenFile(path, flag|openDirect, 0644); err == nil {
			return f, true, nil
		}
	}
	f, err := os.OpenFile(path, flag, 0644)
	return f, false, err
}

// copyBlocks moves size bytes in aligned blocks. The last write is padded to a whole
// block and the padding is truncated away.
func copyBlocks(dest, source *os.File, size int64) error {
	buf := make([]byte, directBufferSize)
	for done := int64(0); done < size; {
		want := size - done
		if want > directBufferSize {
			want = directBufferSize
		}
		// One Read, not io.ReadFull: a retry would start at an unaligned offset.
		n, err := source.Read(buf)
		if err != nil {
			return err
		}
		if int64(n) < want {
			return fmt.Errorf("short read of %d bytes at offset %d", n, done)
		}
		padded := (int(want) + directBlockSize - 1) / directBlockSize * directBlockSize
		for i := int(want); i < padded; i++ {
			buf[i] = 0
		}
		if _, err := dest.Write(buf[:padded]); err != nil {
			return err
		}
		done += want
	}
	return dest.Truncate(size)
}

// CopyWith copies src to dst using Default.
func CopyWith(src, dst string, overwrite bool, options CopyOptions) (CopyOptions, error) {
	return Default.CopyWith(src, dst, overwrite, options)
}
