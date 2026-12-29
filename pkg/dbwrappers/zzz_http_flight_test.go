package dbwrappers

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// gatedService answers each path's IP only when its gate opens. The body names the country by IP,
// so an answer delivered to the wrong waiter shows.
type gatedService struct {
	calls   int32
	gate    chan struct{}
	arrived chan string
	status  int
}

var flightCountries = map[string]string{"8.8.8.8": "US", "1.1.1.1": "AU", "9.9.9.9": "CH", "2.2.2.2": "FR"}

func startGated(t *testing.T) (*gatedService, HTTPConfig) {
	t.Helper()
	service := &gatedService{gate: make(chan struct{}), arrived: make(chan string, 1000), status: http.StatusOK}
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		atomic.AddInt32(&service.calls, 1)
		ip := strings.TrimPrefix(req.URL.Path, "/")
		service.arrived <- ip
		<-service.gate
		rw.WriteHeader(service.status)
		_, _ = rw.Write([]byte(`{"country":"` + flightCountries[ip] + `"}`))
	}))
	t.Cleanup(srv.Close)
	return service, HTTPConfig{
		Key: "remote", URL: srv.URL + "/{ip}", Timeout: 5 * time.Second,
		CacheTTL: time.Hour, CacheMaxEntries: 100,
	}
}

func (s *gatedService) wantCalls(t *testing.T, want int32) {
	t.Helper()
	if got := atomic.LoadInt32(&s.calls); got != want {
		t.Errorf("service calls: got %d want %d", got, want)
	}
}

// burst sends requests lookups per IP at once, opens the gate while they wait, and checks every answer.
func burst(t *testing.T, service *gatedService, source *CachedHTTP, requests int) {
	t.Helper()
	var wg sync.WaitGroup
	for ip, country := range flightCountries {
		for i := 0; i < requests; i++ {
			wg.Add(1)
			go func(ip, country string) {
				defer wg.Done()
				rec, err := source.LookupRecord(context.Background(), ip)
				if err != nil || rec.Country != country {
					t.Errorf("%s: got %+v, %v; want %s", ip, rec, err, country)
				}
			}(ip, country)
		}
	}
	for range flightCountries {
		<-service.arrived
	}
	time.Sleep(200 * time.Millisecond)
	close(service.gate)
	wg.Wait()
}

func TestHTTPFlight_SendsOneCallPerIP(t *testing.T) {
	service, cfg := startGated(t)
	source := openCached(t, cfg, nil)
	burst(t, service, source, 50)
	service.wantCalls(t, 4)
	// Answered from the cache.
	wantCountry(t, source, "8.8.8.8", "US")
	service.wantCalls(t, 4)
}

func TestHTTPFlight_WorksWithoutACache(t *testing.T) {
	service, cfg := startGated(t)
	cfg.CacheTTL = 0
	source := openCached(t, cfg, nil)
	burst(t, service, source, 50)
	service.wantCalls(t, 4)
	wantCountry(t, source, "8.8.8.8", "US")
	service.wantCalls(t, 5)
}

// What Yaegi v0 does.
func TestHTTPFlight_OffSendsOneCallPerRequest(t *testing.T) {
	service, cfg := startGated(t)
	source := openCached(t, cfg, nil)
	source.coalesce = false
	burst(t, service, source, 5)
	service.wantCalls(t, 20)
}

// make test-yaegi runs this one under Yaegi v0 and says so in the environment.
func TestCachedHTTP_SharesCallsExceptInYaegiV0(t *testing.T) {
	inYaegiV0 := os.Getenv("GEOBLOCK_TEST_YAEGI_V0") != ""
	_, cfg := startGated(t)
	var logs bytes.Buffer
	source := openCached(t, cfg, slog.New(slog.NewTextHandler(&logs, nil)))
	if source.coalesce == inYaegiV0 {
		t.Errorf("coalesce: got %v, in Yaegi v0: %v", source.coalesce, inYaegiV0)
	}
	if got := strings.Contains(logs.String(), "level=INFO") && strings.Contains(logs.String(), "Yaegi v2"); got != inYaegiV0 {
		t.Errorf("notice logged: %v, in Yaegi v0: %v; logs %q", got, inYaegiV0, logs.String())
	}
}

