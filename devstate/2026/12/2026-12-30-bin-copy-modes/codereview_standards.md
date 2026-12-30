# Standards

1. [hard] Leave a trail — `pkg/dbwrappers/lifecycle.go:183` — `finishPendingCopy` logs "local copy failed" for two failures: the copy, and `publish` failing to open a copy that was written. In the second case the line contradicts the "BIN copied" line logged just before it
   Fix: Use a message true for both, such as "could not change to the local copy, still reading the source", or log each failure with its own message; update the string asserted in `TestBIN_FailedCopyIsRetried`
   Status: done
   Argument: One message per failure.
2. [hard] Leave a trail — `pkg/dbsource/updater.go:116` — `tick` gained a first step but has no job comment, and the comments on `Updater` and `Updater.Start` still describe only promote and GET, not the `beforePass` step
   Fix: Add a one-line comment to `tick` naming its steps in order (beforePass, promote, GET), and name `beforePass` in the comments of `Updater` and `Updater.Start`
   Status: done
   Argument: Comments of Updater, Start, pass and tick name every step.
3. [hard] Leave a trail — `pkg/geoblock/zzz_copy_test.go:81` — new functions `TestNew_Copy`, `TestPrepare_Copy` (line 110) and `TestParseCopyMode` (`pkg/dbwrappers/zzz_copy_mode_test.go:77`) have no job comment, unlike the other new tests of this change
   Fix: Add one line to each saying what it proves
   Status: done
   Argument: Added.
4. [judgement] Duplicated Code — `pkg/geoblock/zzz_copy_test.go:61` — `storedBINDir` is an identical copy of the helper in `pkg/dbwrappers/zzz_copy_mode_test.go`; its 15s deadline depends on `readGrace`, so a change to that grace must be repeated in both. Test files of two packages cannot share it without a new test-support package
   Fix: Move it to a shared test-support package if one is added for other reasons; otherwise keep both copies
   Status: skipped
   Argument: Judgement: two test packages cannot share it without a new package, for one helper.
