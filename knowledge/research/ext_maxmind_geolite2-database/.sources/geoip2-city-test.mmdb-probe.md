---
url: https://github.com/maxmind/MaxMind-DB/raw/main/test-data/GeoIP2-City-Test.mmdb
title: GeoIP2 City / Enterprise test MMDB coordinate decode (oschwald v1)
fetched: 2026-12-13
authority: source
ref: github.com/oschwald/maxminddb-golang@v1.13.1 against maxmind/MaxMind-DB test-data GeoIP2-City-Test.mmdb and GeoIP2-Enterprise-Test.mmdb
---

`81.2.69.160` in both files: `location.latitude` decoded into `any` as Go `float64` `51.5142` (MMDB double).

`2a02:cf40::` in GeoIP2-City-Test: a 4-key record whose `location.latitude` is `62` (float64).

Decoder behavior with a `reflect.StructOf` dest:
- A leaf whose Go type does not match the stored value fails the whole `Lookup` (`cannot unmarshal map into type float64`).
- A scalar `float64` leaf on an absent path keeps `0`. A pointer leaf stays `nil` (`indirect` allocates only when a value is decoded, `decoder.go:285`).
