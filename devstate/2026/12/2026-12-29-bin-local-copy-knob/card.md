## Motivation
A downloaded BIN is stored in `databaseAutoUpdateDir` and copied to the temp directory before it is opened. The copy happens again on every update.

With a very large BIN that copy takes long and needs the disk space twice. When the row has no bundled `defaultFile`, as with a paid package, the middleware is not created until the copy ends, so Traefik waits at startup. No setting turned the copy off, and its duration was only visible with debug logs.

The only way out was to put the file in `path` without a `url`, which gives up automatic updates.

Priority: P2 — operators with a very large BIN wait at startup, and the workaround loses automatic updates

## Implementation
The shared lifecycle already opened a file in place as the fallback when the startup copy failed. `localCopy: false` makes that the normal path, at startup and on each update. With no copy to wait for, the bundled file does not go first. An unreadable download still falls back to `path`, then the bundled file.

## What this changes
**Operators.** `databaseSources.<name>.localCopy: false` on a `bin` row opens the download where it is stored. The default stays `true`. The file must not be overwritten from outside while Traefik runs. Each copy now logs `BIN copied` with `duration_ms` at `info`.

**Admin users.** None.

**Developers.** `BINConfig.OpenInPlace` is part of the share hash, so two middlewares with different values open the BIN twice.

**End users.** None.

## Merge readiness
Ready for review. 0 items remain.

Priority: P2 — operators with a very large BIN wait at startup, and the workaround loses automatic updates
Reviewed head: 85f1502
Owner decision: None.

## Review scores
| Measure | Result | What it means |
| --- | --- | --- |
| Overall readiness | 6/6 | Ready |
| CI proof | 6/6 | succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52595620440 |
| Local tests proof | N/A | remote PR — CI proof covers this |
| Review resolution | 6/6 | no open PR comments |

## Verification
| Check | Result | Evidence |
| --- | --- | --- |
| Branch | 2026-12-29-bin-local-copy-knob pushed | `git` |
| OpenSpec | bin-local-copy-knob | `openspec/` |
| Pull request | https://github.com/david-garcia-garcia/traefik-geoblock/pull/117 | pr-host |
| CI | build 52595620440 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52595620440 | https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52595620440 |
| Local tests | passed | handoff.yaml localTests |
| PR comments | no comments | devstate/comments.md |

## Specs
Worktree:
- [core_geoblock_database_bin-copy](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/openspec/changes/archive/2026-12-29-bin-local-copy-knob/proposal.md) — modified

Completed:
- [core_geoblock_database_bin-copy](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/openspec/specs/core_geoblock_database_bin-copy/spec.md) — modified


## Deviations from the ask
None.

## Follow-up issues
None.

## How this fits together
Ticket 2026-12-29-bin-local-copy-knob on branch 2026-12-29-bin-local-copy-knob targeting master; PR https://github.com/david-garcia-garcia/traefik-geoblock/pull/117; CI build 52595620440 succeeded https://github.com/david-garcia-garcia/traefik-geoblock/actions/runs/52595620440.

## Explore Decisions
None.

## Findings
None.

## Axis review
[Standards](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_standards.md) — 2 total, 0 pending, 2 completed
[Nitpicks](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_nitpicks.md) — 0 total, 0 pending, 0 completed
[Spec](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_spec.md) — 1 total, 0 pending, 1 completed
[Scope](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_scope.md) — 0 total, 0 pending, 0 completed
[Security](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_security.md) — 0 total, 0 pending, 0 completed
[Performance](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_performance.md) — 0 total, 0 pending, 0 completed
[Dead](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_dead.md) — 1 total, 0 pending, 0 completed, 1 skipped
[Test coverage](https://github.com/david-garcia-garcia/traefik-geoblock/blob/2026-12-29-bin-local-copy-knob/devstate/2026/12/2026-12-29-bin-local-copy-knob/codereview_coverage.md) — 2 total, 0 pending, 1 completed, 1 skipped


## Agent review details

### Review metrics
| Metric | Value | Why it matters |
| --- | --- | --- |
| Specs in this PR | 0 added / 2 modified | Same list as ## Specs |
| Open reviewer comments walked | 0 FIX / 0 ANSWER / 0 open | Unanswered review is merge risk |
| Reviewed head | 85f150211ee238bc76980fd22b72a0088e471f7e | Card must match the branch you measured |

### Stored data model
None.
