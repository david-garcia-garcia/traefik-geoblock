# Performance

1. [hard] I/O in a loop — `pkg/geoblock/plugin.go:472` — `enrich` now does one sequential HTTP call per client-listed hop with no cap; one request with 500 public IPs in `X-Forwarded-For` made 500 calls under `CheckAll` (the default strategy), and also under `CheckFirstNonePrivate` when the service answers 500, a case the start warning at `pkg/geoblock/plugin.go:272` does not cover
   Fix: Cap remote lookups per request, or reject an http row in `Prepare` unless the strategy evaluates one hop (`CheckFirst`, `RightmostUntrusted`)
   Status: skipped
   Argument: a cap changes which hops can deny a request, a policy decision for the maintainer. The start warning now covers `CheckFirstNonePrivate`, the README says so, and `knowledge/debt/2026-12-29-http-source-hop-fanout.md` records it.
2. [hard] Client or pool created per request — `pkg/dbwrappers/http.go:150` — a non-200 response is closed without reading its body, so the connection is not reused; 20 sequential lookups answered 404 with a 2-byte body opened 20 connections (200 opened 1), so TCP/TLS handshakes grow with traffic during 404 or 429 answers
   Fix: Drain the body up to `httpMaxBodyBytes` before returning the status error
   Status: done
   Argument: The body of a non-200 answer is drained up to the cap; a test counts connections.
