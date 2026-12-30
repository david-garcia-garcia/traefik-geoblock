## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: Init and hot-swap log size_bytes
Each `BIN opened` line SHALL include `size_bytes` equal to the byte length of the opened file.

#### Scenario: Init logs opened file size
- **WHEN** a BIN is opened
- **THEN** its `BIN opened` line includes `size_bytes` equal to that opened file’s size

#### Scenario: Hot-swap logs opened file size
- **WHEN** a BIN hot-swaps to a new file
- **THEN** its `BIN opened` line includes `size_bytes` equal to that new opened file’s size

### Requirement: BIN wrapper logger uses owner_plugin
When the plugin opens a BIN wrapper, the wrapper logger SHALL include `owner_plugin` set to that middleware name and MUST NOT include `plugin`. `owner_plugin` is the middleware that created this singleton, not a claim that later binders are excluded.

#### Scenario: First middleware is owner_plugin
- **WHEN** plugin `New` for middleware `traefik-geoblock@kubernetescrd` opens a BIN
- **THEN** `BIN opened` includes `owner_plugin=traefik-geoblock@kubernetescrd`
- **AND** that line does not include `plugin=`

## REMOVED Requirements

### Requirement: Dated BIN initialize opens bundled seed first
**Reason**: `deferred` starts at once from the downloaded file, so lookups need not go through older bundled data.
**Migration**: None.

### Requirement: localCopy false opens a dated BIN in place
**Reason**: Replaced by `copy: none`.
**Migration**: Replace `localCopy: false` with `copy: none`.

### Requirement: localCopy is only valid on bin rows
**Reason**: `localCopy` no longer exists. The same rule holds for `copy`.
**Migration**: None.

### Requirement: Init and hot-swap log source_path and the opened path
**Reason**: It described the seed-first start and log messages that no longer exist. "Each published BIN logs its paths and reason" replaces it.
**Migration**: None.
