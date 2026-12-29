package dbwrappers

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/logging"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/layeredcache"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/lru"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

const (
	// DefaultHTTPCacheTTL is how long an answer is kept when http.cacheTTL is omitted.
	DefaultHTTPCacheTTL = 24 * time.Hour
	// DefaultHTTPCacheMaxEntries is the IPs kept in memory when http.cacheMaxEntries is omitted.
	DefaultHTTPCacheMaxEntries = 10000

	// httpRetryTTL keeps a failure, or an answer without a country, so an outage does not make every
	// request wait for http.timeout. It is short because either can be temporary, such as a used-up quota.
	httpRetryTTL = 10 * time.Second
	// httpRedisLocalTTL caps the memory copy of an answer that Redis also holds.
	httpRedisLocalTTL = 10 * time.Minute
	// httpRedisTimeout bounds one Redis command, dial included. A slow Redis must cost less than the service.
	httpRedisTimeout = 250 * time.Millisecond
	// httpRedisWarnInterval separates two warnings about a failing Redis.
	httpRedisWarnInterval = time.Minute
	// httpRedisPrefix starts every Redis key. Change the version when cachedAnswer changes shape.
	httpRedisPrefix = "geoblock:http:v1:"
)

// HTTPRedisConfig is the optional Redis behind the memory cache. An empty Address means none.
type HTTPRedisConfig struct {
	Address  string
	Username string
	Password string
	Database int
	TLS      bool
}

// answerStore keeps encoded answers by IP. A Get error is a miss with a reason.
type answerStore interface {
	Get(ctx context.Context, key string) (value []byte, found bool, err error)
	Set(ctx context.Context, key string, value []byte) error
}

// cachedAnswer is one stored lookup result.
type cachedAnswer struct {
	Record dbprovider.Record `json:"r"`
	// Failure is the error text of a failed lookup. It is only kept in memory.
	Failure string `json:"f,omitempty"`
}

// result is what the lookup returned.
func (a cachedAnswer) result() (dbprovider.Record, error) {
	if a.Failure != "" {
		return dbprovider.Record{}, errors.New(a.Failure)
	}
	return a.Record, nil
}

// CachedHTTP is an HTTPSource behind a cache. Middlewares with the same row share one.
type CachedHTTP struct {
	source *HTTPSource
	fields FieldMap
	// answers is nil when the cache is off.
	answers answerStore
	// retry holds failures and answers without a country for httpRetryTTL.
	retry *lru.Cache
	// keyPrefix separates rows that share a Redis.
	keyPrefix string
	redis     *simpleredis.SimpleRedis
	// coalesce makes requests that miss the same IP together share one call. Off under Yaegi v0.
	coalesce bool
	flights  httpFlights
	// redisWarned is the unix time of the last Redis warning.
	redisWarned atomic.Int64
	logger      *slog.Logger
}

// OpenHTTP returns the shared source for cfg and fields and binds ctx on the process table, so the
// cache outlives a middleware rebuild. logger is the reclaim table logger, like OpenBIN.
func OpenHTTP(ctx context.Context, cfg HTTPConfig, fields FieldMap, logger *slog.Logger) (*CachedHTTP, error) {
	wrap := logger
	if cfg.OwnerPlugin != "" {
		wrap = logging.NewOwner(cfg.OwnerPlugin, cfg.OwnerLevel, cfg.OwnerFormat)
	}
	return reclaim.OpenTyped[*CachedHTTP](ctx, currentTable(), httpKey(cfg, fields), logger, func() (any, reclaim.Hooks, error) {
		created, err := newCachedHTTP(cfg, fields, wrap)
		if err != nil {
			return nil, reclaim.Hooks{}, err
		}
		return created, reclaim.Hooks{Close: created.Close}, nil
	})
}

// httpKey is the process table key. The owner is left out: it only names who logs.
func httpKey(cfg HTTPConfig, fields FieldMap) string {
	cfg.OwnerPlugin, cfg.OwnerLevel, cfg.OwnerFormat = "", "", ""
	return "http:" + cfg.Key + ":" + rowDigest(cfg, map[string]Field(fields))
}

