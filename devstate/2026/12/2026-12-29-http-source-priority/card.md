## Motivation
Every `databaseSources` row reads a local BIN or MMDB file. An operator whose geo data sits behind an HTTP service (GeoJS, IP2Location.io, an in-house endpoint) cannot use it: `databaseType: http` fails plugin creation. PascalMinder/GeoBlock users have that model today and cannot bring it here.

The order of sources is also not configurable. The merge visits rows alphabetically by key and keeps the first non-empty value, so a row named `api` beats `local` only because of its name. That matters more once one of the rows costs a network call.

Left alone, those operators have to download a database they do not otherwise need, or put another service in front of Traefik.

Priority: P3 — missing capability with a workaround (a local database); no current operator or user harm

## Implementation
An http row sends one GET per lookup to its `url`, with `{ip}` replaced by the client IP the plugin already chose, and maps the response through the same `fields` map as the other formats: dotted JSON paths, or `$body` for plain text. The request ends within `http.timeout` (750ms by default), follows no redirects, and never sends private addresses. Values are checked before they become request headers.

`Combined`, the merge step, now owns three rules:
- Order: higher `priority` first, then the row key. The default is 0 for files and -100 for http, so existing configurations keep their order.
- Skipping: an http row is called only while a field it maps, and the middleware uses, is still empty.
- Failure: if an http row that maps the country fails and nobody else found one, the lookup fails and `banIfError` decides. File sources keep their current rule.

There is no cache, no coalescing of simultaneous lookups, and no shared Redis cache. Each has a debt note. Until the cache lands, the service is called on every request that needs it.

A `/httpsource` route runs an http row with a higher priority inside Traefik, including the fallback to the local file.

## What this changes
**Operators.** `databaseSources` rows accept `databaseType: http` (with `http.timeout`) and `priority`; enabling an http row sends client IPs to that service.
**Admin users.** None.
**Developers.** `dbprovider.Named` has `Priority`, `Remote` and `FillKeys`, and `dbwrappers` has `HTTPSource` and `ValidateHTTP`.
**End users.** None.

## Merge readiness
Ready for review. 4 items remain.

Priority: P3 — missing capability with a workaround (a local database); no current operator or user harm
Reviewed head: bd15ad4
Owner decision: None.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52479270883 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-29-http-source-priority pushed | `git` |
| OpenSpec | http-source-priority | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-geoblock/pull/110 | pr-host |
| CI | build 52479270883 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52479270883 | https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52479270883 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [core_geoblock_database_http-lookup](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/changes/archive/2026-12-29-http-source-priority/proposal.md) — added
- [core_geoblock_database_lookup](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/changes/archive/2026-12-29-http-source-priority/proposal.md) — modified
- [core_geoblock_database_source-catalog](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/changes/archive/2026-12-29-http-source-priority/proposal.md) — modified
- [core_geoblock_database_url-download](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/changes/archive/2026-12-29-http-source-priority/proposal.md) — modified

Completed:
- [core_geoblock_database_http-lookup](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/specs/core_geoblock_database_http-lookup/spec.md) — added
- [core_geoblock_database_lookup](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/specs/core_geoblock_database_lookup/spec.md) — modified
- [core_geoblock_database_source-catalog](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/specs/core_geoblock_database_source-catalog/spec.md) — modified
- [core_geoblock_database_url-download](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/openspec/specs/core_geoblock_database_url-download/spec.md) — modified


## Deviations from the ask
None.

## Follow-up issues
- [ ] [Cache HTTP lookups in memory (LRU)](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/knowledge/debt/2026-12-29-http-source-lru-cache.md) — without a cache an http row sends one request per client request.
- [ ] [Second-level Redis cache for HTTP lookups](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/knowledge/debt/2026-12-29-http-source-redis-cache.md) — a memory cache is not shared between Traefik replicas and is lost on restart.
- [ ] [Coalesce simultaneous HTTP lookups of one IP](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/knowledge/debt/2026-12-29-http-source-coalesce-lookups.md) — simultaneous requests from one new IP each send their own lookup.
- [ ] [Limit HTTP lookups per client request](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/knowledge/debt/2026-12-29-http-source-hop-fanout.md) — with `CheckAll` a client can turn one request into one service call per IP it lists.


## How this fits together
Ticket 2026-12-29-http-source-priority on branch 2026-12-29-http-source-priority targeting master; PR https://github.com/david-garcia-garcia/traefik-geoblock/pull/110; CI build 52479270883 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52479270883.

## Explore Decisions
None.

## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_standards.md) — 2 total, 0 pending, 2 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_nitpicks.md) — 0 total, 0 pending, 0 completed
[Spec](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_spec.md) — 7 total, 0 pending, 7 completed
[Scope](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_performance.md) — 2 total, 0 pending, 1 completed, 1 skipped
[Dead](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_dead.md) — 0 total, 0 pending, 0 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-http-source-priority/devstate/2026/12/2026-12-29-http-source-priority/codereview_coverage.md) — 3 total, 0 pending, 3 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 2 added / 6 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | bd15ad4328c772b06064ab7be2e18cd97c4470e6 | Card must match the branch you measured |

### Stored data model
None.
