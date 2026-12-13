# Issues

- [x] take small  `pkg/dbwrappers/zzz_bin_test.go` `TestOpenBIN_DatedWonBundledMissIsDebug` → per-line level check
  Why: the test failed on master from 2026-11 on: it rejected any WARN in the whole log, and the LITE DB1 seed (version 26.9.15) is now more than 2 months old, so the unrelated age WARN tripped it. CI for this change cannot pass without it.
  Taken: the assertion checks the level on the `bundled file not found` line only (implement).
