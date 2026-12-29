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
Lookup SHALL visit enabled sources in priority order (`Source priority`). For each meta key, the first non-empty value wins. A later source MUST NOT overwrite a non-empty value. An `http` source SHALL be called only while at least one Record key that it maps and that the middleware writes to a header is still empty; an `http` row with no such key SHALL NOT be opened and SHALL be logged as a warning. A source that returns an error SHALL be skipped for that IP. If every called source errors, Lookup SHALL return an error. If an `http` source that maps `country` errors and the merged country is empty, Lookup SHALL return that error. Column sets SHALL come from that row's Field map (preset or operator `fields`).

#### Scenario: Two sources fill different keys
- **WHEN** enabled sources are `default_ip2location` (`fieldsPreconfigured` `ip2location_lite`) and `asnlite` (`fieldsPreconfigured` `ip2location_asn`)
- **AND** geo lookup returns country `US` and ASN lookup returns `AS15169`
- **THEN** the merged Record country is `US`
- **AND** the merged Record ASN is `AS15169`

#### Scenario: First key wins country
- **WHEN** enabled sources `a_maxmind` and `b_ipinfo` have the same priority and both return a country
- **THEN** the merged country is the MaxMind value (`a_maxmind` sorts first)

#### Scenario: HTTP source is skipped
- **WHEN** a local source returned a country and a later `http` source maps only `country`
- **THEN** the service receives no request

#### Scenario: HTTP failure with no country
- **WHEN** the local source has no country for the IP and the `http` source that maps `country` fails
- **THEN** Lookup returns an error and `banIfError` applies

## ADDED Requirements

### Requirement: Source priority
A row MAY set an integer `priority`. A higher priority SHALL be visited first. Equal priorities SHALL be visited in lexicographic catalog-key order. An omitted priority SHALL be `0` for `bin` and `mmdb` rows and `-100` for `http` rows.

#### Scenario: Higher priority wins
- **WHEN** enabled sources `a` (priority omitted) and `z` (priority `10`) both return a country
- **THEN** the merged country is the value from `z`

#### Scenario: HTTP row goes last by default
- **WHEN** an `http` row `api` and a `bin` row `local` omit `priority`
- **THEN** `local` is visited before `api`
