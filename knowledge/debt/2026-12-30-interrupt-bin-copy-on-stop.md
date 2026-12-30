# Interrupt the copy of a BIN when its source stops

IssueKey: 2026-12-30-bin-copy-modes
Size: large
Action: note

## Why this follow-up
A temp copy in progress cannot be interrupted. Sleep and Close of a BIN wait for the rest of it, so opening the same BIN again meanwhile waits too.

## Why it was not taken
It needs a moment with no middleware using the BIN; a normal config reload does not have one. The wait already existed for the copy of an update and for a download, and stopping them means passing a cancellation through `pkg/dbsource` and `pkg/fileutils`.

## Risks
With a BIN of several GB on a slow disk, removing a middleware and adding it again during the copy can delay its creation.
