package dbwrappers

import (
	"context"
	"encoding/binary"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbsource"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/lru"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/reclaim"
)

func openTestBIN(tb testing.TB, path string) *BIN {
	tb.Helper()
	w, err := newBIN(BINConfig{Source: dbsource.Config{Path: path, DatabaseType: dbsource.TypeBIN}}, testLogger())
	if err != nil {
		tb.Fatalf("newBIN: %v", err)
	}
	tb.Cleanup(w.Close)
	return w
}

func testCache(tb testing.TB, w *BIN, preset string, maxEntries int) *CachedBIN {
	tb.Helper()
	entries, err := lru.New(maxEntries)
	if err != nil {
		tb.Fatalf("lru.New: %v", err)
	}
	return &CachedBIN{bin: w, fields: mustFields(tb, preset), entries: entries}
}

func requireCountry(t *testing.T, c *CachedBIN, ip, want string) {
	t.Helper()
	rec, err := c.LookupRecord(ip)
	if err != nil || rec.Country != want {
		t.Fatalf("%s: country=%q err=%v, want %q", ip, rec.Country, err, want)
	}
}

// markCached changes the kept Record of ip, so an answer from the cache can be told from the BIN's.
func markCached(t *testing.T, c *CachedBIN, ip string) {
	t.Helper()
	stored, found := c.entries.Get(ip)
	if !found {
		t.Fatalf("%s is not kept", ip)
	}
	kept, ok := stored.(*cachedRecord)
	if !ok {
		t.Fatalf("kept value is %T", stored)
	}
	kept.rec = dbprovider.Record{Country: "kept"}
}

func TestCachedBIN_AnswersFromMemory(t *testing.T) {
	c := testCache(t, openTestBIN(t, testBIN), PresetIP2LocationLite, 10)
	requireCountry(t, c, "8.8.8.8", "US")
	markCached(t, c, "8.8.8.8")
	requireCountry(t, c, "8.8.8.8", "kept")
	requireCountry(t, c, "2.125.160.216", "GB")
}

func TestCachedBIN_EvictsLeastRecentlyUsed(t *testing.T) {
	c := testCache(t, openTestBIN(t, testBIN), PresetIP2LocationLite, 2)
	for _, ip := range []string{"8.8.8.8", "8.8.4.4", "8.8.8.8", "9.9.9.9"} {
		requireCountry(t, c, ip, "US")
	}
	if c.entries.Len() != 2 {
		t.Fatalf("Len()=%d, want 2", c.entries.Len())
	}
	if _, found := c.entries.Get("8.8.4.4"); found {
		t.Fatal("the least recently used IP is still kept")
	}
}

func TestCachedBIN_ErrorsAreNotKept(t *testing.T) {
	c := testCache(t, openTestBIN(t, testBIN), PresetIP2LocationLite, 10)
	if _, err := c.LookupRecord("not-an-ip"); err == nil {
		t.Fatal("want an error")
	}
	if c.entries.Len() != 0 {
		t.Fatalf("Len()=%d, want 0", c.entries.Len())
	}
}

func TestCachedBIN_HotSwapDropsReplacedFile(t *testing.T) {
	w := openTestBIN(t, testBIN)
	c := testCache(t, w, PresetIP2LocationLite, 10)
	requireCountry(t, c, "8.8.8.8", "US")
	markCached(t, c, "8.8.8.8")
	stale, _ := c.entries.Get("8.8.8.8")

	if err := w.life.hotSwap(testBIN, dbsource.TriggerPromote); err != nil {
		t.Fatalf("hotSwap: %v", err)
	}
	requireCountry(t, c, "8.8.8.8", "US")
	// A lookup that read the replaced file may store its answer after the swap.
	c.entries.Set("8.8.8.8", stale, 0)
	requireCountry(t, c, "8.8.8.8", "US")
}

func TestCachedBIN_ClosedFails(t *testing.T) {
	w := openTestBIN(t, testBIN)
	c := testCache(t, w, PresetIP2LocationLite, 10)
	requireCountry(t, c, "8.8.8.8", "US")
	w.Close()
	if _, err := c.LookupRecord("8.8.8.8"); err == nil {
		t.Fatal("LookupRecord succeeded after Close")
	}
}

func mustOpenCachedBIN(t *testing.T, ctx context.Context, fields FieldMap, maxEntries int) *CachedBIN {
	t.Helper()
	c, err := openCachedBIN(ctx, BINConfig{Source: dbsource.Config{Path: testBIN}, CacheMaxEntries: maxEntries}, fields, testLogger())
	if err != nil {
		t.Fatalf("openCachedBIN: %v", err)
	}
	return c
}

