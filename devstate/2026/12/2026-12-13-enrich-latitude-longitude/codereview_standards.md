# Standards

1. [hard] Leave a trail — `pkg/dbwrappers/mmdb_extract.go:253` — `record()` gains a pointer-unwrap block with no block intro; the reader must go to `float64PtrLeaf` to learn why a nil pointer means "path absent, leave the key empty"
   Fix: Add a one-line intro above the block, e.g. `// float64 leaves are pointers: nil means the path was absent, so the key stays empty.`
   Status: done
   Argument: Added the block intro above the pointer unwrap in `record()` (a2cd7f6).
   Quote:
   ```go
   if cur.Kind() == reflect.Ptr {
       if cur.IsNil() {
           continue
       }
       cur = cur.Elem()
   }
   ```
2. [judgement] Name for the scope — `pkg/dbwrappers/presets_bin.go:65` — the type moved from a function-local `cols` to package scope as `binCols`; at package scope the abbreviation drops the clause "optional columns of one IP2Location package" and reads next to `binColumn` (which reads one column value), so the two are easy to confuse
   Fix: Rename to `ip2locPackageColumns` (or similar) and keep the existing comment
   Status: done
   Argument: Renamed `binCols` to `ip2locPackageColumns` (a2cd7f6).
   Quote:
   ```go
   // binCols is which optional Get_all columns one IP2Location package has.
   type binCols struct{ city, isp, domain, asn, coords bool }
   ```
3. [judgement] Duplicated Code — `pkg/dbprovider/provider.go:146` — `KnownMetaKey` repeats the full key list from `MetaKeys()` (line 25), and this diff had to insert `MetaLatitude, MetaLongitude` identically in both places; the next key has to be added twice again
   Fix: Have `KnownMetaKey` check the normalized key against `MetaKeys()` (or a single shared set) instead of keeping a second literal list
   Status: skipped
   Argument: Judgement; the two literal lists predate this change (both already listed all nine keys). Folding `KnownMetaKey` onto `MetaKeys()` is a refactor outside the ask.
   Quote:
   ```go
   case MetaCountry, MetaCountryName, MetaContinent, MetaContinentCode,
       MetaRegion, MetaCity, MetaLatitude, MetaLongitude,
       MetaIsp, MetaDomain, MetaAsn:
   ```
