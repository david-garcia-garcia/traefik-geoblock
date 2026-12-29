# Requirement
IssueKey: 2026-12-29-bin-local-copy-knob

## Problem
A dated BIN in `databaseAutoUpdateDir` is copied to the process temp directory before it is opened. With a very large BIN that copy is slow, and it blocks middleware creation when the row has no bundled `defaultFile`. No setting turns the copy off.

## Current (code)
- A dated BIN is copied at construction: `pkg/dbwrappers/lifecycle.go` `chooseStartupTarget`.
- Every promote or download is copied again: `pkg/dbwrappers/lifecycle.go` `hotSwap`.
- `path` and the bundled seed are opened in place: `pkg/dbwrappers/lifecycle.go` `chooseStartupTarget`.
- MMDB is read into memory and never copied: `pkg/dbwrappers/mmdb.go` `publishFile`.
- A setting to skip the copy: not found (`pkg/geoblock/config.go` `DatabaseSource`).
- The copy duration is logged only at DEBUG: `pkg/dbwrappers/lifecycle.go` `createLocalCopy`.

## Desired
- `databaseSources.<name>.localCopy`, a boolean, default `true` (today's behavior).
- `localCopy: false` on a `bin` row opens the dated BIN where it is, at startup and on every update.
- Added in chat during the run: when the copy is made, an INFO log line says how long it took.

## Affected
- `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`
- `pkg/dbwrappers/bin.go`, `pkg/dbwrappers/lifecycle.go`
- `docs/configuration.md`, `docs/databases.md`

## Out of scope
- Making the copy itself faster, or moving it to another directory.
- Changing how MMDB is loaded.

## Unknowns
- Whether anything in the plugin rewrites or deletes a dated file that is being served.
- What `localCopy` means on `mmdb` and `http` rows.
- Whether the bundled seed should still go first when there is no copy to wait for.

## Tensions
- none
