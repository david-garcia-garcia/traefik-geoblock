package dbprovider

import (
	"fmt"
	"sort"
)

// Named is one catalog source that can Lookup.
type Named struct {
	Key string
	// Priority orders sources: higher first, equal priorities by Key.
	Priority int
	// Remote marks a source that costs a network request per Lookup. It is called only
	// while one of FillKeys is empty, and its error survives when no country was found.
	Remote bool
	// FillKeys are the Record keys a Remote source can supply and the middleware uses.
	FillKeys []string
	Provider Provider
}

// needed reports whether Lookup has to ask this source, given what is already filled.
func (n Named) needed(filled Record) bool {
	if !n.Remote {
		return true
	}
	for _, key := range n.FillKeys {
		if filled.Field(key) == "" {
			return true
		}
	}
	return false
}

// suppliesCountry reports whether a Remote source was asked for the country.
func (n Named) suppliesCountry() bool {
	for _, key := range n.FillKeys {
		if key == MetaCountry {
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

// Lookup fills empty Record fields from each source. A source error is skipped.
// If every called source errors, the first error is returned. A Remote source that
// failed to supply the country is an error too when no other source found one.
func (c *Combined) Lookup(ip string) (Record, error) {
	if c == nil || len(c.sources) == 0 {
		return Record{}, fmt.Errorf("no catalog sources")
	}
	var out Record
	var firstErr, remoteCountryErr error
	ok := false
	for _, src := range c.sources {
		if !src.needed(out) {
			continue
		}
		rec, err := src.Provider.Lookup(ip)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			if remoteCountryErr == nil && src.Remote && src.suppliesCountry() {
				remoteCountryErr = err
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
	if out.Country == "" && remoteCountryErr != nil {
		return Record{}, remoteCountryErr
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
