[Documentation](README.md) › Databases

# Databases

The plugin answers from local GeoIP files. A free country database is included; add another vendor when you need city, provider or ASN.

Lookups are local by default, with no outbound call on the request path. Only an [`http` source](http-lookups.md) calls an external service. Enable **auto-update** and point `databaseAutoUpdateDir` at a persistent volume so the file stays current and hot-swaps without restarting Traefik.

## Choose your sources

An empty catalog opens the bundled IP2Location LITE country database (`default_ip2location`). Enable another source and set `default_ip2location.enabled: false` if you do not want both. Several enabled rows are consulted in [`priority`](#source-priority) order, and the first non-empty value of each field wins.

```yaml
databaseAutoUpdateDir: "/data/geoblock"
databaseSources:
  default_ip2location:
    enabled: false
  litezip:
    url: "https://download.ip2location.com/lite/IP2LOCATION-LITE-DB1.IPV6.BIN.ZIP"
    databaseType: bin
    archive: zip
    defaultFile: IP2LOCATION-LITE-DB1.IPV6.BIN
    fieldsPreconfigured: ip2location_lite
  # paid:
  #   url: "https://www.ip2location.com/download?token=YOUR_TOKEN&file=DB8BINIPV6"
  #   databaseType: bin
  #   archive: zip
  #   fieldsPreconfigured: ip2location_db8
  # lite:
  #   url: "https://ipinfo.io/data/ipinfo_lite.mmdb?token=YOUR_TOKEN"
  #   databaseType: mmdb
  #   archive: none
  #   fieldsPreconfigured: ipinfo_lite
  # geolite:
  #   url: "https://download.maxmind.com/geoip/databases/GeoLite2-Country/download?suffix=tar.gz"
  #   databaseType: mmdb
  #   archive: tar.gz
  #   fieldsPreconfigured: maxmind_country
  #   headers:
  #     Authorization: "Basic YOUR_BASE64_ACCOUNTID_LICENSEKEY"
```

Each enabled row needs `databaseType` (`bin`, `mmdb`, or [`http`](http-lookups.md)) and either `fieldsPreconfigured` or a `fields` map — not both. Token and permalink URLs with no file extension need `archive` (`zip`, `tar.gz`, or `none`).

## Built-in sources

Reserved catalog keys are inserted when missing. When you write one yourself, your row replaces the built-in one completely, so `enabled: false` is enough to turn it off, but turning one on needs the whole row:

```yaml
databaseSources:
  default_ip2location:
    enabled: false
  default_ipinfo:
    databaseType: mmdb
    defaultFile: ipinfo_lite.mmdb
    fieldsPreconfigured: ipinfo_lite
```

| Key | Inserted as | Type / archive | `fieldsPreconfigured` | Bundled `defaultFile` | URL |
| --- | --- | --- | --- | --- | --- |
| `default_ip2location` | enabled | `bin` / `zip` | `ip2location_lite` | `IP2LOCATION-LITE-DB1.IPV6.BIN` | `https://download.ip2location.com/lite/IP2LOCATION-LITE-DB1.IPV6.BIN.ZIP` |
| `default_ipinfo` | disabled | `mmdb` | `ipinfo_lite` | `ipinfo_lite.mmdb` | add `https://ipinfo.io/data/ipinfo_lite.mmdb?token=YOUR_TOKEN` to keep current |
| `default_maxmind` | disabled | `mmdb` | `maxmind_country` | `GeoIP2-Country-Test.mmdb` (official dummy Country fixture) | official GeoLite: operator row below |
| `default_geolite` | disabled | `mmdb` / `none` | `maxmind_country` | | unofficial `https://github.com/P3TERX/GeoLite.mmdb/raw/download/GeoLite2-Country.mmdb` |

## Vendor downloads

Token and account downloads are operator rows (any key name). Set `archive` on permalinks that have no path extension.

| Example key | Type / archive | `fieldsPreconfigured` | URL |
| --- | --- | --- | --- |
| `paid` | `bin` / `zip` | `ip2location_db8` | `https://www.ip2location.com/download?token=YOUR_TOKEN&file=DB8BINIPV6` |
| `asnlite` | `bin` / `zip` | `ip2location_asn` | `https://www.ip2location.com/download?token=YOUR_TOKEN&file=DBASNLITEBINIPV6` |
| `lite` | `mmdb` / `none` | `ipinfo_lite` | `https://ipinfo.io/data/ipinfo_lite.mmdb?token=YOUR_TOKEN` |
| `geolite` | `mmdb` / `tar.gz` | `maxmind_country` (or `maxmind_city` / `maxmind_asn`) | `https://download.maxmind.com/geoip/databases/GeoLite2-Country/download?suffix=tar.gz` plus `headers.Authorization: Basic …` |

## Source priority

![Animated diagram. Three sources are asked by priority and each one fills the fields still empty.](../assets/diagrams/sources.svg)

> [!NOTE]
> Available from v1.3.0-beta.1.

Any row accepts an integer `priority`. The highest is consulted first. A later source only fills the fields that are still empty, and is not consulted when it has nothing left to add. Rows with the same priority go in alphabetical order of their key.

An omitted `priority` is `0` for every type, so without it the order is alphabetical by key. The order in which you write the rows does not matter.

## Automatic updates

![Animated diagram. The bundled database answers at once while the current one is downloaded, stored and swapped in.](../assets/diagrams/auto-update.svg)

A source with a `url` is checked when the plugin starts and every 24 hours. It is downloaded when there is no dated file yet, or when that file is more than 30 days old. The age is that of the data, the date the vendor built it, not the day you downloaded it. Requests never wait for a download.

> A download or a copy fills the Linux page cache, so memory graphs that include file cache rise by up to the size of the files. The kernel frees that memory when something else needs it.

## Which file is used

`databaseSources.<name>.path` is the seed / fallback, not the live copy once a dated file is stored in `databaseAutoUpdateDir`. For each enabled source the plugin picks a file in this order:

1. **`databaseAutoUpdateDir`** — newest dated file for that catalog key (`YYYYMMDD_<catalogKey>.BIN` or `.mmdb`) when the dir is set.
2. **`path` on that source** — if it is an existing file (full path you mounted or copied).
3. **Bundled database** — `seeds/<defaultFile>` under the plugin install, found [where the plugin is installed](quick-start.md#where-the-plugin-finds-its-files). Do not put that relative name in `path`.

A dated file that cannot be read is skipped with a warning, and the fallback is used.

If none of those exist, it depends on the row. With a `url`, or with neither `path` nor `defaultFile`, the plugin starts with a warning and the source fails until a file arrives; if it is your only source, `banIfError` decides meanwhile. Otherwise the middleware does not start.

The bundled file is only used when there is nothing better: a stored download always goes first.

Set `databaseAutoUpdateDir` when a bound entry has a URL. Prefer a persistent volume that survives container replace. If the dir is empty, the plugin WARNs and writes dated files under the process temp dir (`traefik-geoblock`). That path is wiped on container replace — do not rely on `/tmp` in production. After a restart with an empty dir the plugin falls back to seed/`path` and downloads again.

```yaml
databaseAutoUpdateDir: "/data/geoblock"
#   volumes:
#     - geoblock-db:/data/geoblock
```

## Temporary copy

A `bin` database is read from disk on every lookup. The plugin can copy it to the temporary folder of the Traefik process, so lookups do not depend on where the file is stored. `copy` says when:

| `copy` | At startup | Then |
| --- | --- | --- |
| `none` | Opens the file where it is | Keeps reading it there. |
| `copy` | Waits for the copy | Reads the copy. |
| `deferred` | Opens the file where it is | Changes to the copy when it is ready, with no restart. |

```yaml
databaseSources:
  paid:
    databaseType: bin
    copy: deferred
    # url, archive, fieldsPreconfigured, ...
```

- **Downloads use `deferred` by default.** Traefik starts at once, even with a very large file.
- **A file in `path` is only copied when you set `copy` or `deferred`.** Bundled files are never copied.
- A copy needs as much free space in the temporary folder as the file takes. `none` needs none, but on a network volume lookups read over the network until the system has cached the data.
- After an update, `copy` and `deferred` keep the previous database until the new copy is ready. With no database open yet, the download is used at once and copied afterwards.
- If a copy fails, the plugin logs a warning, reads the file where it is stored and tries again at the next daily check.
- The plugin never changes a file it already stored. Do not overwrite or truncate it from outside while Traefik runs.
- Set the same value on every middleware that uses the same source. Different values open it twice.

Each copy logs `BIN copied` at `info`, with the time it took in `duration_ms`. With `deferred`, `BIN opened` with `reason=copy` says that lookups now read the copy.

An `mmdb` database is loaded into memory, so `copy` is an error on any other type.

> [!WARNING]
> `copy` replaces `localCopy` from v1.3.0-beta.2, which is now ignored. Change `localCopy: false` to `copy: none`, and `localCopy: true` to `copy: copy`.

## Lookup cache

`cacheMaxEntries` keeps the last lookups of a `bin` source in memory, by IP. It is off by default:

```yaml
databaseSources:
  paid:
    databaseType: bin
    cacheMaxEntries: 100000
    # path or url, fieldsPreconfigured, ...
```

- **Use it with Yaegi, when clients come back.** With the plugin compiled in Traefik it makes no difference that you can notice. See the [benchmarks](benchmarks.md).
- 100,000 entries take about 35 to 45 MB with the plugin compiled. When the cache is full, the IP not seen for longest leaves.
- Middlewares that use the same source with the same fields and size share one cache.
- A new version of the file starts from zero: nothing the old one said is used again.

It is an error on any other type: an `mmdb` is already in memory, and an `http` source has [its own cache](http-lookups.md).

## Network access

For automatic updates, allow outbound HTTPS to the vendor you configured:

- `download.ip2location.com` — IP2Location LITE DB1 (no token)
- `www.ip2location.com` — IP2Location token downloads (paid packages and ASN LITE)
- `ipinfo.io` — IPinfo Lite MMDB (token; the response redirects to IPinfo’s CDN)
- `download.maxmind.com` — MaxMind GeoLite2/GeoIP2 permalink (`accountId:licenseKey`; the response redirects)

An empty `databaseSources` still inserts enabled `default_ip2location` with the LITE ZIP URL, so auto-update still needs `download.ip2location.com` unless you disable that row or keep the reserved key without a URL. Lookups stay local either way, unless you add an `http` source.

## Fields

`fieldsPreconfigured` names a vendor column map. Record keys you can map in `requestHeaderEnrich` are `country`, `country_name`, `continent`, `continent_code`, `region`, `city`, `latitude`, `longitude`, `isp`, `domain`, `asn`. Coordinates are decimal strings (`51.5142`); an IP with no coordinate writes `null`. Extra vendor columns (ZIP, timezone, privacy flags) stay unused.

Every shipped name — IP2Location DB/LITE/ASN `file=` codes, IPinfo Lite/Core/Plus, MaxMind Country/City/ASN/ISP/Domain/Enterprise, and `geolite2_*` / `geoip2_*` aliases — is listed in [Preconfigured fields](fields-preconfigured.md).

`fields` is the same map written by hand (`country.iso_code: country`). Do not set both on one row.

A custom `fields` map:

```yaml
custom:
  databaseType: mmdb
  fields:
    country_code: country
    country.iso_code: country
    autonomous_system_number:
      key: asn
      type: uint32
    location.latitude:
      key: latitude
      type: float64
```

`type` is `string` (default), `uint32`, or `float64`. It must match how the file stores the value, or the lookup for that row fails. MaxMind ASN numbers are `uint32`; MaxMind and IPinfo coordinates are `float64`.
