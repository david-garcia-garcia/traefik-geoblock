# Wrapper

## Language

**Wrapper**:
One open geo database file of one format (BIN or MMDB), singleton-per-config. The format owns opening a handle and looking an address up; the shared Lifecycle owns everything around that.
_Avoid_: Factory, vendor brand, slot

**Lifecycle**:
The shared open/update/dispose engine in `lifecycle.go`: resolve the file, publish a handle, log the one opened line, run keep-current, retire temp copies, and join Stop on Close. `databaseFormat` is the per-format part (open a handle, refuse a late publish, close it).
_Avoid_: resolve or hot-swap duplicated in a format; a format that logs its own open line

**Copy mode**:
When a BIN is copied to the temp directory (`CopyMode`, row `copy`): `none`, `copy` or `deferred`. Empty is `deferred` for a dated file and no copy for `path`. MMDB is always `none`.
_Avoid_: `localCopy`, `OpenInPlace`; treating empty as equal to `deferred`

**Format**:
How the bytes are opened (`bin` / `mmdb`). Column maps are named presets or an operator path → Field (Record key + MMDB scalar type, default string).
_Avoid_: treating a file brand as a wrapper type; hidden vendor structs; inferring MMDB type from the Record key

**Published handle**:
The live vendor database object currently visible on a Wrapper (`*ip2loc.DB` or `*maxminddb.Reader`). Neither format locks it: a lookup may see a stale Path/Version/SourcePath or the previous generation’s handle, and the handle a swap replaced is Closed only after `readGrace`.
_Avoid_: a request-path mutex on either format; setting BIN `w.db` to nil on Close; a `closed` flag behind a mutex

**AllowMissing**:
A wrapper open flag that lets initialize return with no published handle so keep-current can GET. Catalog sets it when the row has a URL, or both `path` and `defaultFile` are empty.
_Avoid_: treating a missing `defaultFile` with no URL as optional

**HTTPSource**:
The `databaseType: http` lookup (`http.go`): one GET per IP, response mapped through the row `FieldMap`. No file, no Lifecycle, no state between lookups.
_Avoid_: wrapper; sending an http row through `pkg/dbsource`

**CachedHTTP**:
An `HTTPSource` behind a cache (`http_cache.go`), singleton per row key and settings in the wrappers reclaim table. Memory is an `lru`; with `http.redis` it is a `layeredcache`.
_Avoid_: caching in the plugin or in `Combined`; storing the raw response

## Overview

`pkg/dbwrappers` owns BIN and MMDB open/hot-swap and the named presets. `BIN.LookupRecord` and `MMDB.LookupRecord` take a `FieldMap` (path → Field) and fill a `Record`. MMDB decode uses each Field's type (`string`, `uint32`, or `float64` as a `*float64` leaf, nil when absent) so unused keys are skipped. BIN coordinates come from `Get_all` float32 `Latitude` / `Longitude`; a `0,0` pair is empty. The plugin never type-asserts a wrapper. Prepare expands `fieldsPreconfigured` into that map.

## How to use

