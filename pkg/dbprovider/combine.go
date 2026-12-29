package dbprovider

import (
	"context"
	"errors"
	"fmt"
	"sort"
)

// Named is one catalog source that can Lookup.
type Named struct {
	Key string
	// Priority orders sources: higher first, equal priorities by Key.
	Priority int
	// FillKeys are the Record keys this source can supply and the middleware uses. The
	// source is asked only while one of them is empty. No FillKeys means always asked.
	FillKeys []string
	Provider Provider
}

// needed reports whether Lookup has to ask this source, given what is already filled.
func (n Named) needed(filled Record) bool {
	if len(n.FillKeys) == 0 {
		return true
	}
	for _, key := range n.FillKeys {
		if filled.Field(key) == "" {
			return true
		}
	}
	return false
}

// Combined merges Lookups from Named sources in priority order, then key order.
type Combined struct {
	sources []Named
}

// NewCombined sorts sources by descending Priority, then Key, and returns a Combined Provider.
func NewCombined(sources []Named) *Combined {
	out := append([]Named(nil), sources...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].Key < out[j].Key
	})
	return &Combined{sources: out}
}

// Lookup fills empty Record fields from each source that is still needed. A source error
// is skipped. If every called source errors, the first error is returned.
func (c *Combined) Lookup(ctx context.Context, ip string) (Record, error) {
	if c == nil || len(c.sources) == 0 {
		return Record{}, fmt.Errorf("no catalog sources")
	}
	var out Record
	var firstErr error
	ok := false
	for _, src := range c.sources {
		if !src.needed(out) {
			continue
		}
		rec, err := src.Provider.Lookup(ctx, ip)
		if err != nil {
			// The client left. Another source's answer without a country must not hide that.
			if errors.Is(ctx.Err(), context.Canceled) {
				return Record{}, err
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		ok = true
		mergeEmpty(&out, rec)
	}
	if !ok {
		if firstErr != nil {
			return Record{}, firstErr
		}
		return Record{}, fmt.Errorf("no catalog sources")
	}
	return out, nil
}

// Close is a no-op. Shared wrappers stay open.
func (c *Combined) Close() error {
	return nil
}

// mergeEmpty copies non-empty src fields into empty dst fields.
func mergeEmpty(dst *Record, src Record) {
	*dst = dst.FillEmpty(src)
}
