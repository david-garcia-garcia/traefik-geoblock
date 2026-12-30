# Test harness

## Language

**Package test**:
A `*_test.go` file in the same Go package as the code it covers.
_Avoid_: a parallel `tests/` tree; putting instance-reclaim cases in `pkg/geoblock`.

**Throughput gate**:
A `TestThroughput_*` that fails if ops/s drop below the floor. Skipped with `-short`.
_Avoid_: treating `Benchmark*` as a CI pass/fail.

**Integration case**:
A Pester `It` against one compose `PathPrefix` and its middleware labels. Client IP is `X-Real-IP` or `X-Forwarded-For`.
_Avoid_: calling `go test` an integration test.

## Overview

Unit and bench tests live next to the owner package. Traefik behavior is proven through Docker Compose plus Pester, not through `httptest` alone.

## How to use

- Change `pkg/geoblock` policy or config → add or extend a package test in `pkg/geoblock/zzz_plugin_*_test.go` (config, policy, ipheaders, filters, observe, rightmost untrusted). Shared fixtures stay in `pkg/geoblock/zzz_plugin_test.go`.
- Change instance reclaim (name+config key, grace) → add or extend `zzz_plugin_instance_test.go` at module root. That file calls root `New`, not `newTestPlugin`.
- Change a helper in `pkg/<name>` → add or extend `pkg/<name>/zzz_*_test.go`.
- Change lookup or `ServeHTTP` cost → run `go test -bench=BenchmarkPlugin -benchmem`. MaxMind benches (`BenchmarkPlugin_*MaxMind`) use dummy IP `81.2.69.142`, not 8.8.8.8. Keep `TestThroughput_*` floors conservative; raise them only after CI samples.
- Compare the cost of a lookup in a real Traefik, compiled and with Yaegi v2 → `python benchmarks/run.py`. It writes `docs/benchmarks.md`. Each request has another client IP; a tool that repeats one request only measures cache hits.
- Change Traefik-visible behavior (headers, labels, blocking) → add a `whoami-*` service in `docker-compose.yml` with a unique `PathPrefix` and matching plugin labels, then a Pester `Context` / `It` in `scripts/integration-tests.Tests.ps1`. Shared-middleware incarnation + config-change grace is `/reclaima` `/reclaimb` `/reclaimc` and the Pester Context `Shared middleware incarnation and config change`. Enrich then block on one router is `/enrichthenblock` (`geoblock-chain-enrich` then `geoblock-chain-block`). Block with no prior lookup is `/blockonly`.
- HTTP from Pester: `Invoke-TestRequest`. Access-log asserts: keep the header on the Traefik `accesslog.fields.headers.names.*` command, then `Get-TraefikAccessLogEntries`.
- whoami echoes forwarded request headers in the body (`X-Geo-Country: US`).
- Local: `go test ./...`, `golangci-lint run` (CI is action v6 / golangci-lint v1 — `docker run --rm -v "${PWD}:/app" -w /app golangci/golangci-lint:v1.64.8 golangci-lint run --timeout 5m`), and `./Test-Integration.ps1`. Do not treat a fast desktop `go test` as CI: `TestThroughput_*` floors must also pass on linux/Go 1.21 (CI image). CI runs Lint, `go test -v ./...` (gates included), and the Pester job.
- Token-protected auto-update (paid IP2Location, ASN LITE, IPinfo Lite): copy `.env.example` to `.env` (gitignored). `Test-Integration.ps1` enables compose profile `local-tokens` when `IP2LOCATION_DOWNLOAD_TOKEN` is set. Pester Context `Token-protected database download` skips unless the matching token is set; it asserts Traefik log lines and must not print log bodies (URLs can carry a token).

## Pattern snippet

```go
func TestRequestHeaderEnrich(t *testing.T) {
	handler, err := New(context.TODO(), &noopHandler{}, &Config{Mode: geoblock.ModeEnrichAndBlock, CountryHeader: "X-Country", /* ... */}, pluginName)
	req := httptest.NewRequest(http.MethodGet, "/foobar", nil)
	req.Header.Set("X-Real-IP", "8.8.8.8")
	handler.ServeHTTP(httptest.NewRecorder(), req)
}
```

