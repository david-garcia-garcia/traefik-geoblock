## Context

See proposal.md and the run's explore brief.

## Goals / Non-Goals

**Goals:** any service that answers one GET per IP with JSON or plain text; an explicit source order; no behavior change for existing configs.

**Non-Goals:** cache, coalescing, circuit breaker, vendor presets.

## Decisions

- **`Combined` owns order, skip and failure.** `Named` gains `Priority` and `FillKeys`, and the rules are the same for every source type. Only the merge sees what earlier sources filled.
- **`FillKeys`** is the row's Record keys that the middleware writes to a header. A row with none is not opened, and that is logged.
- **Failure rule applies to http rows only.** A file source error is still skipped when another source answers, as today.
- **Timeout is a duration string**, parsed in `Prepare`, so a typo fails plugin creation.
- **The nested `http` block** is where later cache settings go.
- **Values are sanitized** (scalars only, no control characters, at most 256 bytes): they become request headers, and an invalid header value makes Traefik fail the request.
- **Own transport** with 32 idle connections per host. Go keeps 2 by default, and without a cache every request needs one.

## Risks / Trade-offs

- Every request pays the service latency until the cache lands.
- With `CheckAll` a client can list many IPs, each one a request. Warned at start and documented.
- Client IPs leave the operator's network. Documented.
