[Documentation](README.md) › Allow or block

# Allow or block

Decide who gets in, by country, by address range, or both. It needs `mode: enrichandblock` (the default) or a [`block` middleware after an `enrich` one](modes.md).

## Pick a policy

Block a few countries, let everybody else in:

```yaml
blockedCountries:
  - RU
  - CN
defaultAllow: true
```

Let in a few countries, block everybody else:

```yaml
allowedCountries:
  - ES
  - PT
defaultAllow: false # the default
```

Countries are two-letter ISO 3166-1 codes in uppercase: `us` never matches. A country on both lists is allowed. A public address that no source knows has the country `XX`: list `XX` to decide about it, or leave it to `defaultAllow`.

## Address ranges

A range wins over the country. Write a single address as a range too: `203.0.113.7/32`.

```yaml
allowedIPBlocks:
  - "203.0.113.0/24"    # a partner in a blocked country
blockedIPBlocks:
  - "203.0.113.128/25"  # except this half: the more specific range wins
```

To share long lists between middlewares, put them in `.txt` files, one CIDR per line with `#` for comments, and set `allowedIPBlocksDir` or `blockedIPBlocksDir`. The folder is read recursively when the plugin starts, so a change needs a restart. An invalid line is skipped with a warning. A folder that does not exist is ignored, and only the `debug` log says so.

## Private addresses

Private (RFC 1918 and IPv6 ULA) and loopback addresses follow `allowPrivate`, which is `false` by default, and no list changes that. If your proxy leaves its own address in `X-Forwarded-For`, read [Find the real client IP](client-ip.md) before turning it on.

## Skip rules

Some requests should never be blocked: health checks, CORS preflights, internal calls. Four settings do that, and those requests still get their headers.

- `ignoreVerbs`: by HTTP method.
- `includedPathsRegex`: when set, only matching requests can be blocked.
- `excludedPathsRegex`: matching requests are not blocked.
- `bypassHeaders`: requests with a header and value you choose. With several headers, one match is enough. Treat the value as a password.

`includedPathsRegex` and `excludedPathsRegex` are one Go RE2 regex each, matched against `{host}{path}` (for example `example.com/api/users`). The plugin uses `req.Host` as Traefik sent it and does not strip a port. Path starts with `/` and has no query string. Empty is unset (no effect). Include runs first; exclude still wins after a match. Skip-blocking requests were already enriched.

A public URL match is not a secret — anyone who can guess the path skips blocking. For health checks, `bypassHeaders` is stronger.

```yaml
includedPathsRegex: "^[^/]*/secure/.*"
excludedPathsRegex: "^[^/]*/(health|ready|live)$"
```

| Example | Matches |
| --- | --- |
| `^[^/]*/secure/.*` | `/secure/*` on any host |
| `^app\.example\.com/admin/.*` | `/admin/*` on that host |
| `^[^/]*/health$` | `/health` on any host |
| `^api\.example\.com/.*` | all paths on `api.example.com` |

In YAML, write a pattern with `\.` between single quotes. Between double quotes the backslash has to be doubled.

`ignoreVerbs` is case-insensitive. Those methods skip blocking and still get enrichment.

## Ban page

`banHtmlFilePath` empty means status only. If you set a path and that file is not there, the plugin uses the `geoblockban.html` it ships with, from [its own folder](quick-start.md#where-the-plugin-finds-its-files); when that is missing too, the middleware does not start. Placeholders: `{{.IP}}` and `{{.Country}}` (`Unknown` when the lookup failed). The HTML body is written only for GET; other methods get the status with no body. Do not pair HTML with status `204`.

## Why was this request blocked?

Set `logStatusDetailHeader` and keep that header in the access log. It says `block:blocked_country`, `pass:allowed_ip_block` and so on: see [Decision reasons](decision-reasons.md).
