# Trace: R0494

Commit: a3b20c4fe2c943c69bd90fec4d04dbe112412e2b

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0704:P1: Rewording in the hashed design text (Problem, Solution, Design, Acceptance criteria, Test plan) that changes no meaning makes `./zn approve <id> --check` stop holding, so the human must approve again. | .trackers/z-nile/issues/active/f0704/f0704.md:42-47 | .trackers/z-nile/issues/active/f0704/check.sh:27 (runs TestF0704AC1_DesignAndTestPlanEditsKeepApproval) | z-nile/go/internal/trackerfmt/contract.go:61, z-nile/go/internal/trackerfmt/contract.go:385-387 |
| f0704:S1: Remove the Design and Test plan prose from the approval hash, so edits there keep an existing approval, while changes to Problem, Solution, Acceptance criteria, acceptance specs, `check.sh` and `guesses.md` still invalidate it. | .trackers/z-nile/issues/active/f0704/f0704.md:42-47 | .trackers/z-nile/issues/active/f0704/check.sh:27, .trackers/z-nile/issues/active/f0704/check.sh:28 (runs TestF0704AC1 and TestF0704AC2) | z-nile/go/internal/trackerfmt/contract.go:61, z-nile/go/internal/trackerfmt/contract.go:361-387 |
| f0704:AC1: Editing `## Design` or `## Test plan` prose keeps an existing 3-section approval valid across `zn approve --check`, `zn explain`, and `zn guesses`. | .trackers/z-nile/issues/active/f0704/f0704.md:42-46, .trackers/z-nile/issues/active/f0704/f0704.md:71 | .trackers/z-nile/issues/active/f0704/check.sh:27 (runs TestF0704AC1_DesignAndTestPlanEditsKeepApproval) | z-nile/go/internal/trackerfmt/contract.go:61, z-nile/go/internal/trackerfmt/contract.go:301-309, z-nile/go/internal/trackerfmt/contract.go:385-387, z-nile/go/internal/cmd/query/guesses.go:71-88 |
| f0704:AC2: Editing `## Problem`, `## Solution`, `## Acceptance criteria`, `check.sh`, acceptance specs, or `guesses.md` still invalidates approval and names the exact changed part. | .trackers/z-nile/issues/active/f0704/f0704.md:42-47, .trackers/z-nile/issues/active/f0704/f0704.md:73 | .trackers/z-nile/issues/active/f0704/check.sh:28 (runs TestF0704AC2_ContractChangesStillInvalidateApproval) | z-nile/go/internal/trackerfmt/contract.go:61, z-nile/go/internal/trackerfmt/contract.go:361-387 |
| f0704:AC3: Pure 3-section cutover rejects a legacy 5-section `approval.md` row naming `design.` with no fallback. | .trackers/z-nile/issues/active/f0704/f0704.md:47, .trackers/z-nile/issues/active/f0704/f0704.md:72 | .trackers/z-nile/issues/active/f0704/check.sh:29 (runs TestF0704AC3_NoLegacyFiveSectionFallback) | z-nile/go/internal/trackerfmt/contract.go:61, z-nile/go/internal/trackerfmt/contract.go:385-387 |
| f0704:AC4: `trackerfmt.FencedEnds` keeps detecting fenced `## ` headings inside `## Design` and `## Test plan`, while `z-nile/tests/lib/sealcore.luau` and `z-nile/skills/zz-rules/SKILL.md` match the 3 hashed sections. | .trackers/z-nile/issues/active/f0704/f0704.md:48-50, .trackers/z-nile/issues/active/f0704/f0704.md:57-62, .trackers/z-nile/issues/active/f0704/f0704.md:74, .trackers/z-nile/issues/active/f0704/f0704.md:76 | .trackers/z-nile/issues/active/f0704/check.sh:30 (runs TestF0704AC4_DisplayAndHelperAndDocSync) | z-nile/go/internal/trackerfmt/contract.go:62, z-nile/go/internal/trackerfmt/contract.go:343-345, z-nile/go/internal/trackerfmt/sections.go:344-348, z-nile/tests/lib/sealcore.luau:51 |
| f0704:AC5: `zn rework --stage design` validates `--hash` against the 3-section approval hash, records the 5-section hash in `rework.md`, stays open on a no-op `design: ready` restore, and closes when only `## Design` changes (leaving the 3-section approval intact as `reworked since approval (W1)`). | .trackers/z-nile/issues/active/f0704/f0704.md:51-54, .trackers/z-nile/issues/active/f0704/f0704.md:75 | .trackers/z-nile/issues/active/f0704/check.sh:31 (runs TestF0704AC5_DesignReworkUsesDisplayHeads) | z-nile/go/internal/trackerfmt/contract.go:390-392, z-nile/go/internal/trackerfmt/rework.go:438-444, z-nile/go/internal/trackerfmt/rework.go:474-504, z-nile/go/internal/cmd/rework/rework.go:505-511, z-nile/go/internal/cmd/deliveryutil/readycheck.go:818-822 |
| f0704:AC6: none | .trackers/z-nile/issues/active/f0704/f0704.md:192-193 (vacuous: empty Judged criteria section; not a criterion, derived by zn trace from none) | .trackers/z-nile/issues/active/f0704/check.sh:33 (vacuous: no Judged criterion to test) | z-nile/go/internal/trackerfmt/contract.go:61 (vacuous: no Judged criterion to implement) |
| f0704:AC7: none | .trackers/z-nile/issues/active/f0704/f0704.md:195-196 (vacuous: empty Observed criteria section; not a criterion, derived by zn trace from none) | .trackers/z-nile/issues/active/f0704/check.sh:33 (vacuous: no Observed criterion to test) | z-nile/go/internal/trackerfmt/contract.go:61 (vacuous: no Observed criterion to implement) |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/acceptance_audit_test.go | f0704:AC1, f0704:AC2 |
| z-nile/go/internal/cmd/approve/apply.go | f0704:AC5 |
| z-nile/go/internal/cmd/approve/batch.go | f0704:AC5 |
| z-nile/go/internal/cmd/approve/gather.go | f0704:AC5 |
| z-nile/go/internal/cmd/approve/place.go | f0704:AC5 |
| z-nile/go/internal/cmd/approve/plumbing.go | f0704:AC5 |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | f0704:AC5 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | f0704:AC5 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | f0704:AC5 |
| z-nile/go/internal/cmd/dispatch/finish.go | f0704:AC5 |
| z-nile/go/internal/cmd/idutil/ids.go | f0704:AC5 |
| z-nile/go/internal/cmd/idutil/idutil_test.go | f0704:AC5 |
| z-nile/go/internal/cmd/idutil/keeprecords.go | f0704:AC5 |
| z-nile/go/internal/cmd/livefacts/sections.go | f0704:AC4 |
| z-nile/go/internal/cmd/query/approval.go | f0704:AC1, f0704:AC5 |
| z-nile/go/internal/cmd/query/guesses.go | f0704:AC1, f0704:AC4, f0704:AC5 |
| z-nile/go/internal/cmd/query/guesses_test.go | f0704:AC1, f0704:AC2, f0704:AC4, f0704:AC5 |
| z-nile/go/internal/cmd/query/raftplan.go | f0704:AC5 |
| z-nile/go/internal/cmd/rework/rework.go | f0704:AC5 |
| z-nile/go/internal/cmd/stateutil/sendback.go | f0704:AC5 |
| z-nile/go/internal/cmd/stateutil/stackhold.go | f0704:AC5 |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go | f0704:AC5 |
| z-nile/go/internal/cmd/status/status.go | f0704:AC5 |
| z-nile/go/internal/cmd/work/workread.go | f0704:AC5 |
| z-nile/go/internal/trackerfmt/contract.go | f0704:P1, f0704:S1, f0704:AC1, f0704:AC2, f0704:AC3, f0704:AC4, f0704:AC5 |
| z-nile/go/internal/trackerfmt/rework.go | f0704:AC5 |
| z-nile/go/internal/trackerfmt/sections.go | f0704:AC4 |
| z-nile/go/internal/trackerindex/index.go | f0704:AC5 |
| z-nile/go/internal/trackerindex/types.go | f0704:AC5 |
| z-nile/tests/lib/sealcore.luau | f0704:AC4 |
