# Review 001: R0491 (final mode)
Inputs: HEAD `3ffd9859ca` (finished layer commit `19c879ba551bfded41751d8fb0ffeeaba06cbf17`, `git diff origin/main...HEAD`, `R0491.md`, `R0491/check.sh`, `f0639.md`, `./zn capture f0639`, `guesses.md`, `decisions.md`, `design-review-003.md`, `review-001.md`, `refute-001.md`, `harvest.md`, `f0639/check.sh`, `f0639/acceptance/digest_test.go`, `taste.md`, `z-nile/README.md`, `origin/main:z-nile/settings.toml`)

## Code checks summary
- **Correctness**: Verified `ZN_PROOF_CACHE=off ./zn check f0639` (6/6 AC1–AC6 PASS). Three correctness/test findings remain (F1–F3 below).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0639/acceptance/watch.txt` written by `./zn finish`; `check.sh` and `acceptance/digest_test.go` are unchanged against `origin/main`.
- **Weak tests**: See F1 (worktree `wantHashes` path untested) and F3 (`digestApply` active-raft `RunDone` auto-land and raft-ruling conflict untested despite `review-001.md` F1).
- **Design adherence & scope fidelity**: Matches `./zn capture f0639` (with `idea-review-001` F3 split to `f0767` recorded in `f0639.md`), `guesses.md` (G1–G5), and `decisions.md` (D1–D4). `f0639` has passing `design-review-003.md` (`Verdict: approve`); no unreviewed designs and no `Level:` raise needed.
- **Architecture rules (`zz-arch`)**: Pure leaf package `internal/approvalrules` imports stdlib + `internal/tomlx` only; exported identifiers documented; `trackerstate.configNames` + `VetApprovalRulesCommit` + `publish.ValidateApprovalRules` fail closed; `live-cli.watch.txt` updated.
- **Performance**: `loadRulesFromOrigin` reads `origin/main:<root>/approval-rules.toml` once per project root in `gather()`; `collectRuleHistory` uses batched `gitx.Reader` reads; `detectFailedCheck` reads local `attempts.tsv` and `results.txt` without spawning test suites.
- **Repository safety**: Checked `zz-test` "Caught only by review" items, `sigguard` (`syscall.Kill` absent), `acceptance/digest_test.go` (throwaway `t.TempDir()` git fixtures with `@example.invalid`, `ZN_LIVE=off`, `PICKMAN_WATCH_NET=off`, no real-repo writes), and no guard weakening.
- **Lessons**: Checked `./zn lessons` and `harvest.md`; `origin/main:z-nile/settings.toml` has `[gate] lessons_harvest = "suspended"`. F1 repeats `zz-execute/a-run-config-reaches-every-helper`.
- **Ruling line in the diff**: None (`shipped:` / `Ruled (user, ...)` absent from diff).
- **Bounded commands**: No unbounded commands, loops, or detached processes introduced in diff or `check.sh`.
- **Regressions & Overrides**: `Overrides: none` in `f0639.md`; zero promoted specs under `tests/acceptance/` modified.
- **Mutants**: `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- **Comprehension goldfish & evidence verification**: Re-checked full ask (`./zn capture f0639`), `review-001.md`, `refute-001.md`, `Verification log`, and `trace.md` (`./zn trace R0491 --check --file ...` returned `ok: R0491`). Note that `trace.md` rows `f0639:AC7` (`### Judged: none`) and `f0639:AC8` (`### Observed: none`) are vacuous non-criteria derived from empty sections and marked vacuous in `trace.md`. See F1 and F3 for gaps in `refute-001.md` F5/F1 fixes.
- **Code simplification (`code-simplify`)**: See F4 (`buildUnitOf` duplicated across `digest.go`, `walk.go`, and `apply.go`; dead `ReworkParseErr` field).
- **Avoid list**: Checked `z-nile/README.md` `## Avoid / Tried & rejected` (no clipping of design text in approval walk/expand). Pass.
- **Taste**: Checked `taste.md` (Go tooling, offline fast commands, nothing unapproved lands). Pass.
- **Gate check (`z-nile/check.sh --affected`)**: Ran `GOFLAGS=-p=4 z-nile/check.sh --affected` (`skills`, `doctor --parity`, `gofmt`, `go vet`, `go build znlive/zn`, and every affected Go package including `cmd/zn`, `internal/approvalrules`, `internal/boundcmd`, `internal/cmd/approve`, `internal/cmd/cli`, `internal/cmd/dispatch`, `internal/publish`, `internal/trackerstate`, `internal/modtest`, `internal/znguards`, `internal/znguards/repoguards` PASS; unrelated `znile/cmd/znlive:TestWriteRightAfterShutdown` hit a 2s contention timeout under full parallel gate load and passed in isolated `go test -count=1 ./cmd/znlive` in `14.081s`; `./zn watch-check` and `./zn reach-check` PASS).

