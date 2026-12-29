[Documentation](README.md) › How it works

# How it works

Every request goes through the same steps, in the same order: find the client IP, look it up, write the headers, and only then decide whether to block.

![Animated diagram. A request goes through client IP, lookup, headers, skip rules and block rules before the application. A blocked request gets 403.](../assets/diagrams/request.svg)

Two consequences are worth remembering:

- **The lookup comes first.** A request you exclude from blocking still gets its headers.
- **Headers go on the request, not on the response.** Your application and the access log see them; the visitor does not.

## The order, step by step

1. `mode: disabled` → pass through
2. Read IPs from `ipHeaders` in list order and apply `ipHeaderStrategy`
3. `enrich` / `enrichandblock` → lookup and write `countryHeader` + `requestHeaderEnrich`
4. `enrich` (no block) → pass through
5. Skip blocking (enrichment already done): `ignoreVerbs`, then `includedPathsRegex` miss, then `excludedPathsRegex` match, then `bypassHeaders`
6. More public client IPs than `http.maxIPsPerRequest` (`enrichandblock` with an `http` source and `CheckAll` or `CheckFirstNonePrivate`) → `block:too_many_ips`
7. Lookup failed, no client IP, or no country header, and `banIfError` → `block:error`
8. `block` / `enrichandblock` → private and CIDR per selected IP, then country from `countryHeader`
9. `defaultAllow` if no country rule matched

The two halves of this list can live in different middlewares: see [Modes](modes.md).

## Inside the block rules

For each address to evaluate, the first rule that matches decides:

1. A private or loopback address follows `allowPrivate`.
2. `allowedIPBlocks` and `blockedIPBlocks`. When both match, the more specific range wins; with the same size, the allowed one.
3. `allowedCountries`, then `blockedCountries`.
4. `defaultAllow`.

Every address evaluated can deny the request. Which addresses are evaluated depends on [`ipHeaderStrategy`](client-ip.md).

## Learn more

- [Allow or block](blocking.md): the rules in detail.
- [Databases](databases.md) and [HTTP lookup services](http-lookups.md): where the answers come from.
- [Decision reasons](decision-reasons.md): what each step writes in the log.
