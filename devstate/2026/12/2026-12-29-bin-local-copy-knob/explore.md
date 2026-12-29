# Explore
## Concepts
- `lifecycle` (`pkg/dbwrappers/lifecycle.go`): decides which file is opened and whether through a temp copy. Two copy sites: `chooseStartupTarget` and `hotSwap`. Both read `servesFromFile`, set only by `newBIN` (true) and `newMMDB` (false).
- `BINConfig` (`pkg/dbwrappers/bin.go`): hashed into the reclaim key, so a new field that changes how the file is opened gives a separate wrapper.
- `DatabaseSource` (`pkg/geoblock/config.go`): the operator row. `openCatalogSource` in `pkg/geoblock/plugin.go` is the only production caller of `OpenBIN`.
- Writer: `pkg/dbsource/update.go` `Update` returns early when the dated name exists, so it never rewrites a dated file. Nothing in `pkg/` deletes one.
- Reproduce: not reproduced with a very large BIN. The synchronous copy is proven by the existing `TestOpenBIN_InitLogsDatedCopy`.

## Decisions
- Turn the copy off in `lifecycle`, at the two existing sites. The in-place target is already the fallback when the startup copy fails.
- Rejected: reviving `accessMode` (removed in #109). It chose how lookups read, not where the file is.
- Rejected: moving the copy to a configurable directory. It still copies.
- Live contract: `localCopy` on a `bin` row, folded into `core_geoblock_database_bin-copy`.

## Open questions
- Q: Does the plugin rewrite or delete a dated file that is being served?
  Rank: additive asked — new option, default unchanged; Desired line 2 names opening in place
  Decision: resolved — no. Only an external writer can. Documented as the operator's responsibility.
  By: explore
- Q: What does `localCopy` mean on `mmdb` and `http` rows?
  Rank: additive incidental — new validation of a new key; no line names other formats
  Decision: assumed — an error, for `true` and `false` alike, as the `http` settings are on other rows. MMDB is never copied and http has no file.
  By: explore
- Q: With no copy to wait for, does the bundled seed still open first?
  Rank: additive incidental — only the new option's path; no line names the seed
  Decision: assumed — no. The dated file opens directly, so lookups never see the older bundled data. An unreadable dated file still falls back to `path`, then the seed.
  By: explore
