# Second-level Redis cache for HTTP lookups

IssueKey: 2026-12-29-http-source-priority
Size: large
Action: note

## Why this follow-up
A memory cache belongs to one Traefik process. Each replica would ask the service for the same IP, and a restart would empty it.

## Why it was not taken
Left out of the first version on request. It sits behind the memory cache, which does not exist yet (`2026-12-29-http-source-lru-cache.md`).

## Risks
Vendor quota use grows with the number of replicas and with every restart.

## Context
`traefik-middleware-utilities` already has `simpleredis`. A Redis failure must fall through to the service, not fail the lookup. Client IPs would be stored outside the process, so the TTL and the docs have to cover that.