```yaml
- "traefik.http.routers.router-enrichTest.rule=PathPrefix(`/enrichTest`)"
- "traefik.http.middlewares.geoblock-enrichTest.plugin.geoblock.requestHeaderEnrich.X-Geo-Country=country"
```

## Key files

- `plugin.go` — Yaegi entrypoints and instance reclaim
- `zzz_plugin_instance_test.go` — root `New` share / miss / reclaim / grace
- `pkg/geoblock/zzz_plugin_test.go` — shared fixtures (`noopHandler`, BIN helpers)
- `pkg/geoblock/zzz_plugin_config_test.go` — `New`, config validation, auto-update
- `pkg/geoblock/zzz_plugin_policy_test.go` — country / IP / private allow-deny
- `pkg/geoblock/zzz_plugin_ipheaders_test.go` — IP extraction and `ipHeaderStrategy` (`CheckAll` / `CheckFirst` / `CheckFirstNonePrivate`)
- `pkg/geoblock/zzz_plugin_rightmost_untrusted_test.go` — `RightmostUntrusted` and `trustedProxies`
- `pkg/geoblock/zzz_plugin_filters_test.go` — ignore verbs, include/exclude path regex, bypass headers
- `pkg/geoblock/zzz_plugin_observe_test.go` — `logStatusDetailHeader` and `requestHeaderEnrich`
- `pkg/geoblock/zzz_perf_test.go` — throughput gates and `BenchmarkPlugin_*`
- `pkg/*/zzz_*_test.go` — helper package tests
- `docker-compose.yml` — Traefik + whoami routes
- `scripts/integration-tests.Tests.ps1` — Pester cases
- `Test-Integration.ps1` — compose up, wait, Pester, teardown
- `.env.example` — local download tokens; copy to `.env` (not committed)
- `.golangci.yml` — enabled linters (gofmt, gosec, goconst, unparam, predeclared, …)
- `.github/workflows/ci.yml` — Lint, `go test`, and integration jobs

## Gotchas

- LITE DB1 has country only. Region/city/ISP/domain/ASN integration asserts must not require values the BIN cannot supply. Paid DB8 lives at `testdata/IP2LOCATION-DB8.BIN` (gitignored); package tests skip if it is absent. ASN needs `IP2LOCATION-LITE-ASN.IPV6.BIN` (or `IP2LOCATION_ASN_BIN`). ASN auto-update does not download without a token.
- MaxMind City test file is `testdata/GeoIP2-City-Test.mmdb` (MaxMind-DB test data). `/geocity` compose and coordinate package tests use `81.2.69.142` (`51.5142` / `-0.0931`) and `2.3.3.1` (no `location`, so `null`).
- `/localcopy` compose downloads the zipped LITE BIN into `/data/localcopy`. Its Pester cases run in order and recreate `whoami-localcopy` with other `LOCALCOPY` / `LOCALCOPY_RUN` values.
- `/httpsource` compose uses `seed-http` as the lookup service: `scripts/seed-http/pack.py` writes `geo/8.8.8.8.json` (NZ, Wellington) and any other IP is a 404. Package tests use `httptest` servers.
- IPinfo Lite snapshot is `seeds/ipinfo_lite.mmdb`. Provider tests and `/ipinfo` compose use it. `/ipinfo` enriches every Lite column (country, country_name, continent, continent_code, isp, domain, asn). ASN strings are `AS…`.
- MaxMind dummy seed is `seeds/GeoIP2-Country-Test.mmdb`. `/maxmind` compose uses dummy IPs `81.2.69.142` (GB) and `175.16.199.1` (CN), not 8.8.8.8.
- Compose seed labels are `databaseSources.<key>.path`, `databaseType`, and `fields` or `fieldsPreconfigured`. `/merged` enables BIN LITE and IPinfo Lite on one middleware to prove merge (country from BIN, ASN/continent from IPinfo).
- Traefik `forwardedHeaders` must stay on so the plugin sees `X-Real-IP`, not the Docker network address.
- Throughput floors catch large regressions only. Compare impact with benches on the same machine.
