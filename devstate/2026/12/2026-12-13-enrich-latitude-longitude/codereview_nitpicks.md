# Nitpicks

1. [hard] Name for the scope — `pkg/dbwrappers/presets_bin.go:68` — the changed signature `ip2locMap(c binCols)` introduces the single-letter placeholder `c`; the body reads `c.city`, `c.isp`, `c.coords` as the package's column set
   Fix: Rename the parameter to `columns` (`columns.city`, `columns.coords`, ...)
   Status: done
   Argument: Parameter renamed to `columns` (a2cd7f6).
   Quote:
   ```go
   func ip2locMap(c binCols) FieldMap {
   ```
2. [hard] Name for the scope — `pkg/dbwrappers/fields.go:241` — new `formatCoord(v float32)` uses the placeholder `v` for the coordinate it formats
   Fix: Rename the parameter to `coord`
   Status: done
   Argument: Parameter renamed to `coord`; `formatCoord` moved to `bin.go` next to its only caller (a2cd7f6).
   Quote:
   ```go
   func formatCoord(v float32) string {
       return strconv.FormatFloat(float64(v), 'f', -1, 32)
   }
   ```
