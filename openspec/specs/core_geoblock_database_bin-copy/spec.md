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

### Requirement: BIN wrapper logger uses owner_plugin
When the plugin opens a BIN wrapper, the wrapper logger SHALL include `owner_plugin` set to that middleware name and MUST NOT include `plugin`. `owner_plugin` is the middleware that created this singleton, not a claim that later binders are excluded.

#### Scenario: First middleware is owner_plugin
- **WHEN** plugin `New` for middleware `traefik-geoblock@kubernetescrd` opens a BIN
- **THEN** `BIN opened` includes `owner_plugin=traefik-geoblock@kubernetescrd`
- **AND** that line does not include `plugin=`

### Requirement: Init and hot-swap log size_bytes
Each `BIN opened` line SHALL include `size_bytes` equal to the byte length of the opened file.

#### Scenario: Init logs opened file size
- **WHEN** a BIN is opened
- **THEN** its `BIN opened` line includes `size_bytes` equal to that opened file’s size

#### Scenario: Hot-swap logs opened file size
- **WHEN** a BIN hot-swaps to a new file
- **THEN** its `BIN opened` line includes `size_bytes` equal to that new opened file’s size

### Requirement: Copies stay out of the page cache
Storing a downloaded dated file and writing the temp copy SHALL bypass the page cache on both sides where the platform and filesystem allow it, and SHALL otherwise fall back to a buffered copy without failing.

#### Scenario: Copy is identical
- **WHEN** a dated BIN is copied
- **THEN** the temp copy has the same bytes as the dated file

### Requirement: Temp copy logs its duration
Each successful temp copy SHALL log one info line `BIN copied` with `source_path`, `path` and `duration_ms`.

#### Scenario: Startup copy
- **WHEN** a dated BIN is copied at startup and `logLevel` is `info`
- **THEN** the log has a `BIN copied` line with `duration_ms`

### Requirement: copy chooses when a BIN is copied
`databaseSources.<name>.copy` on a `bin` row SHALL accept `none`, `copy` and `deferred`, without regard to case. Omitted SHALL behave as `deferred` for a dated catalog file, and SHALL NOT copy a file in `path`. `copy` and `deferred` SHALL also copy a file in `path`. The bundled file SHALL NOT be copied in any mode. The plugin MUST NOT delete a dated file or a `path` file on a swap or on Close.

#### Scenario: none opens the stored file for good
- **WHEN** a dated BIN exists, or a newer one is stored later, on a row with `copy: none`
- **THEN** the live path is that dated file and no temp copy is written

#### Scenario: copy waits at startup
- **WHEN** a dated BIN exists on a row with `copy: copy`
- **THEN** plugin creation returns with the temp copy as the live path

#### Scenario: path is copied only on request
- **WHEN** a row has a file in `path` and no dated BIN
- **THEN** the live path ends up being a temp copy with `copy` or `deferred`
- **AND** it stays the `path` file with `none` or with `copy` omitted

### Requirement: Deferred copy starts from the stored file
With `deferred`, plugin creation SHALL open the stored file without waiting for its copy, and lookups SHALL use it until the copy is written. The wrapper SHALL then hot-swap to the copy and log `BIN opened` with `reason=copy`. A lookup already in the replaced handle SHALL still be answered.

#### Scenario: Stored file answers before the copy
- **WHEN** a dated BIN exists and its copy is not written yet
- **THEN** the live path and `source_path` are the dated file, and lookups succeed

#### Scenario: Copy takes over
- **WHEN** the copy is written
- **THEN** the live path is the temp copy and `source_path` is still the dated file

#### Scenario: Close during the copy
- **WHEN** the wrapper is closed before the copy is written
- **THEN** no temp copy remains and lookups fail

### Requirement: A failed copy is tried again
When the copy of the live file fails, the wrapper SHALL keep reading the stored file, log a warning, leave no partial copy, and try again at the next keep-current pass. This SHALL apply to `copy` and `deferred`. When the copy of a newly stored file fails, or no database is open yet, the wrapper SHALL open that stored file in place and leave its copy pending.

#### Scenario: Copy succeeds on a later pass
- **WHEN** the first copy fails and a later pass can write it
- **THEN** lookups succeed all along and the live path becomes the temp copy

#### Scenario: First download
- **WHEN** the first dated BIN arrives on a row with no database open
- **THEN** lookups use the stored file at once, and its copy when it is written

### Requirement: Dated BIN opens ahead of the bundled file
In every copy mode, initialize SHALL open a dated BIN, or its copy, ahead of the bundled `defaultFile`. When the dated BIN cannot be opened, initialize SHALL open `path`, else the bundled file.

#### Scenario: Bundled file does not go first
- **WHEN** a dated BIN and a bundled `defaultFile` both exist
- **THEN** the first `BIN opened` line has `source_path` equal to the dated BIN

#### Scenario: Unreadable dated file falls back
- **WHEN** the dated BIN cannot be opened
- **THEN** initialize opens `path`, else the bundled file

### Requirement: copy is only valid on bin rows
Setting `copy` on an enabled row whose `databaseType` is not `bin`, or to an unknown value, SHALL fail plugin creation with an error that names `copy`.

#### Scenario: Not valid on another type
- **WHEN** an enabled `mmdb` or `http` row sets `copy`
- **THEN** plugin creation fails and the error names `copy`

### Requirement: Each published BIN logs its paths and reason
Each published BIN SHALL log one `BIN opened` line with `path` (the file the SDK opened), `source_path` (the file that handle was taken from) and `reason`. When no copy is made, `source_path` SHALL equal `path`.

#### Scenario: Startup with copy logs the temp copy
- **WHEN** a dated BIN is opened with `copy: copy` and the copy succeeds
- **THEN** the line has `source_path` equal to that dated file and `path` equal to the temp copy

#### Scenario: Deferred logs both handles
- **WHEN** a dated BIN is opened with `deferred`
- **THEN** a line with `reason=init` has `path` equal to `source_path`
- **AND** after the copy, a line with `reason=copy` has the temp copy as `path` and the same `source_path`