// rowDigest hashes values that may include tokens, so it has to be one-way. Values must not have
// methods: Yaegi encodes a FieldMap as {}, and rows with other fields would share their answers.
func rowDigest(values ...any) string {
	encoded, err := json.Marshal(values)
	if err != nil {
		encoded = []byte(fmt.Sprintf("%v", values))
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:16])
}

func newCachedHTTP(cfg HTTPConfig, fields FieldMap, logger *slog.Logger) (*CachedHTTP, error) {
	source := NewHTTPSource(cfg, logger)
	c := &CachedHTTP{source: source, fields: fields, logger: source.logger}
	c.flights.running = map[string]*httpFlight{}
	c.coalesce = !runsInYaegiV0()
	if !c.coalesce {
		c.logger.Info("simultaneous lookups of one IP do not share a call: that needs Yaegi v2 or the plugin compiled into Traefik", "key", cfg.Key)
	}
	if cfg.CacheTTL <= 0 {
		return c, nil
	}
	retry, err := lru.New(cfg.CacheMaxEntries)
	if err != nil {
		return nil, err
	}
	c.retry = retry
	if cfg.Redis.Address == "" {
		entries, err := lru.New(cfg.CacheMaxEntries)
		if err != nil {
			return nil, err
		}
		c.answers = &memoryStore{entries: entries, ttl: cfg.CacheTTL}
		return c, nil
	}
	// What decides the answer, plus the ttl, so lowering it does not serve answers kept for longer.
	// Replicas may differ in limits and row name.
	c.keyPrefix = httpRedisPrefix + rowDigest(cfg.URL, cfg.Headers, map[string]Field(fields), cfg.CacheTTL.String()) + ":"
	c.redis, err = simpleredis.New(redisClientConfig(cfg.Redis))
	if err != nil {
		return nil, err
	}
	localTTL := cfg.CacheTTL
	if localTTL > httpRedisLocalTTL {
		localTTL = httpRedisLocalTTL
	}
	// Yaegi panics when a call result is assigned straight to the interface field.
	layered, err := layeredcache.New(layeredcache.Config{
		Redis:           c.redis,
		LocalMaxEntries: cfg.CacheMaxEntries,
		LocalTTL:        localTTL,
		RedisTTL:        cfg.CacheTTL,
	})
	if err != nil {
		return nil, err
	}
	c.answers = layered
	return c, nil
}

