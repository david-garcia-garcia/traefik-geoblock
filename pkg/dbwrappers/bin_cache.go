package dbwrappers

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	ip2loc "github.com/ip2location/ip2location-go/v9"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/lru"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
)

// CachedBIN is the chain LRU -> BIN of one middleware. The BIN and the LRU are each a shared
// value of the process table; the BIN does not know about the LRU.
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

// OpenCachedBIN opens the shared BIN for cfg and, in front of it, the shared LRU for that BIN,
// fields and maxEntries. Both are bound to ctx. logger is the reclaim table logger, like OpenBIN.
func OpenCachedBIN(ctx context.Context, cfg BINConfig, fields FieldMap, maxEntries int, logger *slog.Logger) (*CachedBIN, error) {
	bin, err := OpenBIN(ctx, cfg, logger)
	if err != nil {
		return nil, err
	}
	// The table shares only the LRU, not a CachedBIN: one that outlived its BIN would keep
	// answering from the closed one.
	entries, err := reclaim.OpenTyped[*lru.Cache](ctx, currentTable(), binCacheKey(cfg, fields, maxEntries), logger, func() (any, reclaim.Hooks, error) {
		created, err := lru.New(maxEntries)
		if err != nil {
			return nil, reclaim.Hooks{}, err
		}
		return created, reclaim.Hooks{}, nil
	})
	if err != nil {
		return nil, err
	}
	return &CachedBIN{bin: bin, fields: fields, entries: entries}, nil
}

// binCacheKey is the process table key: the BIN's, then what decides the content of the LRU.
func binCacheKey(cfg BINConfig, fields FieldMap, maxEntries int) string {
	return "cache:" + binKey(cfg) + ":" + rowDigest(map[string]Field(fields), maxEntries)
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
