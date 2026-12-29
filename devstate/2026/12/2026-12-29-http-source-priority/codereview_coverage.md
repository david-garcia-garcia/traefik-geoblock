# Test coverage

1. [hard] Ticket job unproven — `pkg/geoblock/config.go:511` — Desired 2: a configured `http.timeout` must bound the request; dropping `timeout = parsed`, so every row uses 750ms, leaves all tests green (mutation run). `TestPrepare_HTTPRow` checks only acceptance, and the source test sets `HTTPConfig.Timeout` directly
   Fix: Through a plugin built with `http.timeout: 50ms` and a slower service (under 750ms), assert that the lookup fails
   Status: done
   Argument: `TestHTTPSource_RowSettingsReachTheRequest` uses a 50ms row timeout against a 400ms service.
2. [hard] Ticket job unproven — `pkg/geoblock/config.go:516` — Desired 1: row `headers` are sent; replacing `Headers: entry.Headers` with nil leaves all tests green (mutation run). The only header test builds `HTTPConfig` directly, and the `/httpsource` route sets no headers
   Fix: In a plugin-level test set `headers.Authorization` on the row and assert that the service receives it
   Status: done
   Argument: The same test needs the row `Authorization` header to succeed.
3. [judgement] Edge case untested — `pkg/geoblock/config.go:493` — `defaultFile` on an http row SHALL fail; removing that condition leaves the tests green (mutation run). `archive` and `path` are covered
   Fix: Add a `defaultFile` row to `TestPrepare_HTTPRow`
   Status: done
   Argument: Row added to `TestPrepare_HTTPRow`.
