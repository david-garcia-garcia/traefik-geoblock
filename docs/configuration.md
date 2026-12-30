[Documentation](README.md) › Configuration reference

# Configuration reference

Every setting of the middleware. All of them are optional.

## Mode

| Setting | Default | What it does |
| --- | --- | --- |
| `mode` | `enrichandblock` | `enrich`, `block`, `enrichandblock` or `disabled`. See [Modes](modes.md). |

## Client IP

See [Find the real client IP](client-ip.md).

| Setting | Default | What it does |
| --- | --- | --- |
| `ipHeaders` | `x-forwarded-for`, `x-real-ip` | Where to read client IPs, in order. `remoteAddress` is the direct connection. |
| `ipHeaderStrategy` | `CheckAll` | Which address to evaluate when there are several: `CheckAll`, `CheckFirst`, `CheckFirstNonePrivate` or `RightmostUntrusted`. |
| `trustedProxies` | none | CIDRs or addresses to skip. Only with `RightmostUntrusted`. |

## Request headers

See [Add country, city and ASN](enrichment.md).

| Setting | Default | What it does |
| --- | --- | --- |
| `requestHeaderEnrich` | none | Header name to [field](databases.md#fields), such as `X-Geo-City: city`. |
| `countryHeader` | `X-IPCountry` | The country, from the lookup to the block rules. |
| `logStatusDetailHeader` | none | Header that gets the [decision](decision-reasons.md). Not written in `enrich` or `disabled`. |

## Block rules

See [Allow or block](blocking.md).

| Setting | Default | What it does |
| --- | --- | --- |
| `allowedCountries`, `blockedCountries` | none | Two-letter ISO 3166-1 codes, in uppercase. |
| `defaultAllow` | `false` | When no country or CIDR rule matches. |
| `allowPrivate` | `false` | RFC 1918, IPv6 ULA and loopback addresses (country `PRIVATE`). |
| `allowedIPBlocks`, `blockedIPBlocks` | none | CIDR lists. The more specific range wins. |
| `allowedIPBlocksDir`, `blockedIPBlocksDir` | none | Folders with `.txt` files of CIDRs, read at start. |
| `disallowedStatusCode` | `403` | Status of a blocked request. |
| `banHtmlFilePath` | none | [Ban page](blocking.md#ban-page). |

## Skip rules

See [Skip rules](blocking.md#skip-rules). The headers are still written.

| Setting | Default | What it does |
| --- | --- | --- |
| `ignoreVerbs` | none | HTTP methods that are never blocked. |
| `includedPathsRegex` | none | When set, only matching requests can be blocked. |
| `excludedPathsRegex` | none | Matching requests are not blocked. |
| `bypassHeaders` | none | Header name to value. A request that has any of them is not blocked. |

## When a lookup fails

| Setting | Default | What it does |
| --- | --- | --- |
| `banIfError` | `true` | Block when the lookup fails, the country header is missing or there is no client IP. `false` is fail-open on lookup only: CIDR, private, country lists and `defaultAllow` still apply. |

## Databases

See [Databases](databases.md).

| Setting | Default | What it does |
| --- | --- | --- |
| `databaseAutoUpdateDir` | temporary folder | Where downloads are stored. Use a persistent volume. |
| `databaseSources` | the bundled IP2Location LITE | Map of sources. The key is a name you choose. |

Each entry of `databaseSources`:

| Setting | Default | What it does |
| --- | --- | --- |
| `enabled` | `true` | Turn a source off without removing it. |
| `databaseType` | required | `bin`, `mmdb` or `http`. |
| `url` | none | File to download, or the address of the [HTTP service](http-lookups.md) with `{ip}`. |
| `headers` | none | Sent with the download or the lookup. |
| `archive` | from the URL | `zip`, `tar.gz` or `none`. Set it when the URL has no file extension. |
| `path` | none | A file you provide. It is the fallback when there is no download yet. |
| `defaultFile` | none | Name of a file bundled with the plugin. |
| `copy` | `deferred` for downloads | `bin` only. When the file is [copied to the temporary folder](databases.md#temporary-copy): `none`, `copy` or `deferred`. |
| `cacheMaxEntries` | `0` | `bin` only. Lookups to [keep in memory](databases.md#lookup-cache). `0` is no cache. |
| `fieldsPreconfigured` | none | [Field map of a vendor package](fields-preconfigured.md). This or `fields` is required, not both. |
| `fields` | none | The same [map, by hand](databases.md#fields). |
| `priority` | `0` | [Higher is asked first](databases.md#source-priority). |
| `http` | | Timeout, limits, cache and Redis of an [HTTP service](http-lookups.md). |

## Logs

They go to the output of the Traefik process.

| Setting | Default | What it does |
| --- | --- | --- |
| `logLevel` | `info` | `trace`, `debug`, `info`, `warn` or `error`. |
| `logFormat` | `text` | `text` or `json`. |

## Full example

```yaml
http:
  middlewares:
    geoblock:
      plugin:
        geoblock:
          mode: enrichandblock
          defaultAllow: false
          allowPrivate: true             # default is false
          banIfError: true              # default true (fail-closed until a handle exists)
          disallowedStatusCode: 403

          allowedCountries:
            - US
            - CA
            - GB
          blockedCountries:
            - RU
            - CN

          allowedIPBlocks:           # private ranges follow allowPrivate, not this list
            - "198.51.100.0/24"
            - "2001:db8::/32"
          blockedIPBlocks:
            - "203.0.113.0/24"
          # Directory of .txt files (one CIDR per line, # comments). Scanned
          # recursively at plugin start. Useful for shared ConfigMaps.
          # File changes need a plugin restart.
          # allowedIPBlocksDir: "/data/allowed-ips/"
          # blockedIPBlocksDir: "/data/blocked-ips/"

          ipHeaders:
            - x-forwarded-for
            - x-real-ip
            # - cf-connecting-ip          # Cloudflare
            # - remoteAddress             # SYNTHETIC: req.RemoteAddr
          ipHeaderStrategy: CheckAll   # CheckAll | CheckFirst | CheckFirstNonePrivate | RightmostUntrusted
          # trustedProxies:              # only with RightmostUntrusted
          #   - 10.10.60.0/24
          ignoreVerbs:
            - OPTIONS
            - HEAD
          includedPathsRegex: ""
          excludedPathsRegex: ""
          # Empty bypassHeaders values are rejected at plugin creation.
          bypassHeaders:
            X-Internal-Request: "true"

          countryHeader: X-IPCountry
          requestHeaderEnrich:
            X-Geo-Country: country
            X-Geo-Country-Name: country_name
          logStatusDetailHeader: X-Geoblock-Decision

          databaseAutoUpdateDir: "/data/geoblock"
          databaseSources:
            default_ip2location:     # a reserved key replaces the built-in row
              url: "https://download.ip2location.com/lite/IP2LOCATION-LITE-DB1.IPV6.BIN.ZIP"
              databaseType: bin
              defaultFile: IP2LOCATION-LITE-DB1.IPV6.BIN
              fieldsPreconfigured: ip2location_lite

          logLevel: info                 # trace | debug | info | warn | error
          logFormat: json                # json | text (default text)
          # Plugin logs go to stdout (Traefik process log).
          # banHtmlFilePath: "/path/to/geoblockban.html"   # {{.IP}} {{.Country}}; GET only
          # With ban HTML, use a real status (not 204).
```
