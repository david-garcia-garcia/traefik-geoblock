// Package lru is a Yaegi-safe in-process LRU cache: a fixed number of entries, an optional ttl per entry, one mutex.
package lru

import (
	"errors"
	"sync"
	"time"
)

// errMaxEntries is New with a cap that cannot hold an entry.
var errMaxEntries = errors.New("lru: maxEntries must be positive")

// entry is one stored value and its place in the recency list.
type entry struct {
	// key is the entries map key, so an entry taken from the list can be deleted from the map.
	key   string
	value any
	// expireAt is when the entry stops being returned; the zero time means never.
	expireAt time.Time

	prev *entry
	next *entry
}

// Cache holds at most maxEntries values and evicts the least recently used one to store a new key. Safe for concurrent use.
// It starts no goroutine and needs no Close: an expired entry is dropped when it is read or when it reaches the cold end.
type Cache struct {
	maxEntries int
	now        func() time.Time

	mu      sync.Mutex
	entries map[string]*entry
	// oldest and newest are the ends of the recency list. Concrete pointers, not container/list: its any-typed Value is a
	// Yaegi risk.
	oldest *entry
	newest *entry
}

// New builds a cache of at most maxEntries entries. The cap counts entries, not bytes. Zero or less fails.
func New(maxEntries int) (*Cache, error) {
	if maxEntries <= 0 {
		return nil, errMaxEntries
	}
	return &Cache{
		maxEntries: maxEntries,
		now:        time.Now,
		entries:    map[string]*entry{},
	}, nil
}

// SetNowForTest replaces the clock. Production callers must not use this.
func (c *Cache) SetNowForTest(now func() time.Time) {
	if now == nil {
		c.now = time.Now
		return
	}
	c.now = now
}

// Get returns the value stored for key and makes it the most recently used. found is false when key is missing or expired.
func (c *Cache) Get(key string) (value any, found bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stored := c.entries[key]
	if stored == nil {
		return nil, false
	}
	if !stored.expireAt.IsZero() && !c.now().Before(stored.expireAt) {
		c.removeLocked(stored)
		return nil, false
	}
	c.moveToNewestLocked(stored)
	return stored.value, true
}

// Set stores value for key, replacing the previous value and ttl, and makes it the most recently used. A new key in a full
// cache evicts the least recently used entry. ttl 0 means the entry does not expire. A negative ttl is already expired: the
// key is removed and nothing is stored.
func (c *Cache) Set(key string, value any, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	stored := c.entries[key]
	if ttl < 0 {
		if stored != nil {
			c.removeLocked(stored)
		}
		return
	}
	var expireAt time.Time
	if ttl > 0 {
		expireAt = c.now().Add(ttl)
	}
	if stored != nil {
		stored.value = value
		stored.expireAt = expireAt
		c.moveToNewestLocked(stored)
		return
	}
	if len(c.entries) >= c.maxEntries {
		c.removeLocked(c.oldest)
	}
	stored = &entry{key: key, value: value, expireAt: expireAt}
	c.entries[key] = stored
	c.pushNewestLocked(stored)
}

// Delete removes key. A missing key is a no-op.
func (c *Cache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stored := c.entries[key]; stored != nil {
		c.removeLocked(stored)
	}
}

// Purge removes every entry.
func (c *Cache) Purge() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = map[string]*entry{}
	c.oldest = nil
	c.newest = nil
}

// Len is how many entries are stored, including expired ones not dropped yet.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

// removeLocked deletes a stored entry from the map and the recency list. Caller holds c.mu.
func (c *Cache) removeLocked(stored *entry) {
	if stored.prev != nil {
		stored.prev.next = stored.next
	} else {
		c.oldest = stored.next
	}
	if stored.next != nil {
		stored.next.prev = stored.prev
	} else {
		c.newest = stored.prev
	}
	stored.prev = nil
	stored.next = nil
	delete(c.entries, stored.key)
}

// moveToNewestLocked makes a stored entry the most recently used. The newest itself stays put, so a hot key costs no relink.
// Caller holds c.mu.
func (c *Cache) moveToNewestLocked(stored *entry) {
	if stored == c.newest {
		return
	}
	// Unlink. stored is not the newest, so stored.next is set.
	if stored.prev != nil {
		stored.prev.next = stored.next
	} else {
		c.oldest = stored.next
	}
	stored.next.prev = stored.prev
	c.pushNewestLocked(stored)
}

// pushNewestLocked appends an unlinked entry at the most recently used end. Caller holds c.mu.
func (c *Cache) pushNewestLocked(stored *entry) {
	stored.prev = c.newest
	stored.next = nil
	if c.newest != nil {
		c.newest.next = stored
	} else {
		c.oldest = stored
	}
	c.newest = stored
}
