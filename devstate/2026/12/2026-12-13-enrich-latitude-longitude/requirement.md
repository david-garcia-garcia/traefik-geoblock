# Requirement
IssueKey: 2026-12-13-enrich-latitude-longitude

Source: chat ask (issueHost `local`). The human pointed at fork commit
`YojanaSolutionsInc/traefik-geoblock@df6d090` ("feat(geo): add latitude/longitude enrich keys")
and asked to support the same purpose here. The ask is the concept, not that code.

## Problem

`requestHeaderEnrich` can only write `country`, `country_name`, `continent`, `continent_code`,
`region`, `city`, `isp`, `domain` and `asn`. Operators whose database carries coordinates
(MaxMind/GeoLite2 City and Enterprise, IPinfo Core/Plus, IP2Location packages with lat/long)
cannot forward the client's latitude and longitude to the backend as request headers.

## Current (code)

- Record keys and the enrich allow-list: `pkg/dbprovider/provider.go` (`MetaKeys`, `Record`, `Field`, `Set`, `FillEmpty`, `KnownMetaKey`). No coordinate keys.
- MMDB scalar types on a catalog field: `pkg/dbwrappers/fields.go` (`FieldTypeString`, `FieldTypeUint32`; `normalizeFieldType` rejects anything else).
- MMDB decode dest per field type: `pkg/dbwrappers/mmdb_extract.go` (`destType`: `uint32` or `string`).
- MMDB presets: `pkg/dbwrappers/presets_mmdb.go` (`maxmind_city`, `maxmind_enterprise`, `ipinfo_core`, `ipinfo_plus`) map no coordinate paths.
- IP2Location BIN columns: `pkg/dbwrappers/bin.go` (`binColumn`) reads no coordinate column. Presets: `pkg/dbwrappers/presets_bin.go` (`ip2locMap`) has no coordinate flag.
- Enrich config comment: `pkg/geoblock/config.go` (`RequestHeaderEnrich`).
- Usage docs listing the keys: `README.md` (`fieldsPreconfigured` section, enrich example), `docs/fields-preconfigured.md`.

## Desired

1. `latitude` and `longitude` are Record keys accepted by `requestHeaderEnrich`.
2. Presets for databases that carry coordinates fill those keys (MaxMind City / Enterprise, IPinfo Core / Plus, IP2Location packages that have lat/long).
3. A hand-written `fields` map can point an MMDB path at `latitude` / `longitude`.
4. An IP with no coordinates writes the usual empty value (`null` alias), not a fake coordinate.
5. Docs list the new keys.

## Affected

- `pkg/dbprovider/provider.go`
- `pkg/dbwrappers/` (fields, MMDB extract, BIN column, presets)
- `pkg/geoblock/config.go` (comment)
- `README.md`, `docs/fields-preconfigured.md`

## Out of scope

- Using coordinates in allow/block decisions (distance, radius, bounding boxes).
- Other unused vendor columns (postal code, timezone, accuracy radius, privacy flags).
- Changing how existing keys are formatted.

## Unknowns

- MMDB storage type of IPinfo Core/Plus `latitude` / `longitude` (double vs string). Research notes list them as FLOAT in the schema, but the sample probe in `knowledge/research/ext_ipinfo_core-plus-fields/.sources/ipinfo_core_sample.mmdb-probe.md` does not record the decoded Go type.
- What a typed MMDB leaf decodes to when the path is absent for an IP (zero value vs absent), and what the decoder does when the stored type does not match the leaf type.
- Which IP2Location DB codes carry coordinates (vendor `latitude_position` table in `vendor/github.com/ip2location/ip2location-go/v9/ip2location.go` is the candidate authority).
- Number formatting for header values (precision, `-0`, exponent form).

## Tensions

- The fork maps IP2Location coordinates on every package that has a city column. City packages without coordinates (DB3, DB4, DB7 per the vendor table) would then rely on a runtime zero guard, not on the preset.
- The fork writes a typed `float64` leaf for MMDB coordinates. A zero-valued leaf for an absent path would stringify as `0` (a fake coordinate) unless absence is detected.
