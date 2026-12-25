Commit: fa01248a00e9c3d860a91d0308ad6795ed19462b
Patch: 9d8299c4e5a0b6b06cea4f07636d9d87b0ff994f
# Review 002: c0570 (code mode)
Inputs: fa01248a00e9c3d860a91d0308ad6795ed19462b

## Round 1 findings verification (`review-001.md` / `refute-001.md`)
- **F1 (`fixed`, updated in `fa01248a00`) — accepted**:
  - `z-nile/go/internal/cmd/approve/approve.go:613-649` (`w.record()`) computes and prints `query.CollectAcceptanceSummary` before `w.confirmExplainer`, captures `headBefore` and aborts if `HEAD` moves while the explainer page is open, and appends `w.item.Dir+"/acceptance"` to `dirtyPaths` so uncommitted mid-prompt edits to unhashed `*_test.go` acceptance files abort recording.
  - `z-nile/go/internal/cmd/approve/plumbing.go:87-102,176,223-231,341-362` (`approveOriginLayer`) and `z-nile/go/internal/cmd/approve/batch.go:1083,1166-1176` (`approveOriginLayerBatch`) print `accSummary` on `attempt == 1` before confirmation (and on already-approved short-circuits) and run `checkSequesteredUnchanged` against `initialBaseSHA` on post-confirm and retry advances, closing both local and remote TOCTOU windows.
  - Verified by `TestApproveReview001Regressions` in `z-nile/go/internal/cmd/approve/acceptance_audit_test.go`.
- **F2 (`fixed`, updated in `fa01248a00`) — accepted**:
  - `z-nile/go/internal/cmd/query/acceptance.go:257-278` (`PostApprovalAcceptanceEdits`) and `acceptance.go:304-325` (`collectOverridesFor`) return errors on git/read failures instead of swallowing them; `collectOverridesFor` falls back to the backlog issue doc path at `baseRef` for legacy-started rafts only when `!hasBase && errB == nil`.
  - All remaining guard call sites fail closed on error: `z-nile/go/internal/cmd/work/workread.go:1121-1143`, `z-nile/go/internal/cmd/approve/land.go:44-47,104-116,215-217`, `z-nile/go/internal/cmd/approve/approve.go:348-351`, `z-nile/go/internal/cmd/approve/plumbing.go:266-277`, `z-nile/go/internal/cmd/approve/batch.go:1215-1228`, and `z-nile/go/internal/cmd/approve/place.go:1111-1126`.
  - Verified by `TestAcceptanceReview001Regressions` (`query/acceptance_test.go`), `TestApproveReview001Regressions` (`approve/acceptance_audit_test.go`), and `TestWorkReadAcceptanceAuditIntegration` (`work/acceptance_audit_test.go`).
- **F3 (`fixed`, updated in `fa01248a00`) — accepted**:
  - `z-nile/go/internal/cmd/query/guesses.go:353` guards `CollectAcceptanceSummary` on `issue.State == store.StateActive`; `z-nile/go/internal/cmd/approve/gather.go:924` and `z-nile/go/internal/cmd/approve/apply.go:543` guard on active items or `copy.Active`, keeping backlog `prep-*` edits silent.
  - Verified by `F3 RunGuesses stays silent for backlog prep edits` (`query/acceptance_test.go`) and `F3 acceptanceLinesForStanding stays silent on backlog prep edit` (`approve/acceptance_audit_test.go`).
- **F4 (`fixed`, updated in `fa01248a00`) — accepted**:
  - `z-nile/go/internal/cmd/approve/place.go:1079-1110` accepts `tracker.Find(id)` only when `State == store.StateActive`, falling back to `findOriginActiveItem`, `r.at(tipRef).folderOf(id)`, and active `store.DirFor`.
  - `z-nile/go/internal/cmd/approve/plumbing.go:77-84,206-210`, `z-nile/go/internal/cmd/approve/batch.go:1147-1151`, and `z-nile/go/internal/cmd/query/acceptance.go:295-302,424-426,463-465,490-500` populate/infer `Root` and resolve `raftDir`/`raftDoc` via `store.DirFor(..., issue.State, ...)` on unsynced checkouts.
  - `approve/gather.go:930-934` and `approve/apply.go:551-555` resolve `tipRef` via `topLayer(raft)` for active raft worktrees.
  - `query/acceptance.go:328-341` (`resolveMinRound`) computes the landing's effective `minRound` for `layers: reviewed` rafts consistently with `done.go`.
  - Verified by `F4` and `final-review F1` regression tests in `query/acceptance_test.go` and `approve/acceptance_audit_test.go`.
