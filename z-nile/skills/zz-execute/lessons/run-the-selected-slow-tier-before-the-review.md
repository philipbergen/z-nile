---
title: The slow tier the change selects is run by path before the final review
when: both
tags: [slow-tier, gate, overrides, final-review]
check: Which specs of `z-nile/tests/slow.tsv` does `lune run z-nile/affected -- --base <merge base>` select for this stack, and has each run green by path (in batches under the CPU limit) before the final review starts, with every red compared against origin/main?
---
`z-nile/check.sh --affected`, `./zn finish` and a raft's RC0 exclude the slow tier, so a promoted spec in `slow.tsv` that the change turns red stays red until the watch net after the landing. The Verification log can then claim a spec is "green as it is" that no run ever executed.

**Why:** R0159, 2026-11-28 (final-review-001 F1): `c0117/dispatch-cli.spec` and `dispatch-guards.spec`, both slow, still drove the removed `--mode code` and `--mode stream`; the design named the first on its Overrides line, the build left it unedited and the log called it green. The final reviewer ran the 100 selected slow specs by path and found them red.

**How to apply:** after the last fix and before the final review, intersect the selection with `slow.tsv` (`cut -f2 z-nile/tests/slow.tsv`), split it into batches the caller's CPU limit allows (25 specs ran in 10 to 20 minutes on this machine), run each with `lune run tests/run -- <paths>` from the project home, one batch at a time, and record the result and every red's cause in the Verification log.
