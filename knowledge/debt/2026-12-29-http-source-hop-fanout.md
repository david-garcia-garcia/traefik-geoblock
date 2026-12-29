# Limit HTTP lookups per client request

IssueKey: 2026-12-29-http-source-priority
Size: large
Action: note

## Why this follow-up
The enrich stage looks up every IP that `ipHeaderStrategy` selects, one after another. With an http row each one is a request to the service. Measured: 500 IPs in `X-Forwarded-For` made 500 requests with `CheckAll` (the default), and with `CheckFirstNonePrivate` while the service answers 500.

## Why it was not taken
A limit changes which hops are evaluated, and any hop can deny a request, so it is a policy decision. This change warns at start and recommends `RightmostUntrusted`.

## Risks
A client can hold one request for the number of IPs times `http.timeout`, and spend the vendor quota.

## Context
`Plugin.enrich` in `pkg/geoblock/plugin.go`. After the first public country is written, later lookups only contribute their failure, so skipping them there is one option. The memory cache does not solve it: the client can list different IPs.

Prior art: PascalMinder/GeoBlock denies a request that lists more than 10 addresses in `X-Forwarded-For` and `X-Real-IP` together, before any lookup (its PR 126).
