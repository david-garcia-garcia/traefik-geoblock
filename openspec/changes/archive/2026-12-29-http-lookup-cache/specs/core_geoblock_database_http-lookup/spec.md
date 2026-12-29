## MODIFIED Requirements

### Requirement: HTTP row configuration
An `http` row SHALL set `url` to an `http` or `https` URL that contains `{ip}` in the path or query and not in the host. It SHALL set `fields`. `http.timeout` SHALL be a positive duration and SHALL default to 750ms. `archive`, `path` or `defaultFile` on an `http` row, and any `http` setting on a `bin` or `mmdb` row, SHALL fail plugin creation. An `http` row SHALL NOT start auto-update and SHALL NOT need `databaseAutoUpdateDir`.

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
A lookup that is not cached SHALL send one GET with `{ip}` replaced by the normalized client IP and with the row `headers`. It SHALL end within `http.timeout`. It SHALL NOT follow redirects. An IP that is not global unicast, is private, or is in shared address space (`100.64.0.0/10`) SHALL return an empty Record without a request.

#### Scenario: Request carries IP and headers
- **WHEN** the row `url` is `https://geo.example/{ip}` with header `Authorization: Bearer k` and the client IP is `8.8.8.8`
- **THEN** the service receives `GET /8.8.8.8` with that header

#### Scenario: Slow service
- **WHEN** the service does not answer within `http.timeout`
- **THEN** the lookup fails

## ADDED Requirements

### Requirement: Answers are cached in memory
An `http` row SHALL keep each answer by normalized client IP for `http.cacheTTL` (default 24h), for at most `http.cacheMaxEntries` IPs (default 10000), and SHALL NOT call the service for an IP it holds. `http.cacheTTL` `0` SHALL turn the cache off. Rows with the same key and settings SHALL share one cache in a process, and a middleware rebuild SHALL NOT empty it. A failure, or an answer without the mapped country, SHALL be kept for 10 seconds in memory only, and SHALL NOT replace an answer. A lookup the client canceled SHALL NOT be kept.

#### Scenario: Second request from one IP
- **WHEN** two requests from `8.8.8.8` arrive one after the other
- **THEN** the service receives one request

#### Scenario: Service is down
- **WHEN** the lookup of an IP failed 3 seconds ago
- **THEN** another request from that IP fails without a call to the service

#### Scenario: Client left during the lookup
- **WHEN** a lookup ends because its client disconnected
- **THEN** the next request from that IP asks the service

### Requirement: Redis is an optional second layer
With `http.redis.address`, answers SHALL also be stored in Redis for `http.cacheTTL`, under a key that contains no URL, header value or token in clear. Instances with the same `url`, `headers`, `fields` and `http.cacheTTL` SHALL share them. The memory copy SHALL then live at most 10 minutes, counted from when it was read. A Redis failure SHALL NOT fail a lookup: memory and the service SHALL be used, and a warning SHALL be logged at most once per minute. A stored value that is not a valid answer SHALL be ignored. `http.redis` without an address, or with `http.cacheTTL` `0`, SHALL fail plugin creation.

#### Scenario: Another instance has the answer
- **WHEN** one instance looked `8.8.8.8` up and a second one with the same row receives a request from it
- **THEN** the second instance does not call the service

#### Scenario: Redis is unreachable
- **WHEN** Redis does not answer
- **THEN** the lookup returns the answer of the service
