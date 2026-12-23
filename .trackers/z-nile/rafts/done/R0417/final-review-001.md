# Review 001: R0417 (final mode)
Inputs: HEAD 6e88ced72951650ea34492f347dadaf929426c91 (code layer 9503bc1f0e8e43ce622774dd4e9cd3a4e7e030fe, base origin/main 7a6f49c5d49004d7db1231af7d7ac8ee620fe5e8); .trackers/z-nile/rafts/active/R0417/R0417.md; .trackers/z-nile/issues/active/f0647/{f0647.md,check.sh,guesses.md,acceptance/f0647_test.go}; z-nile/go/internal/cmd/run/{run.go,run_test.go}; z-nile/tests/acceptance/c0521/run-cmd.spec.luau; taste.md; z-nile/README.md; trace.md (`./zn trace R0417 --check --file ...` -> `ok: R0417`).

No findings.

## Checks reviewed (Code mode & unreviewed Design mode for f0647)
- **Correctness**: Verified `CommandKind`, `ClassifyInput`, `singleProcessCPULimit`, `ClassifyExit`, `detectCommandKind`, and `Run` against all edge cases (direct `SIGXCPU` with single/multi-child CPU, direct `exit 1` at `>=90%` CPU, Rokit shim single-process vs multi-process `exit 1`, legacy zero-value `CommandKindUnknown` callers, `EffectiveCPU <= 0`, `WallSeconds <= 0`, symlinked `$HOME`/`.rokit/bin`, `rokit` manager exclusion, `directExec` with/without `Runner`). Ran `gofmt -l .`, `go vet ./...`, `go run ./cmd/sigguard .`, `go test -count=1 ./internal/cmd/run ./internal/modtest` (all pass), `./zn check f0647` (`proof-cache: hit item-check f0647 (6b3d6cb24b12)`), and `z-nile/check.sh --affected` (`GATE PASSED (affected)`, including `cmd/zn`, `internal/cmd/run`, `internal/cmd/sync`, `internal/modtest`, `internal/porttest`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/f0647/acceptance/watch.txt`, which `./zn finish` generates automatically for promoted acceptance specs; `check.sh` and `acceptance/f0647_test.go` are untouched.
- **Weak tests**: `acceptance/f0647_test.go` exercises both pure `ClassifyExit` and real `Run` (including real multi-child `sh`/`perl` and real `SIGXCPU` `perl` kills), and `run_test.go` adds exact boundary cases (`eff+1.0`, `1.5*eff`, `wall*1.15+0.05`, negative wall, `rokit` exclusion, symlinks in/out of `.rokit/bin`, symlinked/relative/empty `HOME`, missing `.rokit/bin`, `directExec` with `Runner != nil`).
- **Design adherence & unreviewed Design check (f0647, `risk: normal`)**: Code matches `f0647.md` Design, `guesses.md` (G1, evidenced by E1–E4), and `./zn capture f0647` verbatim without shrinking scope. Producer/Consumer/Lifecycle Matrix, Unknowns & experiments (E1–E4 including stub-fixture sanity check), and single-test-per-AC layout are complete; `risk: normal` is appropriate (no `Level:` raise needed).
- **Architecture rules (`zz-arch`)**: Standard library Go only, `gofmt`/`go vet`/`sigguard` clean, all new exported identifiers documented in one line, pure classification (`singleProcessCPULimit`, `ClassifyExit`) cleanly separated from filesystem/process adapter (`detectCommandKind`, `Run`), fail-closed default (`CommandKindDirect`).
- **Performance**: One `resolveCommand` call plus at most two `os.Stat` and one `filepath.EvalSymlinks` per `Run` invocation; no extra subprocesses, git calls, or loops.
- **Repository safety**: Checked `check.sh`, `acceptance/f0647_test.go`, `run.go`, and `run_test.go` against `zz-test` "Caught only by review"; no real-repo writes, no guard weakening, no `syscall.Kill`, no `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` overrides, and `check.sh` runs in a throwaway `TMPDIR` copy under `pickman_signal_jail`.
- **Lessons**: `./zn lessons run classify watch sequestration` returned `(none)`; `[gate] lessons_harvest = "suspended"`.
- **Ruling line**: None added in diff.
- **Bounded commands**: E1, E2, E4 ran via `./zn run --time ...`; no unbounded commands in diff or `check.sh`.
- **Overrides & Regressions**: `Overrides: none`; verified `z-nile/tests/acceptance/c0521/run-cmd.spec.luau` stays compatible via zero-value `CommandKindUnknown` + `WallSeconds == 0`.
- **Mutants**: Skipped per `origin/main:z-nile/settings.toml` (`[gate] mutants = "suspended"`).
- **Comprehension goldfish, Evidence verification, Code simplification**: Full diff checked end-to-end; all verification claims match observed runs; diff is minimal (+61/-3 in `run.go`) with no dead code or unnecessary indirection.
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; no conflicts.

## Judged criteria (final mode)
- none

Verdict: approve
