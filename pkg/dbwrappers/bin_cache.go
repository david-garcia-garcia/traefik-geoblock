package dbwrappers

import (
	"fmt"
	"strings"

	ip2loc "github.com/ip2location/ip2location-go/v9"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/lru"
)

// CachedBIN is a BIN behind an LRU of mapped Records by IP. Middlewares that open the same BIN
// with the same fields and size share one, so the memory does not grow with each middleware.
type CachedBIN struct {
	bin     *BIN
	fields  FieldMap
	entries *lru.Cache
}

// cachedRecord is one kept lookup and the handle that answered it. A hot-swap changes the
// handle, so what the replaced file said is a miss, even when a slow lookup stores it late.
type cachedRecord struct {
	db  *ip2loc.DB
	rec dbprovider.Record
}

// Cached returns the shared cache of this BIN for fields and maxEntries.
func (w *BIN) Cached(fields FieldMap, maxEntries int) (*CachedBIN, error) {
	key := rowDigest(map[string]Field(fields), maxEntries)
	w.cachesMu.Lock()
	// Yaegi recovers panics without exiting the process; a trailing Unlock would not run.
	defer w.cachesMu.Unlock()
	if cached := w.caches[key]; cached != nil {
		return cached, nil
	}
	entries, err := lru.New(maxEntries)
	if err != nil {
		return nil, err
	}
	cached := &CachedBIN{bin: w, fields: fields, entries: entries}
	if w.caches == nil {
		w.caches = map[string]*CachedBIN{}
	}
	w.caches[key] = cached
	return cached, nil
}

// LookupRecord returns the kept Record for ip, or reads the BIN and keeps it. Errors are not kept.
func (c *CachedBIN) LookupRecord(ip string) (dbprovider.Record, error) {
	if c.bin.closed.Load() {
		return dbprovider.Record{}, fmt.Errorf("BIN is not open")
	}
	// Read once: the Record is kept with the handle that answered it.
	db := c.bin.db
	if stored, found := c.entries.Get(ip); found {
		if kept, ok := stored.(*cachedRecord); ok && kept.db == db {
			return kept.rec, nil
		}
	}
	rec, err := lookupBIN(db, ip, c.fields)
	if err != nil {
		return dbprovider.Record{}, err
	}
	// Copies: ip may be a slice of a long X-Forwarded-For, and each vendor string points into its
	// own 256-byte read buffer. A kept entry would hold them all in memory.
	c.entries.Set(strings.Clone(ip), &cachedRecord{db: db, rec: rec.Clone()}, 0)
	return rec, nil
}
