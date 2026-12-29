# Explore

## Concepts

- `pkg/dbprovider/combine.go` — `Combined` merges sources. `NewCombined` sorts by key; `Lookup` asks every source and drops an error when another source answered.
- `pkg/geoblock/config.go` — `DatabaseSource` row, `validateDatabaseSources`, `resolveSourceFields`, `enabledURLNeedsDir`.
- `pkg/geoblock/plugin.go` — `openCatalogSources` / `openCatalogRow` turn a row into a `dbprovider.Provider`. One caller of `NewCombined` outside tests, one of `openCatalogSources` (roots: `pkg/`, `plugin.go`).
- `pkg/dbwrappers` — `FieldMap`, value formatting (`stringifyMMDB`), one file per format.
- `pkg/dbsource` — file download and keep-current. An http row has no file, so it does not go through it.

```
row bin/mmdb -> wrapper.LookupRecord -+
row http     -> HTTPSource.LookupRecord -+-> Combined (priority, then key) -> Record -> enrich headers
```

Reproduce: not a bug. `databaseType: http` fails `Prepare` today (`unknown databaseType "http" (bin, mmdb)`).

Outside facts: vendor response shapes were read from the public GeoJS and IP2Location.io docs; no preset depends on them.

## Decisions

- New format unit `pkg/dbwrappers/http.go`. It reuses `FieldMap` and the value formatter.
- `priority` lives on `dbprovider.Named`; `Combined` owns order.
- `Combined` owns the skip rule and the failure rule, because only it sees what earlier sources filled.
- The client IP is parsed and re-printed before it replaces `{ip}`. `{ip}` in the URL host is rejected: the client would pick the destination.
- No redirects: operator headers may carry credentials and Go forwards custom headers to the new host.
- Rejected: `weight` as the name (in Traefik it means traffic share).
- Rejected: going through the reclaim table. Without a cache there is no state worth sharing.
- Rejected: reusing MMDB presets for http rows. The vendor API fields were not checked against each preset.
- Live contracts: `core_geoblock_database_source-catalog`, `core_geoblock_database_lookup`, new `core_geoblock_database_http-lookup`.

## Open questions

- Q: Who owns the client address sent to the service?
  Rank: additive asked — new consumer of an existing value; Desired 1 names the client IP
  Decision: resolved — `ipHeaders` / `ipHeaderStrategy` already choose it (`clientHops`); the http source uses that value and derives nothing.
  By: explore
- Q: What is a country value that is not two letters (an HTML page served with 200, a vendor word for unknown)?
  Rank: additive asked — new source; Desired 5 names the failure rule
  Decision: resolved — a failure of that source. It is skipped when another source answers, and `banIfError` decides when none does (same rule for every source type; the maintainer rejected a per-type marker in review). Empty, null and `-` mean unknown country. Lowercase is uppercased, because country rules compare exact text.
  By: explore
- Q: Do nested `http.timeout` and JSON-path `fields` decode through Traefik's config loader under Yaegi?
  Rank: additive asked — new config block; Desired 2
  Decision: resolved — the `/httpsource` route under Traefik v3.7.11 decoded `http.timeout`, `priority` and flat `fields`. Docker labels split keys at dots, so a nested JSON path fails plugin creation there; it needs YAML. README says so.
  By: implement
- Q: Several client IPs with `CheckAll` mean one request each, and the client chooses how many.
  Rank: additive incidental — follows from existing hop evaluation; no line asks for a limit
  Decision: assumed — warn at start when an http row runs with `CheckAll`, and document `RightmostUntrusted`. No limit.
  By: explore
