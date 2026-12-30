# Requirement
IssueKey: 2026-12-30-bin-copy-modes

## Problem
With a very large BIN the temp copy blocks middleware creation, so Traefik starts slowly. Turning the copy off with `localCopy: false` starts at once, but every lookup then reads the file where it is stored, which is slow on a network volume. There is no way to have both.

## Current (code)
- With no bundled `defaultFile`, construction waits for the copy of a dated BIN: `pkg/dbwrappers/lifecycle.go` `chooseStartupTarget`.
- With one, the bundled database answers until the dated copy is ready: `pkg/dbwrappers/lifecycle.go` `chooseStartupTarget` (`seedFirst`).
- `localCopy: false` opens the dated file in place for good: `pkg/geoblock/config.go` `DatabaseSource.LocalCopy`, released in v1.3.0-beta.2.
- A file in `path` is always opened in place: `pkg/dbwrappers/lifecycle.go` `chooseStartupTarget`.
- When the startup copy fails, the stored file is opened and the copy is never tried again: `pkg/dbwrappers/lifecycle.go` `chooseStartupTarget`.
- Opening in place first and changing to a copy later: not found.

## Desired
1. `databaseSources.<name>.copy` on a `bin` row: `none`, `copy` or `deferred`.
2. `none` opens the file where it is and never copies it.
3. `copy` waits for the copy at startup, then reads the copy.
4. `deferred` opens the stored file at startup and changes to the copy when it is ready.
5. Omitted is `deferred` for a downloaded BIN. A file in `path` is copied only when `copy` or `deferred` is set.
6. The downloaded BIN goes ahead of the bundled one, which stays as the fallback when the download cannot be opened.
7. A failed copy logs a warning, the original stays in use, and the copy is tried again at the next check.
8. `localCopy` is removed. Breaking is accepted.
9. Tests and documentation.

## Affected
- `pkg/geoblock/config.go`, `pkg/geoblock/plugin.go`
- `pkg/dbwrappers/bin.go`, `pkg/dbwrappers/mmdb.go`, `pkg/dbwrappers/lifecycle.go`
- `docs/configuration.md`, `docs/databases.md`, `docker-compose.yml`, `scripts/integration-tests.Tests.ps1`

## Out of scope
- The startup time of MMDB, which is read whole into memory.
- Making the copy faster, or choosing its directory.
- Writing a download under a temporary name and renaming it (several instances on one volume can see a partial file).

## Unknowns
- Which goroutine runs the deferred copy, so it does not overlap a swap and Close still joins it.
- What starts that work when a `path` row has no `databaseAutoUpdateDir`.
- What happens to a config that still has `localCopy`.

## Tensions
- none
