# Standards

1. [hard] Leave a trail — `pkg/dbsource/update.go:99` — the comment says lookups never read the stored file because a BIN is served from a temp copy; with `localCopy: false` lookups read exactly that file
   Fix: Reword it: the download is not cached here, lookups decide what to cache (a BIN is served from a temp copy unless `localCopy` is false)
   Status: done
   Argument: Comment no longer says how lookups read the file.
2. [judgement] Leave a trail — `docs/databases.md:106` — "A `bin` source with a bundled file opens that one first" is stated without condition; it is false with `localCopy: false`, and only the next section says so
   Fix: Add "unless `localCopy` is `false`" with a link to the Temporary copy section
   Status: done
   Argument: The sentence names the localCopy exception.
