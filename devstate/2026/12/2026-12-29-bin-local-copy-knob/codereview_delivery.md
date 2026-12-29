# Delivery

## Motivation
A downloaded BIN is stored in `databaseAutoUpdateDir` and copied to the temp directory before it is opened. The copy happens again on every update.

With a very large BIN that copy takes long and needs the disk space twice. When the row has no bundled `defaultFile`, as with a paid package, the middleware is not created until the copy ends, so Traefik waits at startup. No setting turned the copy off, and its duration was only visible with debug logs.

The only way out was to put the file in `path` without a `url`, which gives up automatic updates.

Priority: P2 — operators with a very large BIN wait at startup, and the workaround loses automatic updates

## Implementation
The shared lifecycle already opened a file in place as the fallback when the startup copy failed. `localCopy: false` makes that the normal path, at startup and on each update. With no copy to wait for, the bundled file does not go first. An unreadable download still falls back to `path`, then the bundled file.

## What this changes
**Operators.** `databaseSources.<name>.localCopy: false` on a `bin` row opens the download where it is stored. The default stays `true`. The file must not be overwritten from outside while Traefik runs. Each copy now logs `BIN copied` with `duration_ms` at `info`.

**Admin users.** None.

**Developers.** `BINConfig.OpenInPlace` is part of the share hash, so two middlewares with different values open the BIN twice.

**End users.** None.
