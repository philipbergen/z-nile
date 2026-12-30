# decisions

## D1 | design | 2026-12-25 | Split un-bisected leak fix out of d0426
- Trigger: choice
- Choice: Ship guard, ./zn kzone, worker Stops line, board/live readouts, manual 3-run leak-check script, and zz-execute/zz-review guidance now; move bisection/fix and post-fix skill removal into follow-up tickets
- Alternatives: Keep bisection, fix, and removal inside d0426 | Drop the meter and ship only the bisection
- Pros: Delivers immediate crash protection and visibility while letting bisection proceed independently
- Cons: Requires follow-up tickets for root-cause leak removal and c0545/docs.spec.luau narrowing
- Ref: none

## D2 | design | 2026-12-25 | Emit kzone line on stderr with prerequisite chore c0769
- Trigger: choice
- Choice: Emit data.kalloc.1024: <count> (warn <warn>, refuse <refuse>) on stderr for every Stops message when zprint is readable, and depend on prerequisite narrowing chore c0769
- Alternatives: Emit on stderr only at or above warn threshold | Emit on stdout inside Stops body with prerequisite chore
- Pros: Keeps zn work next stdout pure, shows all three numbers on healthy and warning Macs alike, and prevents a latent golden failure at 5M+
- Cons: Requires c0769 (mirrored port_golden_test.go stderr scrub) to land before d0426 readies
- Ref: none

## D3 | design | 2026-12-25 | Single Go kzone package with delegation and 5s TTL cache
- Trigger: choice
- Choice: Centralize zprint parsing, threshold precedence, and formatting in internal/kzone; delegate lib/kzone.sh and tests/run.luau to zn kzone --guard; cache znlive /api/state kzone reads for 5s without adding routes or editing index.html renderTop()
- Alternatives: Duplicate parsing in shell, Luau, and Go | Uncached zprint per /api/state request | Add a dedicated /api/kzone route and rewrite renderTop()
- Pros: One reader per format, bounded OS call rate during SSE bursts, zero regressions in c0545/app-surfaces/surfaces/godview guards
- Cons: lib/kzone.sh still keeps a small fallback when zn is unavailable
- Ref: none

## D4 | design | 2026-12-25 | Keep superseded pre-c0545 gate-queue guesses append-only
- Trigger: guess
- Choice: Retain historical guesses G1-G6 in guesses.md unchanged after c0545 removed the old machine-wide gate queue, documenting them as superseded in Design
- Alternatives: Delete or rewrite G1-G6 in guesses.md
- Pros: Preserves append-only guess history required by finish/done/approve checks
- Cons: Readers must check Design §8 to see G1-G6 no longer apply
- Ref: G1, G2, G3, G4, G5, G6

## D5 | design | 2026-12-25 | Build ./cmd/znlive directly in AC5 and settle at round 3
- Trigger: guess
- Choice: Add buildZnLive to acceptance/d0426_acceptance_test.go so AC5 runs znlive serve/shutdown directly (clearing ZN_LIVE_ROOT/ZN_LIVE_DIR/ZN_LIVE_BIN), and settle design review at round 3 of 3 with F1 fixed and recorded as G7
- Alternatives: Call zn live serve with ZN_LIVE_ROOT set | Drop the backend /api/state probe from AC5
- Pros: Tests the execution worktree's real web.go and livecmd/appd.go without writing to <mainCheckout>/.cache/bin/znlive or needing bash/go under binWithoutZprint
- Cons: Builds one extra binary (./cmd/znlive) during AC5; owner reviews G7 at approval because round 3 hit the max
- Ref: G7

## D6 | implementation | 2026-12-26 | Add fence.sh and zn symlink to AC3 synthetic runner fixture
- Trigger: guess
- Choice: Copy z-nile/lib/fence.sh and symlink fx/zn to the built zn binary inside acceptance/d0426_acceptance_test.go (TestD0426AC3_SpecRunnerGuard) without altering any assertion, invariant, or Overrides: entry
- Alternatives: Skip AC3 | Modify tests/run.luau to bypass fenceLib.homes()
- Pros: Minimal fixture adaptation lets tests/run.luau pass fenceLib.homes() and actually exercise zn kzone --guard for refuse, warn, and ok cases
- Cons: Requires Acceptance audit: d0426 pass in review (passed in review-001.md) and owner visibility via G8 at approval
- Ref: G8
