# Store a downloaded database with a rename

IssueKey: 2026-12-30-bin-copy-modes
Size: large
Action: note

## Why this follow-up
A download is written straight to its final dated name. Another instance that shares `databaseAutoUpdateDir` can open or copy it before it is complete.

## Why it was not taken
The write predates this change and is outside the request. Found by reading the code, not reproduced.

## Risks
An instance can fail to open the file, or read a truncated one, until its next daily check.

## Context
`pkg/dbsource/update.go` `Update`: `CopyUncached(tmpPath, finalPath)`. Writing next to it under a name `Latest` does not match, then `os.Rename`, would close the gap.
