package dbwrappers

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	ip2loc "github.com/ip2location/ip2location-go/v9"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/fileutils"
)

// Access modes: where BIN lookups read the database from.
const (
	// AccessCached reads the file through the kernel page cache, which fills on demand.
	AccessCached = "cached"
	// AccessMemory loads the whole file into the process. There is no temp copy.
	AccessMemory = "memory"
	// AccessDirect reads the disk on every lookup and caches nothing.
	AccessDirect = "direct"
)

// NormalizeAccessMode is empty → cached, else the lowercased mode, or an error when unknown.
func NormalizeAccessMode(mode string) (string, error) {
	switch m := strings.ToLower(strings.TrimSpace(mode)); m {
	case "":
		return AccessCached, nil
	case AccessCached, AccessMemory, AccessDirect:
		return m, nil
	default:
		return "", fmt.Errorf("invalid databaseAccessMode %q, must be one of: %s, %s, %s",
			mode, AccessCached, AccessMemory, AccessDirect)
	}
}

// openBINReader opens path for mode.
func openBINReader(path, mode string) (ip2loc.DBReader, error) {
	switch mode {
	case AccessMemory:
		return loadBIN(path)
	case AccessDirect:
		return openDirectReader(path)
	default:
		return os.Open(path)
	}
}

// memoryReader is a BIN held in the process.
type memoryReader struct {
	*bytes.Reader
}

// Close has nothing to release: the bytes go with the last lookup that holds them.
func (memoryReader) Close() error { return nil }

// loadBIN reads the whole file. Yaegi v2 panics when a plugin passes its memory quota
// (1 GiB in Traefik), so that becomes an error the caller can fall back from.
func loadBIN(path string) (reader ip2loc.DBReader, err error) {
	defer func() {
		if r := recover(); r != nil {
			reader, err = nil, fmt.Errorf("loading the database into memory: %v", r)
		}
	}()
	content, err := fileutils.ReadFileUncached(path)
	if err != nil {
		return nil, err
	}
	return memoryReader{bytes.NewReader(content)}, nil
}

// directPooledSize holds any read of the SDK (a row or a 256-byte string) even when it
// crosses a block boundary.
const directPooledSize = 2 * fileutils.DirectBlockSize

// directReader serves small unaligned reads from a file opened with O_DIRECT, by reading
// the whole blocks around them.
type directReader struct {
	*os.File
	size    int64
	buffers sync.Pool
}

func openDirectReader(path string) (ip2loc.DBReader, error) {
	f, err := fileutils.OpenDirect(path)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	return &directReader{File: f, size: info.Size()}, nil
}

// ReadAt implements io.ReaderAt for any offset and length.
func (r *directReader) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, fmt.Errorf("negative offset %d", off)
	}
	if off >= r.size {
		return 0, io.EOF
	}
	start := off - off%fileutils.DirectBlockSize
	end := off + int64(len(p))
	length := int(end - start)
	if rest := length % fileutils.DirectBlockSize; rest != 0 {
		length += fileutils.DirectBlockSize - rest
	}
	var buf []byte
	if length <= directPooledSize {
		pooled, ok := r.buffers.Get().(*[]byte)
		if !ok {
			// Go aligns an allocation of whole 4 KiB blocks to 4 KiB, as O_DIRECT needs.
			fresh := make([]byte, directPooledSize)
			pooled = &fresh
		}
		defer r.buffers.Put(pooled)
		buf = (*pooled)[:length]
	} else {
		buf = make([]byte, length)
	}
	n, err := r.File.ReadAt(buf, start)
	atEOF := end > r.size
	if atEOF {
		end = r.size
	}
	// At the end of the file the kernel may refuse the unaligned retry of os.File. That
	// error does not matter once every byte that exists has been read.
	if int64(n) < end-start {
		if err == nil || err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return 0, err
	}
	copied := copy(p, buf[off-start:end-start])
	if atEOF {
		return copied, io.EOF
	}
	return copied, nil
}
