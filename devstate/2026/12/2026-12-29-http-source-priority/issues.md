# Issues

- [ ] note large  `knowledge/debt/2026-12-29-http-source-lru-cache.md`
  Why: without a cache an http row sends one request per client request.
- [ ] note large  `knowledge/debt/2026-12-29-http-source-redis-cache.md`
  Why: a memory cache is not shared between Traefik replicas and is lost on restart.
- [ ] note large  `knowledge/debt/2026-12-29-http-source-coalesce-lookups.md`
  Why: simultaneous requests from one new IP each send their own lookup.
- [ ] note large  `knowledge/debt/2026-12-29-http-source-hop-fanout.md`
  Why: with `CheckAll` a client can turn one request into one service call per IP it lists.
