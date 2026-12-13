## Context

See proposal.md and the run's explore brief. Measured with the vendored `maxminddb-golang` v1.13.1: IPinfo Core and MaxMind City/Enterprise store coordinates as MMDB double. A struct leaf whose Go type does not match the stored value fails the whole `Lookup`. A scalar leaf on an absent path keeps its zero value. A pointer leaf stays `nil` (`indirect` allocates only on decode). IP2Location `Get_all` returns float32 `0` for both axes when the package has no coordinate column (vendor `latitude_position` is zero for DB1–DB4 and DB7) or the row has no data.

## Goals / Non-Goals

**Goals:**

- `latitude` / `longitude` as Record keys, filled by the coordinate presets and by hand-written maps.
- No fake coordinate: an IP with no coordinate writes `null`.
- Keep the existing Field contract: type is explicit on the Field, never inferred from the Record key.

**Non-Goals:**

- Coordinates in allow/block decisions.
- Other vendor columns.
- Pairing `latitude` and `longitude` across merged sources (per-key `FillEmpty` stays).

## Decisions

- **Record stays strings.** Coordinates are string Record fields like the rest; formatting happens at the wrapper. Alternative: typed float fields on Record — rejected (every consumer of Record is a header write).
- **Field type `float64` with a `*float64` leaf.** `destType` returns `*float64` for `float64`. `record()` dereferences a non-nil pointer and skips a nil one. Alternative: plain `float64` leaf — rejected (absent path writes `0`). Alternative: `any` leaf — rejected (drops the "decode as the Field's type" contract; an interface leaf for no gain).
- **Formatting.** `strconv.FormatFloat(v, 'f', -1, 64)` for MMDB; BIN float32 uses bit size 32 so `41.85003` does not print as `41.850029`. No rounding: the vendor already chose the precision.
- **BIN `0,0` is empty.** `binColumn` returns empty for both axes when both are `0`. One axis at `0` with the other non-zero is kept (equator / prime meridian). Same reason as `usableMeta`: the vendor fills unavailable values with a sentinel.
- **BIN preset flag from the vendor table.** `ip2locMap` gains a `coords` flag. The DB matrix sets it on DB5, DB6, DB8, DB9, DB10, DB11–DB26 (vendor `latitude_position`); LITE DB5/DB9/DB11 reuse those rows. The generic `ip2location` preset maps coordinates too (best-effort unspecified package; the `0,0` rule keeps it `null` when the package lacks them). Alternative: map on every city package — rejected (DB3/DB4/DB7 have no column).
- **Presets.** `maxmind_city` adds `location.latitude` / `location.longitude` (`float64`); `maxmind_enterprise` clones city so it inherits them. `ipinfo_core` adds flat `latitude` / `longitude` (`float64`); `ipinfo_plus` clones core.
- **Key order.** `MetaKeys` lists `latitude`, `longitude` after `city` (docs order).

## Risks / Trade-offs

- `pkg/dbwrappers` is not in the Yaegi CI set (`Makefile` `YAEGI_PACKAGES`). The `*float64` leaf is covered by native tests only. Risk: Yaegi decodes pointer leaves differently. Mitigation: the decode path is `reflect.New` on a basic type, the same mechanism the dest already uses for the struct itself.
- A hand-written `fields` map that names a coordinate path without `type: float64` fails the whole MMDB Lookup (string leaf on a double), as any type mismatch does today. Docs say coordinates need `type: float64`.
