package dbwrappers

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
)

var countryAndCity = FieldMap{"country": {Key: dbprovider.MetaCountry}, "city": {Key: dbprovider.MetaCity}}

// scriptedService counts calls and answers with whatever reply says.
type scriptedService struct {
	calls int32
	mu    sync.Mutex
	code  int
	body  string
}

func (s *scriptedService) reply(code int, body string) {
	s.mu.Lock()
	s.code, s.body = code, body
	s.mu.Unlock()
}

func (s *scriptedService) wantCalls(t *testing.T, want int32) {
	t.Helper()
	if got := atomic.LoadInt32(&s.calls); got != want {
		t.Errorf("service calls: got %d want %d", got, want)
	}
}

// startService returns a service that knows ES / Madrid, and a cached config for it.
func startService(t *testing.T) (*scriptedService, HTTPConfig) {
	t.Helper()
	service := &scriptedService{}
	service.reply(http.StatusOK, `{"country":"ES","city":"Madrid"}`)
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		atomic.AddInt32(&service.calls, 1)
		service.mu.Lock()
		defer service.mu.Unlock()
		rw.WriteHeader(service.code)
		_, _ = rw.Write([]byte(service.body))
	}))
	t.Cleanup(srv.Close)
	return service, HTTPConfig{
		Key: "remote", URL: srv.URL + "/{ip}?token=secret", Timeout: 2 * time.Second,
		CacheTTL: time.Hour, CacheMaxEntries: 100,
	}
}

func openCached(t *testing.T, cfg HTTPConfig, logger *slog.Logger) *CachedHTTP {
	t.Helper()
	source, err := newCachedHTTP(cfg, countryAndCity, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(source.Close)
	return source
}

// lookupAndStore returns once the answer is stored too: a shared call hands it out first.
func lookupAndStore(t *testing.T, source *CachedHTTP, ip string) (dbprovider.Record, error) {
	t.Helper()
	rec, err := source.LookupRecord(context.Background(), ip)
	waitForNoFlights(t, source)
	return rec, err
}

func wantCountry(t *testing.T, source *CachedHTTP, ip, want string) {
	t.Helper()
	rec, err := lookupAndStore(t, source, ip)
	if err != nil || rec.Country != want {
		t.Errorf("%s: got %+v, %v; want country %q", ip, rec, err, want)
	}
}

func TestCachedHTTP_AnswersFromMemoryUntilTheTTL(t *testing.T) {
	service, cfg := startService(t)
	source := openCached(t, cfg, nil)
	now := time.Now()
	source.answers.(*memoryStore).entries.SetNowForTest(func() time.Time { return now })
	for range [3]int{} {
		rec, err := lookupAndStore(t, source, "8.8.8.8")
		if err != nil || rec != (dbprovider.Record{Country: "ES", City: "Madrid"}) {
			t.Fatalf("got %+v, %v", rec, err)
		}
	}
	// The same address written another way.
	wantCountry(t, source, "::ffff:8.8.8.8", "ES")
	service.wantCalls(t, 1)
	wantCountry(t, source, "1.1.1.1", "ES")
	service.wantCalls(t, 2)
	now = now.Add(time.Hour + time.Second)
	wantCountry(t, source, "8.8.8.8", "ES")
	service.wantCalls(t, 3)
}

func TestCachedHTTP_EvictsOverTheEntryCap(t *testing.T) {
	service, cfg := startService(t)
	cfg.CacheMaxEntries = 1
	source := openCached(t, cfg, nil)
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "8.8.8.8"} {
		wantCountry(t, source, ip, "ES")
	}
	service.wantCalls(t, 3)
}

func TestCachedHTTP_TTLZeroTurnsTheCacheOff(t *testing.T) {
	service, cfg := startService(t)
	cfg.CacheTTL = 0
	source := openCached(t, cfg, nil)
	wantCountry(t, source, "8.8.8.8", "ES")
	wantCountry(t, source, "8.8.8.8", "ES")
	service.wantCalls(t, 2)
}

// A failure and an answer without a country are kept, but only for a short time.
func TestCachedHTTP_ShortLivedAnswers(t *testing.T) {
	for name, reply := range map[string]struct {
		code    int
		body    string
		wantErr bool
	}{
		"service error":            {http.StatusInternalServerError, "", true},
		"quota message, no data":   {http.StatusOK, `{"message":"limit reached"}`, false},
		"city without a country":   {http.StatusOK, `{"city":"Madrid"}`, false},
		"country is not a country": {http.StatusOK, `{"country":"Spain"}`, true},
	} {
		t.Run(name, func(t *testing.T) {
			service, cfg := startService(t)
			service.reply(reply.code, reply.body)
			source := openCached(t, cfg, nil)
			now := time.Now()
			source.retry.SetNowForTest(func() time.Time { return now })
			for range [2]int{} {
				rec, err := lookupAndStore(t, source, "8.8.8.8")
				if (err != nil) != reply.wantErr || rec.Country != "" {
					t.Errorf("got %+v, %v", rec, err)
				}
			}
			service.wantCalls(t, 1)
			service.reply(http.StatusOK, `{"country":"ES"}`)
			now = now.Add(httpRetryTTL + time.Second)
			wantCountry(t, source, "8.8.8.8", "ES")
			service.wantCalls(t, 2)
		})
	}
}

