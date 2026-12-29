# Code review

One independent review at 23c5b76, compiled and under Yaegi v0.16.1.

- [x] high: under Yaegi the cache key ignored `fields`, so rows with other fields shared answers. Fixed; `make test-yaegi` runs the cache tests.
- [x] medium: a failure that ended late hid a good answer for 10s. The answer is now read first.
- [x] medium: a lower `http.cacheTTL` kept serving older Redis answers. The TTL is part of the key.
- [x] medium: Redis error replies were silent or flooded the log. One warning per minute at most.
- [x] low: age with Redis and the separate failure limit are now documented.
- [x] low: a lookup on a closed source can log one Redis warning. Accepted.
- [x] tests: keys, TLS and credentials are covered.
