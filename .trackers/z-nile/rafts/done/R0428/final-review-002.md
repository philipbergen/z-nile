# Review 002: R0428 (final mode)
Inputs: commit `be5a96defa34b48e5c583063ade998628d3d886f` (`R0428/1/c0314`, `git diff cec7718c80..HEAD`), `.trackers/z-nile/rafts/active/R0428/final-review-001.md`, `.trackers/z-nile/rafts/active/R0428/final-refute-001.md`, `.trackers/z-nile/issues/active/c0314/explainer.html`, `.trackers/z-nile/rafts/active/R0428/harvest.md`, `taste.md`, `z-nile/settings.toml`, and `trace.md`.

## Round 1 answers
- `final-review-001 F1` (missing `explainer.html`): **accepted as fixed** by `d798c4a020`. `.trackers/z-nile/issues/active/c0314/explainer.html` explains contract `f3ec3ab0bf99f505af6ecff5401dd470393687a112d9f344a75ea1f8105e33d0` in plain words with distinct Before/After inline SVG diagrams, lists all 9 touched modules from `c0314.md`, documents pros/cons for both key choices, follows `taste.md` (philip-bergen.com palette, zero purple), touches no sequestered files, and passes `./zn explain c0314` (`ok`).

### F1 [high] Commit `be5a96defa34` adds raft-level `harvest.md` after finish/trace, making `c0314` unfinished and `trace.md` stale
Where: `.trackers/z-nile/rafts/active/R0428/harvest.md` (added in commit `be5a96defa34`, `R0428: final-refute-001`); `z-nile/go/internal/cmd/guardutil/layergit.go:465`; `z-nile/go/internal/cmd/trace/trace.go:480`
Evidence:
- Running `./zn trace R0428` fails with exit 1:
  `c0314 is not finished: ./zn finish c0314`
- Running `./zn trace R0428 --check` and `./zn trace R0428 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0428/zz-review-final-R0428-3/trace.md` both fail with exit 1:
  `row Commit, commit: table is stale (commit be5a96defa34 added to R0428/1/c0314 after trace.md)`
- Commit `be5a96defa34` (`R0428: final-refute-001`) added `.trackers/z-nile/rafts/active/R0428/harvest.md` (even though `z-nile/settings.toml` sets `lessons_harvest = "suspended"`). While `explainer.html` in `d798c4a020` is allowed by both `guardutil.IsPostFinishPath` (`layergit.go:54`) and `trace.isAllowedAfterTrace` (`trace.go:120`), raft-level `harvest.md` is allowed only in `trackerstate.IsPostFinishPath` (`bindvet.go:121`) and is **not** allowed in `guardutil.IsPostFinishPath` (`layergit.go:465`) or `trace.isAllowedAfterTrace` (`trace.go:480`).
Critique: Because `be5a96defa34` touches a path rejected by both `LayerFinishSHA` and `StaleReasonFor`, `c0314` is no longer recognized as finished and `trace.md` is stale, which blocks `./zn done R0428` and `./zn trace R0428`. Also, `final-refute-001.md` claimed `verified ./zn trace R0428 --check stays green (ok: R0428)`, which was only true before `be5a96defa34` was committed. A tempted author might try to fix this by adding a follow-up commit that deletes `.trackers/z-nile/rafts/active/R0428/harvest.md`, which will **not** fix the failure.
Consequences: Both `guardutil.LayerFinishSHA` (`layergit.go:580-619`) and `trace.StaleReasonFor` (`trace.go:591-597`) scan every commit on `R0428/1/c0314` after the finish commit (`cec7718c80`) and after `trace.md`. A follow-up commit deleting `harvest.md` leaves `be5a96defa34` in history, so both checks continue to fail. Re-finishing `c0314` with `./zn finish c0314` squashes the layer cleanly into a new finish commit (making `count == 1` with the expected subject), which requires repointing `trace.md`'s `Commit:` to that new finish commit so `./zn trace R0428 --check` passes. Modifying `layergit.go` or `trace.go` to whitelist raft-level `harvest.md` is outside `c0314`'s scope and should be tracked separately if desired.
Recommendation: Re-finish `c0314` with `./zn finish c0314` (removing the unneeded `.trackers/z-nile/rafts/active/R0428/harvest.md` first if desired since `lessons_harvest = "suspended"` in `z-nile/settings.toml`), regenerate/update `.trackers/z-nile/rafts/active/R0428/trace.md` with the new finish commit SHA, and verify both `./zn trace R0428` (exit 0) and `./zn trace R0428 --check` (`ok: R0428`) pass on the final committed `HEAD`. Optionally capture a separate backlog issue via `./zn idea` to add raft-level `harvest.md` to `guardutil.IsPostFinishPath` (`layergit.go:465`) and `trace.isAllowedAfterTrace` (`trace.go:480`) so they match `trackerstate.IsPostFinishPath` (`bindvet.go:121`).
Erred: zz-execute
Upstream: none

## Code mode checks (round 2 — changes since round 1)
- **Correctness**: `explainer.html` (`d798c4a020`) passes `./zn explain c0314` (`ok`), and `./zn check c0314` stays green (`proof-cache: hit item-check c0314 (b7114f495fb6)`). Fails on `be5a96defa34`: see **F1 [high]** above (`./zn trace R0428` and `./zn trace R0428 --check` both fail).
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` still lists only `A .trackers/z-nile/issues/active/c0314/acceptance/watch.txt`.
- **Evidence verification**: Fail (see **F1 [high]**). `final-refute-001.md` states `verified ./zn trace R0428 --check stays green (ok: R0428)`, which does not hold on `HEAD` (`be5a96defa34`).
- **Taste / Design mode item 13 (Explainer page)**: Pass. `.trackers/z-nile/issues/active/c0314/explainer.html` uses the philip-bergen.com palette with zero purple, accurate contract hash, distinct Before/After SVGs, all 9 touched modules, and pros/cons for both choices.
- All other Code mode checks passed in `final-review-001.md` and no source code or test file changed between `cec7718c80` and `HEAD`.

## Judged criteria (final mode)
- None (`c0314` has no Judged criteria).

Verdict: changes
