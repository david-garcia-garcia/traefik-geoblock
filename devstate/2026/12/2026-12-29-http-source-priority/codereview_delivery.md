# Delivery

## Motivation
Every `databaseSources` row reads a local BIN or MMDB file. An operator whose geo data sits behind an HTTP service (GeoJS, IP2Location.io, an in-house endpoint) cannot use it: `databaseType: http` fails plugin creation. PascalMinder/GeoBlock users have that model today and cannot bring it here.

The order of sources is also not configurable. The merge visits rows alphabetically by key and keeps the first non-empty value, so a row named `api` beats `local` only because of its name. That matters more once one of the rows costs a network call.

Left alone, those operators have to download a database they do not otherwise need, or put another service in front of Traefik.

Priority: P3 — missing capability with a workaround (a local database); no current operator or user harm

## Implementation
An http row sends one GET per lookup to its `url`, with `{ip}` replaced by the client IP the plugin already chose, and maps the response through the same `fields` map as the other formats: dotted JSON paths, or `$body` for plain text. The request ends within `http.timeout` (750ms by default), follows no redirects, and never sends private addresses. Values are checked before they become request headers.

`Combined`, the merge step, now owns three rules:
- Order: higher `priority` first, then the row key. The default is 0 for files and -100 for http, so existing configurations keep their order.
- Skipping: an http row is called only while a field it maps, and the middleware uses, is still empty.
- Failure: if an http row that maps the country fails and nobody else found one, the lookup fails and `banIfError` decides. File sources keep their current rule.

There is no cache, no coalescing of simultaneous lookups, and no shared Redis cache. Each has a debt note. Until the cache lands, the service is called on every request that needs it.

A `/httpsource` route runs an http row with a higher priority inside Traefik, including the fallback to the local file.

## What this changes
**Operators.** `databaseSources` rows accept `databaseType: http` (with `http.timeout`) and `priority`; enabling an http row sends client IPs to that service.
**Admin users.** None.
**Developers.** `dbprovider.Named` has `Priority`, `Remote` and `FillKeys`, and `dbwrappers` has `HTTPSource` and `ValidateHTTP`.
**End users.** None.
