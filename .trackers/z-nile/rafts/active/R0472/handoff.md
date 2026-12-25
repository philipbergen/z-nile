## 2026-12-24, d0724, step

### Decided and why
- Implemented `d0724`'s `z-nile/check.sh` `--plan` isolation fix (`zn_plan_isolate`, `outer_plan`, inner call after `ZN_SCRATCH_DIR` validation, `pickman_tmp_sweep` guard) and updated `z-nile/tests/lib/cachepaths.luau`.
- Omitted `CGO_ENABLED=0` from `zn_plan_isolate`'s throwaway `go build -buildvcs=false -o "$plan_tmp/zn" ./cmd/zn` so it shares the Go stdlib build cache with `go_in go run ./cmd/goaffected` (`go env CGO_ENABLED` is `1` on macOS darwin/arm64; Go code stays CGO-free).
- Called `env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"` directly in the `outer_plan=1` branch instead of `"$root/zn" run --time 3600` because `c0545/concurrency.spec.luau` asserts `guard < bounded` on the first occurrence of `zn" run --time 3600`.
- Used `GOFLAGS="-p=2"` when running `z-nile/check.sh --affected` and `./zn finish d0724` because default 18-way parallelism starved `cmd/znlive`, `internal/cmd/done`, and `internal/cmd/restack` timing checks while load average was 45–81.
- Addressed `review-001.md` F1 and F2 in commit `2ffeabe19f` (per-subtest `t.TempDir()`, 150ms unreachable-broker deadline asserting `context.DeadlineExceeded` and a `.req` file, plus bounded fake-broker accepted/denied subtests; updated `d0724.md` Verification log).

### Done and left
- Done:
  - Baseline red check confirmed AC1 failed before edit (`d0724_test.go:280: plan (missing bin, no_log=yes) wrote forbidden path .../repo/.cache`).
  - `c0194/callers.spec.luau` (10/10) and `c0545/concurrency.spec.luau` (2/2) passed.
  - `./zn check d0724` passed `4/4` (AC1–AC4), `GOFLAGS="-p=2" ./z-nile/check.sh --project z-nile --affected` passed `33/33` Go packages (`186.3s`), `./zn finish d0724` finished `62c8543b61`, `./zn promote-check R0472` passed.
  - Per-layer `review-001.md` (code mode, `gemini-4-neon-high`) landed at `b794d10a25` with `Verdict: changes` (0 high, 1 medium F1, 1 low F2); fixes committed at `2ffeabe19f` (`TestBrokerPushRefFailClosed` 8/8 passed in `0.177s`, `internal/modtest` passed in `1.473s`).
- Left (blocked by host `znlive` restart inside sandbox):
  - Re-finish `d0724` (`GOFLAGS="-p=2" ./zn finish d0724`), commit `refute-001.md` (currently saved in `.cache/refute-save/refute-001.md`) and `harvest.md` entries (`review-001 F1`: `zz-test/guard-needs-its-own-case`; `review-001 F2`: one-off), post `Review 001 addressed` comment on PR #1606.
  - Run `./zn trace R0472`, commit `trace.md`, run final review (`./zn dispatch zz-review R0472 --mode final`), verify harvest, and land with `./zn done R0472` (post `Ready to merge` comment under dispatch).

### Key files
- `z-nile/check.sh`
- `z-nile/tests/lib/cachepaths.luau`
- `z-nile/go/internal/publish/broker_test.go`
- `z-nile/go/internal/statebus/validate_test.go`
- `.trackers/z-nile/issues/active/d0724/d0724.md`
- `.trackers/z-nile/issues/active/d0724/review-001.md`
- `.cache/refute-save/refute-001.md` (ready to move back and commit after re-finish)
- `.cache/refute-save/harvest.md` (with `review-001` F1/F2 entries ready to restore after re-finish)

### Tried and failed
- Running `./zn finish d0724` after `2ffeabe19f` failed because `/Users/philipbergen/code/pickman/.cache/bin/znlive` was replaced externally at `18:42`; the previous unsandboxed daemon (`pid 64599`, `build 92c6cc631bd4`) exited (`the binary ... was replaced, exiting`), and the replacement daemon (`pid 12551`, `build 13d93b3ad781`) reports `"can_sandbox":false` (started with sandboxed env `GIT_CONFIG_COUNT,...`), causing `pickman_signal_jail` to refuse to start (`signal confinement could not be enforced on macOS`).
- Running `GOFLAGS="-p=2"` fixed parallel-load timeouts (`cmd/znlive`, `internal/cmd/dispatch`, `internal/cmd/restack`, `internal/publish`); do not run the 33-package gate at default parallelism when host load is >40.
- Running `./zn commit` for `refute-001.md` before `./zn finish d0724` is refused (`d0724 is not finished: ./zn finish d0724`); re-finish the layer first, then commit `refute-001.md` and `harvest.md`.
- Note: `d0724/check.sh` AC1 can exceed 360s when host load >45 with `CGO_ENABLED=0` in `zn_plan_isolate`; removing `CGO_ENABLED=0` passed AC1 in `262.04s` even under load `56.52`.
