# Send one HTTP lookup for simultaneous requests of the same IP

IssueKey: 2026-12-29-http-source-priority
Size: large
Action: note

## Why this follow-up
A browser opens several connections at once. Each request starts its own lookup of the same IP, so the service gets duplicates. A cache does not prevent this: all of them miss before the first answer arrives.

## Why it was not taken
Left out of the first version on request. It fits next to the memory cache (`2026-12-29-http-source-lru-cache.md`), which decides who stores the answer.

## Risks
Bursts multiply calls to the service and can trip its rate limit.

## Context
Waiters share one in-flight call and its result or error. That call must use the source's own timeout, not one client's request context, so a client that disconnects does not fail the others.