// redisClientConfig is the client for a row. It does not dial.
func redisClientConfig(cfg HTTPRedisConfig) simpleredis.Config {
	client := simpleredis.Config{
		Host:           cfg.Address,
		User:           cfg.Username,
		Pass:           cfg.Password,
		DialTimeout:    httpRedisTimeout,
		CommandTimeout: httpRedisTimeout,
		PoolSize:       httpIdleConnsPerHost,
		MaxIdleConns:   httpIdleConnsPerHost,
	}
	if cfg.Database != 0 {
		client.Database = strconv.Itoa(cfg.Database)
	}
	if cfg.TLS {
		client.TLS = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return client
}

// validateHTTPCache checks the cache settings of an http row.
func validateHTTPCache(cfg HTTPConfig) error {
	if cfg.CacheTTL < 0 || (cfg.CacheTTL > 0 && cfg.CacheTTL < time.Second) {
		return fmt.Errorf("http.cacheTTL must be 0 or at least 1s")
	}
	if cfg.CacheMaxEntries < 0 {
		return fmt.Errorf("http.cacheMaxEntries must be a positive number")
	}
	if cfg.Redis == (HTTPRedisConfig{}) {
		return nil
	}
	if cfg.CacheTTL == 0 {
		return fmt.Errorf("http.redis needs a cache; http.cacheTTL is 0")
	}
	if host, port, err := net.SplitHostPort(cfg.Redis.Address); err != nil || host == "" || port == "" {
		return fmt.Errorf("http.redis.address must be host:port")
	}
	if cfg.Redis.Database < 0 {
		return fmt.Errorf("http.redis.database must not be negative")
	}
	return nil
}

// LookupRecord returns the cached answer for ip, or asks the service and keeps what it says.
func (c *CachedHTTP) LookupRecord(ctx context.Context, ip string) (dbprovider.Record, error) {
	ipAddr, err := publicIP(ip)
	if err != nil || ipAddr == nil {
		return dbprovider.Record{}, err
	}
	key := c.keyPrefix + ipAddr.String()
	if answer, found := c.cached(ctx, key); found {
		return answer.result()
	}
	if c.coalesce {
		return c.lookupShared(ctx, key, ip)
	}
	rec, err := c.source.LookupRecord(ctx, ip, c.fields)
	if err != nil && ctx.Err() != nil {
		// The client left, which says nothing about the service.
		return rec, err
	}
	c.keep(ctx, key, rec, err)
	return rec, err
}

// cached returns the kept result for key. A real answer wins over a failure: of two lookups that
// overlap, the one that failed may end last.
func (c *CachedHTTP) cached(ctx context.Context, key string) (cachedAnswer, bool) {
	if c.answers == nil {
		return cachedAnswer{}, false
	}
	data, found, err := c.answers.Get(ctx, key)
	c.reportRedis(ctx, err)
	if found {
		if answer, ok := decodeAnswer(data); ok {
			return answer, true
		}
	}
	stored, ok := c.retry.Get(key)
	if !ok {
		return cachedAnswer{}, false
	}
	data, _ = stored.([]byte)
	return decodeAnswer(data)
}

// keep stores the result of one call to the service.
func (c *CachedHTTP) keep(ctx context.Context, key string, rec dbprovider.Record, lookupErr error) {
	if c.answers == nil {
		return
	}
	answer := cachedAnswer{Record: rec}
	if lookupErr != nil {
		answer.Failure = lookupErr.Error()
	}
	data, err := json.Marshal(answer)
	if err != nil {
		return
	}
	if lookupErr != nil || !c.answered(rec) {
		c.retry.Set(key, data, httpRetryTTL)
		return
	}
	c.reportRedis(ctx, c.answers.Set(ctx, key, data))
}

// answered reports whether rec has the country, or any value when the row does not map the country.
// Some services say "quota used up" with status 200 and no data.
func (c *CachedHTTP) answered(rec dbprovider.Record) bool {
	for _, field := range c.fields {
		if field.Key == dbprovider.MetaCountry {
			return rec.Country != ""
		}
	}
	return rec != (dbprovider.Record{})
}

// reportRedis warns that Redis is failing, at most once per httpRedisWarnInterval: every request may
// see the error. It covers error replies too, such as a wrong database or a full Redis.
func (c *CachedHTTP) reportRedis(ctx context.Context, err error) {
	if err == nil || ctx.Err() != nil {
		return
	}
	now := time.Now().Unix()
	last := c.redisWarned.Load()
	if now-last < int64(httpRedisWarnInterval/time.Second) || !c.redisWarned.CompareAndSwap(last, now) {
		return
	}
	c.logger.Warn("http source redis cache is failing; using memory and the service", "key", c.source.cfg.Key, "error", err)
}

// Close drops the connections to the service and to Redis. A lookup still running can finish.
func (c *CachedHTTP) Close() {
	c.source.client.CloseIdleConnections()
	if c.redis != nil {
		c.redis.Close()
	}
}

// decodeAnswer reads a stored answer. A value from Redis becomes request headers, so it passes the
// same checks as a response; one that does not is a miss.
func decodeAnswer(data []byte) (cachedAnswer, bool) {
	var answer cachedAnswer
	if err := json.Unmarshal(data, &answer); err != nil {
		return cachedAnswer{}, false
	}
	country, err := httpCountry(answer.Record.Country)
	if err != nil {
		return cachedAnswer{}, false
	}
	checked := dbprovider.Record{Country: country}
	for _, key := range dbprovider.MetaKeys() {
		if key != dbprovider.MetaCountry {
			checked.Set(key, httpValue(key, answer.Record.Field(key)))
		}
	}
	answer.Record = checked
	return answer, true
}

// memoryStore is the cache of a row without Redis.
type memoryStore struct {
	entries *lru.Cache
	ttl     time.Duration
}

// Get returns the stored bytes. The caller must not modify them.
func (m *memoryStore) Get(_ context.Context, key string) (value []byte, found bool, err error) {
	stored, ok := m.entries.Get(key)
	if !ok {
		return nil, false, nil
	}
	data, _ := stored.([]byte)
	return data, true, nil
}

// Set keeps value for the row ttl.
func (m *memoryStore) Set(_ context.Context, key string, value []byte) error {
	m.entries.Set(key, value, m.ttl)
	return nil
}
