## Motivation
A BIN is read from disk on every lookup. A downloaded one is stored in `databaseAutoUpdateDir`, often a network volume, and copied to the temp directory so lookups read a local file. `localCopy` only offered always copying or never copying.

With a very large BIN, both choices cost something. With the copy on and no bundled `defaultFile`, the middleware is not created until the copy ends, so Traefik starts slowly. With `localCopy: false` it starts at once, but every lookup reads the stored file for good, which is slow on a network volume.

Three related gaps remained:

- With a bundled `defaultFile`, startup did not wait, but the first lookups were answered from the bundled database instead of the download already on disk.
- When the startup copy failed, the stored file was opened and the copy was not tried again.
- A file in `path` could not be copied at all, even when it was on a slow volume.

Left alone, operators with a large BIN have to choose between slow starts and slow lookups.

Priority: P2 — operators with a very large BIN get slow starts or slow lookups, and each setting avoids only one of them

## Implementation
A copy mode (`none`, `copy`, `deferred`) replaces the on/off switch in the lifecycle that BIN and MMDB share. MMDB always uses `none`, because it is loaded into memory.

Each time a file is opened, the lifecycle records whether that file still needs a copy. If it does, the goroutine that already handles updates writes the copy at the end of its current pass and hot-swaps to it. Swaps therefore never overlap, and Close still waits for that goroutine. A `deferred` start and a failed copy take the same path, so both are retried on the next daily pass. A failed copy also removes its partial file.

The bundled file no longer opens first in any mode. It stays as the fallback when the download cannot be opened and there is no usable `path`.

## What this changes
**Operators.** Breaking: `databaseSources.<name>.localCopy` is removed and ignored if left in place, so change `localCopy: false` to `copy: none` and `localCopy: true` to `copy: copy`; a leftover `localCopy: false` on a download now gets the new default, `copy: deferred`, which opens the stored file at startup and changes to a temp copy later (`BIN opened` with `reason=copy`). A file in `path` is copied only when `copy` or `deferred` is set.

**Admin users.** None.

**Developers.** `dbwrappers.BINConfig.Copy` (a `CopyMode`) replaces `OpenInPlace`, `DatabaseSource.Copy` replaces `LocalCopy`, and `dbsource.Start` takes a new `afterPass` callback, nil when unused.

**End users.** None.

## Merge readiness
Ready for review. 2 follow-ups noted.

Priority: P2 — operators with a very large BIN get slow starts or slow lookups, and each setting avoids only one of them
Reviewed head: 999f31c
Owner decision: None.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52700090988 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-30-bin-copy-modes pushed | `git` |
| OpenSpec | bin-copy-modes | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-geoblock/pull/119 | pr-host |
| CI | build 52700090988 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52700090988 | https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52700090988 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [core_geoblock_database_bin-copy](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/openspec/changes/archive/2026-12-30-bin-copy-modes/proposal.md) — modified

Completed:
- [core_geoblock_database_bin-copy](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/openspec/specs/core_geoblock_database_bin-copy/spec.md) — modified


## Deviations from the ask
None.

## Follow-up issues
- [ ] [Interrupt the copy of a BIN when its source stops](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/knowledge/debt/2026-12-30-interrupt-bin-copy-on-stop.md) — Sleep and Close wait for a temp copy in progress.
- [ ] [Store a downloaded database with a rename](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/knowledge/debt/2026-12-30-store-download-with-rename.md) — instances that share the directory can see a download that is still being written. Existed before this change; found by reading the code, not reproduced.


## How this fits together
Ticket 2026-12-30-bin-copy-modes on branch 2026-12-30-bin-copy-modes targeting master; PR https://github.com/david-garcia-garcia/traefik-geoblock/pull/119; CI build 52700090988 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52700090988.

## Explore Decisions
- Assumed: Traefik ignores keys a plugin does not declare, so a leftover `localCopy: false` silently becomes `deferred`. It is documented, and no key is kept only to reject it.

## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_standards.md) — 4 total, 0 pending, 3 completed, 1 skipped
[Nitpicks](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_nitpicks.md) — 4 total, 0 pending, 4 completed
[Spec](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_spec.md) — 2 total, 0 pending, 2 completed
[Scope](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_scope.md) — 1 total, 0 pending, 1 completed
[Security](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_performance.md) — 2 total, 0 pending, 1 completed, 1 skipped
[Dead](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_dead.md) — 0 total, 0 pending, 0 completed
[Test coverage](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-30-bin-copy-modes/devstate/2026/12/2026-12-30-bin-copy-modes/codereview_coverage.md) — 3 total, 0 pending, 3 completed


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 0 added / 2 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | 999f31cd4ddb84b28c39833587579f9bda4a1eb4 | Card must match the branch you measured |

### Stored data model
None.
