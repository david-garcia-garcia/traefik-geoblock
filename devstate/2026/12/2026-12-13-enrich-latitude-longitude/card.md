## Motivation
`requestHeaderEnrich` copies lookup fields from the enabled `databaseSources` rows onto request headers, so a backend behind Traefik can use the client's location without its own GeoIP database. The Record it reads from has nine keys (`country` … `asn`). None of them holds a coordinate.

Several databases operators already run carry coordinates: MaxMind/GeoLite2 City and GeoIP2 Enterprise (`location.latitude` / `location.longitude`), IPinfo Core and Plus (flat `latitude` / `longitude`), and IP2Location packages DB5 and up. Today `requestHeaderEnrich: { X-Geo-Latitude: latitude }` fails plugin creation, because `latitude` is not a Record key. A hand-written `fields` map cannot reach the value either. The only MMDB field types are `string` and `uint32`, and a coordinate is an MMDB double. Pointing a `string` field at it fails the whole lookup for that row, country included.

Left alone, a backend that wants the client's approximate position (distance to a store, a map default, fraud scoring) needs its own GeoIP lookup on data the proxy already loaded. The idea comes from fork commit `YojanaSolutionsInc/traefik-geoblock@df6d090`. This change was designed here, not copied.

Priority: P3 — missing capability with a workaround (a backend-side lookup); no current operator or user harm

## Implementation
Coordinates are two new string Record keys, `latitude` and `longitude`. They go through the same allow-list, merge (`FillEmpty`, per key) and `null` alias as every other key.

On MMDB, a new catalog Field type `float64` compiles to a `*float64` leaf in the per-map `reflect.StructOf` dest. The decoder allocates the pointer only when the path exists, so an IP with no `location` stays empty and writes `null`, never a fake `0`. A plain `float64` leaf was measured to keep `0` on an absent path, so it was rejected. Values are written as the shortest round-trip decimal (`51.5142`).

On BIN, `Get_all`'s float32 `Latitude` / `Longitude` become columns `latitude` / `longitude`. A `0,0` pair (the vendor's "no column or no data" value) is empty; a single `0` axis is kept.

Presets map coordinates only where the data exists:
- `maxmind_city` / `maxmind_enterprise` (and their aliases) and `ipinfo_core` / `ipinfo_plus`, all as `float64`.
- IP2Location packages the vendor's own `latitude_position` table marks (DB5, DB6, DB8, DB9, DB10, DB11 up; the LITE presets of the same codes), through a new `coords` flag on the package matrix.
- The generic `ip2location` preset.

A Docker/Pester route `/geocity` runs a `maxmind_city` row inside Traefik (Yaegi) to prove the pointer leaf there. A pre-existing test assertion that broke on the calendar (any WARN in the log, now that the seed is more than two months old) checks only the line it is about.

## What this changes
**Operators.** `requestHeaderEnrich` accepts `latitude` and `longitude` (for example `X-Geo-Latitude: latitude`), filled by City/Enterprise, IPinfo Core/Plus and IP2Location DB5+ presets, and a `fields` map may use `type: float64`.
**Admin users.** None.
**Developers.** `dbprovider.Record` has `Latitude` / `Longitude` (keys `MetaLatitude` / `MetaLongitude`), and `dbwrappers.FieldTypeFloat64` decodes as an optional double.
**End users.** None.

## Merge readiness
Ready for review. 0 items remain.

Priority: P3 — missing capability with a workaround (a backend-side lookup); no current operator or user harm
Reviewed head: ce2e813
Owner decision: None.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/49105642659 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-13-enrich-latitude-longitude pushed | `git` |
| OpenSpec | enrich-latitude-longitude | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-geoblock/pull/100 | pr-host |
| CI | build 49105642659 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/49105642659 | https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/49105642659 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [core_geoblock_database_lookup](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/openspec/changes/archive/2026-12-13-enrich-latitude-longitude/proposal.md) — modified
- [core_geoblock_database_source-catalog](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/openspec/changes/archive/2026-12-13-enrich-latitude-longitude/proposal.md) — modified

Completed:
- [core_geoblock_database_lookup](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/openspec/specs/core_geoblock_database_lookup/spec.md) — modified
- [core_geoblock_database_source-catalog](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/openspec/specs/core_geoblock_database_source-catalog/spec.md) — modified


## Deviations from the ask
None.

## Follow-up issues
None.

## How this fits together
Ticket 2026-12-13-enrich-latitude-longitude on branch 2026-12-13-enrich-latitude-longitude targeting master; PR https://github.com/david-garcia-garcia/traefik-geoblock/pull/100; CI build 49105642659 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/49105642659.

## Explore Decisions
None.

## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_standards.md) — 3 total, 0 pending, 2 completed, 1 skipped
[Nitpicks](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_nitpicks.md) — 2 total, 0 pending, 2 completed
[Spec](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_spec.md) — 1 total, 0 pending, 1 completed
[Scope](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_performance.md) — 0 total, 0 pending, 0 completed
[Dead](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_dead.md) — 1 total, 0 pending, 1 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-13-enrich-latitude-longitude/devstate/2026/12/2026-12-13-enrich-latitude-longitude/codereview_coverage.md) — 0 total, 0 pending, 0 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 0 added / 4 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | ce2e81369f43ee03790375f947114797fe63fd18 | Card must match the branch you measured |

### Stored data model
None.
