# Performance

1. [judgement] Hot-path full scan or compile — `pkg/dbwrappers/lifecycle.go:179` — the deferred copy cannot be interrupted, so a reopen during Sleep waits for the rest of it; the wait grows with database size
   Quote:
   ```
   source := l.publishedSource
   copied, err := l.createLocalCopy(source)
   ```
   Note:
   ```
   Path: the last holder of the BIN is cancelled during the copy, Sleep calls Updater.Stop
   (pkg/dbsource/updater.go:160), which joins the goroutine that is copying. The reclaim slot
   stays busy, so a later Open of the same BIN config parks on it inside middleware creation.
   Bound: a normal config reload is not affected. The BIN is held by the plugin life context, and
   the plugin table keeps the old plugin for a 10s grace, so the new one binds an awake BIN.
   It needs a gap with no holder: the middleware is removed for longer than that grace and
   added again, or a New that fails after the BIN opened is followed by another New.
   The join itself predates this diff (promote copies and GET). The diff adds the startup copy
   of a stored file, and of path, to it.
   ```
   Fix: Let Stop signal the copy loop so it returns between blocks, and leave copyPending set for the next Wake
   Status: skipped
   Argument: Judgement: needs a gap with no holder, and the join predates this change. Noted in knowledge/debt/2026-12-30-interrupt-bin-copy-on-stop.md.
2. [judgement] Over-fetch — `pkg/dbsource/updater.go:118` — the pending copy runs before promote and GET, so a file the same pass replaces is copied in full first; the wasted I/O grows with database size
   Quote:
   ```
   if u.beforePass != nil {
   	u.beforePass()
   }
   // Promote a dated file already on disk (this pod or another writer). No GET.
   ```
   Note:
   ```
   Reachable with copy: deferred on a row with path and url and no dated file yet: path is copied,
   then the GET runs and the download is copied too. The first download also waits for that copy.
   Same shape when a failed copy is retried after another writer stored a newer dated file.
   Bound: one extra copy per pass, and none once the live handle reads a copy.
   ```
   Fix: Run the pending copy after promote and GET, or skip it when Latest is newer than publishedSource
   Status: done
   Argument: The pending copy now runs after promote and GET.
