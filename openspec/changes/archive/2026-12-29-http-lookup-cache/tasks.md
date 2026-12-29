## 1. Library

- [x] 1.1 `traefik-middleware-utilities` v1.0.18, vendored; suite passes on it alone.

## 2. Cache

- [x] 2.1 `pkg/dbwrappers/http_cache.go`: memory, Redis, short-lived answers, shared source; tests.
- [x] 2.2 `pkg/geoblock/config.go`, `plugin.go`: settings, validation, wiring; tests.

## 3. Docs and integration

- [x] 3.1 README, spec, devdocs; the two cache debt notes are removed.
- [x] 3.2 Valkey on the `/httpsource` route; Pester test.
