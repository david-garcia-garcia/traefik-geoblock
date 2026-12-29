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

### Requirement: localCopy is only valid on bin rows
Setting `localCopy` on an enabled row whose `databaseType` is not `bin` SHALL fail plugin creation.

#### Scenario: Not valid on another type
- **WHEN** an enabled `mmdb` or `http` row sets `localCopy`
- **THEN** plugin creation fails and the error names `localCopy`
