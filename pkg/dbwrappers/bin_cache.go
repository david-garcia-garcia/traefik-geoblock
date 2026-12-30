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

// CachedBIN is a shared BIN behind an LRU of mapped Records by IP. Middlewares with the same BIN,
// fields and size share one. It holds its BIN open; the BIN does not know about it.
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

// OpenCachedBIN returns the shared CachedBIN for cfg, fields and maxEntries and binds ctx on the
// process table. logger is the reclaim table logger, like OpenBIN.
func OpenCachedBIN(ctx context.Context, cfg BINConfig, fields FieldMap, maxEntries int, logger *slog.Logger) (*CachedBIN, error) {
	return reclaim.OpenTyped[*CachedBIN](ctx, currentTable(), cachedBINKey(cfg, fields, maxEntries), logger, func() (any, reclaim.Hooks, error) {
		entries, err := lru.New(maxEntries)
		if err != nil {
			return nil, reclaim.Hooks{}, err
		}
		// The BIN is bound to this CachedBIN, not to the middleware that creates it: others may
		// still use it when that one is gone.
		binCtx, releaseBIN := context.WithCancel(context.Background())
		bin, err := OpenBIN(binCtx, cfg, logger)
		if err != nil {
			releaseBIN()
			return nil, reclaim.Hooks{}, err
		}
		return &CachedBIN{bin: bin, fields: fields, entries: entries}, reclaim.Hooks{Close: releaseBIN}, nil
	})
}

// cachedBINKey is the process table key: the BIN's, then what decides the content of the LRU.
func cachedBINKey(cfg BINConfig, fields FieldMap, maxEntries int) string {
	return "cached-" + binKey(cfg) + ":" + rowDigest(map[string]Field(fields), maxEntries)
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
