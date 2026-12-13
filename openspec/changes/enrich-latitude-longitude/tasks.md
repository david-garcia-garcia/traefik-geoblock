## 1. Record keys

- [ ] 1.1 `pkg/dbprovider/provider.go`: `MetaLatitude` / `MetaLongitude`; `Record.Latitude` / `Longitude`; `MetaKeys` (after `city`), `Field`, `Set`, `FillEmpty`, `KnownMetaKey`.
- [ ] 1.2 `pkg/dbprovider` tests: round-trip `Set` / `Field`, `FillEmpty`, `KnownMetaKey`, `MetaKeys` order.

## 2. MMDB float64

- [ ] 2.1 `pkg/dbwrappers/fields.go`: `FieldTypeFloat64`; `normalizeFieldType` and the `fieldFromObject` error list accept it; `stringifyMMDB` formats float32/float64 with `'f', -1`.
- [ ] 2.2 `pkg/dbwrappers/mmdb_extract.go`: `destType` returns `*float64` for `float64`; `record()` dereferences non-nil pointer leaves and skips nil.
- [ ] 2.3 Presets: `maxmind_city` (and Enterprise via clone) `location.latitude` / `location.longitude`; `ipinfo_core` (and Plus via clone) `latitude` / `longitude`; all `float64`.
- [ ] 2.4 Tests: `ParseField` accepts `float64`; an unknown type still fails (not `float64`); extract dest leaf is `*float64`; Lookup on an MMDB with coordinates fills both keys; a path absent for that IP stays empty; preset maps name the coordinate paths with type `float64`. Update the existing tests that used `float64` as the unknown type.

## 3. BIN

- [ ] 3.1 `pkg/dbwrappers/bin.go`: `binColumn` `latitude` / `longitude`; a `0,0` pair is empty; float32 formatting with bit size 32.
- [ ] 3.2 `pkg/dbwrappers/presets_bin.go`: `coords` flag per DB code from the vendor table; generic `ip2location` maps coordinates.
- [ ] 3.3 Tests: `binColumn` formatting, `0,0` empty, one zero axis kept; preset matrix (DB3/DB4/DB7 without, DB5/DB8/DB11/LITE DB5 with).

## 4. Docs

- [ ] 4.1 `pkg/geoblock/config.go` `RequestHeaderEnrich` comment lists the keys.
- [ ] 4.2 README: key list in `fieldsPreconfigured`, enrich example headers, `type: float64` next to `uint32`.
- [ ] 4.3 `docs/fields-preconfigured.md`: key list, MaxMind City/Enterprise, IPinfo Core/Plus, IP2Location package rows with coordinates.
