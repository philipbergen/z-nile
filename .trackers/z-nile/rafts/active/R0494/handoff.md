## 2026-12-25, f0704, step
### Decided and why
- Implemented the approved pure 3-section approval-hash cutover (`Problem`, `Solution`, `Acceptance criteria`) with 5-section `DisplayHeads()` kept for `FencedEnds`, UI rendering, and `--stage design` rework detection (`BuildDesignReworkContract`), matching `f0704.md` and owner rulings Q1/Q2-2.
- Updated `stack-land.spec.luau:219,262` (`./zn restack` -> `zn restack`) and `approve/acceptance_audit_test.go:567` (`D1. -> D2.` in `## Design` -> `S. -> S2.` in `## Solution`), recorded as `D5` and `D6` in `decisions.md`.
- Fixed `review-001.md` F2 and F3 cleanly in `2913e92ca` by adding `query.DesignReworkPartsOf` (filtering promoted files strictly to `.spec.luau`) and `query.CollectContracts` (one fail-closed filesystem walk), removing duplicate spec loops and `designHashInTree`.
- Stopped on `review-001.md` F1 (high, unclosed): three promoted suites (`c0766` AC3, `c0570` AC1/AC2, `d0768` AC2) fail on this diff and are not in `Overrides:`. Escalated via `## Open to the human` in `f0704.md` and `questions.md` because a feature cannot edit promoted tests under `z-nile/tests/acceptance/`.

### Done and left
- Done: `f0704` implementation committed and finished (`1c86fd45d`), `R0494/check.sh` passed 3/3, `./z-nile/check.sh --affected` passed (184.1s), `review-001.md` committed (`gemini-4-neon-high`, `Verdict: changes`), F2 and F3 fixed in `2913e92ca` and verified (`./zn check f0704` 5/5 PASS; `query`, `deliveryutil`, `idutil`, `dispatch`, `approve`, `work`, `modtest` all PASS), `refute-001.md` and `harvest.md` updated.
- Left: (1) Owner decision on `questions.md` Q1 / `f0704.md` `## Open to the human` F1 (recommended: small prerequisite chore for `c0766`, `c0570`, `d0768`); (2) re-run `./zn finish f0704` after F2/F3 fixes once unblocked (not yet re-squashed on top of `2913e92ca`), then `review-002` (delta check of F1/F2/F3), `trace.md`, final review, `explainer.html` update to the 3-section hash, human `./zn approve f0704`, and `./zn done R0494`.

### Key files
- `z-nile/go/internal/trackerfmt/{contract,sections,rework}.go`
- `z-nile/go/internal/cmd/query/{approval,guesses,raftplan,guesses_test}.go`
- `z-nile/go/internal/cmd/approve/{apply,batch,gather,place,plumbing,acceptance_audit_test}.go`
- `z-nile/go/internal/cmd/deliveryutil/{guesscheck,readycheck,deliveryutil_test}.go`
- `z-nile/go/internal/cmd/stateutil/{sendback,stackhold,stateutil_test}.go`
- `z-nile/go/internal/cmd/idutil/{ids,keeprecords,idutil_test}.go`
- `z-nile/go/internal/cmd/{dispatch/finish,livefacts/sections,rework/rework,status/status,work/workread}.go`
- `z-nile/go/internal/trackerindex/{types,index}.go`
- `z-nile/tests/lib/sealcore.luau`, `z-nile/tests/tooling/stack-land.spec.luau`, `z-nile/skills/zz-rules/SKILL.md`
- `.trackers/z-nile/issues/active/f0704/{review-001.md,refute-001.md,harvest.md,decisions.md,f0704.md}`

### Tried and failed
- `z-nile/check.sh --affected` failed once with transient `exit status 3` in `internal/livecmd`; passed immediately standalone (`3.441s`) and on full re-run (`GATE PASSED (affected)` 184.1s).
- `TestPortGolden/sync/*` failed only when run outside `pickman_signal_jail` because the sandbox forbids `ps`; all `porttest` tests passed inside `z-nile/check.sh --affected` (`47.474s`).
- `stack-land.spec.luau` initially failed on pre-existing stale `./zn restack` message assertions (lines 219, 262); fixed to `zn restack` (7/7 PASS).
