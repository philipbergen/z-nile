# Review 002: f0714 (design mode)
Inputs: stage `f0714` (base `f7d5548177f1ddef6ef85862967f480771db60fd`, capture `247313f06a051823b451425c56f82477a40f762c`), `design-review-001.md`, `design-refute-001.md`, `.trackers/z-nile/issues/f0714/f0714.md`, `guesses.md`, `harvest.md`, `check.sh`, `acceptance/ac1-pure.spec.luau`..`ac7-docs.spec.luau`

Round 1 fixes verified and accepted:
- F1 (design legacy boundary in `done`/`land`), F2 (removed uncaptured Non-goals and `omitLands` in `ready`/`deliveryutil`), F3 (newest-row `HasPostCodeApproval`, `IsBuiltLayer`, `place.go`/`plumbing.go`/`batch.go`/`approve.go` `needsPostCode`, backlog-only `ApprovedPublishProblem`), F4 (`RulingRefusalWithUnits`, `applyRaftApprove`, `unitMode` over `list`, `stage` rule), F5 (design-time vs final-review `Approval:` split, fence stripping, resolved `OriginApproval`, `idea` guard), F6 (`trackerfmt/provenance.go` move, fail-closed `EvalApprovalWaiting`, `Touched modules`), and F8 (`promote-check`, `check`, `check-design`, `stylua`/`selene` recorded in E5–E8).

The remaining findings below are defects introduced by the Round 1 fixes or Round 1 items claimed fixed that remain unfixed:

### F1 [high] New sequestered spec cases added for F1 and F5 fail unconditionally on valid implementations (`ac2-guards.spec.luau:141`, `ac6-done.spec.luau:66,104`)
Where: `.trackers/z-nile/issues/f0714/acceptance/ac2-guards.spec.luau:77,140-143`, `.trackers/z-nile/issues/f0714/acceptance/ac6-done.spec.luau:66-67,104`
Evidence: Two concrete bugs in the lines added during Round 1's revision will fail `check.sh` even on a fully compliant implementation (blocking execution because `acceptance/*.spec.luau` is sequestered):
1. `ac2-guards.spec.luau:141` runs `status f0010 prepared` in `wt` and asserts `has(say(stBad), "approval downgraded from pre-code to auto")` at line 142. However, `f0010` is seeded at line 77 with `status: new-a-b-c` and is never transitioned to `preparing`. In `z-nile/go/internal/cmd/status/status.go:286,420,487`, `carried = stateutil.CarriedByPR("new", "prepared")` is `false`, so `status` skips `checkdesign.RefusalAt` and refuses at line 487 with `"f0010 is new on origin/main: cannot move to prepared"`, never emitting `"approval downgraded from pre-code to auto"`.
2. `ac6-done.spec.luau:104` calls `f0714Landable(t, "", "", deliverytest.Options{}, review, false, false)` for the legacy-boundary case (`rLegacy`). Because `settings == ""`, `docPatch == ""`, and `seedApproval == false`, nothing is written after `deliverytest.New` leaves the working tree clean, yet `f0714Landable` unconditionally calls `r.Commit("f0714 setup")` at line 66 (`git commit -q -m ...`, without `--allow-empty`). `git commit` exits 1 (`nothing to commit, working tree clean`) and `r.Git` aborts the test with `t.Fatalf`.
Critique: Neither bug was exposed during E6 because AC2 stopped earlier at line 97 (`new issue --approval`) and AC6 stopped at Go compile time (`undefined: trackerfmt.PostCodeApprovedDetail`). Weakening line 142 to check only `stBad.ok == false` would leave the test passing for the wrong rule (`new -> prepared` instead of the downgrade guard).
Consequences: Ensuring `f0010` is `preparing` (claimed by `wt`) before mutating `f0010.md` and calling `status f0010 prepared` isolates the downgrade stop rule cleanly; guarding `r.Commit("f0714 setup")` + `push` behind `if settings != "" || docPatch != "" || seedApproval` lets `rLegacy` start its layer directly from `deliverytest.New`'s clean commit.
Recommendation: Update `ac2-guards.spec.luau` so `f0010` is claimed as `preparing` in `wt` before mutating `f0010.md` and running `status f0010 prepared` (still asserting `"approval downgraded from pre-code to auto"`), and wrap `ac6-done.spec.luau:66-67` in `if settings != "" || docPatch != "" || seedApproval { ... }`. Re-run `./zn promote-check f0714` and `./zn check f0714` after fixing.
Lesson: z-design/overlapping-stop-rules-need-a-case-each
Erred: z-design
Upstream: none

