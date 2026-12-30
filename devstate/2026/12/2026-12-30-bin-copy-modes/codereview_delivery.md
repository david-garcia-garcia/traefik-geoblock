# Delivery

## Motivation
A BIN is read from disk on every lookup. A downloaded one is stored in `databaseAutoUpdateDir`, often a network volume, and copied to the temp directory so lookups read a local file. `localCopy` only offered always copying or never copying.

With a very large BIN, both choices cost something. With the copy on and no bundled `defaultFile`, the middleware is not created until the copy ends, so Traefik starts slowly. With `localCopy: false` it starts at once, but every lookup reads the stored file for good, which is slow on a network volume.

Three related gaps remained:

- With a bundled `defaultFile`, startup did not wait, but the first lookups were answered from the bundled database instead of the download already on disk.
- When the startup copy failed, the stored file was opened and the copy was not tried again.
- A file in `path` could not be copied at all, even when it was on a slow volume.

Left alone, operators with a large BIN have to choose between slow starts and slow lookups.

Priority: P2 — operators with a very large BIN get slow starts or slow lookups, and each setting avoids only one of them

## Implementation
A copy mode (`none`, `copy`, `deferred`) replaces the on/off switch in the lifecycle that BIN and MMDB share. MMDB always uses `none`, because it is loaded into memory.

Each time a file is opened, the lifecycle records whether that file still needs a copy. If it does, the goroutine that already handles updates writes the copy at the end of its current pass and hot-swaps to it. Swaps therefore never overlap, and Close still waits for that goroutine. A `deferred` start and a failed copy take the same path, so both are retried on the next daily pass. A failed copy also removes its partial file.

The bundled file no longer opens first in any mode. It stays as the fallback when the download cannot be opened and there is no usable `path`.

## What this changes
**Operators.** Breaking: `databaseSources.<name>.localCopy` is removed and ignored if left in place, so change `localCopy: false` to `copy: none` and `localCopy: true` to `copy: copy`; a leftover `localCopy: false` on a download now gets the new default, `copy: deferred`, which opens the stored file at startup and changes to a temp copy later (`BIN opened` with `reason=copy`). A file in `path` is copied only when `copy` or `deferred` is set.

**Admin users.** None.

**Developers.** `dbwrappers.BINConfig.Copy` (a `CopyMode`) replaces `OpenInPlace`, `DatabaseSource.Copy` replaces `LocalCopy`, and `dbsource.Start` takes a new `afterPass` callback, nil when unused.

**End users.** None.
