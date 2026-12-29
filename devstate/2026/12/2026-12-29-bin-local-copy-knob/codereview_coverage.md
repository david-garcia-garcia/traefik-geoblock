# Test coverage

1. [judgement] Bundled fallback untested in place — `pkg/dbwrappers/zzz_open_in_place_test.go:108` — the unreadable dated file test only falls back to `path`; the spec also names the bundled seed, which this option makes a startup fallback for BIN instead of the first file opened
   Fix: Add a case with no `Path` and a `DefaultFileName`, and assert `SourcePath()` is the bundled file
   Status: done
   Argument: Added TestBIN_OpenInPlaceUnreadableDatedUsesBundledFile.
2. [judgement] Dated to dated swap untested — `pkg/dbwrappers/zzz_open_in_place_test.go:76` — the update test starts from `path`, so the scenario "the previous dated file still exists" is only inferred from an empty `publishedCopy`
   Fix: Start from a dated file, swap to a newer one, and assert the first file still exists after its handle is disposed
   Status: skipped
   Argument: Judgement: the empty publishedCopy is the only input to deletion, and a dated-to-dated swap holds the old file for the 10s grace, which Windows cannot clean up.
