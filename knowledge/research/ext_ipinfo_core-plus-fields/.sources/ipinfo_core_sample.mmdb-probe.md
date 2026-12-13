---
url: file:ipinfo_core_sample.mmdb
title: IPinfo Core sample MMDB decode (oschwald v1)
fetched: 2026-08-31
authority: source
ref: github.com/oschwald/maxminddb-golang@v1.13.1 against ipinfo/sample-database@ff663e00 IPinfo Core/ipinfo_core_sample.mmdb
---

Metadata: DatabaseType `ipinfo bundle_location_core_sample.mmdb`; IPVersion 6; NodeCount 263; RecordSize 32; BuildEpoch 1787474968.

`1.0.0.1` decoded as a flat map (no GeoIP2 nest):

`as_domain=cloudflare.com`, `as_name=Cloudflare, Inc.`, `as_type=hosting`, `asn=AS13335`, `city=Sydney`, `continent=Oceania`, `continent_code=OC`, `country=Australia`, `country_code=AU`, `is_anonymous=false`, `is_anycast=true`, `is_hosting=true`, `is_mobile=false`, `is_satellite=false`, `latitude=-33.86785`, `longitude=151.20732`, `postal_code=1001`, `region=New South Wales`, `region_code=NSW`, `timezone=Australia/Sydney`.

No `network` key. No `isp` key.

Re-probe 2026-12-13 (same reader, sample fetched from `ipinfo/sample-database` `main`): `latitude` / `longitude` decode into `any` as Go `float64` (MMDB double), not strings. A `float64` struct leaf on `latitude` decodes; a `float64` leaf on the string `city` fails the whole `Lookup` (`cannot unmarshal Sydney (string) into type float64`).
