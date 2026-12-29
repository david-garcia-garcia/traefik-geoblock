## MODIFIED Requirements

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
