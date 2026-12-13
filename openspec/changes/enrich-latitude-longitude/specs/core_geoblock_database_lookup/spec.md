## MODIFIED Requirements

### Requirement: MMDB Lookup decodes only mapped paths
`MMDB.LookupRecord` SHALL decode only the Field map paths. Unused MMDB keys SHALL be skipped. Each path SHALL decode as the Field's type (`string`, `uint32`, or `float64`). A `float64` path that is absent for the looked-up IP SHALL leave its Record key empty; it MUST NOT write `0`. The wrapper MUST NOT decode the whole row into `map[string]any`.

#### Scenario: Country map skips unused keys
- **WHEN** the Field map is `maxmind_country` and the file is a GeoIP2 Country MMDB
- **THEN** Lookup fills country and continent from the mapped paths
- **AND** unused locale name keys are not materialized

#### Scenario: uint32 ASN path
- **WHEN** the Field map includes `autonomous_system_number` with type `uint32` and Record key `asn`
- **THEN** Lookup decodes that path as uint32
- **AND** the Record ASN is the string form with an `AS` prefix when the number has none

#### Scenario: float64 coordinate path
- **WHEN** the Field map includes `location.latitude` with type `float64` and Record key `latitude`
- **AND** the record for the IP has that path
- **THEN** Record latitude is the decimal string of that double

#### Scenario: Absent float64 path stays empty
- **WHEN** the Field map includes a `float64` path the record for the IP does not have
- **THEN** that Record key is empty

### Requirement: BIN Lookup applies mapped Get_all columns
`BIN.LookupRecord` SHALL call `Get_all` once and SHALL copy only mapped paths onto the Record. Unused Get_all columns SHALL not be written. Path `asn` SHALL use the Get_all Asn field. Lookup MUST NOT call `Get_asn`. Paths `latitude` and `longitude` SHALL use the Get_all Latitude and Longitude fields; when both are `0` both SHALL be empty on the Record, and when only one is `0` it SHALL be written. Path `country_short` SHALL map IP2Location `-`, empty, and unavailable strings to empty on the Record through the same empty-vendor mapping as the other BIN columns. An invalid `country_short` SHALL remain a lookup error. The BIN wrapper MUST NOT write `XX`. `LookupRecord` SHALL copy the published vendor pointer once and call `Get_all` on that local. It MUST NOT take a mutex on the request path. It MUST NOT call `Get_all` on a nil receiver. A concurrent hot-swap or Close MAY leave Path, Version, or SourcePath stale relative to the handle used for `Get_all`; that inconsistency is accepted.

#### Scenario: ASN-only map does not write country
- **WHEN** the Field map is `ip2location_asn`
- **THEN** Lookup does not set country
- **AND** Record ASN is the Get_all Asn value when the file has that column

#### Scenario: BIN country miss is empty
- **WHEN** the Field map includes `country_short` and `Get_all` `country_short` is `-`
- **THEN** Record country is empty
- **AND** Combined MAY copy country from a later source

#### Scenario: BIN zero coordinate pair is empty
- **WHEN** the Field map includes `latitude` and `longitude` and `Get_all` returns `0` for both
- **THEN** Record latitude and longitude are empty

#### Scenario: Get_all uses a one-copy local handle
- **WHEN** `LookupRecord` is called on an open BIN while Close or hot-swap runs
- **THEN** `Get_all` runs at most once on one non-nil vendor handle, or `LookupRecord` returns that the BIN is not open without calling `Get_all`
- **AND** Close does not set the published pointer to nil