// The client that started the call leaves: it returns at once, the others get the answer.
func TestHTTPFlight_SurvivesTheFirstClientLeaving(t *testing.T) {
	service, cfg := startGated(t)
	source := openCached(t, cfg, nil)
	ctx, leave := context.WithCancel(context.Background())
	first := make(chan error, 1)
	go func() {
		_, err := source.LookupRecord(ctx, "8.8.8.8")
		first <- err
	}()
	<-service.arrived
	second := make(chan string, 1)
	go func() {
		rec, err := source.LookupRecord(context.Background(), "8.8.8.8")
		if err != nil {
			t.Errorf("second client: %v", err)
		}
		second <- rec.Country
	}()
	leave()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Errorf("first client: got %v, want canceled", err)
	}
	close(service.gate)
	if got := <-second; got != "US" {
		t.Errorf("second client: got %q want US", got)
	}
	service.wantCalls(t, 1)
}

func TestHTTPFlight_SharesAFailure(t *testing.T) {
	service, cfg := startGated(t)
	service.status = http.StatusInternalServerError
	source := openCached(t, cfg, nil)
	failures := make(chan error, 20)
	for i := 0; i < 20; i++ {
		go func() {
			_, err := source.LookupRecord(context.Background(), "8.8.8.8")
			failures <- err
		}()
	}
	<-service.arrived
	close(service.gate)
	for i := 0; i < 20; i++ {
		if err := <-failures; err == nil {
			t.Error("want the failure of the shared call")
		}
	}
	service.wantCalls(t, 1)
}

type panickingTransport struct{}

func (panickingTransport) RoundTrip(_ *http.Request) (*http.Response, error) { panic("broken") }

// lateReader blocks the third Get after it missed: the first client reads twice, the second once.
type lateReader struct {
	answerStore
	reads   int32
	missed  chan struct{}
	release chan struct{}
}

func (s *lateReader) Get(ctx context.Context, key string) (value []byte, found bool, err error) {
	value, found, err = s.answerStore.Get(ctx, key)
	if atomic.AddInt32(&s.reads, 1) == 3 {
		close(s.missed)
		<-s.release
	}
	return value, found, err
}

// A request reads the cache just before the running call stores its answer, and gets there when it ended.
func TestHTTPFlight_LateRequestDoesNotCallAgain(t *testing.T) {
	service, cfg := startGated(t)
	source := openCached(t, cfg, nil)
	store := &lateReader{answerStore: source.answers, missed: make(chan struct{}), release: make(chan struct{})}
	source.answers = store
	countries := make(chan string, 2)
	lookup := func() {
		rec, _ := source.LookupRecord(context.Background(), "8.8.8.8")
		countries <- rec.Country
	}
	go lookup()
	<-service.arrived
	go lookup()
	<-store.missed
	close(service.gate)
	first := <-countries
	waitForNoFlights(t, source)
	close(store.release)
	if second := <-countries; first != "US" || second != "US" {
		t.Errorf("got %q and %q, want US", first, second)
	}
	service.wantCalls(t, 1)
}

type panickingStore struct{}

func (panickingStore) Get(_ context.Context, _ string) (value []byte, found bool, err error) {
	return nil, false, nil
}

func (panickingStore) Set(_ context.Context, _ string, _ []byte) error { panic("broken") }

// waitForNoFlights fails when a finished call stays registered: later requests would get its old result.
func waitForNoFlights(t *testing.T, source *CachedHTTP) {
	t.Helper()
	for i := 0; i < 200; i++ {
		source.flights.mu.Lock()
		running := len(source.flights.running)
		source.flights.mu.Unlock()
		if running == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the flight was not removed")
}

// The call runs outside the request goroutine, where net/http does not recover.
func TestHTTPFlight_TurnsAPanicIntoAnError(t *testing.T) {
	_, cfg := startGated(t)
	source := openCached(t, cfg, nil)
	source.source.client.Transport = panickingTransport{}
	if _, err := source.LookupRecord(context.Background(), "8.8.8.8"); err == nil {
		t.Error("want an error")
	}
	waitForNoFlights(t, source)
}

func TestHTTPFlight_SurvivesAPanicWhileStoring(t *testing.T) {
	service, cfg := startGated(t)
	close(service.gate)
	source := openCached(t, cfg, nil)
	source.answers = panickingStore{}
	wantCountry(t, source, "8.8.8.8", "US")
	waitForNoFlights(t, source)
}
