## Why

A very large BIN forces a choice today: wait for its temp copy at startup, or set `localCopy: false` and read it where it is stored on every lookup. On a network volume the second one is slow for good.

## What Changes

- `databaseSources.<name>.copy` on `bin` rows: `none`, `copy` or `deferred`.
- `deferred` opens the stored file at startup and changes to the temp copy once it is written. It is the default for a downloaded BIN.
- `copy` or `deferred` also copies a file in `path`. With `copy` omitted, `path` is still opened in place.
- A downloaded BIN goes ahead of the bundled one in every mode. The bundled file is the fallback.
- A failed copy is tried again at the next daily check.
- **BREAKING**: `localCopy` is removed. `localCopy: false` is `copy: none`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `core_geoblock_database_bin-copy`: when a BIN is copied, and which file answers meanwhile.

## Impact

- `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`, `pkg/dbwrappers/`, `pkg/dbsource/updater.go`, `docs/`
- **Operators:** rows with `localCopy` must change to `copy`. Other rows start from the stored download instead of the bundled file or the copy.
