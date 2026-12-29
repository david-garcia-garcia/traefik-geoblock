## MODIFIED Requirements

### Requirement: Catalog rows are the lookup sources
When `mode` is `enrich` or `enrichandblock`, the plugin SHALL open every `databaseSources` row that is enabled and SHALL merge their Lookups into one Record. Config MUST NOT expose `databaseProvider`, `vendor`, `ip2location_source_geo`, `ip2location_source_asn`, `ipinfo_source`, or `maxmind_source`. An enabled row MUST set `databaseType` to `bin`, `mmdb`, or `http`. Unknown or empty `databaseType` on an enabled row SHALL fail plugin creation.

#### Scenario: Empty lookup config opens default IP2Location
- **WHEN** `mode` is `enrichandblock` and the operator did not set `databaseSources`
- **THEN** plugin creation opens `default_ip2location`
- **AND** does not open `default_ipinfo`, `default_maxmind`, or `default_geolite`

#### Scenario: Unknown databaseType fails
- **WHEN** an enabled catalog row sets `databaseType` to `csv`
- **THEN** plugin creation fails

### Requirement: Merge fills empty keys only
Lookup SHALL visit enabled sources in priority order (`Source priority`). For each meta key, the first non-empty value wins. A later source MUST NOT overwrite a non-empty value. A source of any type that maps at least one Record key the middleware writes to a header SHALL be called only while one of those keys is still empty. An `http` row that maps no such key SHALL NOT be opened and SHALL be logged as a warning. A source that returns an error SHALL be skipped for that IP. If every called source errors, Lookup SHALL return an error. Column sets SHALL come from that row's Field map (preset or operator `fields`).

#### Scenario: Two sources fill different keys
- **WHEN** enabled sources are `default_ip2location` (`fieldsPreconfigured` `ip2location_lite`) and `asnlite` (`fieldsPreconfigured` `ip2location_asn`)
- **AND** geo lookup returns country `US` and ASN lookup returns `AS15169`
- **THEN** the merged Record country is `US`
- **AND** the merged Record ASN is `AS15169`

#### Scenario: First key wins country
- **WHEN** enabled sources `a_maxmind` and `b_ipinfo` have the same priority and both return a country
- **THEN** the merged country is the MaxMind value (`a_maxmind` sorts first)

#### Scenario: Source with nothing left to fill is skipped
- **WHEN** a source returned a country and a source with a lower priority maps only `country`
- **THEN** the second source is not called, whatever its `databaseType`

#### Scenario: One source fails and another answers
- **WHEN** a `bin` source answers without a country and the `http` source fails
- **THEN** Lookup succeeds with an empty country

## ADDED Requirements

### Requirement: Source priority
A row MAY set an integer `priority`. A higher priority SHALL be visited first. Equal priorities SHALL be visited in lexicographic catalog-key order. An omitted priority SHALL be `0` for every `databaseType`.

#### Scenario: Higher priority wins
- **WHEN** enabled sources `a` (priority omitted) and `z` (priority `10`) both return a country
- **THEN** the merged country is the value from `z`

#### Scenario: Omitted priority does not depend on the type
- **WHEN** an `http` row `api` and a `bin` row `local` omit `priority`
- **THEN** `api` is visited before `local`, because its key sorts first
