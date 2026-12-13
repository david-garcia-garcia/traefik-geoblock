# Dead

1. [hard] Dead branch or constant — `pkg/dbwrappers/fields.go:218` — new `case float32` in `stringifyMMDB` is unreachable in production: the only production caller is `mmdbExtract.record` (`mmdb_extract.go:265`), whose leaves come from `destType` and are only `string`, `uint32` or `*float64` (unwrapped to `float64`); only `zzz_fields_test.go` passes a `float32`
   Fix: Delete the `case float32` branch and the `float32(41.85003)` test row; `formatCoord` stays for `usableCoord` (BIN) and can move to `bin.go` next to its only caller
   Status: done
   Argument: Removed the `float32` case from `stringifyMMDB` and its test row; `formatCoord` moved to `bin.go` (a2cd7f6).
   Quote:
   ```go
   case float32:
       s = formatCoord(typed)
   ```
   Note:
   ```text
   grep -rn "stringifyMMDB" --include=*.go -> production: mmdb_extract.go:265 only; others are zzz_fields_test.go
   destType (mmdb_extract.go:24-33) returns only uint32Leaf, float64PtrLeaf, stringLeaf
   ```
