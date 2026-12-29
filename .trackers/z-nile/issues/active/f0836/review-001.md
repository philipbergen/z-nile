Commit: c349ffbcab5204138a612970f91e78f8a8fa3e19
Patch: 7ad37c566396f8d383901bfc1b72049e13bac448
# Review 001: f0836 (code mode)
Inputs: c349ffbcab5204138a612970f91e78f8a8fa3e19 (merge-base 534eef458674570c46dd9e13c9bdb5ac8d1b466a, origin/main dd41b50298c9365bba8963953c1a075fcd889aaf); .trackers/z-nile/issues/active/f0836/{f0836.md,check.sh,guesses.md,decisions.md,harvest.md,results.txt,acceptance/dryrun_test.go}, .trackers/z-nile/rafts/active/R0587/R0587.md, git diff origin/main...HEAD, zn capture f0836 (5151d4bf), taste.md, z-nile/README.md

### F1 [high] `case "pushed"` misses deleted remote branches, checks `HEAD` instead of `topLayer` on local raft worktrees, and skips `checkHigherRemoteLayer`
Where: `z-nile/go/internal/cmd/approve/dryrun.go:250-264`, `z-nile/go/internal/cmd/approve/dryrun.go:349-364`
Evidence:
When `Choose` returns `Choice{Kind: "pushed"}`, `dryRun` runs:
1. For a pushed non-`OriginLayer` worktree (`dryrun.go:359-361`), line 360 calls `checkRemoteDrift(c.ctx, c.env, remote, reachable, "refs/heads/"+branch, "refs/remotes/origin/"+branch, "origin/"+branch, false)` with `requireRemote == false`. Because `w.Pushed` is `true` only when local `refs/remotes/origin/<branch>` matched the approved commit (`place.go:1015-1019`), if `origin/<branch>` was deleted remotely while `origin` is reachable (without a local `git fetch --prune`), `checkRemoteDrift` hits `case !hasRemote` with `requireRemote == false` and returns `nil`. `zn approve --dry-run` exits `0` claiming the approval is pushed (`run: none (already approved)`) even though the remote branch no longer exists.
2. For a local active raft worktree (`w.Raft == true`, `w.OriginLayer == false`), `r.load` evaluates the copy and `w.Pushed` against `layer, ref = r.topLayer(main.Raft)` (`place.go:1007-1017`), not `HEAD`. Yet `dryrun.go:256` and `dryrun.go:359` inspect `symbolic-ref --short -q HEAD` in `w.Path`. When `.worktree/<raft>` is detached or checked out on a lower layer branch, `dryrun.go:359` either skips the drift check completely (detached) or checks the wrong branch (lower layer), so remote commits pushed to `origin/<topLayer>` go undetected and `--dry-run` exits `0` (`run: none (already approved)`).
3. For both `w.OriginLayer` and `w.Raft` in `case "pushed"`, `dryrun.go:349-364` never calls `checkHigherRemoteLayer` (and `dryrun.go:254` does not add `refs/heads/<l.Raft>/*` to `patternSet` when `main == nil` for an `OriginLayer`). If another machine pushes a higher layer `origin/<raft>/2/<next>` that modifies the issue or lacks its approval, `zn approve --dry-run` exits `0` claiming the issue is already approved and pushed.
Critique:
This directly violates dry-run's core guarantee (exiting `0` with `run: none (already approved)` when remote state has moved or been deleted) and contradicts `f0836.md` Design (`pushed` must check pushed-branch drift when `reachable`). A naive fix that only flips `requireRemote` to `true` on line 360 will still miss detached/non-top active raft worktrees and higher remote layers on `origin`.
Consequences:
Switching `case "pushed"` to resolve the exact pushed branch (`layerName` from `w.LayerRef` for `w.OriginLayer`, `r.topLayer(raft)` for `w.Raft`, and `HEAD`'s branch otherwise) with `requireRemote: true`, adding `refs/heads/<raft>/*` to `patternSet` for `OriginLayer`/`Raft` pushed candidates, and calling `checkHigherRemoteLayer` for active pushed candidates closes all three drift paths with zero extra `git ls-remote` calls. Note that if `w.Raft` has `r.topLayer(raft) == ""` (no layer), `w.Pushed` could only come from `tree.Branch` (`place.go:1017`), so falling back to `HEAD`'s branch preserves parity.
Recommendation:
In `z-nile/go/internal/cmd/approve/dryrun.go`:
1. In the `choice.Kind == "pushed"` pattern collection (`lines 250-264`), for `w.OriginLayer` add both `"refs/heads/" + layerName` and `"refs/heads/" + l.Raft + "/*"` (via `guardutil.ParseLayer(layerName)`); for `w.Raft` add `"refs/heads/" + raft + "/*"` and `"refs/heads/" + topLayer` (via `r.topLayer(raft)` when non-empty, else `HEAD`'s branch).
2. In `case "pushed"` (`lines 349-364`), match the chosen `w` and:
   - for `w.OriginLayer`: check `checkRemoteDrift(..., "refs/heads/"+layerName, w.LayerRef, "origin/"+layerName, true)` and `checkHigherRemoteLayer(..., l.Raft, layerName)`;
   - for `w.Raft`: resolve `layer, _ := r.topLayer(w.Copy.Raft)` (falling back to `HEAD` branch only if empty), check `checkRemoteDrift(..., "refs/heads/"+layer, "refs/remotes/origin/"+layer, "origin/"+layer, true)`, and check `checkHigherRemoteLayer(..., w.Copy.Raft, layer)`;
   - for a non-raft pushed worktree (`w.Path != ""`): check `checkRemoteDrift(..., "refs/heads/"+branch, "refs/remotes/origin/"+branch, "origin/"+branch, true)` (requiring the remote ref to exist since `w.Pushed` asserted it was pushed).
3. Add unit tests in `z-nile/go/internal/cmd/approve/dryrun_test.go` covering: (a) pushed prep branch deleted on `origin` fails with `remote drift`, (b) pushed active local raft worktree checked out detached fails when `origin/<topLayer>` moves, and (c) pushed active issue (`OriginLayer` or local raft worktree) fails when a higher remote layer `origin/<raft>/2/<next>` appears.
Erred: zz-execute
Upstream: z-design

### F2 [medium] `dryRunWorktreePublish` discards `matched` from `w.approvedRow` and skips `origin/main` publish-guard checks (`done/`/`closed`, `RecordProvenance`, `ApprovedPublishProblem`)
Where: `z-nile/go/internal/cmd/approve/dryrun.go:1066-1085`
Evidence:
When `dryRunWorktreePublish` takes the backlog publish-to-`origin/main` path (`pushBranch == false`), lines 1079–1081 execute:
```go
if _, err := w.approvedRow(newest); err != nil {
    return dryRunPlan{}, err
}
```
It validates only that the local worktree's `provenance.md` parses and discards the returned `*stateutil.ProvenanceRow` (`matched`). By contrast, real `approve.go:publish()` -> `publishWith(newest, matched)` (`approve.go:893-945`) runs:
- `publish.Commit` guard refusing `done/` items (`z-nile/go/internal/publish/guard.go:878-880`);
- `stateutil.RecordProvenance(recWas, recOK, w.id, "approved", matched.Actor, matched.Detail, matched.When)` against `origin/main`'s `provenance.md` (`approve.go:928`);
- `ApprovedPublishProblem(existing, hasExisting, content, id, beside.was, beside.hasWas, beside.now)` in `guard.ValidateProvenance` (`approve.go:937`).
Both `dryRunMain` (`dryrun.go:442, 506-518`) and `dryRunPending` (`dryrun.go:530, 560-582`) already perform all three checks read-only against `origin/main`, whereas `dryRunWorktreePublish` omits them. Consequently, if `origin/main` holds a corrupt/unparseable `provenance.md` (or the issue is `done/` or `closed` on `origin/main`) while a worktree holds a recorded approval with a valid local `provenance.md` matching `origin/main`'s contract, `zn approve --dry-run` exits `0` (`run: zn approve <id> --publish`) while real `zn approve <id> --publish` fails in `publishWith`.
Critique:
Skipping `origin/main` provenance and publish-guard validation on one of the three `origin/main`-publishing dry-run paths leaves a parity hole between `dryRunWorktreePublish` and `dryRunMain`/`dryRunPending`. A partial fix that only checks `RecordProvenance` without rendering `newAppText` from `onMain` + `newest` and running `ApprovedPublishProblem` (or without `refuseDoneOrClosed`) would still miss `publishWith` refusals.
Consequences:
Running the exact same read-only `origin/main` `refuseDoneOrClosed`, `RecordProvenance`, and `ApprovedPublishProblem` checks already used by `dryRunPending` (`dryrun.go:530, 560-582`) inside `dryRunWorktreePublish` (when `pushBranch == false`) keeps all three `origin/main`-publishing paths consistent without adding any git calls beyond reading `origin/main`'s `w.rec` through the existing `r *reader`.
Recommendation:
In `z-nile/go/internal/cmd/approve/dryrun.go:dryRunWorktreePublish` (after confirming `!pushBranch` and `!lastIs(onMain, newest)`):
1. Call `c.refuseDoneOrClosed(id, w.item.Dir, doc)` (or read `f, files, _, err := r.originFiles(id)` and check `c.refuseDoneOrClosed(id, f.dir, files[id+".md"])`).
2. Keep `matched, err := w.approvedRow(newest)` and, when `matched != nil`, build `newAppText` by appending `newest` to parsed `onMain` rows (resetting to `nil` if `onMain` does not parse, matching `approve.go:916`), read `originProvWas, originProvOK, err := r.text(originMain, w.rec)`, run `stateutil.RecordProvenance(...)`, and run `ApprovedPublishProblem(...)` — extracting a small shared helper with `dryRunPending` (`dryrun.go:560-582`) to avoid duplicating the 20-line check.
3. Add a unit test in `z-nile/go/internal/cmd/approve/dryrun_test.go` where a backlog worktree holds a valid local `approval.md` + `provenance.md` matching `origin/main`, while `origin/main`'s `provenance.md` is unparseable, asserting `zn approve --dry-run` exits non-zero naming `provenance.md`.
Erred: zz-execute
Upstream: z-design

## Checks & audit notes
- **Tests & gate**: Ran `ZN_PROOF_CACHE=off ./zn check f0836` (`6/6 criteria passed`, AC1–AC6 all green uncached) and `./z-nile/check.sh --affected` (`GATE PASSED (affected)`). Note: the gate warned that macOS kernel zone `data.kalloc.1024` is at `5859680` elements (above 5,000,000 warn threshold; a host reboot is due).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths shows only `M .trackers/z-nile/issues/active/f0836/acceptance/dryrun_test.go` (covered by `G1` and `G2` in `guesses.md`) and `A .trackers/z-nile/issues/active/f0836/acceptance/watch.txt` (generated by `zn finish`). `check.sh` and `Overrides: none` are unchanged.
- **Guards & repository safety**: `boundcmd.terminalForm` keeps all mutating flags (`--apply`, `--publish`, `--owner-apply`, `--owner-answer`, `--rule-*`, `--digest`) returning `true` before allowing `--dry-run`, `boundcmd.scrubsMarkers` strengthens cross-segment marker scrubbing when `approve` is mentioned without breaking `verdicts.json`, `dryrun.go` performs zero filesystem/ref/browser mutations, and all new Go tests isolate fixtures under `t.TempDir()` with `@example.invalid` identities and prepended `PATH` stubs.
- **Scope, taste, Avoid, & settings**: Matches `zn capture f0836`, `taste.md`, and `z-nile/README.md` (`Avoid` list). `mutants.md` and `lessons harvest` are suspended in `origin/main:z-nile/settings.toml`.

Acceptance audit: f0836 pass — acceptance/dryrun_test.go adapts only f0836ExplainerHTML (section order idea/before/changes/after/choices and choice block matching explainer.Check, G1) and seeds c0011 as a draft stub on origin/main in AC1 subcase 2 (matching place.go:load cross-worktree discovery, G2); no AC invariant or Overrides entry was weakened or changed.

Verdict: changes
