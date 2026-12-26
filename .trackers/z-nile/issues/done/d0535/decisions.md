# decisions

## D1 | design | 2026-12-25 | Remove DoneNeedsBase while keeping f0619 merge-train base
- Trigger: choice
- Choice: Delete deliveryutil.DoneNeedsBase and simplify DoneGateArgs to DoneGateArgs(mergedOnto, originMain) preserving --base mergedOnto when mergedOnto != originMain
- Alternatives: Always pass plain --affected with no --base even on merge-train slots, or keep DoneNeedsBase behind a flag
- Pros: Fixes d0535 cleanly on Go origin/main, removes dead parameters, and keeps f0619 merge-train slot diffs isolated
- Cons: Changes DoneGateArgs signature across done.go and deliveryutil_test.go
- Ref: G2

## D2 | design | 2026-12-25 | Rely on f0647 instead of adding --own-status
- Trigger: assumption
- Choice: Drop the pre-Go --own-status flag proposal and pin multi-process direct-executable exit-1 behavior via AC2
- Alternatives: Add --own-status to Go zn run and update check.sh, tests/run.luau, and reap.NetScript
- Pros: Avoids duplicating f0647 and leaves TestFormatUsageAndEffectiveCPU and reap.NetScript pins intact
- Cons: Supersedes historical guesses G4 and G6 (preserved untouched with G9 appended)
- Ref: G9

## D3 | design | 2026-12-25 | Migrate d0535 acceptance suite to Go
- Trigger: choice
- Choice: Replace the five stale .spec.luau files with acceptance/d0535_test.go (stdlib Go, one test per checked AC)
- Alternatives: Patch the .spec.luau files to target Go source text
- Pros: Complies with z-design step 4 and c0665, and actually executes while luau_specs is suspended
- Cons: Requires updating check.sh to build zn and run go test under pickman_signal_jail
- Ref: G10

## D4 | design | 2026-12-25 | Append zz-execute note at end of Phase 5 step 2
- Trigger: choice
- Choice: Append the done-gate own-diff sentence after 'before running check.sh.' at the end of Phase 5 step 2
- Alternatives: Insert it after 'runs the gate on that merged tree.'
- Pros: Keeps promoted d0331/docs.spec.luau exact substring assertion green
- Cons: Sentence sits one line further down in step 2
- Ref: none
