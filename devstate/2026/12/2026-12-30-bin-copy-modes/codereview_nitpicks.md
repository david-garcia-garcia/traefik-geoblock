# Nitpicks

1. [hard] Linear coding — `pkg/dbwrappers/lifecycle.go:179` — `finishPendingCopy` puts its main step (publish) under `if err == nil` and handles both failures at the bottom, so a failed open is also logged as "local copy failed"
   Quote:
   ```
   copied, err := l.createLocalCopy(source)
   if err == nil {
   	_, err = l.publish(openTarget{openPath: copied, sourcePath: source, localCopy: copied, reason: reasonCopy})
   }
   if err != nil {
   	l.logger.Warn("local copy failed, still reading the source", "source_path", source, "error", err)
   }
   ```
   Fix: Guard the copy error first (warn and return), then publish at the left margin with its own guard and a message that says the copy could not be opened
   Status: done
   Argument: Guard on the copy error, then publish.
2. [hard] Name for the scope — `pkg/dbwrappers/lifecycle.go:177` — local `source` holds a file path, while `l.source` in the same type is the `dbsource.Config` and `wantsCopy`, `createLocalCopy` and `openTarget` call this role `sourcePath`
   Fix: Rename the local to `sourcePath`
   Status: done
   Argument: Renamed.
3. [hard] Symmetry and consistency — `pkg/dbwrappers/lifecycle.go:146` — `chooseStartupTarget` and `finishPendingCopy` both warn that the local copy failed and the stored file stays in use, but only `finishPendingCopy` (line 183) logs `source_path`
   Fix: Add `"source_path", resolved` to the warning in `chooseStartupTarget`
   Status: done
   Argument: Both warnings carry source_path (copyTarget).
4. [hard] Name for the scope — `scripts/integration-tests.Tests.ps1:471` — in the deferred case `$copied` holds a "BIN opened" line, while in the `copy=copy` case (line 448) `$copied` is the list of "BIN copied" lines
   Fix: Rename it to `$openedCopy`
   Status: done
   Argument: Renamed to $openedCopy.
