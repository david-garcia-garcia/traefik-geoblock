## ADDED Requirements

### Requirement: localCopy false opens a dated BIN in place
`databaseSources.<name>.localCopy` SHALL default to true. When it is false on a `bin` row, initialize and every later promote or download SHALL open the dated file at its own path without writing a temp copy, and initialize SHALL open it ahead of the bundled seed. The plugin MUST NOT delete that dated file on hot-swap or Close.

#### Scenario: Dated file is opened where it is
- **WHEN** a dated BIN exists for a `bin` row with `localCopy: false`
- **AND** `defaultFile` names an existing bundled seed
- **THEN** the live path and `source_path` are that dated file

#### Scenario: Update is opened where it is
- **WHEN** a newer dated BIN replaces the live one on a row with `localCopy: false`
- **THEN** the live path is the newer dated file
- **AND** the previous dated file still exists

#### Scenario: Unreadable dated file falls back
- **WHEN** the dated BIN of a row with `localCopy: false` cannot be opened
- **THEN** initialize opens `path`, else the bundled seed

### Requirement: Temp copy logs its duration
Each successful temp copy SHALL log one info line `BIN copied` with `source_path`, `path` and `duration_ms`.

#### Scenario: Startup copy
- **WHEN** a dated BIN is copied at startup and `logLevel` is `info`
- **THEN** the log has a `BIN copied` line with `duration_ms`

### Requirement: localCopy is only valid on bin rows
Setting `localCopy` on an enabled row whose `databaseType` is not `bin` SHALL fail plugin creation.

#### Scenario: Not valid on another type
- **WHEN** an enabled `mmdb` or `http` row sets `localCopy`
- **THEN** plugin creation fails and the error names `localCopy`

## MODIFIED Requirements

### Requirement: Dated BIN initialize opens bundled seed first
When initialize would copy a dated catalog BIN and a bundled `defaultFile` exists, OpenBIN SHALL open that seed and return before the dated copy finishes. Lookups SHALL use the seed until hot-swap. The keep-current updater SHALL promote an on-disk Latest that differs from the live handle without a GET, then GET only when a URL is set and Latest is missing or older than MinAge. When the dated copy is ready, the wrapper SHALL hot-swap to that copy. When no bundled seed exists, initialize SHALL copy the dated file before return. With `localCopy: false` there is no copy, and this requirement does not apply.

#### Scenario: Seed is live before dated copy
- **WHEN** a dated catalog BIN exists on a row that keeps the copy
- **AND** defaultFile names an existing bundled seed
- **THEN** OpenBIN returns with Path equal to that seed
- **AND** LookupRecord succeeds before the dated temp copy exists

#### Scenario: No seed keeps sync dated copy
- **WHEN** a dated catalog BIN exists on a row that keeps the copy
- **AND** defaultFile is empty or not found
- **THEN** OpenBIN returns with Path a temp copy of the dated file
