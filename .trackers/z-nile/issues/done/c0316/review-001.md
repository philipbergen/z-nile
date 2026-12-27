Commit: 78fc183cf02b6a07235c712a3f653c7577644438
Patch: b9aa367ec05441d3f2e9b96c45139a174310d37c
# Review 001: c0316 (code mode)
Inputs: 410c79982a6645f3028f1cfe75c1b92a1e30a756 (layer finish 78fc183cf02b6a07235c712a3f653c7577644438, origin/main e881e1b538b72522a7c55262cffa4b213917e358), `git diff origin/main...HEAD`, `.trackers/z-nile/issues/active/c0316/c0316.md`, `statement.md`, `check.sh`, `acceptance/c0316_test.go`, `guesses.md`, `approval.md`, `explainer.html`, `harvest.md`, `.trackers/z-nile/rafts/active/R0490/harvest.md`, `taste.md`, `z-nile/README.md`

### F1 [high] Stale `c0316/explainer.html` fails `./zn explain c0316` and blocks required human re-approval
Where: `.trackers/z-nile/issues/active/c0316/explainer.html:5` (and `.trackers/z-nile/issues/active/c0316/guesses.md:2`)
Evidence: Adding build guess `G1` to `.trackers/z-nile/issues/active/c0316/guesses.md` changed `c0316`'s contract hash from `a0298aa547fe...` (in `approval.md`) to `dd5168bc81f7...`. Running `./zn approve c0316 --check` prints `c0316's contract changed since approval: guesses. Run zn approve c0316 again.`, so the human must re-approve `c0316` before `R0490` can land. Running `./zn explain c0316` currently exits 1 with `- .trackers/z-nile/issues/active/c0316/explainer.html: explains contract a0298aa547fe, not dd5168bc81f7`, and `explainer.html` does not describe build guess `G1` (the `.gitignore` adaptation in `acceptance/c0316_test.go`) or the `guardutil/layergit.go` and `trackerstate/bindvet.go` changes. When the human runs `./zn approve c0316`, `z-nile/go/internal/cmd/approve/approve.go:606-615` calls `explain.CheckItem` and refuses (`c0316: the explainer page does not hold: ...`) before opening the page or prompting.
Critique: The branch cannot be approved as submitted, violating `z-nile/skills/zz-execute/SKILL.md:97` ("When the contract changed, update `<issue-dir>/explainer.html` and verify `./zn explain <id>` passes before asking the human to approve"). The author will be tempted to update only the `<meta name="zn-contract">` hash in `explainer.html` and commit it as a standalone post-finish commit on top of `HEAD`.
Consequences: Updating `explainer.html` does not change the contract hash (`query.PartsOf` excludes `explainer.html`), so `dd5168bc81f7...` stays stable. However, committing `explainer.html` as a post-finish commit would be rejected by `trackerstate.IsPostFinishPath` (`z-nile/go/internal/trackerstate/bindvet.go:139-143`, which does not allow `explainer.html` post-finish, unlike `guardutil/layergit.go:55` and `trace/trace.go:120`), and bumping only the hash without explaining `G1` would leave the human's explainer silent on the exact guess requiring re-approval. Folding the updated `explainer.html` into `./zn finish c0316` moves the layer finish SHA, so `R0490/trace.md` will also need refreshing when final review runs next.
Recommendation: Update `.trackers/z-nile/issues/active/c0316/explainer.html` to set `<meta name="zn-contract">` to `dd5168bc81f7c7ae5fe9d0ebdb6e58b79f0f7dfda06c91b96e1398500945a9f2`, document build guess `G1` (`acceptance/c0316_test.go` `.gitignore` adaptation) and the `guardutil/layergit.go` + `trackerstate/bindvet.go` changes, verify `./zn explain c0316` exits 0, and fold the update into the layer commit via `./zn finish c0316`.
Erred: zz-execute
Upstream: zz-review

### F2 [medium] `trackerstate.IsPostFinishPath` omits member-issue `harvest.md`, blocking post-approval escape harvests at bind vetting
Where: `z-nile/go/internal/trackerstate/bindvet.go:139-144`
Evidence: `c0316` adds a `done` escape gate (`z-nile/go/internal/cmd/done/done.go:321-329`) that calls `deliveryutil.HarvestProblem(e.RepoRoot, [raft.ID, memberIDs...])` when `lessons_harvest` is enabled, and updates `trackerstate.IsPostFinishPath` (`bindvet.go:113-115`) to allow late-harvest lesson files alongside raft `harvest.md`. When a member issue is re-approved post-finish (for example, after a build guess in `guesses.md`, appending row 2 to `<member>/approval.md` with a new hash), `done` requires `- escape redesign 2 (erred <skill>): ...` in `<member>/harvest.md`. Both `guardutil.IsPostFinishPath` (`z-nile/go/internal/cmd/guardutil/layergit.go:55`) and `trace.isAllowedAfterTrace` (`z-nile/go/internal/cmd/trace/trace.go:120`) permit `.trackers/.../issues/active/<member>/harvest.md` post-finish, but `trackerstate.IsPostFinishPath` (`bindvet.go:139-143`) omits `harvest.md`, so `JudgeBindDelta` (`bindvet.go:623`) rejects any post-finish member-issue harvest commit with `post-finish commit <sha> touches disallowed path .trackers/.../issues/active/<member>/harvest.md`.
Critique: Once `lessons_harvest` is enabled, harvesting a post-build `redesign` escape (or a member per-layer review finding) after finish passes `trace --check`, `guardutil.LayerFinished`, and `done`'s `HarvestProblem`, then fails bind vetting. The author will be tempted to allow arbitrary `*.md` files under member issue folders in `bindvet.go`.
Consequences: Allowing arbitrary `*.md` paths under member issue folders would let a post-finish commit alter unreviewed files outside the allowed ledger set; keeping the allowlist explicit to `issueRel == "harvest.md"` (with `check.sh`, `acceptance/`, wrong-member IDs, and nested paths still rejected) matches `guardutil/layergit.go:55` and `trace/trace.go:120` without weakening sequestration or member isolation.
Recommendation: Add `issueRel == "harvest.md"` to the member-issue allowlist in `z-nile/go/internal/trackerstate/bindvet.go:139-143`, and add positive (`.trackers/z-nile/issues/active/c0316/harvest.md`) and negative (wrong member `.trackers/z-nile/issues/active/c0999/harvest.md`, nested `.trackers/z-nile/issues/active/c0316/sub/harvest.md`) cases to `TestIsPostFinishPathAllowsLateHarvestAndLessons` in `z-nile/go/internal/trackerstate/bindvet_test.go`.
Erred: zz-execute
Upstream: z-design

## Verification summary
- `cd z-nile/go && gofmt -l . && go vet ./... && go run ./cmd/sigguard .`: clean
- `./zn skills --check`, `./zn watch-check`, `./zn reach-check`, `./zn promote-check R0490`: OK
- `ZN_LESSONS_HARVEST=on ./zn lessons --uncovered R0490 c0316`: `harvest: every finding is covered` (exit 0)
- `ZN_LESSONS_HARVEST=on ./zn lessons --check`: zero problems for `c0316`, `R0490`, or `zz-rules/wait-before-shortening-check`
- `ZN_PROOF_CACHE=off ./zn check c0316`: PASS 7/7 criteria (AC1–AC7)
- `./z-nile/check.sh --affected`: GATE PASSED (affected)
- `./zn metrics`: renders `Escapes:` table immediately before `Rework = ...` with `After the merge: 1 (target 0).` and history note
- `./zn approve c0316 --check`: reports `c0316's contract changed since approval: guesses. Run zn approve c0316 again.`
- `./zn explain c0316`: FAIL (`explains contract a0298aa547fe, not dd5168bc81f7`, F1)
- Sequestration (`git diff --find-renames=100% --name-status origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'`): `M .trackers/z-nile/issues/active/c0316/acceptance/c0316_test.go` (covered by build guess `G1`), `A .trackers/z-nile/issues/active/c0316/acceptance/watch.txt` (generated by `./zn finish`).
- Repository safety, bounded commands, Overrides (`none`), Avoid list, and `taste.md`: clean.

Acceptance audit: c0316 pass — acceptance/c0316_test.go: 1-line .gitignore addition (.worktree/, .cache/, **/prompt.md) in newFixture covered by build guess G1; preserves all AC1–AC6 assertions, invariants, and Overrides unchanged.

Verdict: changes
