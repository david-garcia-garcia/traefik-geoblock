## MODIFIED Requirements

### Requirement: Field values name a Record key and MMDB scalar type
`fields` SHALL map on-disk path to a Field: Record key plus MMDB scalar type. A YAML value MAY be the Record key string (type `string`) or `{ key, type }` with `type` `string`, `uint32`, or `float64`. Empty `type` SHALL be `string`. Unknown Record keys or unknown types SHALL fail plugin creation. Type SHALL NOT be inferred from the Record key. The `maxmind_asn` preset SHALL set `autonomous_system_number` to type `uint32`. IPinfo `asn` SHALL stay type `string`. BIN Lookup SHALL ignore type (columns are strings).

#### Scenario: Shorthand field is string
- **WHEN** an enabled row sets `fields.country_code` to `country`
- **THEN** plugin creation succeeds
- **AND** that path decodes as an MMDB string

#### Scenario: Object field sets uint32
- **WHEN** an enabled row sets `fields.autonomous_system_number` to `{ key: asn, type: uint32 }`
- **THEN** plugin creation succeeds
- **AND** that path decodes as an MMDB uint32

#### Scenario: Object field sets float64
- **WHEN** an enabled row sets `fields.location.latitude` to `{ key: latitude, type: float64 }`
- **THEN** plugin creation succeeds
- **AND** that path decodes as an MMDB double

#### Scenario: Unknown field type fails
- **WHEN** an enabled row sets a field `type` to `int32`
- **THEN** plugin creation fails

## ADDED Requirements

### Requirement: Coordinate Record keys
The Record SHALL have keys `latitude` and `longitude`. `requestHeaderEnrich` and `fields` SHALL accept them. A coordinate SHALL be written as the shortest decimal that round-trips the stored value, without exponent form. An IP with no coordinate in the merged sources SHALL leave the key empty, so `requestHeaderEnrich` writes `null`. Merge SHALL fill each coordinate key on its own.

#### Scenario: City preset forwards coordinates
- **WHEN** an enabled row uses `fieldsPreconfigured` `maxmind_city` and `requestHeaderEnrich` maps `X-Geo-Latitude` to `latitude`
- **AND** the MMDB record for the client IP has `location.latitude` `51.5142`
- **THEN** the request carries `X-Geo-Latitude: 51.5142`

#### Scenario: Missing coordinate is null
- **WHEN** `requestHeaderEnrich` maps a header to `longitude`
- **AND** no enabled source returns a longitude for the client IP
- **THEN** the request carries that header with value `null`

### Requirement: Coordinate presets
`maxmind_city` and `maxmind_enterprise` (and their aliases) SHALL map `location.latitude` and `location.longitude` with type `float64`. `ipinfo_core` and `ipinfo_plus` SHALL map flat `latitude` and `longitude` with type `float64`. IP2Location BIN presets SHALL map columns `latitude` and `longitude` only on packages whose vendor table has them (DB5, DB6, DB8, DB9, DB10, DB11–DB26; LITE DB5, DB6, DB8, DB9, DB10, DB11) and on the generic `ip2location`. Other presets SHALL NOT map coordinates.

#### Scenario: IPinfo Core preset names coordinates
- **WHEN** `fieldsPreconfigured` is `ipinfo_core`
- **THEN** the Field map has `latitude` and `longitude` with type `float64`

#### Scenario: Country and Lite presets have no coordinates
- **WHEN** `fieldsPreconfigured` is `maxmind_country`, `ipinfo_lite`, or `ip2location_lite`
- **THEN** the Field map has no coordinate path

#### Scenario: IP2Location package without coordinates
- **WHEN** a BIN row uses `fieldsPreconfigured` `ip2location_db3`
- **THEN** its Field map has no `latitude` or `longitude` path
