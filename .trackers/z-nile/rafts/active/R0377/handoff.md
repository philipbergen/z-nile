## 2026-12-19, c0534, step
### Decided and why
- Started layer `R0377/1/c0534` and draft PR #1512 via `./zn start R0377`.
- Wrote `z-nile/go/internal/skillexamples/examples_test.go` with `TestC0534ExperimentRecorded` and `TestC0534ExampleBlocks` and confirmed both fail red for missing `experiment.md`, then committed red (`9880da1b8d`).
- Stopped before running live `./zn eval` runs and wrote `questions.md` because running Arm A + Arm B at `--trials 3` on both `cases` and `--holdout` across `zz-review` (seeded f0529 suite) plus new `z-approve`/`z-design` suites totals ~324 live `gemini-4-neon-medium` + `claude-fable-5-2-high` calls (up to 3M tokens each).

### Done and left
- Done: `R0377` started; `c0534` focused; red test `z-nile/go/internal/skillexamples/examples_test.go` committed (`9880da1b8d`); `zz-review` dry-run confirmed `10 cases x 3 trials on gemini-4-neon-medium (judge claude-fable-5-2-high, same-model=no)`; 42 promoted specs quoting the three skills identified under `z-nile/tests/acceptance/`.
- Left: owner ruling on `questions.md`; author `z-nile/evals/z-approve/` and `z-nile/evals/z-design/` (if Option 2); pick longest unpinned prose paragraph in each skill; run A/B evals; write `.trackers/z-nile/issues/active/c0534/experiment.md`; apply kept edits (if any); verify AC1 and AC2; trace, final review, finish.

### Key files
- `z-nile/go/internal/skillexamples/examples_test.go`
- `.trackers/z-nile/issues/active/c0534/c0534.md`
- `.trackers/z-nile/issues/active/c0534/check.sh`
- `z-nile/evals/zz-review/grader.md`
- `z-nile/skills/zz-review/SKILL.md`, `z-nile/skills/z-approve/SKILL.md`, `z-nile/skills/z-design/SKILL.md`

### Tried and failed
- none

## 2026-12-20, c0534, step
### Decided and why
- Kept existing `zz-review: reverted` result in `experiment.md` (Arm B regressed on `cases` and raised tokens).
- Recorded `z-approve: reverted` and `z-design: reverted` as **not measurable** per `c0534.md` step 1: neither has sufficient graded commit-reference `catch` + `clean` cases in git history (`z-approve` runs on gitignored `.cache/approve/<run>/brief.md`; `z-design` prep commits contain well-formed notes without graded `catch` failures).
- Did not edit the sequestered `.trackers/z-nile/issues/active/c0534/check.sh`.

### Done and left
- Done: `experiment.md` records all three skills as `reverted`; `AC1` (`TestC0534ExperimentRecorded`, `TestC0534ExampleBlocks`) passes; all three `SKILL.md` files are unchanged at pre-experiment bytes.
- Left: owner decision in `questions.md` on how to unblock `AC2` (`c0534/check.sh` grep includes `tests/acceptance/f0627/prompt_handoff_test.go`, plus `c0523`/`c0547` fail on unmodified skills).

### Key files
- `.trackers/z-nile/issues/active/c0534/experiment.md`
- `.trackers/z-nile/issues/active/c0534/c0534.md`
- `.trackers/z-nile/issues/active/c0534/check.sh`

### Tried and failed
- `./zn check c0534` -> `AC1 PASS`, `AC2 FAIL` (`f0627/prompt_handoff_test.go` passed to `lune run tests/run`, plus `c0523/ready-stop-start.spec.luau`, `c0547/stack-checkdesign-lessons-trace.spec.luau`, and `c0547/cmd-dispatch.spec.luau`).

## 2026-12-20, c0534, step
### Decided and why
- Re-ran `./zn check c0534` after commit `f6d3ef68e8` (`--include='*.spec.luau'` filter in `c0534/check.sh`).
- `AC1` passes; `AC2` still fails solely on pre-existing `c0547` specs (`parity-cmds.spec.luau` and `cmd-dispatch.spec.luau`) while all three `SKILL.md` files are unchanged at pre-experiment bytes.
- Wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0377/questions.md` with 3 options and stopped; did not edit `check.sh` or any `SKILL.md`.

### Done and left
- Done: verified `AC1 PASS` and narrowed `AC2` failures to `tests/acceptance/c0547/parity-cmds.spec.luau` (1 fail) and `tests/acceptance/c0547/cmd-dispatch.spec.luau` (1 fail: `R1_GuardRepoRoot_non_readonly_refused_readonly_exempt` returned `code=4`).
- Left: owner decision on `questions.md` Q1, then `./zn finish c0534`, trace, final review, and `./zn done R0377`.

### Key files
- `.trackers/z-nile/issues/active/c0534/check.sh`
- `.trackers/z-nile/issues/active/c0534/experiment.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0377/questions.md`

### Tried and failed
- `./zn check c0534` -> `AC1 PASS`, `AC2 FAIL` (126 passed, 5 failed, 31 spec files: `tests/acceptance/c0547/parity-cmds.spec.luau` and `tests/acceptance/c0547/cmd-dispatch.spec.luau`).
