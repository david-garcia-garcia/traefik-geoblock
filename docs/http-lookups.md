[Documentation](README.md) › HTTP lookup services

# HTTP lookup services

No database file at hand, or a field only a service has? Ask an HTTP service for each address, on its own or next to a local database.

> [!NOTE]
> Available from v1.3.0-beta.1.

`databaseType: http` asks an HTTP service for each client IP instead of reading a local file.

```yaml
databaseSources:
  default_ip2location:
    enabled: false        # otherwise the local database answers first
  geojs:
    databaseType: http
    url: "https://get.geojs.io/v1/ip/country/{ip}.json"
    fields:
      country: country    # JSON path: field
```

| Setting | Role |
| --- | --- |
| `url` | `http` or `https` address. `{ip}` is replaced by the client IP and is required, in the path or the query. |
| `headers` | Sent with every request, for example `Authorization` |
| `fields` | Dotted JSON path to field (`location.country.code: country`, `subdivisions.0.name: region`). For a plain-text response use `$body: country` (`$$body` in Docker Compose labels), as the only entry. Docker labels split keys at dots, so nested paths need YAML configuration. |
| `http.timeout` | Limit for each request, as a duration. Default `750ms`. |
| `http.maxIPsPerRequest` | A client request with more public IPs to evaluate than this is blocked without calling the service. Default `10`. Private and loopback IPs do not count; IPs in `allowedIPBlocks` do. With several `http` rows, the lowest value applies. It has no effect with `CheckFirst` or `RightmostUntrusted`, which look up one IP. |
| `http.cacheTTL` | How long an answer is reused, as a duration. Default `24h`, minimum `1s`. `0` turns the cache off. |
| `http.cacheMaxEntries` | IPs kept in memory; the least recently used is dropped first. Default `10000`. Failures are counted apart, with the same limit. |
| `http.coalesceLookups` | `true` sends one request when several client requests for the same uncached IP arrive together. Default `false`. **Only with Yaegi v2 or the plugin compiled into Traefik**: see [One request per IP](#one-request-per-ip). |
| `http.redis.address` | `host:port` of an optional Redis or Valkey, shared by your Traefik instances. See [Cache](#cache). |
| `http.redis.username`, `http.redis.password`, `http.redis.database`, `http.redis.tls` | Optional. `tls: true` checks the certificate against the system roots. |

`fieldsPreconfigured`, `archive`, `path` and `defaultFile` do not apply to an `http` row.

To use a local database and ask the service only for what it lacks, leave both enabled and give the service a negative `priority`. To prefer the service and keep the local database as a fallback, give it a positive one:

```yaml
requestHeaderEnrich:
  X-Geo-City: city
databaseSources:
  # default_ip2location stays enabled as the fallback
  remote:
    databaseType: http
    priority: 10
    url: "https://api.ip2location.io/?ip={ip}&format=json"
    headers:
      Authorization: "Bearer YOUR_KEY"
    fields:
      country_code: country
      city_name: city
```

## Cache

![Animated diagram. Answers come from memory, then Redis if you set it, then the service.](../assets/diagrams/http-cache.svg)

Answers are cached in memory for `http.cacheTTL`. Middlewares whose rows have the same key and settings share one cache, and it survives a configuration reload.

With several Traefik instances, or to keep answers across restarts, add Redis:

```yaml
databaseSources:
  geojs:
    databaseType: http
    url: "https://get.geojs.io/v1/ip/country/{ip}.json"
    fields:
      country: country
    http:
      cacheTTL: 24h
      redis:
        address: "redis:6379"
        password: "YOUR_PASSWORD"
```

- **Failures and answers without a country are kept for 10 seconds**, in memory only. An outage does not make every request wait for `http.timeout`, but a client that hit a failure gets the same result for up to 10 seconds.
- **Redis is never required.** If it fails, memory and the service are used, and a warning is logged at most once per minute. Each command is limited to 250 ms, so when Redis stops answering the first few uncached requests can take up to 0.5 s longer; after that it is only retried now and then.
- **With Redis, memory keeps an answer for at most 10 minutes** before reading Redis again, so an answer can be up to 10 minutes older than `http.cacheTTL`.
- **Client IPs are stored in Redis**, in the key, until `http.cacheTTL` ends. Protect access to it: whoever can write there can change a client's country.
- **Changing `url`, `headers`, `fields` or `http.cacheTTL` starts an empty cache.** Old Redis keys (`geoblock:http:v1:…`) expire on their own.
- Simultaneous first requests from one IP can each call the service, unless you turn on [`http.coalesceLookups`](#one-request-per-ip).
- Some providers limit how long you may store their answers. Check their terms and lower `http.cacheTTL` if needed.

## One request per IP

A browser opens several connections at once. If its IP is not in the cache yet, each of them calls the service. With `http.coalesceLookups: true` they wait for a single call and share its answer, or its failure:

```yaml
databaseSources:
  geojs:
    databaseType: http
    url: "https://get.geojs.io/v1/ip/country/{ip}.json"
    fields:
      country: country
    http:
      coalesceLookups: true
```

> [!WARNING]
> Turn it on only if Traefik runs the plugin in one of these two ways:
>
> - **Compiled into Traefik**, for example with [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins).
> - **With Yaegi v2**: Traefik v3.8 or later with `experimental.defaultRuntimeVersion: v2`. Traefik v3.8 still uses the old interpreter (`v1`) unless you set it.
>
> The old interpreter mixes up requests that wait at the same time, so some would continue without a country. The plugin does not detect this: it is off by default, and turning it on is up to you.

- A client that leaves does not end the call, because others may be waiting for it. `http.timeout` still limits it.
- Each Traefik instance makes its own call, also with Redis.
- It works with `http.cacheTTL: 0` too: only requests that arrive during a call share it.

## Common providers

Set these as `url` and `fields` of an `http` row. Limits and terms were read on 2026-12-29; check the provider's current ones.

| Provider | `url` | `fields` | Key and limits |
| --- | --- | --- | --- |
| [GeoJS](https://www.geojs.io/docs/v1/endpoints/country/) | `https://get.geojs.io/v1/ip/country/{ip}.json` | `country: country` | No key |
| GeoJS, plain text | `https://get.geojs.io/v1/ip/country/{ip}` | `$body: country` | No key |
| [country.is](https://country.is/) | `https://api.country.is/{ip}` | `country: country` | No key, 10 requests per second. An IP it does not know is a 404, which counts as a failure. |
| [ipwho.is](https://ipwhois.io/documentation) | `https://ipwho.is/{ip}` | `country_code: country`<br>`region: region`<br>`city: city` | No key, 1,000 requests per day |
| [ip-api.com](https://ip-api.com/docs/api:json) | `http://ip-api.com/json/{ip}` | `countryCode: country`<br>`regionName: region`<br>`city: city` | No key, 45 requests per minute, no commercial use, **no HTTPS** |
| [ipapi.co](https://ipapi.co/api/) | `https://ipapi.co/{ip}/json/` | `country_code: country`<br>`region: region`<br>`city: city` | Answers 429 over its quota, which counts as a failure |
| [DB-IP](https://db-ip.com/api/) | `https://api.db-ip.com/v2/free/{ip}` | `countryCode: country`<br>`stateProv: region`<br>`city: city` | No key for the `free` path |
| [IP2Location.io](https://www.ip2location.io/ip2location-documentation) | `https://api.ip2location.io/?ip={ip}` | `country_code: country`<br>`region_name: region`<br>`city_name: city` | `Authorization: "Bearer YOUR_KEY"`. 1,000 requests per day without a key, 50,000 per month with a free one. |
| [IPinfo Lite](https://ipinfo.io/developers/lite-api) | `https://api.ipinfo.io/lite/{ip}?token=YOUR_TOKEN` | `country_code: country` | Free token, no request limit |
| [MaxMind GeoLite](https://dev.maxmind.com/geoip/docs/web-services/requests/) | `https://geolite.info/geoip/v2.1/country/{ip}` | `country.iso_code: country` | `Authorization: "Basic BASE64"`, where `BASE64` encodes `ACCOUNT_ID:LICENSE_KEY`. Daily limit. The paid service uses `geoip.maxmind.com`. |
| [ipgeolocation.io](https://ipgeolocation.io/documentation/ip-geolocation-api.html) | `https://api.ipgeolocation.io/v3/ipgeo?apiKey=YOUR_KEY&ip={ip}` | `location.country_code2: country` | 1,000 credits per day on the free plan |

`Authorization` goes in `headers`. MaxMind and ipgeolocation.io use nested paths, so configure them in YAML, not in Docker labels.

IP2Location, IPinfo and MaxMind also publish databases that this plugin reads locally, with no call per request. Prefer those unless you need the service.

Two services can back each other up. The second is only called when the first fails or does not know the country:

```yaml
databaseSources:
  default_ip2location:
    enabled: false
  geojs:
    databaseType: http
    priority: 20
    url: "https://get.geojs.io/v1/ip/country/{ip}.json"
    fields:
      country: country
  countryis:
    databaseType: http
    priority: 10
    url: "https://api.country.is/{ip}"
    fields:
      country: country
```

## Before you enable one

- **The first request from each IP waits for the service.** Later ones use the [cache](#cache). The service is not called when earlier sources already filled every field you use.
- **It also runs for traffic that is never blocked** (`ignoreVerbs`, excluded paths, `bypassHeaders`, allowed CIDRs), because enrichment comes first.
- **If it is your only source, a failure follows `banIfError`.** With the default `true`, clients are blocked while the service is down. If another source answers, the failure is only logged; when that source does not know the country either, it is an unknown country and `defaultAllow` decides. A failure is a connection error, a timeout, a status other than 200, a body that is not JSON (unless you use `$body`) or is over 64 KiB, or a country that is not a two-letter code. Redirects are not followed.
- **Use `ipHeaderStrategy: RightmostUntrusted`.** With `CheckAll`, a client can list several addresses in `X-Forwarded-For` and each one becomes a call, one after another, up to `http.maxIPsPerRequest`. `CheckFirstNonePrivate` does the same while the service is failing. Over that limit, `enrichandblock` blocks the request even if `banIfError` is `false`. `enrich` cannot block, so it looks up the first IPs within the limit and ignores the rest. If they have no country it writes `null`, and the `block` middleware after it applies `banIfError`.
- **If the client disconnects during a lookup**, the call to the service is canceled and the request does not reach your backend (status `499` in the access log).
- **Client IPs are sent to that service.** Private, loopback, link-local, multicast and carrier-grade NAT (`100.64.0.0/10`) addresses are not. Prefer `https`, and check the provider's terms.
