package dbwrappers

import (
	"context"
	"fmt"
	"sync"

	"github.com/david-garcia-garcia/traefik-geoblock/pkg/dbprovider"
)

// httpFlights holds the running lookup of each cache key, so requests that miss together share one call.
type httpFlights struct {
	mu      sync.Mutex
	running map[string]*httpFlight
}

// httpFlight is one call to the service. rec and err are written before done closes.
type httpFlight struct {
	done chan struct{}
	rec  dbprovider.Record
	err  error
}

// lookupShared waits for the running call for key, or starts it. A client that leaves stops waiting
// but does not end the call: others may wait for it, and http.timeout bounds it.
//
// It needs a select that many goroutines run at once. Yaegi v0 mixes up their channels and
// wakes some with no answer and no error, so only http.coalesceLookups leads here.
func (c *CachedHTTP) lookupShared(ctx context.Context, key, ip string) (dbprovider.Record, error) {
	c.flights.mu.Lock()
	flight, found := c.flights.running[key]
	if !found {
		flight = &httpFlight{done: make(chan struct{})}
		c.flights.running[key] = flight
		go c.fly(key, ip, flight)
	}
	c.flights.mu.Unlock()

	select {
	case <-flight.done:
		return flight.rec, flight.err
	case <-ctx.Done():
		return dbprovider.Record{}, ctx.Err()
	}
}

// fly makes the call, hands the result out, and only then stores it. The flight stays joinable until
// the cache has the answer, so no request finds neither.
func (c *CachedHTTP) fly(key, ip string, flight *httpFlight) {
	ctx := context.Background()
	defer func() {
		c.flights.mu.Lock()
		delete(c.flights.running, key)
		c.flights.mu.Unlock()
	}()
	c.callService(ctx, ip, flight)
	c.keep(ctx, key, flight.rec, flight.err)
}

// callService fills flight and closes done. A panic becomes an error: outside the request goroutine
// nothing else would stop it from ending Traefik.
func (c *CachedHTTP) callService(ctx context.Context, ip string, flight *httpFlight) {
	defer func() {
		if cause := recover(); cause != nil {
			flight.err = fmt.Errorf("http source %s: lookup panicked", c.source.cfg.Key)
			c.logger.Error("http source lookup panicked", "key", c.source.cfg.Key, "cause", cause)
		}
		close(flight.done)
	}()
	flight.rec, flight.err = c.source.LookupRecord(ctx, ip, c.fields)
}
