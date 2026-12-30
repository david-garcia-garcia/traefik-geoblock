# Scope

1. [judgement] Scope vs Requirements — `pkg/dbwrappers/lifecycle.go:271` — Desired 7 (failed copy warns, the original stays in use, retried at the next check) is met for the startup file but only partly for a file that arrives later: when `hotSwap` cannot copy a promoted or downloaded BIN it returns without opening that stored file and logs an error, not a warning. The previous database stays and the next pass retries, but on a first download with no file open the source has no database until then, and with a bundled file live the readable download stays behind it (Desired 6). Unclear whether "the original" means the new stored file or the previous database in this case
   Fix: In `hotSwap`, when the copy fails, warn and publish the stored file in place with the copy pending (and let `startUpdate` always pass `finishPendingCopy`, so the next pass retries); or record that Desired 7 keeps the previous database on an update, and log it as a warning
   Status: done
   Argument: Same fix: hotSwap opens the stored file when its copy fails or nothing is live.
