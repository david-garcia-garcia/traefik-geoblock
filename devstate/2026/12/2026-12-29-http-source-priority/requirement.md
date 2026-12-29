# Requirement
IssueKey: 2026-12-29-http-source-priority

Source: chat ask (issueHost `local`), `ticket/source.md`.

## Problem

Every catalog source is a local database file. An operator whose geo data lives behind an HTTP service (GeoJS, IP2Location.io, an in-house endpoint) cannot use it. The order in which sources are consulted is only the alphabetical order of the row names, so an operator cannot say which source wins without renaming rows.

## Current (code)

- Row formats are `bin` and `mmdb` only: `pkg/geoblock/config.go` (`validateDatabaseSources`), `pkg/geoblock/plugin.go` (`openCatalogRow`).
- A row `url` is a file download: archive inference in `pkg/dbsource/config.go` (`Normalize`), auto-update dir in `pkg/geoblock/config.go` (`enabledURLNeedsDir`).
- Merge order is the row key: `pkg/dbprovider/combine.go` (`NewCombined`).
- Every enabled source is asked for every IP, and an error is dropped when another source answers: `pkg/dbprovider/combine.go` (`Lookup`).

## Desired

1. A row with `databaseType: http` looks an IP up with a GET to its `url`, where `{ip}` is the client IP. `headers` are sent. `fields` maps JSON paths to Record keys; `$body` maps a plain-text response.
2. `http.timeout` bounds that request (default 750ms).
3. Any row accepts `priority`: higher is consulted first, equal priorities keep key order. Omitted is 0 for every type (changed by the maintainer in review; it was -100 for `http`). Existing configs keep their order.
4. An http row is not called when the sources before it already filled every key in use that it can supply.
5. An http failure that leaves the country unknown follows `banIfError`.
6. Three debt notes: LRU cache, second-level Redis cache, coalescing simultaneous lookups of one IP.

## Affected

- `pkg/dbprovider/combine.go`, `pkg/dbwrappers/`, `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`
- `README.md`, `docker-compose.yml`, `scripts/integration-tests.Tests.ps1`

## Out of scope

- Any cache, request coalescing, or circuit breaker.
- Merging operator values into reserved rows (`default_*`).
- Priority per field. Presets for HTTP vendors.

## Unknowns

- Whether nested `http.timeout` and `fields` keys decode through Traefik's plugin config loader (Yaegi).

## Tensions

- `README.md` promises there is no outbound GeoIP call on the request path. That stops being true for an operator who enables an http row.
