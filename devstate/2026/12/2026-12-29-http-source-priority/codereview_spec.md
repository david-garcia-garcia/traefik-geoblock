# Spec

1. [missing] Contradicted live requirements — `openspec/specs/core_geoblock_database_url-download/spec.md:43` — the change has no delta for live SHALLs that http rows break: `databaseType` SHALL be `bin` or `mmdb` (line 43); any enabled row with a `url` and no `databaseAutoUpdateDir` SHALL warn and use the temp dir (line 59); and, in `core_geoblock_database_lookup` "Field maps live on the format wrapper", HTTP GET SHALL stay in `pkg/dbsource`
   Fix: Add MODIFIED blocks for those three requirements that limit them to `bin` / `mmdb` file downloads
   Status: done
   Argument: MODIFIED blocks added for the three requirements.
2. [wrong] File settings on a disabled http row — `pkg/geoblock/config.go:445` — `archive`, `path` or `defaultFile` on an `http` row SHALL fail plugin creation, and url-download says an unknown `archive` on any catalog row SHALL fail; the loop skips every http row, so `{databaseType: http, enabled: false, archive: zip, path: /a}` passes `Prepare` (confirmed)
   Fix: Reject those settings before the `continue`, or say "enabled `http` row" in the change spec
   Status: done
   Argument: The all-rows loop rejects file settings on an http row.
3. [wrong] Host header is not sent — `pkg/dbwrappers/http.go:143` — the GET SHALL carry the row `headers`, and `README.md:314` says "Sent with every request"; with `headers: {Host: geo.internal}` the service receives the URL host (confirmed at the pin)
   Fix: Set `req.Host` when the header name is `Host`
   Status: done
   Argument: A `Host` header sets `req.Host`.
4. [wrong] Placeholder in the fragment — `pkg/dbwrappers/http.go:68` — `https://geo.example/lookup#{ip}` passes `ValidateHTTP`, but a fragment is never sent, so the service receives `GET /lookup` with no IP (confirmed) and every client gets the same answer
   Fix: Require `{ip}` in the path or query
   Status: done
   Argument: `{ip}` is required in the path or query.
5. [judgement] README non-public addresses — `README.md:344` — says non-public addresses are not sent; at the pin `100.64.0.1`, `192.0.2.1`, `240.0.0.1` and `2001:db8::1` are all sent (confirmed). The code matches the spec text, so the README is what is inaccurate
   Fix: Name the ranges the code skips instead of "other non-public addresses"
   Status: done
   Argument: README names the skipped ranges; 100.64.0.0/10 is skipped too.
6. [judgement] README failure list — `README.md:342` — defines a failure as a timeout, a status other than 200, or a bad country; the code and spec also fail on a connection error, a body that is not JSON, and a body over 64 KiB
   Fix: Add the three missing cases
   Status: done
   Argument: README lists every failure.
7. [judgement] Location value in the error — `pkg/dbwrappers/http.go:147` — error and log SHALL NOT contain the URL; a 302 with an unparseable `Location` that echoes the request token (`http://%zz/?token=secret`) puts that value in both (confirmed). It needs a malformed redirect from the service
   Fix: Return a fixed message for errors that are not a timeout or a network error
   Status: done
   Argument: An unparseable redirect returns a fixed message; tested.
