# Review 003: R0349 (final mode)
Inputs: 7372fdf6ce (round-3 revision 469cedc5c6, trace/refute update 7372fdf6ce); round-2 commit ee70da4066; origin/main bb37a8c20; `git diff ee70da4066..HEAD`; `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0349/{final-review-002.md,final-refute-002.md,harvest.md,trace.md,experiments/e7-*-stream.jsonl}`; `.trackers/z-nile/issues/active/f0529/f0529.md`; PR #1473 comments

### F1 [high] Sequestered `check.sh` and four acceptance test files remain modified on `origin/main...HEAD` without a verifiable owner ruling (re-raised from `final-review-002 F1` / `final-review-001 F2`)
Where: `.trackers/z-nile/issues/active/f0529/check.sh:19-75`, `.trackers/z-nile/issues/active/f0529/acceptance/ac1_seed_suite_test.go:120-134`, `.trackers/z-nile/issues/active/f0529/acceptance/ac4_grading_test.go:255`, `.trackers/z-nile/issues/active/f0529/acceptance/ac6_wiring_test.go:109-142`, `.trackers/z-nile/issues/active/f0529/acceptance/helpers_test.go:115-129`
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` still lists five `M` entries (`ac1_seed_suite_test.go`, `ac4_grading_test.go`, `ac6_wiring_test.go`, `helpers_test.go`, `check.sh`) alongside `A .../acceptance/watch.txt`. PR #1473 contains only `pbergen-agent` comments, and neither `R0349.md` nor `f0529.md` carries an owner ruling confirming authorization for those sequestered edits. `final-refute-002.md` refutes `F1` because the execution session cannot self-authorize a ruling and asks to move it to `## Open to the human` at this settling round.
Critique: Under `zz-review` Code mode item 2, any non-`R100` modification to sequestered `check.sh` or `acceptance/**` files on `origin/main...HEAD` is **high** and cannot be waived by a reviewer without a verifiable owner record. All code findings from rounds 1 and 2 are now closed; only this sequestration violation remains open at round 3 of 3 (the settling round for `risk: risky`).
Consequences: Re-raising `F1` as the sole remaining open finding at the settling round routes it to `## Open to the human` (qualified as `- final-review-003 F1: ...`) so the branch cannot land until the owner rules on it, without spending any further automated review rounds.
Recommendation: escalate to the user: confirm whether the owner authorized the edits from `ecddeb9b41` and `272ff58c8c` to `f0529`'s sequestered `check.sh` and `acceptance/` files. Options: (1) Owner confirms authorization via a `Ruled (user, YYYY-MM-DD):` ruling under `## Open to the human` (and PR #1473 comment) so the branch's sequestered edits are accepted as reviewed; (2) Revert the sequestered edits on `R0349/1/f0529`, land the four prep spec fixes on `main` in a separate chore/re-prep commit, and restack `R0349` onto it so `origin/main...HEAD` shows no sequestered modifications.
Erred: zz-execute
Upstream: z-design

## Round 2 answers checked
- **F1 (Sequestered files modified on branch)**: Refuted pending owner ruling — re-raised as **F1 [high]** above (round 3 of 3, settling round; routes to `## Open to the human`).
- **F2 (`modelstep.FinalAnswer` empty on real `grok` stream)**: Fixed in `469cedc5c6`. Verified `FinalAnswer` (`z-nile/go/internal/modelstep/final.go:20-69`) accumulates `{"type":"text","data":...}` chunks in `grokText`, resets `grokText` on `tool_call`/`tool_call_update` and non-empty `assistantTurn`, preserves `grokText` across `usage`/`end` metadata lines, writes non-empty runs to `lastTurn`, and keeps `terminalResult` (`end.content`/`end.response`) taking precedence when present. Verified against `e7-grok-stream.jsonl` (`"hello-eval-probe"`), verified all 3 new `grok` subtests (`grok streamed e7 shape`, `grok multiple text chunks`, `grok multi-turn drops preamble`) in `TestRule12_FinalAnswer` (`z-nile/go/internal/modelstep/final_test.go:44-67`) pass (`0.006s`), and verified E7 in `f0529.md:541` was updated.
- **F3 (`extractArchive` early `tar` exit deadlock)**: Fixed in `469cedc5c6`. Verified `extractArchive` (`z-nile/go/internal/eval/runner.go:1111-1149`) replaces `gitCmd.StdoutPipe()` with `os.Pipe()`, closes `pw` immediately after `gitCmd.Start()` (closing both `pw` and `pr` on start error), closes `pr` immediately after `tarCmd.Start()` (closing `pr` and reaping `gitCmd` on start error), waits on `tarCmd` then `gitCmd`, and reports `tErr` ahead of downstream `gErr` (or both when both fail). Verified `TestExtractArchiveEarlyTarExit` (`z-nile/go/internal/eval/runner_test.go:489-514`) runs with a >192 KiB archive, regular-file `dest`, and 5 s timeout, failing promptly with `tar extract` in `0.04s`.

