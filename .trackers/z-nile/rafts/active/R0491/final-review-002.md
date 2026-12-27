# Review 002: R0491 (final mode)
Inputs: HEAD `32a13317be83378097dfbb9f2fda6fb718173ca1` (finished layer commit `f86370dd2cac24fe0d19ca81a7d78a3fa393e2f2`, delta `3ffd9859ca..HEAD`, `git diff origin/main...HEAD`, `final-review-001.md`, `final-refute-001.md`, `review-002.md`, `R0491/harvest.md`, `R0491/trace-001.md`, `R0491.md`, `f0639.md`)

## Round 2 delta verification (against `final-review-001.md` and `final-refute-001.md`)
- **F1 [high] (closed)**: Verified `z-nile/go/internal/cmd/approve/batch.go:352` now propagates `wantHashes: c.wantHashes` onto `there` when `wtDir != top`, `batch.go:917` checks `c.checkWantHash(id, newest.Hash)` in `preparePendingItem`, and `batch.go:1452` checks `c.checkWantHash(id, newest.Hash)` in `classifyWorktreePublish` (alongside existing checks in `recordWorktreeBatch`, `prepareMainItem`, and `approveOriginLayerBatch`). `TestApplyDigestPinsWorktreeContractHashAcrossConfirm` (`z-nile/go/internal/cmd/approve/approve_test.go:1836-1914`) exercises `wtDir != top` with a contract mutation inside `Options.ReadTerminal` during confirmation, asserting refusal and unmarked `applied.tsv`.
- **F2 [medium] (closed)**: Verified `approvalrules.Parse` (`z-nile/go/internal/approvalrules/rules.go:335`) allocates `r.EvidenceIDs` only when `len(arrE) > 0` so `evidence_ids = []` normalizes to `nil`; added `approvalrules.RulesEqual(a, b Rule) bool` (`approvalrules/rules.go:373-390`) comparing all 16 `Rule` fields with `slices.Equal` on all 6 slice fields; replaced `reflect.DeepEqual` with `RulesEqual` in `ValidateSingleRuleDelta` (`approvalrules/rules.go:417`) and `decideRule`'s `checkSnapshot` (`z-nile/go/internal/cmd/approve/rules.go:393`), dropping unused `reflect` imports. `TestValidateSingleRuleDeltaEmptyEvidenceIDs` (`z-nile/go/internal/approvalrules/approvalrules_test.go:308-362`) covers empty `evidence_ids = []` round-trip, direct non-nil `[]string{}` equality, and the negative unrelated-rule modification case.
- **F3 [medium] (closed)**: Verified `TestDigestApplyRaftConflictAndAutoLand` (`z-nile/go/internal/cmd/approve/approve_test.go:1916-2014`) exercises an active ready raft member (`R0010` / `c0010`) approved via `--digest`, confirming (a) a conflicting `R0010 approve` ruling in `rulings.tsv` refuses `--digest` with `"conflicting raft ruling"`, and (b) clearing the conflict approves `c0010` and invokes `Options.RunDone(["R0010"])`.
- **F4 [low] (closed)**: Verified inline `unitOf` discovery in `walk.go:669` (`c.ruling`) and `apply.go:327` (`a.applyRaftApprove`) is replaced by `c.buildUnitOf()` / `a.buildUnitOf()`, removing ~60 lines of duplicated code with safe empty-map behavior in `applyRaftApprove` (`len(memberIDs) == 0` refuses without approving).

## Code checks summary (Round 2)
- **Correctness & gate**:
  - `ZN_PROOF_CACHE=off ./zn check f0639`: 6/6 criteria PASS (AC1–AC6).
  - `go test -count=1 ./internal/approvalrules ./internal/trackerstate ./internal/boundcmd ./internal/cmd/cli ./internal/cmd/dispatch ./internal/cmd/approve ./internal/publish`: all 7 packages PASS.
  - `GOFLAGS=-p=4 z-nile/check.sh --affected`: `GATE PASSED (affected)` (197.4s; `skills`, `doctor --parity`, `gofmt`, `go vet`, and all Go packages including `znile/cmd/zn` and `znile/cmd/znlive` PASS).
- **Sequestration**: Ran `./zn sync --fetch` (synced to `a4d2c1c7f`) and `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'`. Output contains only `A .trackers/z-nile/issues/active/f0639/acceptance/watch.txt` added by `./zn finish`; zero adapted (`M`) `acceptance/` files and `check.sh` / `acceptance/digest_test.go` are unchanged against `origin/main`.
- **Trace**: Verified updated `trace.md` with `./zn trace R0491 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0491/zz-review-final-R0491-2/trace.md` -> `ok: R0491` (at finished layer commit `f86370dd2cac24fe0d19ca81a7d78a3fa393e2f2`).
- **Weak tests, design adherence, architecture, performance, repository safety, lessons, ruling line, bounded commands, regressions/Overrides, mutants, comprehension goldfish, evidence verification, code-simplify, avoid list, taste**: All Round 1 checks remain green; touched delta lines introduce no new defects, guard weakenings, unbounded commands, or scope drift. `f0639` carries passing `design-review-003.md` (`Verdict: approve`); no `Level:` raise needed.

No findings remain.

## Judged criteria (final mode)
none (`f0639.md` lists `### Judged: none` and `### Observed: none`; `trace.md` rows `f0639:AC7` and `f0639:AC8` are vacuous placeholders derived from those empty sections).

Verdict: approve
