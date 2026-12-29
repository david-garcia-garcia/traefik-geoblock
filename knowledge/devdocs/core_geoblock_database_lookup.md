# Database lookup

## Language

**Lookup**:
The merged geo result the plugin calls for one IP (`dbprovider.Provider`). Enabled catalog rows fill one `Record`; first non-empty field wins.
_Avoid_: `databaseProvider` as a Traefik config key; calling this a Provider in operator docs; a vendor constructor; `vendor` on a catalog row

**Record**:
Country, region, city, ISP, domain, and ASN for one IP. Lookup writes country onto `countryHeader`. The block stage reads that header. Other fields may be empty.

**requestHeaderEnrich**:
Traefik map of request header name → metadata key (`country`, `country_name`, `continent`, `continent_code`, `region`, `city`, `latitude`, `longitude`, `isp`, `domain`, `asn`).

**Priority**:
The order in which Lookup asks the catalog rows: higher first, equal values by catalog key. Omitted is 0 for every type.
_Avoid_: weight (a traffic share in Traefik); renaming a row to move it

**FillKeys**:
The Record keys a row maps and the middleware writes to a header. `Combined` calls the row only while one of them is empty. A row without FillKeys is always called.
_Avoid_: a rule per `databaseType`; the operator orders rows with `priority`

## Overview

`NewCore` opens enabled `databaseSources` only when `mode` is `enrich` or `enrichandblock`. Request path calls `Lookup` and gets a `Record`, then writes `countryHeader` and `requestHeaderEnrich`. An empty field is the string `null`. Country on a private IP is `PRIVATE`. A public IP no enabled source returns a country for is `XX`. A `bin` miss (`country_short` `-`) is empty on the Record so a later source may fill country; a BIN-only miss still yields `XX`. `block` and `disabled` do not open catalog sources. A `bin` LITE DB1 is country-only. Region/city/ISP/domain need a richer BIN; coordinates need DB5, DB6, DB8, DB9, DB10, or DB11 up (a `0,0` pair is empty). ASN LITE is a second `bin` row with `fieldsPreconfigured: ip2location_asn` (no shipped seed). An `mmdb` row decodes only the operator or preset Field paths (type `string`, `uint32`, or `float64`). A `float64` path absent for the IP stays empty (`null`), not `0`. The bundled seeds are `ipinfo_lite.mmdb` and official dummy `GeoIP2-Country-Test.mmdb`. Shipped `default_geolite` is a disabled unofficial Country GET.

## How to use

- Enable catalog rows (`databaseType`, optional `defaultFile`, `fields` or `fieldsPreconfigured`). `fields` is on-disk path → Record key or `{key, type}`. Do not combine the two. Omitted `enabled` is on. Disable `default_ip2location` when another country source should be the only one.
- Call `Lookup(ip)` from the plugin only in lookup modes. Write `Record.Country` to `countryHeader`. The block stage reads `countryHeader`. Map errors through `banIfError`.
- Map extra headers with `requestHeaderEnrich`. Unknown keys fail `New`. Write `null` when the Record field is empty. A `country` mapping must use the same header as `countryHeader`.
- Pass the plugin `New` context into wrapper open (`openCatalogSources`). Do not pass `req.Context()`.
- File location and keep-current: see Source (`core_geoblock_database_source`). Open and field maps: see Wrapper (`core_geoblock_database_wrapper`).
- MMDB Lookup walks dotted paths from the row map (`country_code`, `country.iso_code`, …). The plugin does not parse `accountId:licenseKey`.
- `countryHeader` defaults to `X-IPCountry` when omitted. Lookup writes it; block reads it.

- Order, skipping, and the failure rule live in `dbprovider.Combined`. Set `Priority` and `FillKeys` on `Named`; do not add them to a source, and do not branch on the source type.
- A source error is dropped when another source answers, even without a country. Only when every called source fails does `banIfError` apply.
- `Provider.Lookup` takes the client request context. File sources ignore it. A canceled context ends ServeHTTP with 499 and never calls next: fail-open there would let a client skip the country rules by disconnecting.
- `http.maxIPsPerRequest` is checked before enrich (`lookupLimitIndex`, public hops only) and denies on its own. `enrich` mode cannot deny, so it looks up the hops within the limit (`enrichUpToLimit`): writing only `null` there would hide a blocked country from a later `block`. **Do not** turn it into a lookup failure: `banIfError: false` would let the client in.
- `Plugin.Lookup` can leave fields empty that no header uses, because the row that has them was not called.
- An http row that maps no key written to a header is not opened, and that is logged as a warning.

## Pattern snippet

```go
rec, err := p.Lookup(ip)
req.Header.Set("X-Geo-Country", rec.Field("country"))
```

## Key files

- `pkg/dbprovider` — `Provider`, `Combined`, `Record`, meta keys
- `pkg/dbwrappers` — `BIN`, `MMDB`, `LookupRecord`
- `pkg/geoblock/plugin.go` — `openCatalogSources`, `requestHeaderEnrich`, enrich headers
