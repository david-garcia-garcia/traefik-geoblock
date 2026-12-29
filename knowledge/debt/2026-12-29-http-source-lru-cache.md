# Cache HTTP lookups in memory (LRU)

IssueKey: 2026-12-29-http-source-priority
Size: large
Action: note

## Why this follow-up
An http row sends one request per client request, even for an IP it has just resolved. That adds the service's latency to every request and spends the vendor quota.

## Why it was not taken
Left out of the first version on request. The LRU belongs in `traefik-middleware-utilities`, so it needs a release there first.

## Risks
A free vendor tier runs out quickly. While the service is down, every request waits for `http.timeout`.

## Context
Proposed: a bounded store with a TTL per entry (`Get(key) (any, bool)`, `Set(key, value, ttl)`). It has to store `any`: a generic type from another package fails under Yaegi (`knowledge/research/ext_traefik_plugins_yaegi-generics`). Keep the source in the wrappers reclaim table, keyed by the row config, so middlewares share it and it survives a config reload. Cache failures for a short time too. Check each vendor's terms for the maximum storage time.

Prior art, PascalMinder/GeoBlock: failures are cached for a short time too, so an outage does not make every request wait for the timeout; a lookup canceled by the client is never cached as a failure; and a cached struct with methods cannot be saved with gob under Yaegi (its PRs 126 and 129).
