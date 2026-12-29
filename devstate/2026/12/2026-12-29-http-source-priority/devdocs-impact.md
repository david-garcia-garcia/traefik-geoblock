# Devdocs impact
change: http-source-priority

## Units
- Lookup merge (priority, remote sources) — subsystem — `pkg/dbprovider/combine.go`
- HTTPSource — subsystem — `pkg/dbwrappers/http.go`
- Test harness route `/httpsource` — pattern — `docker-compose.yml`

## Findings
- [x] language-gap  Priority, Remote source — `core_geoblock_database_lookup`
- [x] language-gap  HTTPSource — `core_geoblock_database_wrapper`
- [x] stale-usage  Source — `core_geoblock_database_source` read as if every row were a file
- [x] stale-usage  Test harness — `core_geoblock_test-harness` did not name the fake lookup service
