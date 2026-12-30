# Explore
## Concepts
- `lifecycle` (`pkg/dbwrappers/lifecycle.go`): decides which file is opened, and copies it in `chooseStartupTarget` and `hotSwap`. Used by `newBIN` and `newMMDB` only.
- `Updater` (`pkg/dbsource/updater.go`): one goroutine per source. Each pass, at start and every 24h, promotes the newest dated file and then may GET. `Stop` joins it, and Sleep and Close of a wrapper call `Stop`.
- `BINConfig` (`pkg/dbwrappers/bin.go`): hashed into the reclaim key, so the copy mode separates wrappers.
- `CachedBIN` (`pkg/dbwrappers/bin_cache.go`): keeps lookups with the handle that answered them, so changing to the copy empties it once. Nothing to change there.
- `openCatalogRow` (`pkg/geoblock/plugin.go`): the only production caller of `OpenBIN`. `dbsource.Start` has one production caller, `lifecycle.startUpdate` (roots searched: `pkg/`, `plugin.go`, `tools/`).
- Reproduce: not reproduced with a very large BIN. The synchronous copy is proven by `TestOpenBIN_InitLogsDatedCopy`.
- Outside facts: none. `vendor/github.com/ip2location` reads with `ReadAt` on the file it opened, so a handle keeps working while another one replaces it.

## Decisions
- The deferred copy runs at the start of a pass of the existing `Updater` goroutine, through a `beforePass` callback of `dbsource.Start`.
- Rejected: a goroutine of its own. Two goroutines would publish handles, and Sleep and Close would have to join both.
- "Copy still pending" is one flag set by `publish`, so a failed `copy`, a `deferred` start and a fallback to `path` are the same case.
- The bundled file no longer goes first in any mode, so `seedFirst` disappears.
- Live contract: `core_geoblock_database_bin-copy`.

## Open questions
- Q: Which goroutine runs the deferred copy?
  Rank: bounded incidental — `dbsource.Start` gains a parameter, 1 production caller and 3 test callers, all migrated here; no Desired line names it
  Decision: resolved — the `Updater` one. It already serializes swaps and is joined by Sleep and Close.
  By: explore
- Q: What starts that goroutine when a `path` row has no `databaseAutoUpdateDir`?
  Rank: additive asked — Desired 5 copies `path` when the mode is set
  Decision: resolved — a `beforePass` starts the loop even with nothing to watch. It also gives the 24h retry.
  By: explore
- Q: What happens to a config that still has `localCopy`?
  Rank: additive asked — Desired 8 removes it
  Decision: assumed — Traefik ignores keys a plugin does not declare, so `localCopy: false` silently becomes `deferred`. Documented; no leftover key is kept only to reject it.
  By: explore
- Q: Does `copy: copy` still open the bundled file first?
  Rank: bounded asked — Desired 3 waits for the copy and Desired 6 puts the download first
  Decision: resolved — no. Startup waits for the copy, with or without a bundled file.
  By: explore
