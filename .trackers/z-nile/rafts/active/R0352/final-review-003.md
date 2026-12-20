# Review 003: R0352 (final mode)
Inputs: 73026ade29 (top finish ad2ad5b0a5), `git diff eb2d4880e4..HEAD` (14 files), `.trackers/z-nile/rafts/active/R0352/{final-review-002.md,final-refute-002.md,R0352.md}`, `.trackers/z-nile/issues/active/c0248/c0248.md`.

No findings.

## Round 2 answers checked (`final-review-002.md` / `final-refute-002.md`)
- **F1 (landing 2+ dispatched final review `PromptInput.MinRound` / `LaterRule`)**: Verified fixed in `z-nile/go/internal/dispatch/prompt.go:23,122-131`, `z-nile/go/internal/cmd/dispatch/step.go:247,520,545`, and `z-nile/go/internal/dispatch/dispatch_test.go:385-394`. `roundStep()` populates `r.minRound` before `prompt()` runs; `prompt.go` normalizes `minR := max(1, in.MinRound)`, gates `LaterRule` on `in.Round > minR`, prints the landing-relative round `in.Round - (minR - 1)`, and keeps prior review/refute filenames at `in.Round - 1`. Unmarked rafts (`MinRound == 0`) remain unchanged. Closed.
- **F2 (`workread.go` rebased `fact.FinalMax` and `EasyReviewTexts(landingSides)`)**: Verified fixed in `z-nile/go/internal/cmd/work/workread.go:745-746,783` and `z-nile/go/internal/cmd/work/work_test.go:284-310`. `fact.FinalMax = fact.CodeMax + (minRound - 1)` is passed into `reviewState` and used by `lastRound` / `ofAtMost` in `work/work.go:575,583`; `landingSides` is passed to `deliveryutil.EasyReviewTexts(landingSides)`, preventing landing 1 reviews from leaking into `LightGitInput.Finals`. Closed.
- **F3 (`dispatch/step.go:filing()` fail-closed `IssueRiskOnMain` promotion in `--mode code`)**: Verified fixed in `z-nile/go/internal/cmd/dispatch/step.go:1035-1040`, matching `place()` (`step.go:410-415`) and `guardutil.CompleteReason`. Lowering `risk:` on a layer branch can no longer bypass `in.Unanswered` while `## Open to the human` rulings are still read from `docText`. Closed.

## Independent verification
- `cd z-nile/go && go test -count=1 ./internal/dispatch/... ./internal/cmd/dispatch/... ./internal/cmd/work/... ./internal/completion/...` -> all PASS (`internal/dispatch` 0.008s, `internal/cmd/dispatch` 17.325s, `internal/cmd/work` 4.108s, `internal/completion` 0.010s).
- `./zn trace R0352 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0352/zz-review-final-R0352-4/trace.md` -> `ok: R0352`.
- `ZN_PROOF_CACHE=off ZN_TEST_POOL=off ./zn check c0248` -> **17/17 criteria passed**.
- `ZN_TEST_POOL=off z-nile/check.sh --affected` -> **`GATE PASSED (affected)`** (format, lint, skills, doctor parity, gofmt, go vet, all affected Go packages, 47 passed / 0 failed across 12 spec files).
- Sequestration diff since round 2 added only `z-nile/go/internal/cmd/work/work_test.go` to finish-generated `watch.txt`; prior sequestered acceptance spec edits remain covered by owner rulings recorded in `R0352.md` `## Open to the human` (re-approval via `./zn approve c0248` remains owed before `./zn done R0352`).

## Judged criteria (final mode)
- None (`c0248.md` lists `### Judged: None.`).

Verdict: approve
