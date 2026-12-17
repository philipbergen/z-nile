# Review 002: R0295 (final mode)
Inputs: `origin/main` `71172cc54` (also the merge-base; c0608 is already on it, `ee0b8b80e` R0299 bind), branch `R0295/1/d0535` HEAD `8ff1bbc90`, finish commit `3fcd91a6e` (the `Commit:` this review writes into `trace.md`); `final-review-001.md`, `final-refute-001.md`; `git diff origin/main...HEAD`; `d0535.md`, `check.sh`, `acceptance/*.spec.luau`, `mutants.md`; `R0295.md`. Reviewer: grok, a first-party fallback. `./zn model final-review --for R0295 --cli grok` exits 1 (`grok cannot deliver final-review/normal (heavy)`). Round 2 of 2 (the raft's highest level is `risk: normal`), the settling round: it checks the answers to round 1 and the lines they changed.

## What was run
From the worktree, through `./zn run --time`. `ZN_LUAU_SPECS=run` from `z-nile/` unless noted.

| Check | Result |
|---|---|
| `d0331/docs`, `c0488/done-cas-skip`, `c0488/treehash`, `c0191/docs`, `c0545/concurrency`, `d0535` docs, bounded-own-status, own-status-callers, runner-failed-recap, done-own-diff, `tooling/run-failed-recap`, `tooling/treehash` | all green: d0331 3, done-cas-skip 8, c0488 treehash 4, c0191 docs 11, c0545 2, d0535 docs 2, bounded-own-status 3, own-status-callers 3, runner-failed-recap 2, done-own-diff 3, run-failed-recap 3, tooling treehash 5 |
| `go test -count=1 -run 'TestDoneGatesOnlyTheRaftsOwnChanges\|TestClassifyExitOwnStatus\|TestParseArgsOwnStatusTwiceRefused' ./internal/cmd/done/ ./internal/cmd/run/` | both packages `ok` |
| `c0049/parallel-runner` alone, `ZN_SPEC_CACHE=off` | 14 passed, 2 failed (lanes; runs-once). The same two fail on a clone of `origin/main` `71172cc54`, which also fails `--jobs N is a cap` (13 passed, 3 failed). Not this diff |
| Sequestration name-status | only `A .trackers/z-nile/issues/active/d0535/acceptance/watch.txt` |
| `./zn trace R0295 --check` before this refill | stale: the table named `9da7d596c`, the top layer's finish commit is `3fcd91a6e` |

## The answers to final-review-001
- **F1 (the zz-execute sentence split d0331's pin)**: accepted. Phase 5 step 2's paragraph now ends with the new sentence, after "done refuses before running check.sh." (`z-nile/skills/zz-execute/SKILL.md:90`). d0331's AC10 substring and c0488's AC7 sentence stay contiguous. `d0331/docs` 3 passed, `c0488/done-cas-skip` 8 passed, d0535 `docs` 2 passed.
- **F2 (c0545 pins the bounded line)**: accepted. `c0545/concurrency.spec.luau:151-180` accepts the bounded line with `--own-status` before or after `--time 3600`, and `z-nile/check.sh:66` is the after form. The spec is 2 passed, 0 failed on this tip. Ruling F2=A is already under `## Open to the human` in `R0295.md`. c0608 is an ancestor of this base. `4496dd48a` (landed while this review was open) puts c0606 and c0608 on d0535's `depends_on` and names `c0488/treehash` and `c0545/concurrency` on `Overrides:`, and rewrites the refute's F2 line to `fixed`. That commit changes no source.
- **F3 (serial exempt recap, and one site of three)**: accepted. The serial exempt-worker branch records a failed file when the worker outcome fails (`z-nile/tests/run.luau:1442`), load and case failures record too (`:1494`, `:1526`), and `--report-seconds` workers skip `printFailed` (`:1557`) so the parent names each file once. `tooling/run-failed-recap` is 3 passed (serial exempt order, concurrent once, and the twice-flag). The orchestrator still collects from `merged` in file order and prints at `:938`; a nested jailed run does not reach it, and the collection matches the serial rule. The stray blank line is gone.
- **F4 (Go `done` untested)**: accepted. `TestDoneGatesOnlyTheRaftsOwnChanges` (`z-nile/go/internal/cmd/done/landing_test.go:202`) lands a fixture after main gained `pickman/src` and requires the stub gate's log to be exactly `--affected`. The package test passed. `done.go:675` passes no `--base`.
- **F5 (twice-flag untested)**: accepted. `tooling/run-failed-recap` refuses a doubled `--own-status` (exit 2, the text), and `TestParseArgsOwnStatusTwiceRefused` does the same in Go. Both ran green above.

No answer is a refutation, and no high or medium finding is left open. Nothing from this review goes under `## Open to the human`.

## Lines the fixes touched
The done gate in both engines is plain `--affected` (`done.luau:520`, `done.go:675`). `bounded.pl:185` and `run.go:207` keep status 1 only when `--own-status` was not given, and still name 128+SIGXCPU. The three summary sites call `printFailed`. No guard file in the repository-safety list is in the diff. No sequestered `check.sh` or acceptance spec is edited. The Go test and the recap spec write under temp dirs and `.cache`.

## Judged criteria (final mode)
- none: d0535 has no Judged or Observed criterion.

Verdict: approve
