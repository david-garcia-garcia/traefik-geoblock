package layeredcache

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/backendbackoff"
	"github.com/david-garcia-garcia/traefik-middleware-utilities/simpleredis"
)

// ErrBackoff is a call that did not contact Redis because it failed repeatedly and the next probe is not due. Match it with
// errors.Is. The returned error also wraps the last Redis failure.
var ErrBackoff = errors.New("layeredcache: redis backoff")

// gateKey is the only key of a cache's gate: one cache has one Redis.
const gateKey = "redis"

// redisBackoff stops calls to a failing Redis and remembers the outage.
type redisBackoff struct {
	gate *backendbackoff.Gate
	now  func() time.Time

	mu sync.Mutex
	// since is when the first failure of the current outage was seen; zero when Redis last answered.
	since time.Time
	// lastErr is the latest failure of the current outage, and deniedErr is that failure wrapped with ErrBackoff.
	lastErr   error
	deniedErr error
}

// newRedisBackoff builds the gate. The zero cfg is the backendbackoff defaults.
func newRedisBackoff(cfg backendbackoff.Config) (*redisBackoff, error) {
	gate, err := backendbackoff.New(cfg)
	if err != nil {
		return nil, err
	}
	return &redisBackoff{gate: gate, now: time.Now}, nil
}

// admit returns the permit of one Redis call, or why it must not be made: ctx is done, or Redis is backing off. A nil error
// must be followed by settle.
func (b *redisBackoff) admit(ctx context.Context) (backendbackoff.Permit, error) {
	if err := ctx.Err(); err != nil {
		return backendbackoff.Permit{}, err
	}
	permit, _, err := b.gate.Allow(gateKey)
	if err != nil {
		return backendbackoff.Permit{}, err
	}
	if permit.Allowed() {
		return permit, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.deniedErr == nil {
		return backendbackoff.Permit{}, ErrBackoff
	}
	return backendbackoff.Permit{}, b.deniedErr
}

// settle records the outcome of an admitted call. A canceled call says nothing about Redis and is not recorded; when it was
// the probe, another one is admitted after BaseCooldown.
func (b *redisBackoff) settle(permit backendbackoff.Permit, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	if isRedisFailure(err) {
		// Before Report, so a call denied by this failure finds its cause.
		b.mu.Lock()
		if b.lastErr == nil {
			b.since = b.now()
		}
		b.lastErr = err
		b.deniedErr = fmt.Errorf("%w: %w", ErrBackoff, err)
		b.mu.Unlock()
		_, _ = b.gate.Report(permit, false)
		return
	}
	// A late answer to a call from before the gate tripped is not applied, and does not end the outage.
	if applied, reportErr := b.gate.Report(permit, true); reportErr != nil || !applied {
		return
	}
	b.mu.Lock()
	b.since = time.Time{}
	b.lastErr = nil
	b.deniedErr = nil
	b.mu.Unlock()
}

// outage returns the current outage, or zero values.
func (b *redisBackoff) outage() (since time.Time, lastErr error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.since, b.lastErr
}

// setNowForTest replaces the clock of the gate and of the outage start.
func (b *redisBackoff) setNowForTest(now func() time.Time) {
	b.gate.SetNowForTest(now)
	if now == nil {
		now = time.Now
	}
	b.now = now
}

// isRedisFailure reports whether err means Redis is not usable. A miss, or an error reply to one command such as WRONGTYPE
// or OOM, is an answer: Redis is up. So is ErrIssue, which one key with a value above the client's size limit returns on
// every Get: that key must not cut the others off from Redis. A caller deadline that expired while waiting for Redis counts as a failure.
func isRedisFailure(err error) bool {
	if err == nil {
		return false
	}
	for _, failure := range []error{
		simpleredis.ErrUnreachable,
		simpleredis.ErrTimeout,
		simpleredis.ErrNoAuth,
		simpleredis.ErrTLS,
		simpleredis.ErrUnsupportedReply,
		context.DeadlineExceeded,
	} {
		if errors.Is(err, failure) {
			return true
		}
	}
	return false
}
