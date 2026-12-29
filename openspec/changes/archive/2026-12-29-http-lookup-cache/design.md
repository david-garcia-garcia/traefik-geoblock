## Context

See proposal.md and the run's explore brief.

## Decisions

- **`CachedHTTP` wraps `HTTPSource`**, which stays stateless. It lives in the wrappers reclaim table, so middlewares share it and a reload keeps it.
- **The mapped Record is stored, not the response.** A response can be 64 KiB. The row `fields` are part of the key.
- **On by default.** Without a cache a free tier runs out in minutes.
- **Failures and answers without a country are kept 10s, in memory.** Some services report a used-up quota with status 200 and no data; keeping that for 24h would block the client all day.
- **With Redis the memory copy lives at most 10 minutes**, so an answer is at most `http.cacheTTL` plus 10 minutes old.
- **Redis values are checked like a response** before they become headers.
- **Redis commands are capped at 250 ms** and `layeredcache` stops calling a failing Redis, so an outage costs little.
- **The Redis key has a SHA-256 of `url`, `headers`, `fields` and `http.cacheTTL`**: they may hold tokens, and a lower TTL must not find older answers.

## Risks / Trade-offs

- A country can be stale for up to `http.cacheTTL`.
- A client that hits a failure keeps it for 10 seconds.
- Client IPs are stored in Redis. Documented.