- Open through `OpenBIN` or `OpenMMDB` with the plugin `New` context. Same config hash shares one file and one Updater. The wrapper logger is scoped with `key` equal to the catalog map key. BIN and MMDB open from catalog use `logging.NewOwner`: `owner_plugin` is the creating middleware; do not attach `plugin` on that logger. Its level and format are those of the creating middleware (`OwnerLevel`, `OwnerFormat`), and neither is in the config hash.
- Pass `AllowMissing` on BIN and MMDB when the catalog row has a URL, or both `Path` and `DefaultFileName` are empty. `MMDBConfig.AllowMissing` is the MMDB field; do not hardcode false. initialize WARNs `no database file yet; waiting for auto-update` (with `reason` when Resolve returned an error) and returns; when the row cannot wait it returns the error without logging it; keep-current still starts. Nil-handle lookup is `BIN is not open` / `MMDB is not open`. Missing `defaultFile` with no URL fails New.
- `BIN opened` / `MMDB opened` is one info line per published handle, construction and hot-swap alike. `reason` says why it is live (`init`, `seed`, `promote`, `download`, `copy`), `path` is the opened file (temp copy when one exists), `source_path` is the file that handle was taken from, `version` appears when the format has a header, and `size_bytes` is that opened file’s length. Temp copy basename is `bin_<catalogKey>_<unixNano>.BIN`. `BINConfig.Copy` is in the config hash.
- A dated BIN always opens ahead of the bundled file. `publish` sets `copyPending` when the live file is one the copy mode wants copied, and `finishPendingCopy` writes that copy at the end of an Updater pass and publishes it as `reason=copy`. A deferred start, a failed copy, a first download with nothing live and a fallback to `path` all take this path, so all retry every 24h. **Do not** copy or publish from another goroutine: Sleep and Close join only the Updater.
- Database copies use `fileutils.Copy` (`io.Copy` and a sync). **Do not** bring back `O_DIRECT`: it waits for every block, which is slow on a network volume, and the page cache it avoids is reclaimable. Each temp copy logs one info line, `BIN copied`, with `source_path`, `path` and `duration_ms`.
- Those opens go through the wrappers reclaim table (`std_go_reclaim.md`) with `bin:<catalogKey>:<hash>` / `mmdb:<catalogKey>:<hash>` keys. Sleep and Close join the keep-current loop by calling `Updater.Stop` only. Wake starts one updater again after the previous Stop has returned. Close marks the wrapper closed before that Stop, then closes the file or reader. Unreclaimed hash ends after grace. `openBINFile` / `OpenMMDB` hand back the typed wrapper through `reclaim.OpenTyped`, then `LookupRecord(ip, fields)` via `dbprovider.Bind`.
- After Close returns, that generation stays disposed: Lookup fails, and a download that finishes afterward must not assign a live handle. BIN closes and removes a temp copy opened after Close. `db == nil` is not closed (AllowMissing may start with no file).
- One catalog row is one wrapper. A BIN ASN LITE row sets `fieldsPreconfigured: ip2location_asn` (map `asn` → `asn`). Lookup copies only that path from `Get_all`.
- `OpenBIN(ctx, cfg, fields, logger)` is the only way in for a `bin` row and returns its `Provider`. `BINConfig.CacheMaxEntries` (row `cacheMaxEntries`, off by default) decides whether that reads the shared `BIN` (`openBINFile`) or the shared `CachedBIN` (`openCachedBIN`, `bin_cache.go`). It is not in the config hash, so rows with and without cache share one open file. A `CachedBIN` is an `lru` of mapped Records by IP in front of a shared `BIN`. Its key in the wrappers table is `cached-<binKey>:<digest of fields and size>`. It binds the BIN to its own context and releases it in Close, so the BIN outlives its caches, and an unused cache ends after grace even while its BIN stays open. **Do not** bind that BIN to the ctx of the middleware: it would close under the others. The cache is not in `Combined`: `http` rows keep their own ttl.
- `Provider.Close` must not close the shared wrapper.
- Tests call `dbwrappers.Reset`. Short-grace plugin tests call `ResetWith`.

- For an http row, call `ValidateHTTP` in Prepare, then `OpenHTTP` and `LookupRecord(ctx, ip)`. A path is a dotted JSON path (a numeric part indexes an array) or `$body` for the whole text. Field `type` is ignored.

## Gotchas