func TestOpenCachedBIN_SharedBySameFieldsAndSize(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	ctx := holdCtx(t)
	lite := mustFields(t, PresetIP2LocationLite)
	c := mustOpenCachedBIN(t, ctx, lite, 10)
	if mustOpenCachedBIN(t, ctx, lite, 10) != c {
		t.Fatal("same fields and size got another cache")
	}
	size := mustOpenCachedBIN(t, ctx, lite, 20)
	if size == c {
		t.Fatal("another size shares the cache")
	}
	fields := mustOpenCachedBIN(t, ctx, FieldMap{"country_long": {Key: dbprovider.MetaCountryName}}, 10)
	direct, err := openBINFile(ctx, BINConfig{Source: dbsource.Config{Path: testBIN}}, testLogger())
	if err != nil {
		t.Fatal(err)
	}
	if c.bin != direct || size.bin != direct || fields.bin != direct {
		t.Fatal("the file is open more than once")
	}
	requireCountry(t, c, "8.8.8.8", "US")
	requireCountry(t, fields, "8.8.8.8", "")
}

// eventually waits for what happens some time after the grace of the table.
func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !done(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timeout: %s", what)
		}
	}
}

// A reload may change the size while other middlewares keep the BIN open.
func TestOpenCachedBIN_UnusedCacheLeavesBeforeItsBIN(t *testing.T) {
	ResetWith(20 * time.Millisecond)
	t.Cleanup(func() { ResetWith(reclaim.DefaultGrace) })
	lite := mustFields(t, PresetIP2LocationLite)
	kept := mustOpenCachedBIN(t, holdCtx(t), lite, 20)
	ctx, cancel := context.WithCancel(context.Background())
	old := mustOpenCachedBIN(t, ctx, lite, 10)
	cancel()
	eventually(t, "the unused cache leaves", func() bool {
		time.Sleep(100 * time.Millisecond)
		// A probe that still finds the old cache lets go of it at once.
		probeCtx, probeDone := context.WithCancel(context.Background())
		defer probeDone()
		return mustOpenCachedBIN(t, probeCtx, lite, 10) != old
	})
	if kept.bin != old.bin || kept.bin.closed.Load() {
		t.Fatal("the BIN did not stay open")
	}
	requireCountry(t, kept, "8.8.8.8", "US")
}

func TestOpenCachedBIN_HoldsItsBIN(t *testing.T) {
	ResetWith(20 * time.Millisecond)
	t.Cleanup(func() { ResetWith(reclaim.DefaultGrace) })
	lite := mustFields(t, PresetIP2LocationLite)
	creator, creatorGone := context.WithCancel(context.Background())
	c := mustOpenCachedBIN(t, creator, lite, 10)
	last, lastGone := context.WithCancel(context.Background())
	defer lastGone()
	if mustOpenCachedBIN(t, last, lite, 10) != c {
		t.Fatal("got another cache")
	}
	creatorGone()
	time.Sleep(200 * time.Millisecond)
	if c.bin.closed.Load() {
		t.Fatal("the BIN closed with the middleware that created the cache")
	}
	lastGone()
	eventually(t, "the BIN closes after its cache", c.bin.closed.Load)
}

// Middlewares with and without cache, of several fields and sizes, come and go over one file. A
// lookup must never fail while its middleware lives, and nothing may stay open after the last one.
func TestOpenBIN_MixedSettingsComeAndGo(t *testing.T) {
	ResetWith(time.Millisecond)
	t.Cleanup(func() { ResetWith(reclaim.DefaultGrace) })
	fieldMaps := []FieldMap{mustFields(t, PresetIP2LocationLite), {"country_short": {Key: dbprovider.MetaCountry}}}
	open := func(ctx context.Context, n int) (dbprovider.Provider, error) {
		cfg := BINConfig{Source: dbsource.Config{Path: testBIN}, CacheMaxEntries: n % 3 * 10}
		return OpenBIN(ctx, cfg, fieldMaps[n%2], testLogger())
	}
	var wg sync.WaitGroup
	for worker := 0; worker < 8; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 60; i++ {
				ctx, cancel := context.WithCancel(context.Background())
				lookup, err := open(ctx, worker+i)
				if err != nil {
					cancel()
					t.Errorf("OpenBIN: %v", err)
					return
				}
				// Longer than the grace at times, so units also end and are created again.
				for n := 0; n < 3; n++ {
					if rec, err := lookup.Lookup(ctx, "8.8.8.8"); err != nil || rec.Country != "US" {
						t.Errorf("settings %d: country=%q err=%v", (worker+i)%6, rec.Country, err)
					}
					time.Sleep(time.Duration(i%3) * time.Millisecond)
				}
				cancel()
			}
		}(worker)
	}
	wg.Wait()

	ctx, cancel := context.WithCancel(context.Background())
	last := mustOpenCachedBIN(t, ctx, fieldMaps[0], 10)
	cancel()
	eventually(t, "the file closes after the last middleware", last.bin.closed.Load)
}