### F1 [high] `batch.go` drops `wantHashes` for worktree tickets (`wtDir != top`) and skips hash pinning in `preparePendingItem`
Where: `z-nile/go/internal/cmd/approve/batch.go:346` (`batch`) and `z-nile/go/internal/cmd/approve/batch.go:903-948` (`preparePendingItem`)
Evidence:
1. `applyDigestApprove` (`z-nile/go/internal/cmd/approve/digest.go:271`) passes `wantHashes: wantHashes` onto `batchCmd` so `batchCmd.batch(verifiedIDs, false)` pins each verified ticket's contract hash across the `[y/N]` confirmation prompt. When any covered ticket's authoritative copy lives in a worktree other than `top` (the standard case when running `zn approve --apply <run>` or `zn approve --digest <run>` from the main checkout while a covered ticket sits in `.worktree/prep-<slug>` or an active raft worktree `.worktree/R<NNNN>`), `batch.go:346` constructs `there := &command{ctx: c.ctx, env: c.within(wtDir, "ZN_APPROVE_IN", wtDir), opts: c.opts}` **without** copying `wantHashes: c.wantHashes`. `there.recordWorktreeBatch` (`batch.go:541`) then invokes `there.checkWantHash(w.id, query.HashContract(parts))` with `there.wantHashes == nil`, which unconditionally returns `nil` and silently commits and pushes a contract modified during confirmation.
2. In `preparePendingItem` (`batch.go:903-948`), when `Choose` routes a ticket through `choice.Kind == "pending-main"` (`refs/zn/pending-approve/<id>`), `c.checkWantHash(id, newest.Hash)` is never called before publishing that pending approval.
3. `TestApplyDigestPinsContractHashAcrossConfirm` (`z-nile/go/internal/cmd/approve/approve_test.go:1753-1799`) exercises only the `origin/main` (`prepareMainItem`) path, leaving `there` and `preparePendingItem` untested.
Critique: Pinning confirmed hashes on `command` only enforces the confirmation boundary if every sub-command and batch path inherits and checks `wantHashes`. Copying `wantHashes` onto `there` without also checking `newest.Hash` in `preparePendingItem` leaves the `pending-main` route unpinned.
Consequences: Propagating `wantHashes: c.wantHashes` to `there` and calling `c.checkWantHash(id, newest.Hash)` in `preparePendingItem` closes the confirmation TOCTOU hole across all four batch destinations (`main`, `pending-main`, `worktree`, `origin-layer`) without altering direct `zn approve <id1> <id2>` behavior (`wantHashes == nil`). On drift during confirmation, `batch` refuses the drifted ticket and exits non-zero, so `applyDigestApprove` leaves `applied.tsv` unmarked.
Recommendation:
1. In `z-nile/go/internal/cmd/approve/batch.go:346`, set `wantHashes: c.wantHashes` on `there`.
2. In `z-nile/go/internal/cmd/approve/batch.go:903-948` (`preparePendingItem`), call `if err := c.checkWantHash(id, newest.Hash); err != nil { return nil, err }` right after reading `newest`.
3. Add a unit test in `z-nile/go/internal/cmd/approve/approve_test.go` covering a digest ticket approved from a separate worktree (`wtDir != top`) whose contract changes inside `Options.ReadTerminal` during confirmation, asserting that `applyDigestApprove` refuses to commit the drifted worktree contract and leaves `applied.tsv` unmarked.
Lesson: zz-execute/a-run-config-reaches-every-helper
Erred: zz-execute
Upstream: none

