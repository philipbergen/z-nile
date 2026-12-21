## 2026-12-20, f0661, step

### Decided and why
- Applied E7 fallback (grok entries of other families carry no effort) after both `claude-opus-5-5` and `gemini-4-neon` hit Pro+ monthly quota (resets 12/30/2026) during the Phase 1 probe; matches the seeded lists where only `grok-4.7-high` carries an effort.
- Did NOT touch `z-nile/tests/lib/fence.luau`, `z-nile/lib/fence.sh`, or `z-nile/go/internal/testpool/worker.go` (outside f0661's contract and repository guards) and did NOT kill unrelated host process `agy` PID 2760.
- Escalated to the human via `questions.md` and PR #1451 `BLOCKED:` comment because all `f0661` tests pass (`8/8` AC8, `5/5` AC11, `9/11` `check.sh` exit 0, `14/14` narrowed/docs promoted specs, `GATE PASSED (static)`), and only an unrelated host-wide defunct zombie PID 2815 causes `SWEEPER` (exit 71) and `znlive` `pool-exec` (`sweep-failed`, exit 1) to fail.

### Done and left
- Done (committed on `R0339/1/f0661`):
  - Steps 1–5: `internal/tomlx/toml.go`, `guardutil/{rotation.go,models.go,sessionread.go,toml.go}`, `query/turn.go`, `model/{model.go,modelguard.go}`, `dispatch/step.go`, `idea/cmd.go`, `approve/walk.go`, `work/{work.go,workcan.go,workerlive.go,workwalk.go,work_test.go}`, `setup/{models.go,setup.go}`.
  - Unit tests (all `t.Parallel()`, passing): `tomlx/toml_test.go`, `guardutil/rotation_test.go`, `query/turn_test.go`, `model/rotation_test.go`, `dispatch/rotation_test.go`, `idea/rotation_test.go`, `approve/rotation_test.go`, `work/rotation_test.go`, `setup/rotation_test.go`.
  - Step 6: `.models.toml` seeded rotation lists and comments, `z-nile/skills/zz-rules/SKILL.md` rotation rule (keeping `f0421 slice 3` `[catalog]`/`offers`/`modelconsent.md` text), `z-nile/tests/tooling/live-cli.watch.txt` (+3 new Go files).
  - Step 7: narrowed the 5 promoted specs on `Overrides:` (`c0494/lineup-invariants.spec.luau`, `c0500/lineup.luau`, `c0500/promoted-specs.spec.luau`, `f0459/delegation-docs.spec.luau`, `f0612/model-defaults.spec.luau`).
  - Step 8: closed `c0654` with `--carry`; recorded E7 and `Verification log` in `f0661.md`.
  - Verified: `ZN_TEST_POOL=off ./z-nile/check.sh --static` exit 0 (101.6s); `./zn watch-check`, `./zn reach-check`, `./zn audit` (0 errors); `./zn approve f0661 --check` ok; sequestration check clean; `ZN_TEST_POOL=off ./zn check f0661` passed AC1–AC7, AC9, AC10 and ran AC8 `8/8` + AC11 `5/5` with 0 test failures (exit 71 on zombie PID 2815); 5 promoted specs ran `14/14` (exit 71 on zombie PID 2815).
- Left (once zombie PID 2815 is gone or `SWEEPER`/`testpool` fix lands on `main`):
  - Re-run `./zn check f0661` (expect 11/11 PASS).
  - Run `./zn finish f0661` (writes `results.txt` and squashes layer 1).
  - Generate and commit `./zn trace R0339` skeleton as `trace.md`.
  - Run final review: `./zn dispatch zz-review R0339 --mode final`, commit `trace.md` + `final-review-001.md`, handle any findings, verify `./zn trace R0339 --check`, post `Ready to merge`.

### Key files
- `z-nile/go/internal/tomlx/toml.go`
- `z-nile/go/internal/cmd/guardutil/rotation.go`, `models.go`, `sessionread.go`, `toml.go`
- `z-nile/go/internal/cmd/query/turn.go`
- `z-nile/go/internal/cmd/model/model.go`, `modelguard.go`
- `z-nile/go/internal/cmd/dispatch/step.go`, `idea/cmd.go`, `approve/walk.go`
- `z-nile/go/internal/cmd/work/work.go`, `workcan.go`, `workerlive.go`, `workwalk.go`, `work_test.go`
- `z-nile/go/internal/setup/models.go`, `setup.go`
- `.models.toml`, `z-nile/skills/zz-rules/SKILL.md`, `z-nile/tests/tooling/live-cli.watch.txt`
- `z-nile/tests/acceptance/{c0494/lineup-invariants.spec.luau,c0500/lineup.luau,c0500/promoted-specs.spec.luau,f0459/delegation-docs.spec.luau,f0612/model-defaults.spec.luau}`
- `.trackers/z-nile/issues/c0654/c0654.md`

### Tried and failed
- `./zn check f0661` (default, `ZN_TEST_POOL=on` set by `z-nile/lib/ac.sh`): every Go `TestF0661AC*` test printed `PASS ok`, then exited 1 because `znlive`'s `pool-exec` failed its sandbox sweep on host defunct zombie PID 2815 (`STAT Z+`, parent `agy` PID 2760).
- `ZN_TEST_POOL=off ./zn check f0661`: AC1–AC7, AC9, AC10 all PASS; AC8 (`8 passed, 0 failed`) and AC11 (`5 passed, 0 failed`) exited 71 from `z-nile/tests/lib/fence.luau`'s Perl `SWEEPER` hitting the same defunct zombie PID 2815 (50 passes, `kill 'KILL', 2815` cannot reap a zombie).
- Same exit 71 on `ZN_TEST_POOL=off ZN_LUAU_SPECS=run lune run tests/run` for the 5 promoted specs (`14 passed, 0 failed`).
