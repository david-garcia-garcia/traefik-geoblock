# Explore

## Concepts

Units this change touches:

- `pkg/dbprovider/provider.go` — `Record` and its key helpers (`MetaKeys`, `Field`, `Set`, `FillEmpty`, `KnownMetaKey`). The enrich allow-list and the merge rule both come from here.
- `pkg/dbwrappers/fields.go` — catalog `Field` types (`string`, `uint32`), `ParseField`, `stringifyMMDB`.
- `pkg/dbwrappers/mmdb_extract.go` — compiles a Field map into a `reflect.StructOf` dest. `destType` picks the leaf type per Field. `record()` copies leaves into the Record.
- `pkg/dbwrappers/presets_mmdb.go` — `maxmind_city` (and `maxmind_enterprise`, cloned from city), `ipinfo_core`, `ipinfo_plus`.
- `pkg/dbwrappers/bin.go` (`binColumn`) and `pkg/dbwrappers/presets_bin.go` (`ip2locMap`, DB-code matrix).
- `pkg/geoblock/config.go` — validates `requestHeaderEnrich` values and `fields` Record keys through `KnownMetaKey` / `MetaKeys` (two call sites, lines 474 and 491). No other non-test callers of `MetaKeys` / `KnownMetaKey`. `FillEmpty` has one caller: `pkg/dbprovider/combine.go:62`. Roots searched: `pkg/` (non-test `.go`).

```
catalog row ──fields / fieldsPreconfigured──► FieldMap (path → {Record key, type})
   MMDB: FieldMap ─compileExtract─► StructOf dest ─maxminddb.Lookup─► record() ─► Record
   BIN:  FieldMap ─apply(binColumn)─────────────────────────────────────────────► Record
Record (per source) ─Combined.FillEmpty─► merged Record ─requestHeaderEnrich─► request headers ("null" when empty)
```

Reproduce (measured with a throwaway test against the vendored `maxminddb-golang` v1.13.1, file removed afterwards):

| File / IP | Stored coordinate | Typed `float64` leaf | `any` leaf |
| --- | --- | --- | --- |
| IPinfo `ipinfo_core_sample.mmdb` / `1.0.0.1` | `latitude` = float64 `-33.86785` | decodes; an absent path stays `0` | decodes; absent path `nil` |
| GeoIP2-City-Test / `81.2.69.160` | `location.latitude` = float64 `51.5142` | — | — |
| GeoIP2-Enterprise-Test / `81.2.69.160` | `location.latitude` = float64 `51.5142` | — | — |

- A leaf whose type does not match the stored value (`float64` leaf on the string `city`) fails the **whole** `Lookup` (`cannot unmarshal Sydney (string) into type float64`). This also takes out country for that source.
- A typed scalar leaf on an absent path keeps its zero value, so a plain `float64` leaf would write `0` for an IP with no coordinates.
- The vendored decoder's `indirect` allocates a pointer leaf only when the value is present (`vendor/github.com/oschwald/maxminddb-golang/decoder.go:285`). A `*float64` leaf is `nil` when the path is absent. `unmarshalFloat32` / `unmarshalFloat64` both accept a `Float64` kind.
- IP2Location coordinates: vendor `latitude_position` / `longitude_position` tables (`vendor/github.com/ip2location/ip2location-go/v9/ip2location.go:141`) are non-zero for DB5, DB6, DB8, DB9, DB10, DB11–DB26 and zero for DB1–DB4 and DB7. On a package without the column, and on rows without data, `Get_all` leaves `Latitude` / `Longitude` at `0` (float32).

Outside facts: `knowledge/research/ext_ipinfo_core-plus-fields` (Core/Plus schema lists `latitude` / `longitude` FLOAT; probe source updated with the decoded Go type), `knowledge/research/ext_maxmind_geolite2-database` (City binary `location.latitude` / `location.longitude`, double; probe line added). Sample files: `ipinfo/sample-database` `IPinfo Core/ipinfo_core_sample.mmdb`, `maxmind/MaxMind-DB` `test-data/GeoIP2-City-Test.mmdb`, `GeoIP2-Enterprise-Test.mmdb`.

