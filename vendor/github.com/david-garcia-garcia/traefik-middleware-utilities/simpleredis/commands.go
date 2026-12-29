package simpleredis

import (
	"context"
	"strconv"
)

// Get fetches the value for key name in redis.
func (sr *SimpleRedis) Get(ctx context.Context, name string) ([]byte, error) {
	values, err := sr.exec(ctx, []byte("GET"), []byte(name))
	if err != nil {
		return nil, err
	}
	if len(values) != 1 {
		return nil, errIssue
	}
	if values[0] == nil {
		return nil, errMiss
	}
	return values[0], nil
}

// MGet fetches the values for keys names in redis, nil where a key is missing.
func (sr *SimpleRedis) MGet(ctx context.Context, names []string) ([][]byte, error) {
	if len(names) == 0 {
		return nil, nil
	}
	args := make([][]byte, 0, len(names)+1)
	args = append(args, []byte("MGET"))
	for _, name := range names {
		args = append(args, []byte(name))
	}
	values, err := sr.exec(ctx, args...)
	if err != nil {
		return nil, err
	}
	if len(values) != len(names) {
		return nil, errIssue
	}
	return values, nil
}

// Set updates the value for key name in redis with value data for duration.
func (sr *SimpleRedis) Set(ctx context.Context, name string, data []byte, duration int64) error {
	_, err := sr.exec(ctx, []byte("SET"), []byte(name), data, []byte("EX"), []byte(strconv.FormatInt(duration, 10)))
	return err
}

// SetNX sets name to data with EX duration only when the key is missing.
// It sends SET name data NX EX duration. true means this call wrote the key.
// false with a nil error means the key already existed; that is not redis:miss.
// A Redis error reply returns (false, err) as Set does; any other reply shape is redis:issue?.
// Duration <= 0 is not checked here; Redis returns its expire-time error.
// When the first SET NX applied but its reply was lost and the command is sent again,
// the retry sees the key and returns false for a key this call set. A caller that needs
// certainty sets MaxRetries to -1.
func (sr *SimpleRedis) SetNX(ctx context.Context, name string, data []byte, duration int64) (bool, error) {
	values, err := sr.exec(ctx, []byte("SET"), []byte(name), data, []byte("NX"), []byte("EX"), []byte(strconv.FormatInt(duration, 10)))
	if err != nil {
		return false, err
	}
	if len(values) != 1 {
		return false, errIssue
	}
	if values[0] == nil {
		return false, nil
	}
	if string(values[0]) != "OK" {
		return false, errIssue
	}
	return true, nil
}

// Del removes the key name in redis.
func (sr *SimpleRedis) Del(ctx context.Context, name string) error {
	_, err := sr.exec(ctx, []byte("DEL"), []byte(name))
	return err
}

// Incr adds one to key name and returns the integer after the increment.
func (sr *SimpleRedis) Incr(ctx context.Context, name string) (int64, error) {
	return parseIntegerReply(sr.exec(ctx, []byte("INCR"), []byte(name)))
}

// IncrBy adds delta to key name and returns the integer after the increment.
func (sr *SimpleRedis) IncrBy(ctx context.Context, name string, delta int64) (int64, error) {
	return parseIntegerReply(sr.exec(ctx, []byte("INCRBY"), []byte(name), []byte(strconv.FormatInt(delta, 10))))
}

// Expire sets a TTL in seconds on key name. Integer 0 or 1 is success.
func (sr *SimpleRedis) Expire(ctx context.Context, name string, seconds int64) error {
	_, err := sr.exec(ctx, []byte("EXPIRE"), []byte(name), []byte(strconv.FormatInt(seconds, 10)))
	return err
}

// ExpireAt sets an absolute Unix expiry on key name. Integer 0 or 1 is success.
func (sr *SimpleRedis) ExpireAt(ctx context.Context, name string, unixSeconds int64) error {
	_, err := sr.exec(ctx, []byte("EXPIREAT"), []byte(name), []byte(strconv.FormatInt(unixSeconds, 10)))
	return err
}

// parseIntegerReply reads one decimal integer from a : reply. Garbage payload is redis:issue?.
func parseIntegerReply(values [][]byte, err error) (int64, error) {
	if err != nil {
		return 0, err
	}
	if len(values) != 1 {
		return 0, errIssue
	}
	n, convErr := strconv.ParseInt(string(values[0]), 10, 64)
	if convErr != nil {
		return 0, errIssue
	}
	return n, nil
}
