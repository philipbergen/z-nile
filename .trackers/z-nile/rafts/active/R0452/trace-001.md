# Trace: R0452

Commit: fe28475726616e4640ff9a20c174579e841fee73

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0570:P1: Allow minimal fixture/adaptation edits in acceptance specs during execution when justified and confirmed by zz-review without weakening any AC, surfaced visibly during ./zn approve | .trackers/z-nile/issues/active/c0570/c0570.md:36 | .trackers/z-nile/issues/active/c0570/check.sh:63 | z-nile/go/internal/trackerfmt/acceptance_audit.go:238, z-nile/go/internal/cmd/query/acceptance.go:371, z-nile/go/internal/cmd/done/done.go:322, z-nile/go/internal/cmd/approve/approve.go:614 |
| c0570:AC1: ./zn done enforces acceptance adaptation rules (guess, unfenced Acceptance audit pass per file, negative audit blocks landing, check.sh/add/delete/Overrides refused, watch.txt exempted, unapproved and post-approval non-.spec.luau edits refused, real pre-code-approved -> finish -> review -> approve -> done lands) | .trackers/z-nile/issues/active/c0570/c0570.md:40 | .trackers/z-nile/issues/active/c0570/check.sh:63 | z-nile/go/internal/trackerfmt/overrides.go:120, z-nile/go/internal/trackerfmt/acceptance_audit.go:238, z-nile/go/internal/cmd/query/acceptance.go:371, z-nile/go/internal/cmd/done/done.go:322, z-nile/go/internal/cmd/finish/finish.go:160, z-nile/go/internal/cmd/work/workread.go:1141 |
| c0570:AC2: ./zn guesses and ./zn approve surface acceptance adaptation summaries and audit confirmations (including origin-layer reads from main), with exact baseline output when none exist | .trackers/z-nile/issues/active/c0570/c0570.md:57 | .trackers/z-nile/issues/active/c0570/check.sh:64 | z-nile/go/internal/trackerfmt/acceptance_audit.go:373, z-nile/go/internal/cmd/query/acceptance.go:462, z-nile/go/internal/cmd/query/guesses.go:354, z-nile/go/internal/cmd/approve/approve.go:348, z-nile/go/internal/cmd/approve/gather.go:940, z-nile/go/internal/cmd/approve/plumbing.go:274 |
| c0570:AC3: zz-execute, zz-review, zz-test, and dispatch/prompt.go document the audited acceptance adaptation protocol (including round N+1 re-auditing) while trackerstate keeps Sequestered for tracker-state pushes | .trackers/z-nile/issues/active/c0570/c0570.md:114 | .trackers/z-nile/issues/active/c0570/check.sh:65 | z-nile/go/internal/dispatch/prompt.go:68 |
| c0570:AC4: Go hygiene passes (gofmt, vet, sigguard, and touched package unit tests) | .trackers/z-nile/issues/active/c0570/c0570.md:224 | .trackers/z-nile/issues/active/c0570/check.sh:66 | z-nile/go/internal/trackerfmt/acceptance_audit_test.go:9, z-nile/go/internal/cmd/query/acceptance_test.go:70, z-nile/go/internal/cmd/done/acceptance_audit_test.go:88, z-nile/go/internal/cmd/approve/acceptance_audit_test.go:18, z-nile/go/internal/cmd/work/acceptance_audit_test.go:17 |
| c0570:AC5: none | .trackers/z-nile/issues/active/c0570/c0570.md:242 | .trackers/z-nile/issues/active/c0570/check.sh:66 | z-nile/go/internal/trackerfmt/acceptance_audit.go:238 |
| c0570:AC6: none | .trackers/z-nile/issues/active/c0570/c0570.md:245 | .trackers/z-nile/issues/active/c0570/check.sh:66 | z-nile/go/internal/trackerfmt/acceptance_audit.go:373 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/approve/acceptance_audit_test.go | c0570:AC2, c0570:AC4 |
| z-nile/go/internal/cmd/approve/apply.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/approve.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/batch.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/gather.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/land.go | c0570:P1, c0570:AC1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/place.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/plumbing.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/run.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/approve/wait.go | c0570:AC2 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | c0570:AC1 |
| z-nile/go/internal/cmd/done/acceptance_audit_test.go | c0570:AC1, c0570:AC4 |
| z-nile/go/internal/cmd/done/done.go | c0570:P1, c0570:AC1 |
| z-nile/go/internal/cmd/finish/finish.go | c0570:P1, c0570:AC1 |
| z-nile/go/internal/cmd/finish/guards_test.go | c0570:AC1, c0570:AC4 |
| z-nile/go/internal/cmd/query/acceptance.go | c0570:P1, c0570:AC1, c0570:AC2 |
| z-nile/go/internal/cmd/query/acceptance_test.go | c0570:AC1, c0570:AC2, c0570:AC4 |
| z-nile/go/internal/cmd/query/guesses.go | c0570:P1, c0570:AC2 |
| z-nile/go/internal/cmd/work/acceptance_audit_test.go | c0570:AC1, c0570:AC4 |
| z-nile/go/internal/cmd/work/work.go | c0570:P1, c0570:AC1 |
| z-nile/go/internal/cmd/work/workread.go | c0570:P1, c0570:AC1 |
| z-nile/go/internal/dispatch/prompt.go | c0570:AC3 |
| z-nile/go/internal/trackerfmt/acceptance_audit.go | c0570:P1, c0570:AC1, c0570:AC2 |
| z-nile/go/internal/trackerfmt/acceptance_audit_test.go | c0570:AC1, c0570:AC2, c0570:AC4 |
| z-nile/go/internal/trackerfmt/overrides.go | c0570:AC1 |
