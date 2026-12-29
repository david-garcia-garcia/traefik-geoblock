# Explore

## Findings

- `layeredcache` requires Redis, so a row without Redis uses `lru` directly. Both store `[]byte`.
- `layeredcache` already stops calling a failing Redis and reports the outage (`Outage()`), so no second gate is needed.
- Neither caches misses; failures need their own short-lived store.
- The wrappers reclaim table already shares BIN and MMDB between middlewares and across reloads. The cache goes there.
- Yaegi v0.16.1 mixes up the channels of a `select` between goroutines. Neither package uses `select`, and neither does this change.

## Open questions

- [x] Cache on by default? Yes: http rows are not in a release yet, and a free quota does not last without it. By: explore
- [x] Default TTL? 24h; countries of an IP change rarely, and vendors update daily. By: explore
- [x] Coalescing? No, by the maintainer.
