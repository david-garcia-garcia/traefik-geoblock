# core_geoblock_database_http-lookup Specification

## Purpose
Defines how a catalog row with `databaseType` `http` looks an IP up in an HTTP service: the request it sends, how the response fills the Record, and which responses are failures.

## Requirements

### Requirement: HTTP row configuration
An `http` row SHALL set `url` to an `http` or `https` URL that contains `{ip}` in the path or query and not in the host. It SHALL set `fields`. `http.timeout` SHALL be a positive duration and SHALL default to 750ms. `archive`, `path` or `defaultFile` on an `http` row, and `http.timeout` on a `bin` or `mmdb` row, SHALL fail plugin creation. An `http` row SHALL NOT start auto-update and SHALL NOT need `databaseAutoUpdateDir`.

#### Scenario: URL without the placeholder fails
- **WHEN** an enabled `http` row sets `url` to `https://geo.example/lookup`
- **THEN** plugin creation fails

#### Scenario: Placeholder in the host fails
- **WHEN** an enabled `http` row sets `url` to `https://{ip}/country`
- **THEN** plugin creation fails

#### Scenario: Invalid timeout fails
- **WHEN** an enabled `http` row sets `http.timeout` to `soon`
- **THEN** plugin creation fails

### Requirement: One bounded GET per lookup
A lookup SHALL send one GET with `{ip}` replaced by the normalized client IP and with the row `headers`. It SHALL end within `http.timeout`. It SHALL NOT follow redirects. An IP that is not global unicast, is private, or is in shared address space (`100.64.0.0/10`) SHALL return an empty Record without a request.

#### Scenario: Request carries IP and headers
- **WHEN** the row `url` is `https://geo.example/{ip}` with header `Authorization: Bearer k` and the client IP is `8.8.8.8`
- **THEN** the service receives `GET /8.8.8.8` with that header

#### Scenario: Slow service
- **WHEN** the service does not answer within `http.timeout`
- **THEN** the lookup fails

### Requirement: Response fills mapped keys
`fields` SHALL map dotted JSON paths to Record keys; a numeric part is an array index. The path `$body` SHALL map the whole trimmed response text and SHALL NOT be combined with other paths. Missing, null, object and array values SHALL leave the key empty. A value longer than 256 bytes or with control characters SHALL leave the key empty. Country SHALL be uppercased. An empty country or `-` SHALL be an unknown country.

#### Scenario: Nested JSON path
- **WHEN** `fields` maps `location.country.code` to `country` and the body is `{"location":{"country":{"code":"es"}}}`
- **THEN** Record country is `ES`

#### Scenario: Plain text
- **WHEN** `fields` maps `$body` to `country` and the body is `ES` with a trailing newline
- **THEN** Record country is `ES`

### Requirement: HTTP lookup failures
A transport error, a timeout, a status other than 200, a body over 64 KiB, a body that is not JSON when JSON paths are mapped, and a country that is not two letters SHALL be lookup errors. The error and the log line SHALL NOT contain the URL or header values. Each failure SHALL be logged as a warning with the row key.

#### Scenario: Error page with status 200
- **WHEN** `fields` maps `$body` to `country` and the body is an HTML page
- **THEN** the lookup fails

#### Scenario: Token stays out of the error
- **WHEN** the row `url` has a token in its query and the service is unreachable
- **THEN** the error text does not contain the token

### Requirement: Client IPs per request are limited
`http.maxIPsPerRequest` SHALL default to 10; a negative value, or the setting on a `bin` or `mmdb` row, SHALL fail plugin creation. With several open `http` rows the lowest value SHALL apply. Only public IPs SHALL count. Over the limit, `enrichandblock` SHALL call no source, SHALL write `null` on every enrich header, and SHALL deny the request with reason `too_many_ips` whatever `banIfError` and `defaultAllow` say, unless a block skip rule matches. `enrich` cannot deny: it SHALL evaluate only the IPs within the limit, and SHALL write a `null` country when they have none. `CheckFirst` and `RightmostUntrusted` evaluate one IP and SHALL NOT be limited. Without an open `http` row there SHALL be no limit.

#### Scenario: Too many addresses with fail-open settings
- **WHEN** `ipHeaderStrategy` is `CheckAll`, `banIfError` is `false`, and `X-Forwarded-For` lists 11 public IPs
- **THEN** the request is denied
- **AND** the service receives no request

#### Scenario: Blocked client lists more addresses in an enrich and block chain
- **WHEN** `enrich` runs before `block`, the first evaluated IP is in a blocked country, and the client lists 20 more IPs
- **THEN** `countryHeader` holds the blocked country and `block` denies the request

### Requirement: Client disconnect ends the lookup
When the client request is canceled during a lookup, the call to the service SHALL end, no other source SHALL answer in its place, the next handler SHALL NOT be called, and the response status SHALL be 499. The cancellation SHALL NOT be logged as a service failure.

#### Scenario: Client leaves while the service is slow
- **WHEN** the client disconnects before the service answers and `banIfError` is `false`
- **THEN** the call to the service is canceled
- **AND** the backend receives nothing
