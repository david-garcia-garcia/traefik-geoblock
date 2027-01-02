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
- Simultaneous cache misses for one IP share one call to the service, except with the old Yaegi interpreter: see [Request coalescing](#request-coalescing).
- Some providers limit how long you may store their answers. Check their terms and lower `http.cacheTTL` if needed.

## Request coalescing

A browser opens several connections at once. When requests for the same IP miss the cache at the same time, the plugin can make a single call to the service and give its answer, or its failure, to all of them. This pattern is also known as single-flight. There is nothing to set. It depends on how Traefik runs the plugin:

| Traefik runs the plugin | Simultaneous cache misses for one IP |
| --- | --- |
| Compiled, for example with [traefik-with-plugins](https://github.com/david-garcia-garcia/traefik-with-plugins) | Share one call |
| With Yaegi v2: Traefik v3.8 or later with `experimental.defaultRuntimeVersion: v2` | Share one call |
| With the old Yaegi, the default in Traefik v3.8 and the only one before | Each one calls the service |

**Compiled and Yaegi v2.** Misses for the same IP in the same source's cache share one call. It runs in its own goroutine with a background context and belongs to no client. `http.timeout` limits its HTTP call to the service.

Each waiting request ends when the shared result arrives or when its own client disconnects, whichever comes first. A client that disconnects, even the one whose request started the call, ends only its own request. The other waiting requests get the answer or the same failure.

The call runs to the end even when every waiting client has disconnected. Its result is cached by the usual rules: an answer for `http.cacheTTL` (in memory, and in Redis if set), a failure or an answer without a country for 10 seconds, in memory only.

**Old Yaegi.** Coalescing is off, because that interpreter mishandles a `select` run by several goroutines at once: it can wake a waiting request with no answer and no error. The plugin detects it and says so in an `info` log line. Each cache miss makes its own call, tied to its own request. A client that disconnects cancels only its own call. A canceled lookup is not cached, so the next request for that IP calls the service again.

| The client disconnects during a lookup | Compiled and Yaegi v2 | Old Yaegi |
| --- | --- | --- |
| That request | Ends with `499`, backend not called | Ends with `499`, backend not called |
| Call to the service | Continues, even with no other request waiting | Canceled |
| Result | Cached by the usual rules | Not cached |

- With `http.cacheTTL: 0`, coalescing still applies where supported: only requests that arrive during a call share it, and nothing is kept afterward.
- Each Traefik instance makes its own call, also with Redis.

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
- **If the client disconnects during a lookup**, the request does not reach your backend (status `499` in the access log). With the old Yaegi interpreter, that request's call to the service is canceled and nothing is cached. Compiled or with Yaegi v2, the call is shared: it continues and its result is cached. See [Request coalescing](#request-coalescing).
- **Client IPs are sent to that service.** Private, loopback, link-local, multicast and carrier-grade NAT (`100.64.0.0/10`) addresses are not. Prefer `https`, and check the provider's terms.
