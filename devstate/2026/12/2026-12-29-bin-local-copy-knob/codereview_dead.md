# Dead

1. [judgement] Dead branch or constant — `pkg/dbwrappers/lifecycle.go:150` — `seedFirst` is now read only after the `servesFromCopy` guard, and the only wrapper that can pass that guard (BIN) always sets it true, so the false arm is unreachable
   Fix: Remove `seedFirst` and its two assignments, or keep it and record why
   Status: skipped
   Argument: Judgement: the field states why a bundled MMDB must not go first, independently of copying.
