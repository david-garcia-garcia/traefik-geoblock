[Documentation](README.md) › Decision reasons

# Decision reasons

Every value of the header you name in `logStatusDetailHeader`. Use it to find out why a request was blocked, or to chart decisions.

Format `{action}:{reason}`. These are the values on `X-Geoblock-Decision` (or whatever name you set) and in the dashboard donut. The header is written only in `block` / `enrichandblock`, and only when `logStatusDetailHeader` is set.

**Bypass (skip blocking after enrichment):**

| Value | Description | Example |
| --- | --- | --- |
| `pass:ignore_verb` | HTTP method is in `ignoreVerbs` | OPTIONS CORS preflight |
| `pass:not_included_regex` | `includedPathsRegex` is set and the request did not match | `/docs` when include is `/secure/.*` |
| `pass:excluded_regex` | Request matched `excludedPathsRegex` | `/health` |
| `pass:bypass_header` | Request matched `bypassHeaders` | Internal service with a secret header |

**Allowed by geo rules:**

| Value | Description | Example |
| --- | --- | --- |
| `pass:allow_private` | Private/internal IP and `allowPrivate` is true | `192.168.1.100` |
| `pass:allowed_ip_block` | CIDR in `allowedIPBlocks` or `allowedIPBlocksDir` | Trusted partner `203.0.113.50` |
| `pass:allowed_country` | Country is in `allowedCountries` | US when `allowedCountries: ["US"]` |
| `pass:default_allow` | No rule matched and `defaultAllow` is true | Unknown country, permissive config |
| `pass:error` | No client IP was found and `banIfError` is false | Misconfigured `ipHeaders` |
| `pass:none` | No address could be read as an IP and `banIfError` is false. Not with `RightmostUntrusted`, where `defaultAllow` decides. | `X-Forwarded-For: unknown` |

**Denied:**

| Value | Description | Example |
| --- | --- | --- |
| `block:allow_private` | Private/internal IP and `allowPrivate` is false | Internal IP, strict config |
| `block:blocked_ip_block` | CIDR in `blockedIPBlocks` or `blockedIPBlocksDir` | Known bad range |
| `block:blocked_country` | Country is in `blockedCountries` | Request from a blocked region |
| `block:default_allow` | No rule matched and `defaultAllow` is false | Unknown country, strict config |
| `block:too_many_ips` | The request has more public client IPs than `http.maxIPsPerRequest`. Only with an `http` source and `CheckAll` or `CheckFirstNonePrivate`. | 50 addresses in `X-Forwarded-For` |
| `block:error` | `banIfError` is true, and the lookup failed, there is no client IP, an address is not an IP, or `countryHeader` is missing or `null` in `block` mode. A skip reason above wins over a failed lookup. | Database lookup failure |

To keep the header in the Traefik access log, see [Access logs and dashboards](enrichment.md#access-logs-and-dashboards).
