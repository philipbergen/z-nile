# Review 002: R0476 (final mode)
Inputs: f1eb5ce5d3 (delta commits 53d924f456, f1eb5ce5d3 over e75a81c643), .trackers/z-nile/rafts/active/R0476/final-review-001.md, .trackers/z-nile/rafts/active/R0476/final-refute-001.md, .trackers/z-nile/rafts/active/R0476/harvest.md, .trackers/z-nile/rafts/active/R0476/trace-001.md, z-nile/go/internal/cmd/done/done_conflict_test.go, .trackers/z-nile/issues/active/d0768/explainer.html, git diff e75a81c643..HEAD

## Round 1 answers (delta check)
- **final-review-001 F1** (`z-nile/go/internal/cmd/done/done_conflict_test.go`): accepted. Commit `53d924f456` removes the unused `marker`/`raftSh` setup, writes `z-nile/settings.toml` with `[gate] pre_code_approval = "off"` so the fixture reaches `done.go:597-600`, asserts `strings.Contains(errOut, "R0001 is built on R0000, which has not landed")` alongside `!strings.Contains(errOut, "does not merge onto main")`, and asserts `r.Snapshot()` is unchanged. Verified `ZN_PROOF_CACHE=off ./zn check d0768` (4/4 PASS) and `z-nile/check.sh --affected` (`GATE PASSED (affected)`).
- **final-review-001 F2** (`.trackers/z-nile/issues/active/d0768/explainer.html`): accepted. Commit `53d924f456` updated `<meta name="zn-contract" content="562abce2d83d36ca200db923c7c47e5fe45253ddd24c7c698af8f692ada12e93">`. Verified `./zn explain d0768` exits 0 (`ok`).
- **Sequestration & harvest**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths still lists only `A .trackers/z-nile/issues/active/d0768/acceptance/watch.txt`. `harvest.md` entries match `final-review-001.md`'s `Erred:` lines.

### F1 [high] Layer d0768 was not re-finished after round-1 fix commit 53d924f456, leaving trace.md stale and ./zn trace R0476 failing
Where: R0476/1/d0768 (`53d924f456`, `f1eb5ce5d3`), `.trackers/z-nile/rafts/active/R0476/trace.md` / `trace-001.md`
Evidence: Commit `53d924f456` (`d0768: fix final-review-001 F1 and F2`) modified `z-nile/go/internal/cmd/done/done_conflict_test.go` on top of finish commit `85ca73e8dc` and `trace.md` (`1ec6403ba1`), and commit `f1eb5ce5d3` added `final-refute-001.md` and `harvest.md`, without running `./zn finish d0768` or updating `trace.md`. Running `./zn trace R0476` exits 1 with:
```
d0768 is not finished: ./zn finish d0768
```
Running `./zn trace R0476 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0476/zz-review-final-R0476-2/trace.md` exits 1 with:
```
row Commit, commit: table is stale (commit 53d924f4564e added to R0476/1/d0768 after trace.md)
```
Critique: Per `zz-review` Final mode item 2 and `zz-execute` Phase 5 step 3, any commit modifying a source file (or `harvest.md`) after the top layer's finish commit requires re-finishing the layer and refreshing `trace.md`, and any `./zn trace <R-id> --check` failure is a high finding. Leaving `53d924f456` un-squashed after `85ca73e8dc` breaks `./zn trace R0476` (`guardutil.LayerFinishSHA` rejects non-post-finish paths after the finish commit) and will block `./zn done R0476` from landing. The author will be tempted to edit `Commit:` in `trace.md` by hand or re-run `./zn trace R0476` without re-finishing, which still fails because `53d924f456` touches `done_conflict_test.go` (and `f1eb5ce5d3` touches `harvest.md`) after `85ca73e8dc`.
Consequences: Running `./zn finish d0768` squashes the layer — including `53d924f456`, `final-review-001.md`, `final-refute-001.md`, `harvest.md`, and the existing trace files — into a new single finish commit on `R0476/1/d0768`. Because `R0476` is a single-layer raft, no upper layers need restacking. Repointing `trace.md` (`Commit:` header) to the new finish SHA in a commit touching only `trace.md` and pushing with `--force-with-lease` makes `./zn trace R0476` and `./zn trace R0476 --check` pass cleanly.
Recommendation: Run `./zn finish d0768` to fold `53d924f456` and `harvest.md` into the single finish commit, update `trace.md`'s `Commit:` header to the new finish SHA in a commit touching only `trace.md`, verify `./zn trace R0476 --check` exits 0, and push `R0476/1/d0768` with `--force-with-lease`.
Lesson: zz-execute/final-lessons-ride-a-refinish
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
- none (d0768 has no Judged criteria)

Verdict: changes