// A client that leaves must not make the next client see a failure. A shared call has its own test.
func TestCachedHTTP_CanceledLookupIsNotKept(t *testing.T) {
	service, cfg := startService(t)
	source := openCached(t, cfg, nil)
	source.coalesce = false
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := source.LookupRecord(ctx, "8.8.8.8"); err == nil {
		t.Fatal("want an error")
	}
	wantCountry(t, source, "8.8.8.8", "ES")
	service.wantCalls(t, 1)
}

func TestCachedHTTP_PrivateAddressSkipsEverything(t *testing.T) {
	service, cfg := startService(t)
	redis := startFakeRedis(t)
	cfg.Redis.Address = redis.addr
	source := openCached(t, cfg, nil)
	wantCountry(t, source, "10.0.0.1", "")
	service.wantCalls(t, 0)
	if got := redis.commandCount(); got != 0 {
		t.Errorf("redis commands: got %d want 0", got)
	}
}

// Two middlewares with one row share the cache, also after the first one is rebuilt.
func TestOpenHTTP_SharesTheCache(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	service, cfg := startService(t)
	open := func(ctx context.Context, owner string, fields FieldMap) *CachedHTTP {
		row := cfg
		row.OwnerPlugin = owner
		source, err := OpenHTTP(ctx, row, fields, slog.Default())
		if err != nil {
			t.Fatal(err)
		}
		return source
	}
	first, cancelFirst := context.WithCancel(context.Background())
	wantCountry(t, open(first, "one", countryAndCity), "8.8.8.8", "ES")
	cancelFirst()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	wantCountry(t, open(ctx, "two", countryAndCity), "8.8.8.8", "ES")
	service.wantCalls(t, 1)
	// Other fields are another answer.
	wantCountry(t, open(ctx, "two", FieldMap{"country": {Key: dbprovider.MetaCountry}}), "8.8.8.8", "ES")
	service.wantCalls(t, 2)
}

func TestCachedHTTP_RedisIsSharedBetweenInstances(t *testing.T) {
	service, cfg := startService(t)
	redis := startFakeRedis(t)
	cfg.Redis = HTTPRedisConfig{Address: redis.addr, Password: "redis-pass", Database: 3}
	wantCountry(t, openCached(t, cfg, nil), "8.8.8.8", "ES")
	second := openCached(t, cfg, nil)
	rec, err := lookupAndStore(t, second, "8.8.8.8")
	if err != nil || rec != (dbprovider.Record{Country: "ES", City: "Madrid"}) {
		t.Errorf("got %+v, %v", rec, err)
	}
	service.wantCalls(t, 1)

	key, value, seconds := redis.only(t)
	if !strings.HasPrefix(key, httpRedisPrefix) || !strings.HasSuffix(key, ":8.8.8.8") || strings.Contains(key, "secret") {
		t.Errorf("key: %s", key)
	}
	if value != `{"r":{"country":"ES","city":"Madrid"}}` || seconds != "3600" {
		t.Errorf("value %s for %s s", value, seconds)
	}
	if !redis.saw("AUTH redis-pass") || !redis.saw("SELECT 3") {
		t.Error("AUTH or SELECT was not sent")
	}
}

// Failures stay in this process: another instance may reach the service.
func TestCachedHTTP_FailureIsNotWrittenToRedis(t *testing.T) {
	service, cfg := startService(t)
	service.reply(http.StatusInternalServerError, "")
	redis := startFakeRedis(t)
	cfg.Redis.Address = redis.addr
	source := openCached(t, cfg, nil)
	if _, err := lookupAndStore(t, source, "8.8.8.8"); err == nil {
		t.Error("want an error")
	}
	if redis.saw("SET") {
		t.Error("the failure was written to redis")
	}
}

