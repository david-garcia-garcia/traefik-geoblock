# Devdocs impact
change: bin-copy-modes

## Units
- Lifecycle — subsystem — pkg/dbwrappers/lifecycle.go
- Updater — subsystem — pkg/dbsource/updater.go
- Copy mode — subsystem — pkg/dbwrappers/copymode.go

## Findings
- [x] language-gap  Copy mode — `core_geoblock_database_wrapper` had no term
- [x] stale-usage  Lifecycle — `core_geoblock_database_wrapper` described seed first and `localCopy`
- [x] stale-usage  Updater — `core_geoblock_database_source` did not know `afterPass`
- [x] stale-usage  Lifecycle — `core_geoblock_test-harness` named the `/localcopy` route