### F2 [medium] `Parse` yields non-nil empty `EvidenceIDs` for `evidence_ids = []`, making `ValidateSingleRuleDelta` fail every subsequent rule update
Where: `z-nile/go/internal/approvalrules/rules.go:321-334` (`Parse`) and `z-nile/go/internal/approvalrules/rules.go:374-415` (`ValidateSingleRuleDelta`)
Evidence:
In `Parse` (`rules.go:325`), an explicit `evidence_ids = []` in `approval-rules.toml` (permitted by `Parse` and `ValidateRule`) allocates `r.EvidenceIDs = make([]string, 0, len(arrE))` (non-nil empty slice `[]string{}`). In `Render` (`rules.go:484-486`), `evidence_ids` is emitted only `if len(r.EvidenceIDs) > 0`, so re-rendering omits `evidence_ids` and re-parsing yields `EvidenceIDs: nil`.
When `./zn approve --rule-approve|reject|revoke <other-rule>` subsequently edits a different rule in that file, `oldRF` parses the untouched rule with `EvidenceIDs: []string{}` while `newRF` parses the re-rendered file with `EvidenceIDs: nil`. `ValidateSingleRuleDelta` (`rules.go:399`) compares untouched rules via `reflect.DeepEqual(oldR, newR)` — where `reflect.DeepEqual([]string{}, []string(nil))` is `false` — and returns `approval-rules.toml: unrelated rule <id> was modified`, failing both `decideRule`'s `ValidateApprovalRules` guard and `trackerstate.VetApprovalRulesCommit`.
Critique: Using `reflect.DeepEqual` on structs containing slices makes semantic equality brittle to nil-vs-empty slice representation. Fixing only `Parse` leaves direct Go callers of `ValidateSingleRuleDelta` vulnerable if they construct `Rule{EvidenceIDs: []string{}}`, while fixing only `ValidateSingleRuleDelta` leaves `decideRule`'s `reflect.DeepEqual` in `checkSnapshot` (`rules.go:395`) exposed to the same mismatch.
Consequences: Normalizing empty `evidence_ids` to `nil` in `Parse` and comparing rules via a slice-nil-tolerant `RulesEqual(a, b Rule) bool` helper (using `slices.Equal` on all slice fields) in both `ValidateSingleRuleDelta` and `decideRule`'s `checkSnapshot` guarantees clean round-tripping and eliminates false concurrent-change / unrelated-rule refusals.
Recommendation:
1. In `z-nile/go/internal/approvalrules/rules.go:325`, allocate `r.EvidenceIDs` only when `len(arrE) > 0` (so `evidence_ids = []` parses to `nil`, matching `Render`).
2. Add exported `RulesEqual(a, b Rule) bool` in `z-nile/go/internal/approvalrules/rules.go` using `slices.Equal` for all slice fields, and use it in place of `reflect.DeepEqual` in `ValidateSingleRuleDelta` (`rules.go:399`) and `decideRule`'s `checkSnapshot` (`z-nile/go/internal/cmd/approve/rules.go:395`).
3. Add unit tests in `z-nile/go/internal/approvalrules/approvalrules_test.go` verifying that parsing a file containing `evidence_ids = []` on an untouched rule, adding/updating another rule, rendering, re-parsing, and calling `ValidateSingleRuleDelta` succeeds (alongside negative cases where an unrelated rule changes).
Erred: zz-execute
Upstream: none