### F2 [high] Round 1 F7 (and F4/F5 spec consequences) remain largely unfixed: `ac2`–`ac6` still omit most behaviors claimed in `design-refute-001.md` and `check.sh`
Where: `.trackers/z-nile/issues/f0714/acceptance/ac2-guards.spec.luau`..`ac6-done.spec.luau`, `design-refute-001.md` (F4, F5, F7), `check.sh`
Evidence: `design-refute-001.md` F4, F5, and F7 claim these cases were added, and `check.sh` / `AC2`–`AC6` name them, yet inspecting `ac2`–`ac6` shows they are still missing:
- `ac2-guards.spec.luau`: zero tests for `stagegate.Prep`, `stagegate.Raft`, `idea.Apply` / `idea` recapture downgrade guard, or `check-design R0010`.
- `ac3-waiting.spec.luau`: `TestF0714TrackerIndexProvenanceAndWaiting` only checks `shouldReadItemFile("active", "f0010", "provenance.md")` and calls `waitingReason` on a hand-built `IndexedItem`; it never runs `finalizeGraphAndAudit`, `WorktreeApprovals`, or `encodeApprovalsView`/`ApprovalsJSON` to verify `trackerindex` parses `provenance.md` into `HasPostCodeApproval`, collapses `UnitMode` across raft members, or applies the `origin/main` floor.
- `ac4-ready-work.spec.luau`: runs only 5 `ready` calls plus pre-build `work next` on `auto` and `post-code`; it never tests built `post-code` 0-guess pre-land pause in `work next`, approved `pre-code` 0-touch to land, `both` in `work next`, multi-issue collapse in `work next`, or the `origin/main` floor blocking a layer-branch downgrade.
- `ac5-approve.spec.luau`: despite `design-refute-001.md` F4/F7 claiming "raft `--apply`, conflict refusal, and stale-hash refusal cases" and "`both` checkpoint ... and `f0512`", the spec has zero tests for `both`'s post-code checkpoint (`approve --check` failing with `"awaiting post-code approval (both)"`, recording `stage=post-code` on a built layer while keeping 4-column `approval.md`, second `--check` passing), zero calls to `approve --apply <run>`, zero stale-hash refusal during raft `--apply`, zero single-member `look` inside a collapsed raft, and zero `f0512` auto-land tests.
- `ac6-done.spec.luau`: still omits the `origin/main` floor blocking a layer-branch downgrade to `auto`, multi-issue raft collapse in `done`, proving that approving after a final-review `Approval: post-code` raise lands cleanly (no deadlock), and malformed `Approval:` line refusal.
Critique: Leaving these checks out allows an executor to leave `stagegate.Prep`/`Raft`, `idea` recapture, `applyRaftApprove`, `both`'s `place.go`/`plumbing.go`/`batch.go` recording, `f0512` `CollectLandFact`, post-build `work next`, `trackerindex` `finalizeGraphAndAudit`/`WorktreeApprovals`, and the `origin/main` floor unimplemented while still passing `check.sh` 7/7.
Consequences: Adding Go integration tests inside the copied `z-nile/go` harness (matching `ac1`/`ac3`/`ac5`/`ac6`'s existing pattern) alongside the CLI fixture cases keeps runtime bounded while genuinely exercising every package and flow in `AC2`–`AC6`.
Recommendation: Re-open F7 and add concrete failing assertions for every missing case before re-running E5–E8:
- `ac2`: add tests covering `stagegate.Prep`, `stagegate.Raft`, `idea.Apply` / `idea` recapture downgrade guard, and `check-design <R-id>`.
- `ac3`: add a `trackerindex` test over a real fixture/snapshot verifying `provenance.md` loading -> `HasPostCodeApproval`, `finalizeGraphAndAudit` collapsing `UnitMode`, `origin/main` floor and `Built` in `WorktreeApprovals`, and `ApprovalsJSON` parity.
- `ac4`: add `work next` (or `work.Collect`/`ForRaft` on fixture repos) cases for built `post-code` 0-guess pre-land pause, approved `pre-code` 0-touch to land, `both`, multi-issue collapse, and layer-branch downgrade blocked by `origin/main` floor.
- `ac5`: add cases for `both` (`approve --check` refusal -> built-layer approve writing 4-column `approval.md` + `stage=post-code` `provenance.md` -> second `--check` pass), `approve --apply <run>` batch commit for `R0010` (plus stale-hash refusal and single-member `look` inside a collapsed raft), and `f0512` `CollectLandFact` auto-land after `post-code`/`both` confirm.
- `ac6`: add cases for `origin/main` floor blocking a layer-branch downgrade to `auto`, multi-issue raft collapse, final-review `Approval: post-code` raise landing once approved, and malformed `Approval:` refusal.
Erred: z-design
Upstream: none

### F3 [high] `trackerindex` `Built` detection and `WorktreeApprovals` skip check are underspecified and drop built `post-code`/`both` waiting states
Where: `f0714.md` (Design §4 `trackerindex`), `z-nile/go/internal/trackerindex/index.go:1838-1850,2004-2035`
Evidence: Round 1's fix for F6 added `Built bool` to `IndexedItem` and wired `Built` stage detection into `finalizeGraphAndAudit`, `WorktreeApprovals`, and `encodeApprovalsView`. Inspecting `z-nile/go/internal/trackerindex/index.go` shows two concrete gaps in that revision:
1. `trackerindex` currently only reads layer branch *names* (`ReadLayerBranchesFast` at `index.go:1844`) and never inspects commit subjects on layer branches; Design §4 does not state how `trackerindex` computes `Built` (`trackerfmt.IsBuiltLayer`) for active issues in `finalizeGraphAndAudit` or `WorktreeApprovals`.
2. `WorktreeApprovals` (`index.go:2004-2029`) skips a worktree (`continue`) whenever `DocText`, `CheckShText`, `GuessesText`, `ApprovalText`, `ReworkText`, `wtSpecs`, and `wtReviews` all match `mainIt`. When coding a `post-code` or `both` issue only modifies source files (leaving tracker files unchanged), or when only `provenance.md` changes, `WorktreeApprovals` skips the worktree (`continue`), leaving `znlive` out of sync with `./zn approve --queue`.
Critique: Leaving `Built` computation unspecified and leaving the fast-skip condition at `index.go:2022` unchanged causes `znlive`'s `/api/approvals` to miss built `post-code`/`both` waiting states or stale `provenance.md` updates.
Consequences: Caching per-active-layer `Built` booleans under `layerRefsSig` alongside `idx.layerBranches` (computing `trackerfmt.IsBuiltLayer` from `origin/main..<layerRef>` commit subjects only when `RefsSig` changes, so steady-state polls remain 0-subprocess) and storing `ProvenanceText` on `IndexedItem` so `WorktreeApprovals` compares `ProvenanceText` and `wtBuilt == mainIt.Built` preserves both parity and `znlive`'s polling budget.
Recommendation: Update Design §4 (`trackerindex`) to specify: (1) compute `Built` for active layer refs via `trackerfmt.IsBuiltLayer` (checking commit subjects on the layer ref beyond `origin/main` / layer base, cached under `layerRefsSig` alongside `layerBranches`); (2) store `ProvenanceText` on `IndexedItem` and include `mainIt.ProvenanceText == string(provBytes)` and `wtBuilt == mainIt.Built` in `WorktreeApprovals`'s skip check (`index.go:2022`). Cover this path in `ac3-waiting.spec.luau`.
Erred: z-design
Upstream: none

### F4 [low] `f0714.md` Design cites `G1`–`G5`, while `guesses.md` only has `G1`–`G4` with shifted numbering
Where: `f0714.md` (Design lines 31–36), `guesses.md` (lines 1–5)
Evidence: `f0714.md` lists `G1`, `G2`, `G3`, `G4 (orthogonal to risk: and model/)`, and `G5 (normal feature default)`, whereas `guesses.md` contains only `G1`, `G2`, `G3`, and `G4 (Default approval: for risk: normal issues...)` — `G4` in `f0714.md` is absent from `guesses.md`, and `f0714.md`'s `G5` is `G4` in `guesses.md`.
Critique: Mismatched guess IDs confuse the owner during `z-approve` walkthroughs when matching the design text to `guesses.md`.
Consequences: None.
Recommendation: Reconcile `f0714.md` lines 34–36 with `guesses.md` so every `G<n>` label in `f0714.md` matches the exact entry in `guesses.md` (either drop the `G4` label from the orthogonality note and renumber `G5` -> `G4`, or record the orthogonality decision in `guesses.md` with matching IDs).
Erred: z-design
Upstream: none

Verdict: changes
