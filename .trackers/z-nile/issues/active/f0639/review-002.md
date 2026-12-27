Commit: f86370dd2cac24fe0d19ca81a7d78a3fa393e2f2
Patch: 799954e872bac45dfbe6b093f21b3594995cf063
# Review 002: f0639 (code mode)
Inputs: 6d432f396debe41d4d0dafffe646d4ae9acf9f80 (delta `4134b2380544cc6b869ba54ec561253c37c773bb..HEAD`, `review-001.md`, `refute-001.md`, `final-review-001.md`, `final-refute-001.md`, `f0639.md`, `guesses.md`, `harvest.md`)

Delta verification (Round 2, delta-only against `review-001.md` F1–F6 and touched lines through `HEAD`):
- **F1 (closed)**: `digestApply` (`z-nile/go/internal/cmd/approve/digest.go:339-384`) checks `found.Applied` via `ap.answers(r)` for idempotent re-runs, rejects overlapping individual and raft rulings in `found.Rulings` via `c.buildUnitOf()`, and invokes extracted `(a *applier) autoLandTouchedRafts()` (`apply.go:133-179`). Covered by `TestDigestApplyLifecycleAndConflicts` and `TestDigestApplyRaftConflictAndAutoLand` (including raft-ruling conflict and `Options.RunDone(["R0010"])`).
- **F2 (closed)**: `validPathPrefix` (`z-nile/go/internal/approvalrules/rules.go:432-452`) rejects `.`, `./`, `\`, `//`, and `..` segments; `cleanRelativePath` + `matchesPathPrefix` (`classify.go:65-95`) fail closed on absolute paths, backslashes, `//`, `.`, and any `..` segment. Covered by `TestParseRejectsInvalidSchemas` and `TestClassifyRulesAndBoundaries`.
- **F3 (closed)**: `g.add` returns `doc` (`gather.go:920,1024`), and `gather()` parses `front := cli.LenientFront(doc)` and `raftID := cmp.Or(front["raft"], tk.front["raft"])` from the standing copy at `st.place` (`gather.go:837-847`), removing the duplicate `g.read`. Covered by `TestGatherUsesStandingFrontOverStaleLocal`.
- **F4 (closed)**: Added `approvalrules.RulesEqual` (slice-nil-tolerant across all 16 `Rule` fields, with empty `evidence_ids = []` normalized to `nil` in `Parse`) and `approvalrules.ValidateSingleRuleDelta` (`approvalrules/rules.go:373-430`); `decideRule` captures the pre-confirmation rule snapshot and enforces `checkSnapshot` in both `build(snap)` and `guard.ValidateApprovalRules` alongside `ValidateSingleRuleDelta` (`approve/rules.go:311-447`); `VetApprovalRulesCommit` captures `(ruleID, action)` from the commit subject and validates the single-rule delta against `e.OldBlob` (`trackerstate/rulesvet.go:12-104`). Covered by `TestValidateSingleRuleDeltaEmptyEvidenceIDs`, `TestDecideRuleRefusesConcurrentChange`, and `TestApprovalRulesProtectedAndVet`.
- **F5 (closed)**: Added `wantHashes map[string]string` on `command` (`walk.go:84`), populated in `applyDigestApprove` (`digest.go:264-276`), propagated onto `there` when `wtDir != top` (`batch.go:352`), and checked via `checkWantHash` in `recordWorktreeBatch`, `prepareMainItem`, `preparePendingItem`, `approveOriginLayerBatch`, and `classifyWorktreePublish` (`batch.go:511-516,541-544,847-849,917-919,1181-1184,1452-1455`). Covered by `TestApplyDigestPinsContractHashAcrossConfirm` and `TestApplyDigestPinsWorktreeContractHashAcrossConfirm`.
- **F6 (closed)**: Added `z-nile/go/internal/publish/approvalrules_test.go`, skipped non-ASCII tributaries in `approvalrules.Propose` (`propose.go:102-104`) with a `ValidateRule` assertion in `TestProposeHistoryOnly`, routed `gather.go:849-861` through `approvalrules.BuildDigest` per project root, deduplicated `buildUnitOf()` across `digest.go`/`walk.go`/`apply.go`, and dropped unused parameters in `collectRuleHistory`, `detectFailedCheck`, and `buildDigestCandidate`.

Verified checks:
- `ZN_PROOF_CACHE=off ./zn check f0639`: 6/6 criteria PASS (AC1–AC6).
- `go vet` and `gofmt -l` across all touched Go packages: clean.
- `go test -count=1 ./internal/modtest ./internal/approvalrules ./internal/trackerstate ./internal/boundcmd ./internal/cmd/cli ./internal/cmd/dispatch ./internal/cmd/approve`: PASS; `go test -count=1 -v ./internal/publish`: PASS (`2.351s`, including `TestApprovalRulesPublishGuard` and `TestCommitReadsAreBatched` after a transient parallel-load `15 vs 16` git-process count).
- Sequestration (`./zn sync --fetch` then `git diff --find-renames=100% --name-status origin/main...HEAD -- ...`): only `A .trackers/z-nile/issues/active/f0639/acceptance/watch.txt` added by `./zn finish`; `check.sh` and `acceptance/digest_test.go` are unchanged against `origin/main`.

No findings remain.

Verdict: approve
