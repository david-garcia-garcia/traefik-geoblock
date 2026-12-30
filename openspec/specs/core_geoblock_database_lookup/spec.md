## Purpose

Defines how the plugin looks up geo fields for an IP from enabled catalog sources so initialization, country lookup, and auto-update are not tied to one vendor at the plugin boundary. Enabled catalog rows open as BIN or MMDB wrappers and fill one Record.

## Requirements

### Requirement: Plugin looks up country through merged catalog sources
When `mode` is `enrich` or `enrichandblock`, the plugin SHALL obtain the country for an IP from the merged enabled catalog sources and SHALL write it to `countryHeader`. It MUST NOT call a vendor SDK type from the request path. The block stage SHALL use the `countryHeader` value for country allow/block, not the lookup `Record` directly. A failed lookup SHALL surface as an error to the existing `banIfError` / allow-on-error behavior. When `mode` is `block` or `disabled`, the plugin MUST NOT look up through catalog sources.

#### Scenario: Public IP lookup
- **WHEN** `mode` is `enrichandblock` and the plugin checks a public IP
- **THEN** it asks the merged sources for a country code
- **AND** it writes that code to `countryHeader`
- **AND** country allow/block reads `countryHeader`

#### Scenario: Lookup error
- **WHEN** every enabled source returns an error for an IP
- **THEN** the plugin applies the existing `banIfError` rule for that IP

#### Scenario: Block mode has no lookup
- **WHEN** `mode` is `block`
- **THEN** the plugin does not call source Lookup

### Requirement: Lookup opens enabled catalog rows
Creating the plugin SHALL open enabled `databaseSources` rows. Config MUST NOT expose `databaseProvider` or `vendor`. An enabled row SHALL open as BIN when `databaseType` is `bin`, as MMDB when `databaseType` is `mmdb`, and as an HTTP source when `databaseType` is `http`. Lookup SHALL call `LookupRecord(ip, fields)` with that row's Field map.

#### Scenario: Default sources
- **WHEN** the plugin is created with empty `databaseSources` and `mode` is `enrichandblock`
- **THEN** the open source is `default_ip2location`

#### Scenario: Explicit IPinfo row
- **WHEN** an enabled catalog row has `databaseType` `mmdb` and `fieldsPreconfigured` `ipinfo_lite`
- **THEN** that row is opened through the MMDB wrapper with the IPinfo Lite Field map

#### Scenario: Explicit MaxMind row
- **WHEN** an enabled catalog row has `databaseType` `mmdb` and `fieldsPreconfigured` `maxmind_country`
- **THEN** that row is opened through the MMDB wrapper with the MaxMind Country Field map

#### Scenario: HTTP row
- **WHEN** an enabled catalog row has `databaseType` `http`
- **THEN** that row looks IPs up as specified in `core_geoblock_database_http-lookup`

### Requirement: Field maps live on the format wrapper
Field maps and named presets SHALL live in `pkg/dbwrappers`. Open and hot-swap SHALL live in `pkg/dbwrappers`. Database file GET and Resolve SHALL stay in `pkg/dbsource`; the per-IP GET of an `http` row SHALL live in `pkg/dbwrappers`. Shipped seed filenames and reserved download URLs SHALL live on catalog insert. The tree MUST NOT keep a vendor package or hidden IPinfo/GeoIP2 record types that only wrap Lookup. The plugin MUST NOT type-assert a format wrapper to read source state.

#### Scenario: Implemented formats
- **WHEN** this change ships
- **THEN** BIN `LookupRecord` exists
- **AND** MMDB `LookupRecord` exists

#### Scenario: Plugin does not use a wrapper type
- **WHEN** the plugin looks up a public IP
- **THEN** it calls merged source Lookup only
- **AND** it does not type-assert a BIN or MMDB wrapper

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

### Requirement: Open and hot-swap are per format
The format-wrapper package SHALL expose one BIN wrapper and one MMDB wrapper. IPinfo and MaxMind files SHALL open through the MMDB wrapper. IP2Location geo and ASN files SHALL open through the BIN wrapper (one instance per catalog row). The same wrapper configuration SHALL share one open file and one download ticker. Closing the merged Lookup MUST NOT close that shared wrapper.

#### Scenario: IPinfo and MaxMind share the MMDB wrapper
- **WHEN** an enabled row has `databaseType` `mmdb`
- **THEN** that file is opened through the shared MMDB wrapper

#### Scenario: IP2Location uses one BIN wrapper per row
- **WHEN** enabled rows have `databaseType` `bin` with `fieldsPreconfigured` `ip2location_lite` and `ip2location_asn`
- **THEN** each row is opened through the shared BIN wrapper
- **AND** merge maps geo fields plus ASN onto one Record

#### Scenario: Same config shares one wrapper
- **WHEN** two plugin instances are created with the same enabled catalog rows
- **THEN** both Lookups succeed
- **AND** closing one merged Lookup does not make the other Lookup fail

### Requirement: A bin row may keep lookups in memory
`databaseSources.<name>.cacheMaxEntries` SHALL default to 0, which is no cache. When it is positive on a `bin` row, the plugin SHALL keep up to that many lookups by IP and evict the least recently used one. Middlewares that share the BIN with the same fields and size SHALL share the cache. A cache that no middleware uses SHALL be released after grace, also while its BIN stays open. A lookup answered by a replaced file MUST NOT be served after a hot-swap. Errors MUST NOT be kept. Creation SHALL fail when the value is negative, or not 0 on a row that is not `bin`.

#### Scenario: Repeated IP
- **WHEN** the same IP is looked up twice on a `bin` row with `cacheMaxEntries: 100000`
- **THEN** the second lookup does not read the file

#### Scenario: New file
- **WHEN** a newer BIN replaces the live one
- **THEN** the next lookup of a kept IP reads the newer file

#### Scenario: Size changed in a reload
- **WHEN** no middleware uses a cache any more and another one keeps its BIN open
- **THEN** that cache is released after grace
- **AND** the BIN is not opened again

#### Scenario: Other database type
- **WHEN** `cacheMaxEntries` is 100000 on an `mmdb` or `http` row
- **THEN** creation fails with an error that names `cacheMaxEntries`
