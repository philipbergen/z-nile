# Trace: R0494

Commit: a3b20c4fe2c943c69bd90fec4d04dbe112412e2b

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0704:P1: Rewording in the hashed design text (Problem, Solution, Design, Acceptance criteria, Test plan) that changes no meaning makes `./zn approve <id> --check` stop holding, so the human must approve again. |  |  |  |
| f0704:S1: Remove the Design and Test plan prose from the approval hash, so edits there keep an existing approval, while changes to Problem, Solution, Acceptance criteria, acceptance specs, `check.sh` and `guesses.md` still invalidate it. |  |  |  |
| f0704:AC1: Editing `## Design` or `## Test plan` prose keeps an existing 3-section approval valid across `zn approve --check`, `zn explain`, and `zn guesses`. |  |  |  |
| f0704:AC2: Editing `## Problem`, `## Solution`, `## Acceptance criteria`, `check.sh`, acceptance specs, or `guesses.md` still invalidates approval and names the exact changed part. |  |  |  |
| f0704:AC3: Pure 3-section cutover rejects a legacy 5-section `approval.md` row naming `design.` with no fallback. |  |  |  |
| f0704:AC4: `trackerfmt.FencedEnds` keeps detecting fenced `## ` headings inside `## Design` and `## Test plan`, while `z-nile/tests/lib/sealcore.luau` and `z-nile/skills/zz-rules/SKILL.md` match the 3 hashed sections. |  |  |  |
| f0704:AC5: `zn rework --stage design` validates `--hash` against the 3-section approval hash, records the 5-section hash in `rework.md`, stays open on a no-op `design: ready` restore, and closes when only `## Design` changes (leaving the 3-section approval intact as `reworked since approval (W1)`). |  |  |  |
| f0704:AC6: none |  |  |  |
| f0704:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/acceptance_audit_test.go |  |
| z-nile/go/internal/cmd/approve/apply.go |  |
| z-nile/go/internal/cmd/approve/batch.go |  |
| z-nile/go/internal/cmd/approve/gather.go |  |
| z-nile/go/internal/cmd/approve/place.go |  |
| z-nile/go/internal/cmd/approve/plumbing.go |  |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/dispatch/finish.go |  |
| z-nile/go/internal/cmd/idutil/ids.go |  |
| z-nile/go/internal/cmd/idutil/idutil_test.go |  |
| z-nile/go/internal/cmd/idutil/keeprecords.go |  |
| z-nile/go/internal/cmd/livefacts/sections.go |  |
| z-nile/go/internal/cmd/query/approval.go |  |
| z-nile/go/internal/cmd/query/guesses.go |  |
| z-nile/go/internal/cmd/query/guesses_test.go |  |
| z-nile/go/internal/cmd/query/raftplan.go |  |
| z-nile/go/internal/cmd/rework/rework.go |  |
| z-nile/go/internal/cmd/stateutil/sendback.go |  |
| z-nile/go/internal/cmd/stateutil/stackhold.go |  |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go |  |
| z-nile/go/internal/cmd/status/status.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/trackerfmt/contract.go |  |
| z-nile/go/internal/trackerfmt/rework.go |  |
| z-nile/go/internal/trackerfmt/sections.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
| z-nile/tests/lib/sealcore.luau |  |