## Code mode checks
- **Correctness**: Re-ran `gofmt -l .` (empty), `go vet ./...` (clean), `go run ./cmd/sigguard .` (clean), `go test -count=1 ./internal/eval ./internal/cmd/eval ./internal/modelstep ./internal/cmd/guardutil ./internal/cmd/idutil ./cmd/zn` (all 6 packages passed), `go test -v -count=1 -run '^TestRule12_FinalAnswer$' ./internal/modelstep` (`15/15` subtests passed in `0.006s`), `go test -v -count=1 -run '^TestExtractArchiveEarlyTarExit$' ./internal/eval` (`0.04s`), `./zn check f0529` (`proof-cache: hit item-check f0529 (2673de71bbb0)`), `(cd z-nile && lune run tests/run tests/acceptance/c0077/cache-paths.spec.luau)` (`4 passed, 0 failed`), and `./zn trace R0349 --check` (`ok: R0349`). No code defects remain.
- **Sequestration**: Still failed — re-raised as **F1 [high]** above.
- **Weak tests**: Both round-3 test additions (`TestRule12_FinalAnswer` real-`grok` cases and `TestExtractArchiveEarlyTarExit` >192 KiB timeout test) are deterministic, cover negative/edge cases, and directly pin the fixes.
- **Design adherence**: E7 `FinalAnswer` verification for `grok` now complete and recorded in `f0529.md:541`; round-3 fixes match `f0529.md`.
- **Architecture rules**: `gofmt`, `go vet`, and `sigguard` clean; round-3 changes follow `zz-arch`.
- **Performance**: `extractArchive` early-`tar`-exit pipe deadlock eliminated via `os.Pipe()` with immediate parent fd closes.
- **Judged criteria**: Ruled below (`JC1: pass`).
- **Repository safety**: `TestExtractArchiveEarlyTarExit` uses only `t.TempDir()` and `fxGit` (`@example.invalid`); `c0077/cache-paths.spec.luau` 4/4 green; no guard weakened.
- **Everything in the first round**: Round 3 scoped strictly to round 2's answers, refutations, and the lines touched in `469cedc5c6`/`7372fdf6ce`.
- **Lessons**: Checked `.trackers/z-nile/rafts/active/R0349/harvest.md` (all three `final-review-002` findings harvested with matching `Erred:`/`Upstream:` lines; `./zn lessons --check` exits 0 with harvest suspended).
- **A ruling line in the diff**: None added; sequestered edits still lack a verifiable owner ruling (**F1**).
- **Bounded commands**: No new shell or unbounded subprocess introduced in round 3 (`extractArchive` uses `exec.CommandContext` and reaps children on every path).
- **Regressions and the Overrides check**: `Overrides: none` unchanged; no promoted acceptance spec modified.
- **Mutants**: Suspended by `origin/main:z-nile/settings.toml`.
- **Comprehension goldfish**: Verified round-3 edits preserved all round-1 and round-2 fixes, `FinalAnswer` behavior on non-`grok` streams, and `extractArchive` error reporting.
- **Evidence verification**: `final-refute-002.md`, `trace.md`, and E7 in `f0529.md` verified against `git diff ee70da4066..HEAD`, PR #1473 comments, `./zn trace R0349 --check` (`ok: R0349`), and live test runs.
- **Code simplification**: Round-3 changes are minimal and direct with no dead code or unnecessary indirection.

## Judged criteria (final mode)
- JC1: pass. Unchanged from round 1 (`z-nile/evals/zz-review/**` was untouched in rounds 2 and 3).

Verdict: changes
