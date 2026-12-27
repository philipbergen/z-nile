# Trace: R0561

Commit: e79020ef157bf4641f01e0e555d3d02072f1a60a

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0818:P1: Backtest cheap static/CI guardrails against past defects | .trackers/z-nile/issues/active/f0818/f0818.md:21 | .trackers/z-nile/issues/active/f0818/check.sh:67 | z-nile/go/internal/cmd/backtest/backtest.go:198 |
| f0818:AC1: `zn backtest` runs supplied check commands on bind and direct pre-fix commits and `main`, reporting `main` pass/fail, runtime, and caught fraction in text and JSON. | .trackers/z-nile/issues/active/f0818/f0818.md:55 | .trackers/z-nile/issues/active/f0818/check.sh:67 | z-nile/go/internal/backtest/backtest.go:158 |
| f0818:AC2: Unresolvable defects are skipped with reasons, shared pre-fix commits execute once while crediting all matching defects, and `--project` scopes discovery including zero defects. | .trackers/z-nile/issues/active/f0818/f0818.md:67 | .trackers/z-nile/issues/active/f0818/check.sh:68 | z-nile/go/internal/backtest/backtest.go:255 |
| f0818:AC3: Multiple `--check` commands report independently in order, `--limit` evaluates the newest N defects, and `--timeout` terminates checks without counting timeouts as caught. | .trackers/z-nile/issues/active/f0818/f0818.md:74 | .trackers/z-nile/issues/active/f0818/check.sh:69 | z-nile/go/internal/backtest/backtest.go:286 |
| f0818:AC4: Backtest runs checks in a disposable shared scratch clone under `.cache/.tmp/`, isolates git hooks/origin/prompts, leaves the source repo untouched, and cleans up on exit. | .trackers/z-nile/issues/active/f0818/f0818.md:79 | .trackers/z-nile/issues/active/f0818/check.sh:70 | z-nile/go/internal/cmd/backtest/backtest.go:149 |
| f0818:AC5: `--help` exits 0 with usage and invalid invocations exit 2 naming the offending flag or rule. | .trackers/z-nile/issues/active/f0818/f0818.md:35 | .trackers/z-nile/issues/active/f0818/check.sh:71 | z-nile/go/internal/cmd/backtest/backtest.go:51 |
| f0818:AC6: `backtest` is registered sorted and unique in `nativeGoCommands`, marked `readOnly` in `wave_d1`, listed in `wantsFrontDoor`/`main`/`stateutil`, and `go vet`, `sigguard`, `TestNativeGoCommands`, and `TestAfterTheCutoverEveryCommandIsGo` pass. | .trackers/z-nile/issues/active/f0818/f0818.md:48 | .trackers/z-nile/issues/active/f0818/check.sh:72 | z-nile/go/cmd/zn/commands.go:9 |
| f0818:AC7: none | .trackers/z-nile/issues/active/f0818/f0818.md:184 | .trackers/z-nile/issues/active/f0818/check.sh:67 | z-nile/go/internal/cmd/backtest/backtest.go:198 |
| f0818:AC8: none | .trackers/z-nile/issues/active/f0818/f0818.md:187 | .trackers/z-nile/issues/active/f0818/check.sh:67 | z-nile/go/internal/cmd/backtest/backtest.go:198 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0818:AC6 |
| z-nile/go/cmd/zn/commands_test.go | f0818:AC6 |
| z-nile/go/cmd/zn/front.go | f0818:AC6 |
| z-nile/go/cmd/zn/main.go | f0818:AC5, f0818:AC6 |
| z-nile/go/cmd/zn/wave_d1.go | f0818:AC6 |
| z-nile/go/internal/backtest/backtest.go | f0818:P1, f0818:AC1, f0818:AC2, f0818:AC3 |
| z-nile/go/internal/backtest/backtest_test.go | f0818:AC1, f0818:AC2, f0818:AC3 |
| z-nile/go/internal/cmd/backtest/backtest.go | f0818:P1, f0818:AC1, f0818:AC2, f0818:AC3, f0818:AC4, f0818:AC5 |
| z-nile/go/internal/cmd/backtest/backtest_test.go | f0818:AC4, f0818:AC5 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0818:AC6 |
| z-nile/go/internal/cmd/stateutil/render.go | f0818:AC5, f0818:AC6 |
