# Spec

1. [wrong] Kept requirements name log lines that do not exist — `openspec/specs/core_geoblock_database_bin-copy/spec.md:59` — the delta adds "Each published BIN SHALL log one `BIN opened` line" and removes "Init and hot-swap log source_path and the opened path" because its messages no longer exist, but leaves "Init and hot-swap log size_bytes" and "BIN wrapper logger uses owner_plugin" untouched; both still bind `BIN initialized` / `BIN hot-swapped`, which `pkg/dbwrappers/lifecycle.go:221` never logs, so the folded spec contradicts itself
   Fix: Add MODIFIED blocks for those two requirements to the change spec, naming `BIN opened` (with `size_bytes` and `owner_plugin`)
   Status: done
   Argument: MODIFIED blocks for both requirements.
2. [judgement] Failed copy of an update is not handled like a failed copy of the live file — `pkg/dbwrappers/lifecycle.go:271` — requirement.md Desired 7 says "A failed copy logs a warning, the original stays in use"; when the copy of a promoted or downloaded file fails, `hotSwap` returns and line 252 logs an ERROR, while `docs/databases.md` promises a warning; on a first download with nothing open yet, the readable stored file is not opened either, so the source keeps failing until the next pass or a restart; the SHALL covers only "the copy of the live file", so no SHALL is broken
   Fix: When that copy fails, log a warning, and if no handle is live open the stored file in place so the pending copy retries; or state the difference in the spec and the docs
   Status: done
   Argument: A file that cannot be copied is warned about and opened in place, its copy pending.
