## Why

`requestHeaderEnrich` cannot forward a client's coordinates. MaxMind/GeoLite2 City and Enterprise, IPinfo Core/Plus, and IP2Location packages from DB5 up all carry latitude and longitude, but the Record has no key for them, the MMDB Field types cannot decode a double, and no preset maps the columns. Idea taken from fork commit `YojanaSolutionsInc/traefik-geoblock@df6d090`; this change is designed here, not copied.

## What Changes

- Record keys `latitude` and `longitude` (strings, like every Record key), accepted by `requestHeaderEnrich` and hand-written `fields`.
- MMDB Field type `float64`. An absent path stays empty (header `null`), not `0`.
- Coordinates are written as the shortest round-trip decimal, no exponent.
- Presets: `maxmind_city` / `maxmind_enterprise` (and their `geolite2_*` / `geoip2_*` aliases) map `location.latitude` / `location.longitude`; `ipinfo_core` / `ipinfo_plus` map `latitude` / `longitude`; all as `float64`.
- IP2Location BIN: columns `latitude` / `longitude` from `Get_all`. A `0,0` pair is empty. Presets map them only on packages whose vendor table has the columns (DB5, DB6, DB8, DB9, DB10, DB11–DB26; LITE DB5, DB6, DB8, DB9, DB10, DB11) and on the generic `ip2location` preset.
- Docs: README key list and enrich example, `docs/fields-preconfigured.md` key list and preset tables, `Config.RequestHeaderEnrich` comment.

Out: coordinates in allow/block rules; other unused vendor columns (postal code, timezone, accuracy radius).

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `core_geoblock_database_source-catalog`: Field type `float64`; Record keys `latitude` / `longitude`; coordinate presets.
- `core_geoblock_database_lookup`: MMDB `float64` paths decode as optional doubles; BIN coordinate columns and the `0,0` rule.

## Impact

- `pkg/dbprovider/provider.go` (`MetaKeys`, `Record`, `Field`, `Set`, `FillEmpty`, `KnownMetaKey`)
- `pkg/dbwrappers/fields.go`, `mmdb_extract.go`, `bin.go`, `presets_mmdb.go`, `presets_bin.go`
- `pkg/geoblock/config.go` (comment only; validation already goes through `KnownMetaKey`)
- `README.md`, `docs/fields-preconfigured.md`, usage packets under `knowledge/devdocs/` that list Record keys or Field types
- **Operators:** two new enrich keys; a `fields` map may use `type: float64`. Existing configs are unchanged. A config that used `type: float64` used to fail plugin creation and now succeeds.
