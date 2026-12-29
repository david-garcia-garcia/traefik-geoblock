[Documentation](README.md) › Find the real client IP

# Find the real client IP

Behind a load balancer or a CDN, the address that connects to Traefik is not the visitor's. The visitor's is in a header, and visitors can write in that header too.

![Animated diagram. A forged address, the real one and the load balancer in one chain, and which of them each ipHeaderStrategy evaluates.](../assets/diagrams/client-ip.svg)

> [!TIP]
> Behind proxies you know, use `RightmostUntrusted` and list them in `trustedProxies`. It is the only strategy that a visitor cannot steer by sending a forged header.

## Where the address is read

`ipHeaders` cannot be empty (except `mode: disabled`, which skips this check). Header order matters: headers are read in list order; within a header, IPs are left-to-right (leftmost is usually the original client). A port after the address is removed.

`remoteAddress` is a synthetic name for `req.RemoteAddr` (the direct connection). Use it when you also need the hop that connected to Traefik:

```yaml
ipHeaders:
  - x-forwarded-for
  - remoteAddress
```

## Which address counts

| `ipHeaderStrategy` | Which IPs are evaluated |
| --- | --- |
| `CheckAll` | Every IP found (default) |
| `CheckFirst` | Only the first IP |
| `CheckFirstNonePrivate` | First public IP; if none, the last private hop |
| `RightmostUntrusted` | Walk the selected chain from the right; skip `trustedProxies`; evaluate one hop |

`CheckAll` / `CheckFirst` / `CheckFirstNonePrivate` still concatenate every present `ipHeaders` entry and keep the first occurrence of a repeated IP. They read only the first field line of each header.

## RightmostUntrusted

This strategy uses the same rule as Traefik `ipStrategy.excludedIPs`: walk hops from the right, skip trusted proxies, evaluate exactly one hop. A client cannot pick the country by forging left-side hops.

Forwarding headers (every `ipHeaders` entry except `remoteAddress`) are alternatives, tried in config order, so list them by priority. The first header that yields at least one hop is the selected header; a header that is absent, empty, or has no address in it (`" , "`) is skipped. Later forwarding headers are ignored for that request; they are never concatenated. The default `ipHeaders` (`x-forwarded-for`, `x-real-ip`) stays valid: `X-Forwarded-For` when present, else `X-Real-IP`.

`remoteAddress`, when listed, must be last and always closes the chain. A direct peer that is not in `trustedProxies` is then the evaluated hop, so every forwarding header is ignored. Omitting `remoteAddress` is allowed (one warning at creation): headers are trusted without checking who sent them. Put `remoteAddress` last so a request that did not come through your proxies cannot choose a header.

Several HTTP field lines of the selected header are one list (every line, in order, each split on `,`).

```yaml
ipHeaders:
  - cf-connecting-ip     # requests that come through Cloudflare
  - x-forwarded-for      # requests that come through the load balancer
  - remoteAddress        # always last: the direct peer
ipHeaderStrategy: RightmostUntrusted
trustedProxies:
  - 10.10.60.0/24        # load balancer
  - 173.245.48.0/20      # Cloudflare range (example; use the published list)
```

Each proxy in front of Traefik must overwrite or strip every configured forwarding header it does not set. Otherwise a client that can get an earlier header through (for example `CF-Connecting-IP` through a load balancer that only sets `X-Forwarded-For`) picks the header. Binding each header to the proxies allowed to set it is not implemented.

When every hop is a trusted proxy (a load balancer health check, an internal call from inside the proxy chain), the leftmost hop, where the request started, is evaluated. A private load balancer address therefore follows `allowPrivate`, and no CIDR list changes that. To let its health checks in with `allowPrivate: false`, use a [skip rule](blocking.md#skip-rules). Only a request with no hop at all goes to the `banIfError` path.

When the evaluated hop is not an IP address (for example `CF-Connecting-IP: garbage`), `banIfError: true` blocks it; with `banIfError: false`, `defaultAllow` decides.

`trustedProxies` entries are CIDRs or single addresses (`10.10.60.5`, `2001:db8::1`, `::ffff:10.10.60.5`). A single address trusts only that host; an IPv4-mapped address is the IPv4 host.

`trustedProxies` is rejected with `CheckAll` / `CheckFirst` / `CheckFirstNonePrivate`. Empty `trustedProxies` with `RightmostUntrusted` is valid: the rightmost hop (often the direct peer) is the client.

Traefik entrypoint `forwardedHeaders.trustedIPs` runs before this plugin. When the TCP peer is not in that list and `insecure` is false, Traefik deletes managed `X-Forwarded-*` / `X-Real-Ip` and then fills empties: `X-Forwarded-For` is empty at middleware time, `X-Real-Ip` is the TCP peer, and `req.RemoteAddr` is still the TCP peer. Listing `remoteAddress` last still gives this plugin a hop to evaluate.

## Several addresses in one request

Country allow/block uses the single `countryHeader` value (first public country written). `CheckAll` still applies CIDR and private rules to every selected IP. To choose which hop’s country is written, use another strategy. To deny a later hop by address, use `blockedIPBlocks`, or omit that hop from `ipHeaders`.

**Every selected hop can deny.** An earlier allowed hop does not vouch for the ones after it; `pass:{reason}` names the first *allowing* hop. If a forwarding proxy leaves its own private address in the chain, set `allowPrivate: true` or use `CheckFirstNonePrivate` — `allowedIPBlocks` cannot allow a private hop, because private, IPv6 ULA, and loopback addresses answer to `allowPrivate` before the CIDR lists are consulted. CGNAT (`100.64/10`), link-local, and benchmark IPs are not `PRIVATE`; they enrich as `XX`.

On lookup modes, `countryHeader` starts as `PRIVATE` and is overwritten by the first real country. An IP header value the plugin cannot parse enriches as `XX`, never as itself. The header only ever carries an ISO country, `PRIVATE`, `XX`, or `null` when the request goes over [`http.maxIPsPerRequest`](http-lookups.md). It also stays `PRIVATE` when the request has no address to read. A public IP for which no enabled source returns a country is `XX`, so it reaches the country rules and `defaultAllow` rather than `allowPrivate`. `XX` is ISO 3166-1 user-assigned and may be listed in `allowedCountries` / `blockedCountries`. An IP2Location `bin` miss (`country_short` `-`) is empty at merge, so a later catalog source may fill country and a BIN-only miss still writes `XX`.
