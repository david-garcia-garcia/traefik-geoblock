# Spec

1. [judgement] Live requirement not qualified — `openspec/changes/bin-local-copy-knob/specs/core_geoblock_database_bin-copy/spec.md:1` — the delta only ADDs; the live "Dated BIN initialize opens bundled seed first" still says initialize SHALL copy the dated file when no seed exists (scenario "No seed keeps sync dated copy"), which contradicts `localCopy: false` once folded
   Fix: Add that requirement as MODIFIED, limited to rows where `localCopy` is not false
   Status: done
   Argument: Added a MODIFIED block for that requirement.
