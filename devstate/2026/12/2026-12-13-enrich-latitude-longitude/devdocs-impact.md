# Devdocs impact
change: enrich-latitude-longitude
## Units
- Lookup (Record keys written by `requestHeaderEnrich`) — subsystem — `pkg/dbprovider/provider.go`; spec `Coordinate Record keys`
- Source catalog Field types — subsystem — `pkg/dbwrappers/fields.go`; spec `Field values name a Record key and MMDB scalar type`
- Wrapper MMDB decode and BIN columns — subsystem — `pkg/dbwrappers/mmdb_extract.go`, `pkg/dbwrappers/bin.go`; spec `MMDB Lookup decodes only mapped paths`, `BIN Lookup applies mapped Get_all columns`
- Test harness fixtures — pattern — `testdata/GeoIP2-City-Test.mmdb`, `/geocity`
## Findings
- [x] stale-usage  Lookup — `core_geoblock_database_lookup` lists nine Record keys and MMDB types `string` / `uint32` only
- [x] stale-usage  Source catalog — `core_geoblock_database_source` Field-value Language lists `string` / `uint32` only
- [x] stale-usage  Wrapper — `core_geoblock_database_wrapper` overview names decode types `string` / `uint32` only; no BIN coordinate rule
- [x] stale-usage  Test harness — `core_geoblock_test-harness` Gotchas do not name the City test file or `/geocity` IPs
