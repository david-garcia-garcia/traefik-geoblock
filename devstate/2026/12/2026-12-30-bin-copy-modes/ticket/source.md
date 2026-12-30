# Source (chat)

I have a problem with database copying on binaries: if I copy, it starts very slow on huge databases; if I
do not copy, I penalize runtime. What about having three options: no copy, copy, copy deferred. Copy deferred
starts with the original database path, and when the copy is ready, moves to that.

Confirmed in chat (translated from Spanish): implement a per-source `copy` option (`none`, `copy`,
`deferred`), with `deferred` the default for downloaded BIN databases, with tests and documentation. A file
in `path` is copied only when `copy` or `deferred` is set explicitly. If a copy fails, warn, keep the
original, and try again at the next check. Remove the old `localCopy` flag: it was in a beta, and breaking
changes are fine.
