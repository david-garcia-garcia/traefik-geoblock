// Package simpleredis is a stdlib pooled TCP RESP client (GET, MGET, SET with EX, SET NX, DEL, INCR, INCRBY, EXPIRE, EXPIREAT, EVAL, MSetEX, MSetEXAt).
package simpleredis

import (
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"
)

// Error strings for redis. Keep for display and legacy text matching.
const (
	RedisUnreachable      = "redis:unreachable"
	RedisMiss             = "redis:miss"
	RedisTimeout          = "redis:timeout"
	RedisNoAuth           = "redis:noauth"
	RedisIssue            = "redis:issue?"
	RedisUnsupportedReply = "redis:unsupported-reply"
	// RedisTLS is a deterministic TLS rejection: an untrusted or misnamed server certificate, a server TLS alert, or a non-TLS peer.
	RedisTLS = "redis:tls"
)

// Exported sentinels. Match with errors.Is or IsMiss / IsUnreachable / IsPoolWait, not string equality.
var (
	ErrUnreachable      = errors.New(RedisUnreachable)
	ErrMiss             = errors.New(RedisMiss)
	ErrTimeout          = errors.New(RedisTimeout)
	ErrNoAuth           = errors.New(RedisNoAuth)
	ErrIssue            = errors.New(RedisIssue)
	ErrUnsupportedReply = errors.New(RedisUnsupportedReply)
	// ErrTLS is a TLS rejection the operator must fix (certificates, names, versions). It is not retried and does
	// not wrap ErrUnreachable, so IsUnreachable is false for it.
	ErrTLS = errors.New(RedisTLS)
)

// ErrPoolWait is pool saturation. It wraps ErrUnreachable so callers matching the broad condition keep working.
var ErrPoolWait = fmt.Errorf("%w", ErrUnreachable)

var (
	errUnreachable      = ErrUnreachable
	errPoolWait         = ErrPoolWait
	errMiss             = ErrMiss
	errTimeout          = ErrTimeout
	errNoAuth           = ErrNoAuth
	errIssue            = ErrIssue
	errUnsupportedReply = ErrUnsupportedReply
	// errTLS is the TLS rejection sentinel the session returns bare, so Error() is exactly redis:tls.
	errTLS = ErrTLS
	// errNotFromNew is a client that did not come from New (zero in-use-turn cap). Error() is redis:unreachable. Distinct from errUnreachable so MaxRetries does not sleep a programming error. Wraps ErrUnreachable so IsUnreachable stays true.
	errNotFromNew = fmt.Errorf("%w", ErrUnreachable)
)

// IsMiss reports whether err is a Redis miss, including wrapping.
func IsMiss(err error) bool { return errors.Is(err, ErrMiss) }

// IsUnreachable reports whether err is redis:unreachable, including pool wait and wrapping.
func IsUnreachable(err error) bool { return errors.Is(err, ErrUnreachable) }

// IsPoolWait reports whether err is pool saturation, including wrapping.
func IsPoolWait(err error) bool { return errors.Is(err, ErrPoolWait) }

// SimpleRedis is a pooled TCP RESP client. Obtain one with New; commands dial on first use.
// Pool, timeout, and retry knobs live on Config and are frozen at New; they are not fields on this type.
type SimpleRedis struct {
	host     string
	user     string
	pass     string
	database string
	// tlsConfig is New's clone of Config.TLS; nil means plain TCP.
	tlsConfig *tls.Config

	maxRetries      int
	minRetryBackoff time.Duration
	maxRetryBackoff time.Duration

	poolSize       int
	maxIdleConns   int
	poolTimeout    time.Duration
	idleTimeout    time.Duration
	dialTimeout    time.Duration
	commandTimeout time.Duration
	logger         *slog.Logger

	// idleConnsMu guards idleConns (the unused sockets waiting for reuse).
	idleConnsMu sync.Mutex
	idleConns   []*pooledConn
	closed      atomic.Bool
	// inUseMu guards the in-use-turn semaphore (freeTurns and turnWaiters; turnCap is frozen in New).
	// It is a mutex and not a channel because session source has no select (pool.go borrowSocket says why).
	// Idle sockets do not hold a turn.
	inUseMu sync.Mutex
	// freeTurns is how many in-use turns are free. It is above zero only while turnWaiters is empty:
	// a give-back with a live waiter queued hands the turn to that waiter instead, and one that finds
	// only abandoned waiters drops them all before it frees the turn.
	freeTurns int
	// turnCap is the in-use-turn cap New froze from PoolSize; it is read without inUseMu because it never
	// changes after New. Zero means the client did not come from New.
	turnCap int
	// turnWaiters is the FIFO of borrows waiting for a turn past PoolSize. It may also hold waiters that
	// abandoned (settled, not granted) until a give-back reaches and drops them.
	turnWaiters []*turnWaiter
	// overFrees counts in-use-turn returns that were dropped because the semaphore was already full.
	overFrees atomic.Int64

	// groupWriteMu guards groupWrite (native MSETEX vs Lua fallback). Not idleConnsMu: that lock is the unused-socket list.
	groupWriteMu sync.Mutex
	groupWrite   groupWritePath
}

