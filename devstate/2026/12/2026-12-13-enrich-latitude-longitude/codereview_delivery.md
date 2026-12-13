# Delivery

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
