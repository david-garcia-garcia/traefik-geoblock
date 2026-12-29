## Why

An http row calls its service for every client request, even for an IP it has just resolved. That adds latency and spends the quota, and each Traefik replica asks on its own.

## What Changes

- Answers are cached in memory: `http.cacheTTL` (24h), `http.cacheMaxEntries` (10000).
- `http.redis` adds a second layer shared by replicas. Its failure never fails a lookup.
- `traefik-middleware-utilities` goes from v1.0.8 to v1.0.18 for `lru` and `layeredcache`.

Out: coalescing simultaneous lookups of one IP (debt note), caching `bin` and `mmdb` rows.

## Capabilities

### Modified Capabilities

- `core_geoblock_database_http-lookup`: memory and Redis cache.

## Impact

- `pkg/dbwrappers/http_cache.go`, `pkg/dbwrappers/http.go`, `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`, `vendor/`
- **Operators:** http rows are cached by default. Other rows do not change.