// New copies cfg onto a client and builds the in-use-turn semaphore. Does not dial. Call before concurrent use.
// An explicit MaxIdleConns above PoolSize returns ErrMaxIdleConnsAbovePoolSize and a nil client; a defaulted one follows PoolSize.
func New(cfg Config) (*SimpleRedis, error) {
	cfg, err := cfg.applyDefaults()
	if err != nil {
		return nil, err
	}
	sr := &SimpleRedis{
		host:            cfg.Host,
		user:            cfg.User,
		pass:            cfg.Pass,
		database:        cfg.Database,
		tlsConfig:       cfg.TLS.Clone(),
		maxRetries:      cfg.MaxRetries,
		minRetryBackoff: cfg.MinRetryBackoff,
		maxRetryBackoff: cfg.MaxRetryBackoff,
		poolSize:        cfg.PoolSize,
		maxIdleConns:    cfg.MaxIdleConns,
		poolTimeout:     cfg.PoolTimeout,
		idleTimeout:     cfg.IdleTimeout,
		dialTimeout:     cfg.DialTimeout,
		commandTimeout:  cfg.CommandTimeout,
		logger:          cfg.Logger,
	}
	// Nil Config.Logger is a discard handler so later call sites never nil-check.
	if sr.logger == nil {
		sr.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	sr.ensureInUseTurns()
	sr.logger.Debug("simpleredis_open", "host", sr.host)
	return sr, nil
}

// Close drains unused pooled connections and stops pooling. Further Get/Set/SetNX/Del/MGet/Incr/IncrBy/Expire/ExpireAt/Eval/MSetEX/MSetEXAt return redis:unreachable and do not dial. In-flight commands still finish; their sockets are closed on release. Safe to call more than once.
func (sr *SimpleRedis) Close() {
	if !sr.closed.CompareAndSwap(false, true) {
		return
	}
	sr.idleConnsMu.Lock()
	idleConns := sr.idleConns
	sr.idleConns = nil
	sr.idleConnsMu.Unlock()
	for _, conn := range idleConns {
		conn.close()
	}
}

// isClosed is true after Close. Used so a closed-client unreachable does not spin MaxRetries.
func (sr *SimpleRedis) isClosed() bool {
	return sr.closed.Load()
}

// PoolSize is the live-socket cap New froze (idle plus in-use).
func (sr *SimpleRedis) PoolSize() int {
	return sr.liveCap()
}

// MaxIdleConns is the idle-list trim New froze, never above PoolSize. New does not create a client when an explicit trim sits above PoolSize.
func (sr *SimpleRedis) MaxIdleConns() int {
	return sr.maxIdleConns
}

// OverFrees is how many extra in-use-turn returns were dropped because the semaphore was already full.
func (sr *SimpleRedis) OverFrees() int64 {
	return sr.overFrees.Load()
}

// PoolTimeout is how long a waiter past PoolSize blocks.
func (sr *SimpleRedis) PoolTimeout() time.Duration {
	return sr.inUseTurnWait()
}

// IdleTimeout is the idle reuse gate New froze.
func (sr *SimpleRedis) IdleTimeout() time.Duration {
	if sr.idleTimeout > 0 {
		return sr.idleTimeout
	}
	return defaultIdleTimeout
}

// DialTimeout is the per-attempt dial bound New froze: the TCP connect plus the TLS handshake when TLS is set.
func (sr *SimpleRedis) DialTimeout() time.Duration {
	if sr.dialTimeout > 0 {
		return sr.dialTimeout
	}
	return defaultDialTimeout
}

// CommandTimeout is the whole-command bound New froze: every attempt, dial, AUTH, SELECT and command I/O share it.
func (sr *SimpleRedis) CommandTimeout() time.Duration {
	if sr.commandTimeout > 0 {
		return sr.commandTimeout
	}
	return defaultCommandTimeout
}

// MaxRetries is the extra-retry count New froze (1 after zero Config, -1 off). It bounds attempts, not wall time.
func (sr *SimpleRedis) MaxRetries() int {
	return sr.maxRetries
}
