// Package layeredcache is a Yaegi-safe two-layer cache: an in-process LRU in front of Redis. It keeps working from the LRU
// while Redis is down.
package layeredcache

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/lru"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

var (
	errRedis    = errors.New("layeredcache: Redis is required")
	errLocalTTL = errors.New("layeredcache: LocalTTL must be positive and not above RedisTTL")
	errRedisTTL = errors.New("layeredcache: RedisTTL must be positive")
)

// Config is the freeze-at-New settings of a Cache. Every field but Backoff is required.
type Config struct {
	// Redis is the second layer, from simpleredis.New. The caller owns it: Cache does not close it.
	Redis *simpleredis.SimpleRedis
	// LocalMaxEntries caps the in-process LRU. It counts entries, not bytes.
	LocalMaxEntries int
	// LocalTTL is how long this process serves an entry without asking Redis again. It bounds how long a Set or Delete made
	// by another Traefik instance, or an expiry in Redis, goes unnoticed here. It must not be above RedisTTL.
	LocalTTL time.Duration
	// RedisTTL is the expiry of every key in Redis, counted from its Set. Redis receives whole seconds, rounded up.
	RedisTTL time.Duration
	// Backoff decides when to stop calling a failing Redis and when to probe it again. The zero value is the backendbackoff
	// defaults: a dead Redis is left alone after 5 failures, for 1s at first and up to 10s.
	Backoff backendbackoff.Config
}

// Cache reads the in-process LRU first and Redis second. Safe for concurrent use. It starts no goroutine and needs no Close.
type Cache struct {
	redis        *simpleredis.SimpleRedis
	local        *lru.Cache
	localTTL     time.Duration
	redisSeconds int64
	backoff      *redisBackoff

	// writesMu makes "bump writes and change local" and "check writes and fill local" atomic with respect to each other.
	writesMu sync.Mutex
	// writes counts Set and Delete calls that reached the local layer. A Get that saw it change while it was reading Redis
	// does not fill the local layer, because what it read may predate that write.
	writes uint64
}

// New builds a cache on a SimpleRedis the caller already constructed. It does not contact Redis.
func New(cfg Config) (*Cache, error) {
	if cfg.Redis == nil {
		return nil, errRedis
	}
	if cfg.RedisTTL <= 0 {
		return nil, errRedisTTL
	}
	if cfg.LocalTTL <= 0 || cfg.LocalTTL > cfg.RedisTTL {
		return nil, errLocalTTL
	}
	local, err := lru.New(cfg.LocalMaxEntries)
	if err != nil {
		return nil, err
	}
	backoff, err := newRedisBackoff(cfg.Backoff)
	if err != nil {
		return nil, err
	}
	// Whole seconds, rounded up: Redis rejects EX 0.
	redisSeconds := int64(cfg.RedisTTL / time.Second)
	if cfg.RedisTTL%time.Second != 0 {
		redisSeconds++
	}
	return &Cache{
		redis:        cfg.Redis,
		local:        local,
		localTTL:     cfg.LocalTTL,
		redisSeconds: redisSeconds,
		backoff:      backoff,
	}, nil
}

// SetNowForTest replaces the clock of the local layer and of the backoff. Production callers must not use this.
func (c *Cache) SetNowForTest(now func() time.Time) {
	c.local.SetNowForTest(now)
	c.backoff.setNowForTest(now)
}

// Outage reports the Redis failure this cache last saw: when it started and its latest error. Both are zero when the last
// call that reached Redis was answered. Local hits do not reach Redis, so they do not update it.
func (c *Cache) Outage() (since time.Time, lastErr error) {
	return c.backoff.outage()
}

// Get returns the value for key from the local layer or, when it is not there, from Redis, and then keeps it locally for
// LocalTTL. A key in neither layer is found=false with a nil error. When Redis fails, found is false and err says why: the
// answer is unknown, and a caller that only wants a cache can treat it as a miss. After repeated failures err matches
// ErrBackoff and returns at once, without calling Redis. Keys in the local layer are served in every case. The caller must
// not modify value: the local layer returns the same slice to every Get.
func (c *Cache) Get(ctx context.Context, key string) (value []byte, found bool, err error) {
	if stored, ok := c.local.Get(key); ok {
		// Only this package stores in local, always []byte.
		data, _ := stored.([]byte)
		return data, true, nil
	}
	c.writesMu.Lock()
	writesBefore := c.writes
	c.writesMu.Unlock()
	permit, err := c.backoff.admit(ctx)
	if err != nil {
		return nil, false, err
	}
	data, err := c.redis.Get(ctx, key)
	c.backoff.settle(permit, err)
	if err != nil {
		if simpleredis.IsMiss(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	c.writesMu.Lock()
	if c.writes == writesBefore {
		c.local.Set(key, data, c.localTTL)
	}
	c.writesMu.Unlock()
	return data, true, nil
}

// Set stores value in Redis for RedisTTL and in the local layer for LocalTTL. When Redis fails, or is
// not called because of ErrBackoff, the value is still kept locally and the error is returned: this process serves it for
// LocalTTL, other instances do not see it, and Redis may still hold the previous value. The caller must not modify value
// afterwards: the local layer keeps the same slice.
func (c *Cache) Set(ctx context.Context, key string, value []byte) error {
	// Redis first, so a concurrent Get that read the previous value from Redis sees the writes bump and does not keep it.
	permit, err := c.backoff.admit(ctx)
	if err == nil {
		err = c.redis.Set(ctx, key, value, c.redisSeconds)
		c.backoff.settle(permit, err)
	}
	c.writesMu.Lock()
	c.writes++
	c.local.Set(key, value, c.localTTL)
	c.writesMu.Unlock()
	return err
}

// Delete removes key from both layers. When Redis fails, or is not called because of ErrBackoff, the local copy is
// still removed and the error is returned; the key may remain in Redis, and a later Get can bring it back. Other instances keep their local copy for up to
// LocalTTL.
func (c *Cache) Delete(ctx context.Context, key string) error {
	// Redis first, for the same reason as Set.
	permit, err := c.backoff.admit(ctx)
	if err == nil {
		err = c.redis.Del(ctx, key)
		c.backoff.settle(permit, err)
	}
	c.writesMu.Lock()
	c.writes++
	c.local.Delete(key)
	c.writesMu.Unlock()
	return err
}
