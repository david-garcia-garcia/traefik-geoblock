## Purpose

Names the BIN temp copy so an operator can join `/tmp` to a catalog key, and logs both the opened file and the catalog/seed file it was copied from, plus which middleware created the shared wrapper.

## Requirements

### Requirement: Temp copy basename includes format, catalog key, and Unix nanosecond
When BIN initialize or hot-swap copies a catalog or seed file into the process temp directory, the copy basename SHALL be `bin_<catalogKey>_<unixNano>.BIN`. `catalogKey` SHALL be the `databaseSources` map key with runes outside `[A-Za-z0-9._-]` replaced by `_`. When that key is empty, the basename SHALL be `bin_<unixNano>.BIN`. The prefix `IP2LOCATION_` and a wall-clock date-time-nanosecond triple MUST NOT be used.

#### Scenario: Dated catalog copy uses catalog key
- **WHEN** a BIN is opened for catalog key `paid` from a dated catalog file
- **AND** the local copy succeeds
- **THEN** the opened file basename matches `bin_paid_<digits>.BIN`

#### Scenario: Unsafe catalog key is sanitized
- **WHEN** a BIN is opened for catalog key `paid/prod`
- **AND** the local copy succeeds
- **THEN** the opened file basename matches `bin_paid_prod_<digits>.BIN`

### Requirement: Init and hot-swap log source_path and the opened path
`BIN initialized` SHALL include `path` (the file the SDK opened) and `source_path` (the file that handle was taken from). When no copy is made, `source_path` MAY equal `path`. `BIN hot-swapped` SHALL include `new_path` (the new opened file) and `source_path` (the new catalog or seed file).

#### Scenario: Init without a bundled seed copies dated first
- **WHEN** a BIN is opened from a dated catalog file
- **AND** no bundled defaultFile exists
- **AND** the local copy succeeds
- **THEN** the `BIN initialized` line includes `source_path` equal to that dated file
- **AND** `path` is the temp copy

#### Scenario: Seed-first init then swap logs dated on hot-swap
- **WHEN** a BIN is opened from a dated catalog file
- **AND** a bundled defaultFile exists
- **THEN** `BIN initialized` has `path` and `source_path` equal to that seed
- **AND** after the dated copy, `BIN hot-swapped` has `source_path` equal to the dated file
- **AND** `new_path` is the temp copy

### Requirement: BIN wrapper logger uses owner_plugin
When the plugin opens a BIN wrapper, the wrapper logger SHALL include `owner_plugin` set to that middleware name and MUST NOT include `plugin`. `owner_plugin` is the middleware that created this singleton, not a claim that later binders are excluded.

#### Scenario: First middleware is owner_plugin
- **WHEN** plugin `New` for middleware `traefik-geoblock@kubernetescrd` opens a BIN
- **THEN** `BIN initialized` includes `owner_plugin=traefik-geoblock@kubernetescrd`
- **AND** that line does not include `plugin=`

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

### Requirement: Init and hot-swap log size_bytes
`BIN initialized` and `BIN hot-swapped` SHALL include `size_bytes` equal to the byte length of the opened file.

#### Scenario: Init logs opened file size
- **WHEN** a BIN is opened
- **THEN** `BIN initialized` includes `size_bytes` equal to that opened file’s size

#### Scenario: Hot-swap logs opened file size
- **WHEN** a BIN hot-swaps to a new file
- **THEN** `BIN hot-swapped` includes `size_bytes` equal to that new opened file’s size

### Requirement: Copies stay out of the page cache
Storing a downloaded dated file and writing the temp copy SHALL bypass the page cache on both sides where the platform and filesystem allow it, and SHALL otherwise fall back to a buffered copy without failing.

#### Scenario: Copy is identical
- **WHEN** a dated BIN is copied
- **THEN** the temp copy has the same bytes as the dated file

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
