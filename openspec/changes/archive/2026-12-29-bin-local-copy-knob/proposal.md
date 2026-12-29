## Why

A downloaded BIN is copied to the temp directory before it is opened. With a very large BIN that copy is slow, and it blocks middleware creation when the row has no bundled file. An operator cannot turn it off.

## What Changes

- `databaseSources.<name>.localCopy` on `bin` rows. Default `true`: today's behavior.
- `false` opens the dated BIN where it is, at startup and on every update. The bundled file does not go first.
- `localCopy` on an enabled `mmdb` or `http` row fails plugin creation.
- `BIN copied`, with the time the copy took, is logged at `info` instead of `debug`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `core_geoblock_database_bin-copy`: the copy becomes optional per row.

## Impact

- `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`, `pkg/dbwrappers/`, `docs/`
- **Operators:** a new key only. Existing configs behave the same.
