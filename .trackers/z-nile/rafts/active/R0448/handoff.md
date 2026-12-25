## 2026-12-23, c0734, step

### Decided and why
- Confirmed `c0733` (`93bad71a07`) is landed on `origin/main`, started `R0448/1/c0734` (PR #1590), and completed the full AST-scoped Go output sweep (109 non-test, non-testdata `.go` files, 528 `./zn` -> `zn` replacements, 8 allowed exclusions preserved, 0 suspicious).
- Updated `verdicts.json` (378 rows: hard-coded refusal strings and unset-`ctx.zn` rows only; input fields and explicit `ctx.zn` kept), `decisions.jsonl` (296 rows: output fields only), 36 Go unit test files, 34+34 `porttest`/`c0594` golden files + both `port_golden_test.go` (`golden-dispatch__tripwire-main.txt` kept byte-identical; input `< ` and `$ ` lines untouched), 8 overridden Go acceptance tests (15 hunks), and 33 overridden Luau acceptance specs (63 hunks).
- Stopped before running runtime test suites, `mutants.md`, or `./zn finish c0734` because `pickman_signal_jail` refuses to start in this outer sandbox (`/usr/bin/sandbox-exec` unavailable, `ps`/`sysctl` outer confinement check false, and `znlive` daemon not running).

### Done and left
- Done and committed on `R0448/1/c0734`:
  - Full AST sweep + testdata + unit tests + goldens + 8 Go and 33 Luau overridden acceptance specs (`+1477/-1479`).
  - `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .`, `go test -run '^$' ./...` (all packages compile), `stylua --check` (all 33 Luau specs), `selene` (0 errors, 0 warnings), `z-work.md` sync check, and `golden-dispatch__tripwire-main.txt` byte-identity check all pass.
- Left (requires `pickman_signal_jail` / `znlive` running outside this outer sandbox):
  - `./zn check c0734` (4/4 ACs).
  - Run `go test` on affected packages + `internal/porttest` + overridden Go acceptance dirs + `c0693`.
  - Run `ZN_LUAU_SPECS=run lune run tests/run` on all 33 overridden Luau specs.
  - Build and verify `mutants.md` under `pickman_signal_jail --require`.
  - Append Verification log, `./zn finish c0734`, Phase 3 checks, `trace.md`, final review, harvest checks, and `./zn done R0448`.

### Key files
- `z-nile/go/cmd/zn/main.go`, `z-nile/go/cmd/zn/live_launcher.go`
- `z-nile/go/internal/boundcmd/boundcmd.go`, `z-nile/go/internal/boundcmd/testdata/verdicts.json`
- `z-nile/go/internal/cmd/work/testdata/decisions.jsonl`
- `z-nile/go/internal/porttest/port_golden_test.go`, `z-nile/go/internal/porttest/testdata/port/`
- `z-nile/tests/acceptance/c0594/` (34 goldens + `port_golden_test.go`)
- 8 Go acceptance tests under `z-nile/tests/acceptance/{d0591,f0512,f0618,f0619,f0663,f0709}/`
- 33 Luau acceptance specs listed in `c0734.md` `Overrides:`

### Tried and failed
- `./zn check c0734` failed on all 4 ACs with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- `./zn live status` and `./zn live pool-status` reported `live daemon not running (no /Users/philipbergen/code/pickman/.cache/live)`.

## 2026-12-23, c0734, step

### Decided and why
- Confirmed `pickman_signal_jail` **does** work in this environment when invoked under `bash` (earlier failure was `zsh` where `BASH_SOURCE[0]` is empty).
- Ran `./zn check c0734`, affected Go unit tests, `internal/porttest`, `c0693/overrides_test.go`, and all 33 overridden Luau acceptance specs under `ZN_LUAU_SPECS=run` to collect the full failure list before escalating.
- Stopped with `questions.md` because the sequestered acceptance test `acceptance/go_output_sweep_test.go` has 3 defects that cannot be edited during execution without owner approval.

### Done and left
- Done (all verified runs completed, no code edits made this step):
  - `./zn check c0734`: 3/4 PASS (AC1, AC3, AC4 PASS; AC2 FAIL on `go_output_sweep_test.go:170`: `background: expected refusal, got allow ("")` because `"echo"` is in `boundcmd.go:623` `trivial`).
  - Affected Go unit tests: 85+ packages PASS; 4 FAIL:
    - `internal/cmd/dispatch` (`TestStepScript`): `run_test.go:137` swept to `zn ready R0013` while `dispatch/steps.go` kept `./zn`.
    - `internal/cmd/doctor` (`TestZnCheck/missing_zn`): `doctor.go` swept `run ./zn install` to `run zn install` (unrunnable when `zn` is missing; missing from AC3 allowlist).
    - `internal/cmd/watchcmd` (`TestKick`): `reap.go:22` `NetScript` swept `./zn run ... ./zn watch-net` to bare `zn` (`zn: command not found`; missing from AC3 allowlist).
    - `internal/cmd/work` (`TestExecuteFanoutTaskLanding`, `TestRecordedDecisions`, `TestReview001Fixes`): `fanout_test.go` expectations and `decisions.jsonl` input vs output fields.
  - `internal/porttest`: 6 golden failures (`watch-kick/off-and-on` from `reap.go:22` `NetScript`; `dispatch/{chain-ready,flushes-a-run-row,rafting-gate,design-step,chain-design}` from `dispatch/steps.go` keeping `./zn` while goldens were swept).
  - `c0693/overrides_test.go`: pre-existing twin mismatch on `port_cases_run_test.go` (from `f0530`/`c0248`, untouched by `c0734`).
  - 33 overridden Luau specs (`ZN_LUAU_SPECS=run`): 28/33 PASS (126 passed, 13 failed); 5 failing specs to inspect after unblock: `c0522/parity-cmds.spec.luau:295`, `c0053/commands-start.spec.luau:22` (Steelman), `c0069/prompt.spec.luau:181` (`signal: killed`), `c0552/record-spend.spec.luau:157`, `c0488/done-cas-skip.spec.luau:389`.
- Left:
  - Resolve `questions.md` (3 fixes to `acceptance/go_output_sweep_test.go` + `c0734.md`).
  - Revert `doctor.go` (`znCheck` `./zn install`) and `reap.go:22` (`NetScript`), fix `dispatch/run_test.go`, `work/fanout_test.go`, `work/testdata/decisions.jsonl`, and 6 `porttest` goldens, and check/fix the 5 failing Luau specs.
  - Build `mutants.md`, append Verification log, `./zn finish c0734`, Phase 3, `trace.md`, final review, harvest, and `./zn done R0448`.

### Key files
- `.trackers/z-nile/issues/active/c0734/acceptance/go_output_sweep_test.go` (AC2 line 158 `"echo x"`, AC3 `isAllowedSlashZnLiteral`)
- `z-nile/go/internal/boundcmd/boundcmd.go:623` (`trivial` includes `"echo"`)
- `z-nile/go/internal/cmd/doctor/doctor.go:83,90,93` (`prereq:zn` `./zn install` hints)
- `z-nile/go/internal/cmd/reap/reap.go:22` (`NetScript` internal checkout exec)
- `z-nile/go/internal/cmd/dispatch/run_test.go:137`, `z-nile/go/internal/cmd/work/{fanout_test.go,testdata/decisions.jsonl}`

### Tried and failed
- `./zn check c0734` AC2 failed with `background: expected refusal, got allow ("")` on `"echo x"`.
- Bare `zsh` `source ../lib/fence.sh && pickman_signal_jail` failed because `BASH_SOURCE[0]` is empty in `zsh`; wrapping with `bash -c` works.

## 2026-12-23, c0734, step

### Decided and why
- Re-verified `./zn check c0734` (exit 1: AC1, AC3, AC4 PASS; AC2 FAIL on `go_output_sweep_test.go:170: background: expected refusal, got allow ("")` because `"echo"` is in `boundcmd.go:623` `trivial`).
- Confirmed `/Users/philipbergen/code/pickman/.cache/dispatch/R0448/questions.md` was missing on disk and wrote it with the 3 concrete options (Option A recommended: fix AC2's command and allowlist `doctor.go` `znCheck` and `reap.go` `NetScript`; Option B: break production code; Option C: return to `z-design`).

### Done and left
- Done: wrote `/Users/philipbergen/code/pickman/.cache/dispatch/R0448/questions.md`; no production or sequestered files edited.
- Left: owner ruling on `questions.md`, then revert `doctor.go`/`reap.go`, fix remaining unit/golden/Luau failures, build `mutants.md`, finish `c0734`, final review, and `./zn done R0448`.

### Key files
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0448/questions.md`
- `.trackers/z-nile/issues/active/c0734/acceptance/go_output_sweep_test.go`
- `z-nile/go/internal/boundcmd/boundcmd.go:623`
- `z-nile/go/internal/cmd/doctor/doctor.go:83,90,93`
- `z-nile/go/internal/cmd/reap/reap.go:22`

### Tried and failed
- `./zn check c0734` exited 1 (`3/4 criteria passed`); AC2 failed on `"echo x"` with `run_in_background: true`.

## 2026-12-23, c0734, step

### Decided and why
- After `questions.md` resolution merged `origin/main` (`75ba9adebe`), reverted `doctor.go` (`znCheck`) and `reap.go` (`NetScript`), restored `./zn` script-exec lines in `dispatch/run_test.go:137` and 5 dispatch goldens (both `porttest` and `c0594`), updated `work/fanout_test.go` + 11 `decisions.jsonl` input rows, and updated `z-nile/tests/lib/cachepaths.luau:367` for `prompt.go`.
- Verified `./zn check c0734` PASS 4/4 and `GATE PASSED (static)` (all 100+ Go packages pass, 272.9s).
- Stopped with `questions.md` because `./zn finish c0734` ran 29 selected Luau specs (102 passed, 3 failed) and all 3 failures are unrelated to `c0734`'s `./zn -> zn` sweep.

### Done and left
- Done and committed on `R0448/1/c0734`:
  - All `c0734` code/test/golden/cachepaths fixes + `Verification log` + refreshed `acceptance/watch.txt`.
  - `./zn check c0734`: 4/4 PASS.
  - `z-nile/check.sh --static`: GATE PASSED (static), 272.9s.
  - 26/29 watched Luau specs PASS (102 passed, 3 failed).
- Left (blocked on `questions.md`):
  - Resolve 3 unrelated Luau spec failures: `c0552/record-spend.spec.luau:157`, `c0522/parity-cmds.spec.luau:295`, `c0488/done-cas-skip.spec.luau:389`.
  - Re-run `./zn finish c0734`, Phase 3 checks, `trace.md`, final review, harvest checks, and `./zn done R0448`.

### Key files
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0448/questions.md`
- `z-nile/go/internal/cmd/doctor/doctor.go`, `z-nile/go/internal/cmd/reap/reap.go`
- `z-nile/go/internal/cmd/dispatch/run_test.go`, `z-nile/go/internal/cmd/work/{fanout_test.go,testdata/decisions.jsonl}`
- `z-nile/tests/lib/cachepaths.luau:367`
- `z-nile/tests/acceptance/{c0552/record-spend,c0522/parity-cmds,c0488/done-cas-skip}.spec.luau`

### Tried and failed
- `./zn finish c0734` exited 1 (`102 passed, 3 failed, 29 spec files`) on those 3 unrelated Luau specs after `GATE PASSED (static)`.

## 2026-12-24, c0734, step

### Decided and why
- Merged `origin/main` (`dd768a39f1`) into `R0448/1/c0734` (`e9b14493f`), resolving 8 content conflicts by keeping `origin/main`'s logic with bare `zn` strings.
- Swept the 15 newly landed `./zn` Go output string literals flagged by AC3 (across 11 files) and updated 4 newly failing Go unit tests (`install_test.go`, `guards_test.go`, `actions_test.go`, `done_conflict_test.go`).
- Stopped with `questions.md` because `./zn finish c0734` passed `./zn check c0734` (4/4), passed `z-nile/check.sh --static` (all 120+ Go packages), and passed 27/29 watched Luau specs (including `c0522`, `c0488`, `c0552`), leaving 2 unrelated `origin/main` regressions (`c0546/cli-and-basic-cmds.spec.luau` and `d0331/on-landed.spec.luau`).

### Done and left
- Done and committed on `R0448/1/c0734`:
  - Merge commit `e9b14493f` (`origin/main` `dd768a39f1`).
  - Swept 15 newly landed `./zn` literals (`+21/-21`), updated 4 Go unit tests (`+4/-4`, `+1/-1`), and refreshed `acceptance/watch.txt`.
  - `./zn check c0734`: PASS 4/4 (proof-cache hit).
  - `z-nile/check.sh --static`: PASS (all 120+ Go packages, stylua, selene, luau-lsp, skills, parity, gofmt, go vet, go build).
  - Watched Luau specs: 27/29 PASS (100 passed, 5 failed; `c0522` 3/3, `c0488` 8/8, `c0552` 1/1 all PASS).
- Left (blocked on `questions.md`):
  - Resolve 2 unrelated `origin/main` regressions: `c0546/cli-and-basic-cmds.spec.luau` (helper collision with `c0570`'s `internal/cmd/query/acceptance_test.go`) and `d0331/on-landed.spec.luau` (`d0587`'s `checkpaths.go:2065` refusing unlanded `--on` base path `src/base.luau`).
  - Merge/restack if needed, run `./zn finish c0734`, `./zn dispatch zz-review R0448 --mode final --cli agy`, resolve any findings, and `./zn done R0448 --stage`.

### Key files
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0448/questions.md`
- `z-nile/go/internal/cmd/query/acceptance_test.go` (`fa01248a00`, `c0570`)
- `z-nile/go/internal/cmd/deliveryutil/checkpaths.go:2065` (`b49fd4b735`, `d0587`)
- `z-nile/tests/acceptance/c0546/cli-and-basic-cmds.spec.luau`
- `z-nile/tests/acceptance/d0331/on-landed.spec.luau:22`

### Tried and failed
- `./zn finish c0734` exited 1 (`100 passed, 5 failed, 29 spec files`) on `c0546/cli-and-basic-cmds.spec.luau` and `d0331/on-landed.spec.luau` after `GATE PASSED (static)`.
