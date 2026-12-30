# Test coverage

1. [hard] Critical path untested — `pkg/dbsource/updater.go:118` — nothing proves a failed copy is retried by the 24h ticker; the retry test restarts the loop with `wake()`, so it only ever sees first passes
   Quote:
   ```
   // production
   if u.beforePass != nil {
       u.beforePass()
   }
   // pkg/dbwrappers/zzz_copy_mode_test.go TestBIN_FailedCopyIsRetried
   w.life.wake()
   w.life.sleep()
   requireLiveCopy(t, w, dated, tempDir)
   ```
   Note:
   ```
   Checked with go test -overlay: with `u.beforePass(); u.beforePass = nil` (first pass only) the copy,
   in-place, updater, reclaim and hot-swap tests of pkg/dbwrappers and pkg/dbsource stay green.
   Every pkg/dbsource test passes nil as beforePass.
   ```
   Fix: In `pkg/dbsource/zzz_updater_test.go`, call `tick` twice on one Updater with a counting `beforePass` and assert it ran twice
   Status: done
   Argument: TestUpdater_AfterPassRunsOnEveryPass.
2. [hard] Edge case untested — `pkg/dbwrappers/lifecycle.go:316` — the spec says a failed copy leaves no partial copy; no test fails if that cleanup is removed
   Quote:
   ```
   // production
   // A full disk leaves a partial file, and a later pass writes another one.
   l.discardCopy(tmpFile)
   // pkg/dbwrappers/zzz_copy_mode_test.go TestBIN_FailedCopyIsRetried
   tempDir := filepath.Join(isolateTempDir(t), "missing")
   ```
   Note:
   ```
   The only failing-copy test has no temp directory, so the destination is never created and there is
   nothing to clean. Checked with go test -overlay: without the discardCopy line the same tests stay green.
   A directory as source does not help either: Copy rejects it before it creates the destination.
   ```
   Fix: Make the copy fail after it has created the destination (a test seam around the copy call is enough) and assert the temp directory is empty
   Status: done
   Argument: TestBIN_FailedCopyIsRetried fails the copy halfway and checks the temp directory is empty.
3. [judgement] Happy path only — `pkg/dbwrappers/lifecycle.go:204` — an unreadable dated BIN that falls back to `path` must still get its copy with `copy` or `deferred` (design.md, "publish decides whether a copy is pending"); untested
   Quote:
   ```
   // production
   l.copyPending = target.localCopy == "" && l.wantsCopy(target.sourcePath)
   // pkg/dbwrappers/zzz_open_in_place_test.go TestBIN_OpenInPlaceUnreadableDatedUsesPath
   Copy:   CopyNone,
   ```
   Note:
   ```
   Checked with go test -overlay: with `target.reason != reasonSeed &&` added to that condition, the copy,
   in-place and corrupt-dated tests stay green. The behavior itself works today: a scratch test with
   CopyDeferred passed on the current code and failed with that mutation.
   ```
   Fix: Add a `CopyDeferred` case with a corrupt dated BIN and `Path: testBIN`, then assert `requireLiveCopy(t, w, testBIN, tempDir)` after `w.life.sleep()`
   Status: done
   Argument: TestBIN_FallbackPathIsCopied.
