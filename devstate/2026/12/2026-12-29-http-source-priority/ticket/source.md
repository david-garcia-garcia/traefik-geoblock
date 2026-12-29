# Source (issueHost: local)

Chat asks, in order:

1. Add a new source type that reads over HTTP, to cover external lookup services as https://github.com/PascalMinder/GeoBlock does. Propose the operator configuration.
2. "We need a priorities/weights system for the sources."
3. "Forget the reserved rows. Make a PR with priority + http support, without a cache for now; that is a second round. Record as technical debt: (a) add an LRU cache, (b) add a second-level Redis cache, (c) protect the backend so simultaneous lookups of the same IP do not all go out."

Shape agreed in chat before ask 3: `databaseType: http`, `url` with `{ip}`, `fields` as JSON path to Record key, `$body` for plain text, nested `http.timeout` (750ms), `priority` (higher first, ties by key, default 0, http default -100), http rows skipped when earlier sources filled what they can supply, API failure with no country reaches `banIfError`.
