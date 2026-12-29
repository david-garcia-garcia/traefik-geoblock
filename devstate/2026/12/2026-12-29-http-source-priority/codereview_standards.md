# Standards

1. [hard] Leave a trail — `README.md:344` — the README says private "and other non-public addresses" are not sent, but `LookupRecord` only skips non-global-unicast and RFC1918/ULA, so carrier-grade NAT client `100.64.1.1` is sent to the service (confirmed with a local server)
   Fix: Also skip `100.64.0.0/10` in `HTTPSource.LookupRecord`, or narrow the README line to what the code skips
   Status: done
   Argument: `LookupRecord` skips 100.64.0.0/10.
2. [judgement] Leave a trail — `README.md:314` — `headers` is documented as "Sent with every request", but `req.Header.Set` at `pkg/dbwrappers/http.go:143` has no effect for `Host`: with `Host: geo.internal` the service still receives the URL host (confirmed)
   Fix: Set `req.Host` when the header name is `Host`, or reject it in `ValidateHTTP`
   Status: done
   Argument: A `Host` header sets `req.Host`.