### F3 [medium] `digestApply` active-raft `RunDone` auto-land and raft-ruling conflict paths have no unit test coverage
Where: `z-nile/go/internal/cmd/approve/digest.go:350-377` (`digestApply`) and `z-nile/go/internal/cmd/approve/approve_test.go:1671-1725` (`TestDigestApplyLifecycleAndConflicts`)
Evidence:
`review-001.md` F1 specifically requested unit tests covering `zn approve --digest <run>` happy path, already-applied idempotency, conflicting rulings, and `Options.RunDone` invocation for a ready active raft. `refute-001.md` F1 marked F1 fixed citing `TestDigestApplyLifecycleAndConflicts`, but `TestDigestApplyLifecycleAndConflicts` (`approve_test.go:1671-1725`) only tests backlog chores (`c0001`, `c0002`) with an individual `change` conflict; neither `approve_test.go` nor `acceptance/digest_test.go` exercises `digestApply`'s raft-ruling overlap check (`digest.go:351-357`) or `a.autoLandTouchedRafts()` / `Options.RunDone` invocation (`digest.go:375`) for an active raft.
Critique: Extracting `autoLandTouchedRafts()` makes `digestApply` call the shared helper, but without a test exercising `digestApply` on an active raft (confirming `a.touchedRafts` is populated and `Options.RunDone` fires) and on a conflicting raft ruling in `rulings.tsv`, a regression in either branch goes undetected.
Consequences: Adding active-raft `RunDone` and raft-ruling conflict cases to `approve_test.go` closes the verification gap from `review-001.md` F1 with minimal runtime cost.
Recommendation:
1. Extend `TestDigestApplyLifecycleAndConflicts` (or add a focused test in `z-nile/go/internal/cmd/approve/approve_test.go`) to verify (a) a conflicting raft ruling (`R0001 approve`) in `rulings.tsv` refuses `zn approve --digest <run>`, and (b) approving an active ready raft member via `zn approve --digest <run>` invokes `Options.RunDone` with that raft ID.
Erred: zz-execute
Upstream: none

### F4 [low] Duplicated `unitOf` discovery across `digest.go`, `walk.go`, and `apply.go`, and unwired `ReworkParseErr` field
Where: `z-nile/go/internal/cmd/approve/digest.go:292-320`, `z-nile/go/internal/cmd/approve/walk.go:674-707`, `z-nile/go/internal/cmd/approve/apply.go:332-360`, and `z-nile/go/internal/cmd/approve/digest.go:154-162`
Evidence:
`digest.go:292-320` introduces `(c *command) buildUnitOf()`, duplicating the exact 30-line `universe` + `originActiveRafts` `unitOf` map construction already inline in `walk.go:674-707` (`c.ruling`) and `apply.go:332-360` (`applyRaftApprove`). Additionally, `approvalrules.NotabilityInput.ReworkParseErr` (`classify.go:31`) is never set by `buildDigestCandidate` (`digest.go:154-162`) because `originRework` already errors out on unparseable `rework.md`.
Critique: Keeping three copies of `unitOf` construction risks subtle divergence (indeed, `walk.go:682` nests the `originActiveRafts` scan inside `if tracker, terr := ...; terr == nil`, whereas `digest.go:303` runs it unconditionally).
Consequences: Calling `c.buildUnitOf()` from `walk.go:674` and `apply.go:332` removes ~60 lines of duplicated code with identical behavior.
Recommendation:
1. Replace the inline `unitOf` construction in `walk.go:674-707` and `apply.go:332-360` with calls to `c.buildUnitOf()`.
Erred: none
Upstream: none

## Judged criteria (final mode)
none (`f0639.md` lists `### Judged: none` and `### Observed: none`; `trace.md` rows `f0639:AC7` and `f0639:AC8` are vacuous placeholders derived from those empty sections).

Verdict: changes
