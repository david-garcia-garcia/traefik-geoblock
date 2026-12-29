## Why

Every catalog source is a local database file, so an operator whose geo data sits behind an HTTP service cannot use it. The order of sources is only the alphabetical order of row names, so an operator cannot say which one wins without renaming rows.

## What Changes

- `databaseType: http`: a GET to the row `url` (with `{ip}`) per lookup, `headers` sent, `fields` mapping JSON paths (or `$body`) to Record keys, `http.timeout` (default 750ms).
- `priority` on any row: higher first, ties by key. Omitted is 0 for every type.
- A row is called only while a key it can supply, and that the middleware uses, is still empty.
- A request with more client IPs than `http.maxIPsPerRequest` (10) is denied without a lookup.
- A client that disconnects cancels the lookup, and the backend is not called.
- An http failure is skipped when another source answers, like any other source failure. When none answers, `banIfError` applies.

Out: caching, coalescing, circuit breaking (debt notes), vendor presets for http rows, priority per field, merging values into reserved rows.

## Capabilities

### New Capabilities

- `core_geoblock_database_http-lookup`: request, response mapping and failures of an http row.

### Modified Capabilities

- `core_geoblock_database_source-catalog`: `http` format, `priority`, merge order and http skip/failure rules.
- `core_geoblock_database_lookup`: an http row opens as an HTTP source.
- `core_geoblock_database_url-download`: its rules cover `bin` and `mmdb` rows only.

## Impact

- `pkg/dbprovider/combine.go`, `pkg/dbwrappers/http.go`, `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`
- `README.md`, `docker-compose.yml`, `scripts/integration-tests.Tests.ps1`, `knowledge/devdocs/`
- **Operators:** new keys only. Existing configs behave the same.
