## Context

See proposal.md and the run's explore brief.

## Goals / Non-Goals

**Goals:** open a dated BIN without copying it; no change for existing configs.

**Non-Goals:** a faster copy, another copy directory, MMDB loading.

## Decisions

- **`lifecycle` owns the choice.** `servesFromFile` becomes `servesFromCopy`, false for MMDB and for a BIN opened in place. Both copy sites already branch on it.
- **No copy, no seed first.** The seed only covers the wait for the copy, so the in-place return moves ahead of it.
- **`BINConfig.OpenInPlace`** is false by default, so its zero value keeps the copy. It is part of the share hash.
- **`localCopy` is a `*bool`**, like `enabled`: omitted differs from `false`.

## Risks / Trade-offs

- Another process that overwrites or truncates the file breaks lookups. The plugin never does. Documented.
- On a network volume, lookups not in the page cache read over the network. Documented.
