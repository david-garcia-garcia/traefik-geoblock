## Context

`lifecycle` owns which file a wrapper opens. `Updater` owns the one goroutine that swaps it afterwards.

## Goals / Non-Goals

**Goals:**
- No wait for a copy at startup by default, and local reads once it is ready.

**Non-Goals:**
- MMDB startup, copy speed, the temp directory, atomic writes of downloads.

## Decisions

- **`CopyMode` replaces `servesFromCopy` and `seedFirst` in `lifecycle`.** MMDB is `CopyNone`. The empty mode stays distinct from `deferred` because only a set mode copies `path`.
- **The pending copy runs in the `Updater` goroutine**, after promote and GET, so a file the same pass replaces is not copied first. A second goroutine would publish handles concurrently and need its own join in Sleep and Close.
- **`publish` decides whether a copy is pending.** Every way to end up on an uncopied file (deferred start, failed copy, fallback to `path`) then gets the same retry.
- **A failed copy removes its partial file.** Retries on a full disk would otherwise pile them up.

## Risks / Trade-offs

- [Lookups and the copy read the same disk for a while] → Only until the copy ends. `none` avoids it.
- [Close waits for a copy in progress] → As it already did for the copy of a promoted file.
- [`localCopy` left in a config is ignored] → Named in the documentation as removed.

## Migration Plan

`localCopy: false` → `copy: none`. `localCopy: true` → `copy: copy`, or remove it for `deferred`.