- Everything `HTTPSource` returns becomes a request header, and Traefik fails a request whose header value is invalid. **Do** pass new values through `httpValue`, and the country through `httpCountry`.
- `HTTPSource` errors and logs must not contain the row URL or headers (tokens). `net/http` quotes malformed responses, which may echo them: pass its errors through `withoutRequestURL`.
- A `CachedBIN` entry holds the vendor handle that answered it, and is a miss once `w.db` is another one. **Do not** replace that with a purge on hot-swap: a lookup that read the old file may store its answer after the purge.
- Vendor BIN strings point into 256-byte read buffers. **Do** `Record.Clone()` before keeping one, and `strings.Clone` an IP used as a key: it may be a slice of a whole `X-Forwarded-For`.
- `CachedHTTP` keeps failures and answers without a country for `httpRetryTTL` (10s), in memory only, and never a lookup whose client left. **Do not** give them `http.cacheTTL`: a quota message with status 200 would block a client all day.
- `CachedHTTP` shares one call between simultaneous lookups of an IP (`http_flight.go`). It waits with a `select` that request goroutines share. Yaegi v0 keeps the cases of a `select` per statement, not per goroutine: under load v0.16.1 woke waiters early or with another request's cancellation, with an empty record and no error. Yaegi v2 and compiled Go do not. `runsInYaegiV0` detects v0 by a struct type without a name and turns sharing off. **Do not** reach `lookupShared` there, and keep the `TestHTTPFlight_*` tests out of `make test-yaegi` (v0.16.1).
- What `CachedHTTP` reads back becomes headers, so it goes through `decodeAnswer`. Changing the shape of `cachedAnswer` or the JSON names of `Record` needs a new `httpRedisPrefix` version.
- Convert a `FieldMap` to `map[string]Field` before `json.Marshal`. Yaegi encodes a type with methods held in an `any` as `{}`, so rows with other fields shared one cache. Compiled tests do not show it; `make test-yaegi` runs the cache tests.
- In plugin tests an IP repeated against one service is answered by the cache. Set `HTTP.CacheTTL = "0"` when a test counts calls.
- Name the parameters of every callback and method, even as `_`. Yaegi panics when `net/http` calls `func(*http.Request, []*http.Request) error`; compiled tests do not show it.

- Yaegi v2 (Traefik 3.8+) gives a plugin only a read-only `syscall` subset, even with `useUnsafe`. Raw system calls such as `fadvise` load but fail when called, so use `os` functions and `syscall` constants. Yaegi v1 reads `// +build` lines and `_GOOS` file names, not `//go:build`.
- MMDB stays in memory: the vendor decoder indexes one `[]byte`, and Yaegi v2 refuses mmap. **Do** open it with `os.ReadFile` + `maxminddb.FromBytes`. After `go mod vendor`, run `scripts/apply-oschwald-yaegi-patch.ps1` so Yaegi never loads upstream mmap / `x/sys` (`incomplete type ifreq`).
- Sleep/Close on a URL-backed wrapper may wait out an in-flight GET (up to `dbutils.HTTPGetTimeout`, 30m). Reclaim parks that key only; other keys stay usable.
- Ignore a late update with a closed flag set before Stop and a re-check before publish. Do not add a mutex around BIN `LookupRecord` for that ignore.
- Neither format locks the published handle on the request path. Copy it once, then `Get_all` (BIN) or `Lookup` (MMDB) on that local. Path, Version, and SourcePath may be stale during hot-swap — accepted. After Close, a lookup fails on the `closed` atomic flag before it touches the pointer. BIN must not set `w.db` to nil (nil `Get_all` panics on `d.metaok`); MMDB may leave its pointer because a closed vendor reader fails its own lookups cleanly.
- A hot-swap Closes the handle it replaced only after `readGrace` (10s), through `disposeAfterGrace` in `lifecycle.go`, which also retires the file that handle was reading. Both formats go through it. Reclaim Close Closes the live handle.

## Pattern snippet

```go
w, err := dbwrappers.OpenMMDB(ctx, dbwrappers.MMDBConfig{Source: src}, logger)
rec, err := w.LookupRecord(ip, fields)
```

## Key files

- `pkg/dbwrappers` — BIN, MMDB, `FieldMap`, presets, `Reset`
- `pkg/dbwrappers/http.go` — `HTTPSource`, `ValidateHTTP`
- `pkg/dbwrappers/http_cache.go` — `CachedHTTP`, `OpenHTTP`
- `pkg/dbwrappers/http_flight.go` — one shared call per IP, `runsInYaegiV0`
- `pkg/dbwrappers/lifecycle.go` — shared open/update/dispose, `databaseFormat`, `readGrace`, `disposeAfterGrace`
- `pkg/dbwrappers/openreason.go` — `openReason` on the one opened line
- `vendor/.../traefik-middleware-utilities/reclaim` — wrappers table (`any`)
- `pkg/dbsource` — Resolve and Updater used by both wrappers