## Decisions

- Add Record keys `latitude` and `longitude` (string values, like every other Record key) to `MetaKeys`, `Field`, `Set`, `FillEmpty`, `KnownMetaKey`. Order: after `city`.
- Add catalog Field type `float64`. Its MMDB leaf is `*float64`, so an absent path stays empty (→ `null` on the header) instead of a fake `0`. `record()` dereferences a non-nil pointer leaf and skips a nil one.
- Format a coordinate as the shortest decimal that round-trips (`strconv.FormatFloat(v, 'f', -1, 64)`; BIN float32 uses bit size 32). No exponent form.
- Presets: `maxmind_city` maps `location.latitude` / `location.longitude` (type `float64`); `maxmind_enterprise` inherits them through the city clone; `ipinfo_core` / `ipinfo_plus` map `latitude` / `longitude` (type `float64`). Lite and Country presets stay without coordinates.
- BIN: `binColumn` reads `latitude` / `longitude`. A `0,0` pair is treated as "no coordinate" (empty). A single `0` axis with the other non-zero is kept (equator / prime meridian).
- BIN presets: a `coords` column flag in the DB-code matrix, set from the vendor position table (DB5, 6, 8, 9, 10, 11–26). LITE DB5, DB9, DB11 inherit it. The generic `ip2location` preset (unknown commercial package, already best-effort with city/isp/domain) also maps coordinates; the `0,0` rule keeps packages without them empty.
- Rejected: a plain `float64` leaf (absent path writes `0`, a fake location — the fork's approach for MMDB).
- Rejected: an `any` leaf for coordinates (gives up the existing "Type SHALL NOT be inferred / decode as the Field's type" contract and puts an interface leaf on the Yaegi path for no gain over a pointer).
- Rejected: mapping BIN coordinates on every city package (the fork's approach). DB3, DB4 and DB7 have no coordinate column in the vendor table; the preset should not name a column the package does not have.
- Rejected: inferring `float64` from the Record key. The source-catalog spec says type SHALL NOT be inferred from the Record key.
- Live contracts: `core_geoblock_database_source-catalog` (Field types `string` / `uint32`), `core_geoblock_database_lookup` (MMDB decodes as the Field's type; BIN mapped columns), `core_geoblock_database_maxmind-geolite` (City / Enterprise preset paths), `core_geoblock_database_ipinfo-lite` (IPinfo preset maps). Propose writes deltas on these.

## Open questions

- Q: Does a `*float64` leaf in a `reflect.StructOf` dest decode under Yaegi (Traefik's interpreter)?
  Rank: additive asked — new leaf type on a Field type this change creates; Desired 3 names hand-written MMDB coordinate fields
  Decision: resolved — the Docker/Pester route `/geocity` (`maxmind_city` on `testdata/GeoIP2-City-Test.mmdb`) runs the plugin inside Traefik under Yaegi and writes `X-Geo-Latitude: 51.5142` / `X-Geo-Longitude: -0.0931`, and `null` for an IP with no `location`. Local `./Test-Integration.ps1`: 67 passed, 0 failed.
  By: implement
- Q: When two sources merge, can `latitude` come from one source and `longitude` from another?
  Rank: additive asked — new keys on the existing per-key `FillEmpty`; Desired 1 names the keys
  Decision: assumed — keep per-key fill. Every shipped preset maps both axes together, and both BIN axes empty together under the `0,0` rule, so a mixed pair needs a hand-written map that names only one axis.
  By: explore
- Q: How many decimals should the header carry?
  Rank: additive asked — formatting of keys this change creates; Desired 1
  Decision: assumed — shortest round-trip decimal of the stored value; no rounding. The vendor already chose the precision.
  By: explore
- Q: Should the generic `ip2location` BIN preset map coordinates?
  Rank: additive asked — preset row this change extends; Desired 2 names IP2Location packages with lat/long
  Decision: assumed — yes; that preset is the best-effort map for an unspecified commercial package, and the `0,0` rule keeps a package without coordinates at `null`.
  By: explore
