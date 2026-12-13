# Spec

1. [wrong] Coordinate presets on LITE DB6/DB8/DB10 — `pkg/dbwrappers/presets_bin.go:55` — `specs/core_geoblock_database_source-catalog/spec.md` "Coordinate presets" says BIN presets SHALL map `latitude` / `longitude` only on DB5, DB6, DB8, DB9, DB10, DB11–DB26, LITE DB5, DB9, DB11 and generic `ip2location`, and "Other presets SHALL NOT map coordinates"; the LITE loop reuses `db[n]` for n=1..11, so `ip2location_lite_db6`, `ip2location_lite_db8` and `ip2location_lite_db10` also map coordinates (docs table rows at `docs/fields-preconfigured.md:71` and below agree with the code, while the prose at `docs/fields-preconfigured.md:27` agrees with the spec)
   Fix: Pick one contract: either amend the change spec, design and `docs/fields-preconfigured.md:27` to name LITE DB6, DB8, DB10 (the LITE rows reuse the commercial vendor rows), or clear `coords` for LITE n=6, 8, 10 in the loop and drop latitude/longitude from those docs table rows
   Status: open
   Argument: none.
