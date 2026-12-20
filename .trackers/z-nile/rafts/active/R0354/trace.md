# Trace: R0354

Commit: 7076659082c5a7e532b7aa32624910ba87032d2b

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0600:P1: z-nile's code sets no dollar cap per run, tributary or period, and cumulative spend per tributary is uncapped, so spend is bounded only by per-step token, call, time and timeout limits plus any provider or account cap, and no measurement yet shows whether those stop a runaway run. | .trackers/z-nile/issues/active/f0600/f0600.md:36 | .trackers/z-nile/issues/active/f0600/check.sh:32 | z-nile/go/internal/budget/eval.go:123 |
| f0600:S1: Each tributary gets a weekly or monthly metered-spend envelope that, once spent, stops new tasks and rafts from starting while in-flight runs drain and the tributary goes to review before drawing again, each run is killed when its own metered spend, read at request time, reaches a fixed dollar hard cap that the owner sets with headroom over vendor overshoot, and an optional board warning shows at 85% of the envelope. | .trackers/z-nile/issues/active/f0600/f0600.md:46 | .trackers/z-nile/issues/active/f0600/check.sh:32 | z-nile/go/internal/modelstep/runner.go:341 |
| f0600:AC1: `z-nile/budgets.toml` is read strictly from `origin/main` (working-tree edits ignored), missing file imposes no limits, and malformed config (unknown section/key, duplicate key, non-positive USD limit, bad period, bad `warn_pct`, mismatched `reviewed_period`, missing/negative pricing rate) fails closed naming `origin/main:z-nile/budgets.toml` and the rule. | .trackers/z-nile/issues/active/f0600/f0600.md:48 | .trackers/z-nile/issues/active/f0600/check.sh:30 | z-nile/go/internal/budget/config.go:225 |
| f0600:AC2: `refs/zn/state/budget` stores validated append-only per-tributary per-writer TSV rows (`when\ttributary\tperiod\trun_id\titem_id\tphase\tmodel\tcost_usd\ttokens\toutcome`), merges across two clones without advancing `refs/heads/main`, computes ISO-week (`YYYY-Www`) and UTC calendar-month (`YYYY-MM`) totals from row timestamps, and charges a raft once to its primary tributary. | .trackers/z-nile/issues/active/f0600/f0600.md:77 | .trackers/z-nile/issues/active/f0600/check.sh:31 | z-nile/go/internal/statebus/budget.go:69 |
| f0600:AC3: Once a tributary's metered spend reaches `envelope_usd` (`>=`) in period `P`, `./zn ready` (single and multi-member), `./zn start` (backlog), `./zn work next` (skipping as non-fixable), and `./zn dispatch` (backlog start) all refuse before starting work, while already-`active` rafts continue to drain; period `P+1` remains blocked in `review` until `origin/main:z-nile/budgets.toml` sets `reviewed_period >= P`, which never unblocks period `P` itself. | .trackers/z-nile/issues/active/f0600/f0600.md:169 | .trackers/z-nile/issues/active/f0600/check.sh:32 | z-nile/go/internal/budget/eval.go:155 |
| f0600:AC4: A fake `claude` CLI under `.cache/` streaming `assistant` events (including duplicate `message.id` blocks and cache token buckets) is allowed while `< hard_cap_usd` and immediately killed with outcome `"budget-cap"` (no CLI fallback, distinct from `"cap"`) when its own spend reaches `hard_cap_usd` (`>=`), recording metered USD on `refs/zn/state/budget`, without killing another run in the same tributary whose own spend is below `hard_cap_usd`. | .trackers/z-nile/issues/active/f0600/f0600.md:139 | .trackers/z-nile/issues/active/f0600/check.sh:33 | z-nile/go/internal/modelstep/runner.go:518 |
| f0600:AC5: With `hard_cap_usd > 0`, `./zn dispatch` refuses before launching any non-request-metered runtime (`cursor-cli`, `kimi-cli`) or any `(model, effort)` missing from `[pricing.<model>]`, naming the tributary, CLI/model, and `z-nile/budgets.toml`. | .trackers/z-nile/issues/active/f0600/f0600.md:164 | .trackers/z-nile/issues/active/f0600/check.sh:34 | z-nile/go/internal/cmd/dispatch/step.go:586 |
| f0600:AC6: `./zn board -O` omits `budgets` when `z-nile/budgets.toml` is absent, shows no warning below `warn_pct` (default 85%), shows a warning badge at `>= warn_pct` when `board_warning` is true (suppressed when false), and always shows a review badge when wall-spent or unreviewed from an earlier period. | .trackers/z-nile/issues/active/f0600/f0600.md:93 | .trackers/z-nile/issues/active/f0600/check.sh:35 | z-nile/go/internal/cmd/board/collect.go:674 |
| f0600:AC7: `nativeGoCommands` registers `budget` sorted and duplicate-free, `TestNativeGoCommands` passes, `gofmt -l` and `go vet ./...` are clean on touched packages, and unconfigured `dispatch`/`ready`/`board` keep existing output and JSON unchanged. | .trackers/z-nile/issues/active/f0600/f0600.md:178 | .trackers/z-nile/issues/active/f0600/check.sh:36 | z-nile/go/cmd/zn/commands.go:10 |
| f0600:AC8: (none) | .trackers/z-nile/issues/active/f0600/f0600.md:286 | .trackers/z-nile/issues/active/f0600/check.sh:30 | z-nile/go/cmd/zn/commands.go:10 |
| f0600:AC9: OC1: After configuring real `[pricing.<model>]` rates and a `hard_cap_usd` with headroom on `origin/main:z-nile/budgets.toml`, compare one vendor invoice against the metered USD recorded on `refs/zn/state/budget` to calibrate headroom over vendor overshoot. | .trackers/z-nile/issues/active/f0600/f0600.md:290 | .trackers/z-nile/issues/active/f0600/check.sh:33 | z-nile/go/internal/cmd/dispatch/step.go:780 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0600:AC7 |
| z-nile/go/cmd/zn/commands_test.go | f0600:AC7 |
| z-nile/go/cmd/zn/main.go | f0600:AC7 |
| z-nile/go/cmd/zn/wave_d4.go | f0600:AC7 |
| z-nile/go/internal/budget/budget_test.go | f0600:AC1, f0600:AC2, f0600:AC3 |
| z-nile/go/internal/budget/config.go | f0600:AC1 |
| z-nile/go/internal/budget/eval.go | f0600:P1, f0600:S1, f0600:AC2, f0600:AC3 |
| z-nile/go/internal/budget/ledger.go | f0600:AC2 |
| z-nile/go/internal/budget/origin.go | f0600:AC1, f0600:AC2 |
| z-nile/go/internal/cmd/board/collect.go | f0600:AC6 |
| z-nile/go/internal/cmd/board/model.go | f0600:AC6 |
| z-nile/go/internal/cmd/budget/budget.go | f0600:AC1, f0600:AC2, f0600:AC7 |
| z-nile/go/internal/cmd/budget/budget_test.go | f0600:AC2, f0600:AC3 |
| z-nile/go/internal/cmd/dispatch/budget_test.go | f0600:AC5 |
| z-nile/go/internal/cmd/dispatch/state.go | f0600:AC4, f0600:AC7 |
| z-nile/go/internal/cmd/dispatch/step.go | f0600:AC3, f0600:AC4, f0600:AC5, f0600:AC9 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0600:AC7 |
| z-nile/go/internal/cmd/ready/ready.go | f0600:AC3 |
| z-nile/go/internal/cmd/start/start.go | f0600:AC3 |
| z-nile/go/internal/cmd/work/budget_test.go | f0600:AC3 |
| z-nile/go/internal/cmd/work/hot.go | f0600:AC3 |
| z-nile/go/internal/cmd/work/work.go | f0600:AC3 |
| z-nile/go/internal/cmd/work/workpick.go | f0600:AC3 |
| z-nile/go/internal/cmd/work/workread.go | f0600:AC3 |
| z-nile/go/internal/cmd/work/workwalk.go | f0600:AC3 |
| z-nile/go/internal/modelstep/adapters.go | f0600:AC4, f0600:AC5 |
| z-nile/go/internal/modelstep/modelstep.go | f0600:AC4 |
| z-nile/go/internal/modelstep/modelstep_test.go | f0600:AC4, f0600:AC5 |
| z-nile/go/internal/modelstep/runner.go | f0600:S1, f0600:AC4 |
| z-nile/go/internal/statebus/budget.go | f0600:AC2 |
| z-nile/go/internal/statebus/statebus_test.go | f0600:AC2 |
| z-nile/go/internal/statebus/sync.go | f0600:AC2 |
| z-nile/go/internal/statebus/types.go | f0600:AC2 |
| z-nile/go/internal/statebus/validate.go | f0600:AC2 |
| z-nile/templates/board.html | f0600:AC6 |
