// Command client sends requests with a different client IP in each one. The load generators at hand
// repeat one request, which a lookup cache would always answer from memory.
package main

import (
	"container/list"
	"context"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	fewIPs     = 10_000
	manyIPs    = 1_000_000
	zipfSkew   = 1.05
	cacheSize  = 100_000
	differents = 1 << 24
)

// ip is always the same public address for one n, and another one for each n below differents.
func ip(n uint32) string {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], n*2654435761)
	b[0] = 11 + b[0]%100
	return netip.AddrFrom4(b).String()
}

// next returns the function that picks the client of each request. new shares its counter.
func next(workload string, seed int64, counter *atomic.Uint32) func() uint32 {
	r := rand.New(rand.NewSource(seed))
	switch workload {
	case "few":
		return func() uint32 { return uint32(r.Intn(fewIPs)) }
	case "many":
		zipf := rand.NewZipf(r, zipfSkew, 1, manyIPs-1)
		return func() uint32 { return uint32(zipf.Uint64()) }
	case "new":
		return func() uint32 { return counter.Add(1) % differents }
	}
	fmt.Fprintln(os.Stderr, "unknown workload", workload)
	os.Exit(2)
	return nil
}

// hitRate is the part of the requests that an LRU of cacheSize answers, once it is warm.
func hitRate(workload string) float64 {
	var counter atomic.Uint32
	pick := next(workload, 1, &counter)
	order, entries := list.New(), map[uint32]*list.Element{}
	hits, measured := 0, 0
	for i := 0; i < 2_000_000; i++ {
		n := pick()
		element, found := entries[n]
		if found {
			order.MoveToFront(element)
		} else {
			if order.Len() == cacheSize {
				delete(entries, order.Remove(order.Back()).(uint32))
			}
			entries[n] = order.PushFront(n)
		}
		if i >= 1_000_000 {
			measured++
			if found {
				hits++
			}
		}
	}
	return float64(hits) / float64(measured)
}

func main() {
	url := flag.String("url", "", "")
	workload := flag.String("workload", "few", "few, many or new")
	connections := flag.Int("c", 50, "")
	duration := flag.Duration("z", 0, "send during this time")
	requests := flag.Int64("n", 0, "send this many instead")
	simulate := flag.Bool("hit-rate", false, "print the hit rate of the workload and send nothing")
	flag.Parse()
	if *simulate {
		fmt.Println(hitRate(*workload))
		return
	}

	ctx := context.Background()
	if *duration > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, *duration)
		defer cancel()
	}
	client := &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: *connections, DisableCompression: true}}
	var done, failed, sent atomic.Int64
	var counter atomic.Uint32
	counter.Store(rand.Uint32())
	start := time.Now()
	var wg sync.WaitGroup
	for range *connections {
		pick := next(*workload, rand.Int63(), &counter)
		wg.Go(func() {
			for ctx.Err() == nil && (*requests == 0 || sent.Add(1) <= *requests) {
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, *url, nil)
				if err != nil {
					failed.Add(1)
					return
				}
				req.Header.Set("X-Client-Ip", ip(pick()))
				res, err := client.Do(req)
				if err == nil {
					_, err = io.Copy(io.Discard, res.Body)
					res.Body.Close()
				}
				switch {
				case ctx.Err() != nil:
				case err != nil || res.StatusCode != http.StatusOK:
					failed.Add(1)
				default:
					done.Add(1)
				}
			}
		})
	}
	wg.Wait()
	_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
		"requests": done.Load(), "failed": failed.Load(), "seconds": time.Since(start).Seconds(),
	})
}
