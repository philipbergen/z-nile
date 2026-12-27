# decisions

## D1 | design | 2026-12-27 | Self-contained quote-aware line walk in swapAgyBlock
- Trigger: choice
- Choice: Replace swapAgyBlock in each of the three specs with an identical self-contained line-walk that strips [catalog]/[catalog.*] tables and single- or multi-line [clis.<cli>].offers entries while ignoring brackets in quotes and comments
- Alternatives: Single-line regex strip; or extracting a new shared Luau helper module across c0494/c0500
- Pros: Handles multi-line arrays, quoted [1m] IDs, comment brackets, and line-1 [catalog] cleanly; zero while/repeat loops (zz-arch rule 9); zero new shared files or cross-folder edits
- Cons: Duplicates ~60 lines across three promoted spec files
- Ref: none

## D2 | design | 2026-12-27 | Leave c0500/tooling-specs.spec.luau withXhigh assertion untouched and outside AC3
- Trigger: choice
- Choice: Keep c0500/tooling-specs.spec.luau line 243 unmodified per Non-goals, verify its swapAgyBlock and real/catalog outputs in Go AC1/AC2, and omit tooling-specs.spec.luau from AC3 tests/run while reporting the pre-existing f0661 mismatch
- Alternatives: Fix tooling-specs.spec.luau line 243 inside c0807 (violates Non-goal against weakening xhigh assertions); or include tooling-specs.spec.luau in AC3 (guaranteed red on main)
- Pros: Satisfies the full captured contract and all Non-goals without introducing an unrelated known-red gate
- Cons: Leaves tooling-specs.spec.luau line 243 for a separate follow-up chore
- Ref: none

## D3 | design | 2026-12-27 | Execute extracted Luau swapAgyBlock via lune run in Go acceptance test
- Trigger: choice
- Choice: Extract swapAgyBlock from each spec, run it directly via lune run in t.TempDir(), and validate output TOML with overlaid Go guardutil.Parse/Config and c0494driver
- Alternatives: Run only tests/run inside check.sh (blocked inside nested macOS sandbox); or duplicate swapAgyBlock in Go
- Pros: Tests the real Luau swapAgyBlock functions in under 1s inside pickman_signal_jail -- go test without nested sandbox-exec, while AC3 covers end-to-end tests/run
- Cons: Couples extraction to top-level local function swapAgyBlock(...) ... end
- Ref: none

## D4 | implementation | 2026-12-27 | Align drifted pre-f0661 withXhigh expectation in c0500/tooling-specs.spec.luau
- Trigger: choice
- Choice: Update line 318 of z-nile/tests/acceptance/c0500/tooling-specs.spec.luau (Q1 Option 1) to expect true for models-pin, models-review-table, and models-activities and false for model-cmd, matching main's landed f0661 contract and c0500/promoted-specs.spec.luau
- Alternatives: Leave line 318 broken (keeps z-nile/check.sh --affected red on modified spec); or revert swapAgyBlock edit in tooling-specs.spec.luau (fails c0807 AC1)
- Pros: Unblocks z-nile/check.sh --affected while aligning stale pre-f0661 expectation to main's landed contract; tooling-specs.spec.luau is already declared in c0807 Overrides
- Cons: Modifies one assertion outside swapAgyBlock inside the same file (recorded per Q1 resolution)
- Ref: none
