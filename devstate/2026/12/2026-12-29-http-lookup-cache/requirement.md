# Requirement
IssueKey: 2026-12-29-http-lookup-cache

Source: chat ask (issueHost `local`), `ticket/source.md`.

## Problem

An http row sends one request to its service for every client request, even for an IP it has just resolved. That adds the service latency to each request and spends the quota. Several Traefik replicas each ask for the same IP.

## Current (code)

- Every lookup is a GET: `pkg/dbwrappers/http.go` (`HTTPSource.LookupRecord`).
- One `HTTPSource` per middleware, no shared state: `pkg/geoblock/plugin.go` (`openCatalogRow`).
- `layeredcache` and `lru`: not found in `go.mod` v1.0.8; released in `traefik-middleware-utilities` v1.0.18.

## Desired

1. Answers are cached in memory, bounded by a TTL and an entry count.
2. An optional Redis is a second layer shared by replicas and kept across restarts.
3. A Redis failure falls through to memory and the service. It never fails the lookup.
4. The two cache debt notes are closed.

## Affected

- `go.mod`, `vendor/`, `pkg/dbwrappers/`, `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`
- `README.md`, `docker-compose.yml`, `scripts/integration-tests.Tests.ps1`

## Out of scope

- Coalescing simultaneous lookups of one IP: the maintainer does not want it here; its debt note stays.
- A cache for `bin` and `mmdb` rows.

## Unknowns

- Whether the utilities upgrade changes `reclaim` or `iplookup` for this plugin.
- Whether `lru`, `layeredcache` and `simpleredis` run under Traefik's Yaegi.

## Tensions

None.