- **F5 (`fixed`, updated in `fa01248a00`) — accepted**:
  - `z-nile/go/internal/cmd/work/acceptance_audit_test.go:59-236` (`TestWorkReadAcceptanceAuditIntegration`) exercises `Collect` (`workread.go` / `activeApprovals`) and `ForRaft` against real fixture repositories covering failing audit (`AcceptanceProblem` -> `none`), post-approval non-`.spec.luau` edit (`Unapproved` -> `stage`/`wait`), and `legacy` unapproved adaptation (`Unapproved`).

## Code mode checks
- **Correctness**: Inspected `git diff origin/main...HEAD` (layer finish `fa01248a00e9c3d860a91d0308ad6795ed19462b`, HEAD `0a48abced5ef8dc6135c73d1e946e4be80f95a01`) across all touched Go packages and skills. Verified `ZN_PROOF_CACHE=off ./zn check c0570` live (exit 0, `4/4 criteria passed`: AC1 13 subtests, AC2 3 subtests, AC3 doc/trackerstate anchors, AC4 `gofmt`, `go vet ./...`, `sigguard`, and uncached `go test -count=1` on all 8 touched packages) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/c0570/acceptance/watch.txt` (generated by `./zn finish`). No sequestered `check.sh` or acceptance test file was edited.
- **Weak tests**: Unit and integration tests cover negative cases, boundary cases (`Overrides:`, case variants, `D`+`A` symlink mode swaps, fenced `~~~`/```` ``` ```` blocks, multi-member bare refusal, prefix collisions, unsynced checkouts, mid-prompt/retry TOCTOU, fail-closed errors, and `standingOfMode` preserving `Approval = "bad"` while merging `Changed`).
- **Design adherence**: Matches `c0570.md` Design and captured problem/solution (`./zn capture c0570`) with no scope cuts.
- **Architecture rules**: Pure over texts in `trackerfmt/overrides.go` and `trackerfmt/acceptance_audit.go`; single `OverridesOf` reader shared by `checkdesign`; edge git/fs reads in `query/acceptance.go` via `gitx.Reader`; fail-closed error handling across all guards (`zz-arch` rules 2, 4, 5, 6, 7, 8).
- **Performance**: Offline root-scoped `git diff-tree` with zero network calls added to `guesses`, `approve`, or `work next`.
- **Repository safety**: No guard files (`fence.*`, `git-hooks/`, `ac.sh`, `fencerules.luau`, `sigguard`, `proc`, `trackerstate.go`) were modified or weakened; all Go tests use `t.TempDir()` and `@example.invalid`; `sigguard` clean.
- **Lessons**: Checked `./zn lessons acceptance sequestration approve review` and `c0570/harvest.md`; `harvest.md` attributes `review-001` F1–F5 cleanly (`[gate] lessons_harvest = "suspended"` on `origin/main`).
- **Ruling line in diff**: None added.
- **Bounded commands**: No unbounded probes, loops, or background commands added.
- **Regressions and Overrides**: `Overrides: none`; no promoted acceptance specs under `z-nile/tests/acceptance/` were modified.
- **Mutants**: Suspended per `origin/main:z-nile/settings.toml` (`[gate] mutants = "suspended"`).
- **Comprehension goldfish / Evidence verification**: Verified `refute-001.md`, `final-refute-001.md`, and `Verification log` claims directly against `fa01248a00` source lines and live uncached test runs.
- **Code simplification**: Shared helpers (`OverridesOf`, `rootOfDir`, `inferRoot`, `checkSequesteredUnchanged`, `resolveMinRound`) keep logic compact without unnecessary indirection.
- **Avoid list**: Checked `z-nile/README.md` `## Avoid / Tried & rejected` (f0437 G40); no violation.
- **Taste**: Matches `taste.md` (Go tooling, offline fast everyday commands, fail-closed approval bar).

Verdict: approve