func TestCachedHTTP_BadRedisValueIsAMiss(t *testing.T) {
	for name, stored := range map[string]string{
		"not json":           "garbage",
		"not a country":      `{"r":{"country":"Spain"}}`,
		"header line breaks": `{"r":{"country":"E\r\n"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			service, cfg := startService(t)
			redis := startFakeRedis(t)
			redis.answerEveryGet(stored)
			cfg.Redis.Address = redis.addr
			wantCountry(t, openCached(t, cfg, nil), "8.8.8.8", "ES")
			service.wantCalls(t, 1)
		})
	}
	answer, ok := decodeAnswer([]byte(`{"r":{"country":"ES","city":"a\r\nX-Evil: 1"}}`))
	if !ok || answer.Record != (dbprovider.Record{Country: "ES"}) {
		t.Errorf("got %+v, %v", answer, ok)
	}
}

// Without Redis the service answers and memory still caches. The outage is one warning.
func TestCachedHTTP_RedisDown(t *testing.T) {
	service, cfg := startService(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Redis = HTTPRedisConfig{Address: listener.Addr().String(), Password: "redis-pass"}
	_ = listener.Close()
	var logs bytes.Buffer
	source := openCached(t, cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	for _, ip := range []string{"8.8.8.8", "8.8.8.8", "1.1.1.1", "9.9.9.9"} {
		wantCountry(t, source, ip, "ES")
	}
	service.wantCalls(t, 3)
	if got := strings.Count(logs.String(), "redis cache is failing"); got != 1 {
		t.Errorf("warnings: got %d want 1\n%s", got, logs.String())
	}
	if strings.Contains(logs.String(), "redis-pass") || strings.Contains(logs.String(), "secret") {
		t.Error("a secret was logged")
	}
}

func TestValidateHTTP_Cache(t *testing.T) {
	redis := HTTPRedisConfig{Address: "redis:6379"}
	for _, tt := range []struct {
		name    string
		cfg     HTTPConfig
		wantErr string
	}{
		{"off", HTTPConfig{}, ""},
		{"memory", HTTPConfig{CacheTTL: time.Hour}, ""},
		{"redis", HTTPConfig{CacheTTL: time.Hour, Redis: redis}, ""},
		{"negative ttl", HTTPConfig{CacheTTL: -time.Hour}, "http.cacheTTL"},
		{"ttl under a second", HTTPConfig{CacheTTL: time.Millisecond}, "http.cacheTTL"},
		{"negative entries", HTTPConfig{CacheTTL: time.Hour, CacheMaxEntries: -1}, "http.cacheMaxEntries"},
		{"redis without a cache", HTTPConfig{Redis: redis}, "http.redis"},
		{"redis without a port", HTTPConfig{CacheTTL: time.Hour, Redis: HTTPRedisConfig{Address: "redis"}}, "http.redis.address"},
		{"redis password without an address", HTTPConfig{CacheTTL: time.Hour, Redis: HTTPRedisConfig{Password: "secret"}}, "http.redis.address"},
		{"negative database", HTTPConfig{CacheTTL: time.Hour, Redis: HTTPRedisConfig{Address: "redis:6379", Database: -1}}, "http.redis.database"},
	} {
		tt.cfg.URL = "https://geo.example/{ip}"
		err := ValidateHTTP(tt.cfg, countryAndCity)
		if (tt.wantErr == "") != (err == nil) || (err != nil && (!strings.Contains(err.Error(), tt.wantErr) || strings.Contains(err.Error(), "secret"))) {
			t.Errorf("%s: got %v", tt.name, err)
		}
	}
}

// fakeRedis speaks enough RESP for GET, SET, AUTH and SELECT.
type fakeRedis struct {
	addr     string
	mu       sync.Mutex
	values   map[string]string
	expiry   map[string]string
	commands []string
	fixed    *string
	setError string
}

func startFakeRedis(t *testing.T) *fakeRedis {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	f := &fakeRedis{addr: listener.Addr().String(), values: map[string]string{}, expiry: map[string]string{}}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *fakeRedis) serve(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	number := func() (int, error) {
		line, err := reader.ReadString('\n')
		if err != nil {
			return 0, err
		}
		return strconv.Atoi(strings.TrimSpace(line)[1:])
	}
	for {
		count, err := number()
		if err != nil {
			return
		}
		args := make([]string, count)
		for i := range args {
			size, err := number()
			if err != nil {
				return
			}
			data := make([]byte, size+2)
			if _, err := io.ReadFull(reader, data); err != nil {
				return
			}
			args[i] = string(data[:size])
		}
		if _, err := conn.Write([]byte(f.handle(args))); err != nil {
			return
		}
	}
}

func (f *fakeRedis) handle(args []string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, strings.Join(args, " "))
	switch strings.ToUpper(args[0]) {
	case "GET":
		value, ok := f.values[args[1]]
		if f.fixed != nil {
			value, ok = *f.fixed, true
		}
		if !ok {
			return "$-1\r\n"
		}
		return fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
	case "SET":
		if f.setError != "" {
			return "-" + f.setError + "\r\n"
		}
		f.values[args[1]] = args[2]
		f.expiry[args[1]] = args[len(args)-1]
	}
	return "+OK\r\n"
}

func (f *fakeRedis) answerEveryGet(value string) {
	f.mu.Lock()
	f.fixed = &value
	f.mu.Unlock()
}

func (f *fakeRedis) commandCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.commands)
}

func (f *fakeRedis) saw(prefix string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, command := range f.commands {
		if strings.HasPrefix(command, prefix) {
			return true
		}
	}
	return false
}

// only returns the single stored key, its value, and its expiry in seconds.
func (f *fakeRedis) only(t *testing.T) (key, value, seconds string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.values) != 1 {
		t.Fatalf("stored keys: got %d want 1", len(f.values))
	}
	for stored := range f.values {
		key = stored
	}
	return key, f.values[key], f.expiry[key]
}

// Every setting that changes an answer, or how long it lives, needs its own key. Run this under
// Yaegi too: it encodes some types differently.
func TestCachedHTTP_KeysSeparateRows(t *testing.T) {
	base := HTTPConfig{
		Key: "remote", URL: "https://geo.example/{ip}", Headers: map[string]string{"X-Key": "a"}, Timeout: time.Second,
		CacheTTL: time.Hour, CacheMaxEntries: 10, Redis: HTTPRedisConfig{Address: "127.0.0.1:1"},
	}
	redisKey := func(cfg HTTPConfig, fields FieldMap) string {
		source, err := newCachedHTTP(cfg, fields, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer source.Close()
		return source.keyPrefix
	}
	otherURL, otherHeader, otherTTL, otherOwner, otherName := base, base, base, base, base
	otherURL.URL = "https://other.example/{ip}"
	otherHeader.Headers = map[string]string{"X-Key": "b"}
	otherTTL.CacheTTL = time.Minute
	otherOwner.OwnerPlugin = "two"
	otherName.Key = "renamed"
	otherFields := FieldMap{"registered": {Key: dbprovider.MetaCountry}, "city": {Key: dbprovider.MetaCity}}
	for _, tt := range []struct {
		name                  string
		cfg                   HTTPConfig
		fields                FieldMap
		sameSource, sameRedis bool
	}{
		{"same row", base, countryAndCity, true, true},
		{"url", otherURL, countryAndCity, false, false},
		{"headers", otherHeader, countryAndCity, false, false},
		{"fields", base, otherFields, false, false},
		{"ttl", otherTTL, countryAndCity, false, false},
		{"owner", otherOwner, countryAndCity, true, true},
		{"row name", otherName, countryAndCity, false, true},
	} {
		if got := httpKey(tt.cfg, tt.fields) == httpKey(base, countryAndCity); got != tt.sameSource {
			t.Errorf("%s: same source %v want %v", tt.name, got, tt.sameSource)
		}
		if got := redisKey(tt.cfg, tt.fields) == redisKey(base, countryAndCity); got != tt.sameRedis {
			t.Errorf("%s: same redis key %v want %v", tt.name, got, tt.sameRedis)
		}
	}
}

func TestRedisClientConfig(t *testing.T) {
	plain := redisClientConfig(HTTPRedisConfig{Address: "redis:6379"})
	if plain.TLS != nil || plain.Database != "" || plain.CommandTimeout != httpRedisTimeout || plain.DialTimeout != httpRedisTimeout {
		t.Errorf("got %+v", plain)
	}
	full := redisClientConfig(HTTPRedisConfig{Address: "redis:6379", Username: "u", Password: "p", Database: 3, TLS: true})
	if full.TLS == nil || full.TLS.InsecureSkipVerify || full.User != "u" || full.Pass != "p" || full.Database != "3" {
		t.Error("tls, username, password or database is not applied")
	}
}

// Two first lookups overlap and the failed one ends last.
func TestCachedHTTP_AnswerWinsOverALaterFailure(t *testing.T) {
	service, cfg := startService(t)
	source := openCached(t, cfg, nil)
	wantCountry(t, source, "8.8.8.8", "ES")
	source.keep(context.Background(), "8.8.8.8", dbprovider.Record{}, fmt.Errorf("late failure"))
	wantCountry(t, source, "8.8.8.8", "ES")
	service.wantCalls(t, 1)
}

// Redis answers, but refuses the write: that is worth a warning too, not one per request.
func TestCachedHTTP_RedisErrorReplyIsWarnedOnce(t *testing.T) {
	_, cfg := startService(t)
	redis := startFakeRedis(t)
	redis.setError = "OOM command not allowed"
	cfg.Redis.Address = redis.addr
	var logs bytes.Buffer
	source := openCached(t, cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	for _, ip := range []string{"8.8.8.8", "1.1.1.1", "9.9.9.9"} {
		wantCountry(t, source, ip, "ES")
	}
	if got := strings.Count(logs.String(), "redis cache is failing"); got != 1 {
		t.Errorf("warnings: got %d want 1\n%s", got, logs.String())
	}
}
