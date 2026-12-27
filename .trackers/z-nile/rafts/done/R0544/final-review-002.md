# Review 002: R0544 (final mode)
Inputs: commit 3d260d349a (trace-001 update) atop bcb03b61b0 (c0135: New issue refuses a used slug), origin/main dbef1e59d8; round-2 delta `git diff 5361e3b298..HEAD`; `git diff origin/main...HEAD -- '.trackers/**/check.sh' '.trackers/**/acceptance/**'`; R0544/final-review-001.md, R0544/final-refute-001.md, R0544/harvest.md, R0544/handoff.md, R0544/trace-001.md; c0135/c0135.md, c0135/guesses.md, c0135/decisions.md, c0135/explainer.html; touched Go files (`trackerindex/{types,query,c0135_slugs_test}.go`, `livecmd/busindex.go`, `work/{work,hot,workread,workpick,hot_parity_test,plan_test,c0135_slugs_test}.go`) and Luau specs (`d0694/watch-map-miss-dedupe.spec.luau`, `tests/tooling/watch-map.spec.luau`).

Ran:
- `./zn trace R0544 --check --file .../trace.md` -> exit 0 (`ok: R0544`)
- `z-nile/check.sh --affected` -> exit 0 (`GATE PASSED (affected)`, 104.4s; full Go suite + `d0694/watch-map-miss-dedupe.spec.luau` 4/4)
- `ZN_PROOF_CACHE=off ./zn check c0135` -> exit 0 (`8/8 criteria passed`, AC1–AC8 all PASS)
- `bash .trackers/z-nile/rafts/active/R0544/check.sh` -> exit 0 (`3/3 criteria passed`)
- `./zn promote-check R0544` -> exit 0 (`promote-check OK`)
- `./zn explain c0135` -> exit 0 (`contract dd5b0bd3eeb316735274053e95f0e88de3689ceac2f2aeac9364098930ef5988`, `ok`)
- `cd z-nile/go && gofmt -l internal/trackerindex internal/livecmd internal/cmd/work && go vet ./internal/trackerindex ./internal/livecmd ./internal/cmd/work && go run ./cmd/sigguard . && go test -count=1 ./internal/trackerindex ./internal/livecmd ./internal/cmd/work` -> exit 0 (0 formatting/vet/sigguard issues; all 3 packages PASS)
- `stylua --check` and `selene --quiet` on `d0694/watch-map-miss-dedupe.spec.luau` and `tests/tooling/watch-map.spec.luau` -> exit 0 (`0 errors, 0 warnings`)
- `cd z-nile && ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off lune run tests/run -- tests/acceptance/d0694/watch-map-miss-dedupe.spec.luau tests/tooling/watch-map.spec.luau` -> exit 0 (`20 passed, 0 failed, 2 spec files`: 4/4 + 16/16)
- `./zn lessons --check` -> exit 0 (`SKIP harvest (--check): lessons harvest is suspended`)

Acceptance audit: c0135 pass — acceptance/slugs_cli_test.go: unchanged since round 1 (minimal fixture adaptations only: G12 adds the 3-line `z-nile/templates/prompt.md` stub to `newFixture`, G13 moves `git pull -q --rebase origin main` ahead of modifying tracked `z-nile/lib/old.luau` in `TestC0135AC4`, both recorded as `--step build` guesses in `guesses.md`, zero assertions weakened); `acceptance/watch.txt` was updated by `./zn finish c0135`; `check.sh` and `watchvet_slugs_test.go` are unchanged. Note: `c0135.md` added `z-nile/tests/acceptance/d0694/watch-map-miss-dedupe.spec.luau` to `Overrides:` (G14/D7, refreshed `explainer.html`), so owner approval via `./zn approve c0135` is required before landing.

Round 2 delta review (verifying `final-review-001.md` answers in `final-refute-001.md`):
- **F1 (accepted / closed)**: `trackerindex/types.go` and `trackerindex/query.go` add `WorkRaftSummary.Slug` and global `coupled-*` `WorkSummary.TakenRaftSlugs` across `backlog`, `active`, `done`, and `retired` rafts (ignoring issue slugs and project filters; `shouldReadItemFile` always reads `<id>.md` for `done`/`retired`). `livecmd/busindex.go` forwards `taken_raft_slugs`. `work/work.go` adds `Input.TakenRaftSlugs`, populated on the hot path (`work/hot.go`, also reading `rf.Slug` via `cmp.Or` for `new`/`preparing` rafts) and cold path (`work/workread.go:takenCoupledRaftSlugs`, one fail-closed `git grep -l -E '^slug:[[:space:]]*coupled-'` on `origin/main` + batch `r.fetch` + `stateutil.ItemDocPath`), and `work/workpick.go:evalClusterCandidate` unions `in.TakenRaftSlugs` with `r.Slug`. Unit tests in `trackerindex/c0135_slugs_test.go` and `work/c0135_slugs_test.go` cover `new`, `preparing`, `done`, and `retired` rafts plus issue-slug exclusion on both `Collect` and `CollectHot`, and `TestCollectHotParityWithCollect` passes. No defects or guard weakenings introduced in touched lines.
- **F2 (accepted / closed)**: `z-nile/tests/acceptance/d0694/watch-map-miss-dedupe.spec.luau:168-170` now asserts `(watch-map-miss-2)` and `#openChoresNamed(f, "watch-map-miss-2") == 1` while keeping all other cases expecting bare `watch-map-miss`, and is recorded on `c0135.md`'s `Overrides:` line with build guess `G14`, decision `D7`, and refreshed `explainer.html`. `z-nile/tests/tooling/watch-map.spec.luau` updates `suiteRedOnMain` with an optional `expectedSlug` (defaulting to `"suite-red"`) and updates `watchmap-red-chore` to assert `"(suite-red-2)"`, `"pushed defect suite-red"`, and `#suiteRedOnMain(f, "suite-red-2") == 1` while preserving bare `"suite-red"` on `watchmap-red-quote` and all other cases. Both specs pass uncached under `ZN_LUAU_SPECS=run` (4/4 and 16/16) and pass `stylua --check` and `selene --quiet`.
- **Harvest & trace**: `R0544/harvest.md` records both round-1 findings with matching attributions (`lessons_harvest` is suspended on `origin/main:z-nile/settings.toml`). `trace.md` is verified against `bcb03b61b0` with `zn trace R0544 --check` (`ok: R0544`), updating the `c0135:AC9`/`c0135:AC10` line numbers for the edited `c0135.md`.

No remaining high or medium findings.

## Judged criteria (final mode)
None.

Verdict: approve