func TestOpenBIN_CacheOfMissingFileFailsAndCanRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "later.BIN")
	// After TempDir: Windows does not remove a file that is still open.
	Reset()
	t.Cleanup(Reset)
	cfg := BINConfig{Source: dbsource.Config{Path: path}, CacheMaxEntries: 10}
	fields := mustFields(t, PresetIP2LocationLite)
	if _, err := OpenBIN(holdCtx(t), cfg, fields, testLogger()); err == nil {
		t.Fatal("want an error")
	}
	content, err := os.ReadFile(testBIN)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	lookup, err := OpenBIN(holdCtx(t), cfg, fields, testLogger())
	if err != nil {
		t.Fatalf("OpenBIN once the file is there: %v", err)
	}
	if rec, err := lookup.Lookup(context.Background(), "8.8.8.8"); err != nil || rec.Country != "US" {
		t.Fatalf("country=%q err=%v", rec.Country, err)
	}
}

func TestCachedBIN_Concurrent(t *testing.T) {
	c := testCache(t, openTestBIN(t, testBIN), PresetIP2LocationLite, 50)
	var wg sync.WaitGroup
	for worker := uint32(0); worker < 8; worker++ {
		wg.Add(1)
		go func(worker uint32) {
			defer wg.Done()
			for i := uint32(0); i < 500; i++ {
				ip := benchIP(worker*31 + i%100)
				want, err := c.bin.LookupRecord(ip, c.fields)
				if err != nil {
					t.Errorf("%s: %v", ip, err)
					return
				}
				if got, err := c.LookupRecord(ip); err != nil || got != want {
					t.Errorf("%s: got %+v err=%v, want %+v", ip, got, err, want)
					return
				}
			}
		}(worker)
	}
	wg.Wait()
}

const benchEntries = 100000

// benchIP spreads n over the public IPv4 space, always the same address for one n.
func benchIP(n uint32) string {
	var b [4]byte
	// An odd multiplier keeps the last three bytes different for 16 million n.
	binary.BigEndian.PutUint32(b[:], n*2654435761)
	b[0] = 11 + b[0]%100
	return netip.AddrFrom4(b).String()
}

// benchBINs are the committed LITE file and the large DB8, when it is on this machine.
func benchBINs(b *testing.B, run func(b *testing.B, w *BIN, preset string)) {
	files := []struct{ name, path, preset string }{
		{"LITE", testBIN, PresetIP2LocationLite},
		{"DB8", filepath.Join("..", "..", "testdata", "IP2LOCATION-DB8.BIN"), "ip2location_db8"},
	}
	for _, file := range files {
		b.Run(file.name, func(b *testing.B) {
			if _, err := os.Stat(file.path); err != nil {
				b.Skip(err)
			}
			run(b, openTestBIN(b, file.path), file.preset)
		})
	}
}

func benchIPs() []string {
	ips := make([]string, 0, benchEntries)
	for n := uint32(0); n < benchEntries; n++ {
		ips = append(ips, benchIP(n))
	}
	return ips
}

func BenchmarkBIN_Lookup(b *testing.B) {
	ips := benchIPs()
	benchBINs(b, func(b *testing.B, w *BIN, preset string) {
		fields := mustFields(b, preset)
		hits := testCache(b, w, preset, benchEntries)
		// A cache this small never holds the next of the IPs: every lookup is a miss that evicts.
		misses := testCache(b, w, preset, 1000)
		for _, ip := range ips {
			if _, err := hits.LookupRecord(ip); err != nil {
				b.Fatal(err)
			}
		}
		lookups := []struct {
			name   string
			lookup func(ip string) (dbprovider.Record, error)
		}{
			{"direct", func(ip string) (dbprovider.Record, error) { return w.LookupRecord(ip, fields) }},
			{"hit", hits.LookupRecord},
			{"miss", misses.LookupRecord},
		}
		for _, l := range lookups {
			b.Run(l.name, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := l.lookup(ips[i%len(ips)]); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run(l.name+"-parallel", func(b *testing.B) {
				b.RunParallel(func(pb *testing.PB) {
					for i := 0; pb.Next(); i++ {
						if _, err := l.lookup(ips[i%len(ips)]); err != nil {
							b.Error(err)
							return
						}
					}
				})
			})
		}
	})
}

// BenchmarkBIN_CacheMemory reports the heap of a full cache.
func BenchmarkBIN_CacheMemory(b *testing.B) {
	ips := benchIPs()
	benchBINs(b, func(b *testing.B, w *BIN, preset string) {
		for i := 0; i < b.N; i++ {
			before := heapInUse()
			c := testCache(b, w, preset, benchEntries)
			for _, ip := range ips {
				if _, err := c.LookupRecord(ip); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(heapInUse()-before)/(1<<20), "MB")
			b.ReportMetric(float64(c.entries.Len()), "entries")
			runtime.KeepAlive(c)
		}
	})
}

func heapInUse() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}
