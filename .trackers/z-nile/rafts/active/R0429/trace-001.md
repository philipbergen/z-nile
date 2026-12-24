# Trace: R0429

Commit: 4fe074d3c614131e5f03a81874db05d8093644ad

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0733:P1: Step 1 of 3 from c0485 (user Scope decision 2026-12-21, Q1 Option A + Q2 Option A+C): document ./zn install in SETUP.md, add install step/check to z-nile/setup.sh, add a zn doctor check that fails when zn is missing or out of date on PATH, and update command-form parsers/matchers (guardbash, boundcmd, checkdesign, workpick, and any other ./zn regexes in z-nile/go) to accept both bare zn and ./zn without loosening any guard. (tributary: pipeline) |  |  |  |
| c0733:AC1: `SETUP.md` documents `./zn install` in the host setup flow (`./zn install`, `~/.local/bin`, `/usr/local/bin`, `PATH`, and `doctor`) without removing existing pinned sentences. |  |  |  |
| c0733:AC2: `z-nile/setup.sh` runs `./zn install` before `./zn doctor` and `z-nile/check.sh --full` when `./zn` is executable, records its failure without skipping doctor/gate and exits non-zero with `SETUP FAILED: zn install`, and skips `./zn install` under `--tools` and `--doctor`. |  |  |  |
| c0733:AC3: `zn doctor` fails with `FAIL prereq:zn:` when `zn` is missing, unstamped, or out of date against `origin/main`'s `z-nile/` commit on `PATH`, and passes with `OK prereq:zn:` when current or when `origin/main` is unavailable. |  |  |  |
| c0733:AC4: `checkdesign`, `workpick`, `boundcmd`, and `guardbash` accept both bare `zn` and `./zn` without loosening any guard (unbounded `zn run`, terminal-only `zn approve`/`rework`/`stack resolve`, marker scrubbing, terminal wrappers, main-checkout git mutations inside `zn run`, and non-`zn` prefixes remain refused). |  |  |  |
| c0733:AC5: None. |  |  |  |
| c0733:AC6: OC1: After `c0733` lands, run `./zn install` on worker hosts and confirm `zn doctor` reports `OK prereq:zn:`. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/install.go |  |
| z-nile/go/cmd/zn/install_test.go |  |
| z-nile/go/internal/boundcmd/boundcmd_test.go |  |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go |  |
| z-nile/go/internal/cmd/checkdesign/checkdesign_test.go |  |
| z-nile/go/internal/cmd/doctor/doctor.go |  |
| z-nile/go/internal/cmd/doctor/doctor_test.go |  |
| z-nile/go/internal/cmd/guardbash/guardbash_test.go |  |
| z-nile/go/internal/cmd/work/work_test.go |  |
| z-nile/go/internal/cmd/work/workpick.go |  |
| z-nile/go/internal/proofcache/stages_test.go |  |
| z-nile/go/internal/release/version.go |  |
| z-nile/setup.sh |  |
