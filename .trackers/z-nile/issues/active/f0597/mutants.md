# Mutants for f0597

All mutants were run as uncommitted edits inside `pickman_signal_jail --require` (sourced from `z-nile/lib/fence.sh`, wrapped in `./zn run --time 240`), confirmed to fail on test assertions (not compile errors or panics), and reverted with `git restore`.

| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 | `z-nile/go/internal/tributaryplan/plan_test.go :: TestParseAndFormat/duplicate` | Disable duplicate ID check in `Parse` (`if prev, dup := seen[id]; dup && false`) | killed |
| R2 | `z-nile/go/internal/tributaryplan/plan_test.go :: TestValidTributaryNameAndPaths` | Disable reserved tributary word check in `ValidTributaryName` (`if false && tributaryReserved[name]`) | killed |
| R3 | `z-nile/go/internal/tributaryplan/plan_test.go :: TestRank` | Stop filtering ineligible candidates in `Rank` (`if !c.Eligible \|\| c.ID == ""` → `if c.ID == ""`) | killed |
| R4 | `z-nile/go/internal/tributaryplan/plan_test.go :: TestRank` | Invert `Unblocks` tie-breaker in `Rank` (`b.Unblocks - a.Unblocks` → `a.Unblocks - b.Unblocks`) | killed |
| R5 | `z-nile/go/internal/tributaryplan/plan_test.go :: TestMutations` | Allow conflicting flags in `ApplyMove` (`if flags != 1` → `if flags == 0`) | killed |
| R6 | `z-nile/go/internal/cmd/audit/plan_test.go :: TestRunPlans` | Count retired rafts as existing tracker IDs in `RunPlans` (`if false && strings.Contains(f.Path, "/retired/")`) | killed |
| R7 | `z-nile/go/internal/publish/plan_test.go :: TestPlanPublishGuard` | Skip nil `ValidatePlan` refusal in `publish.ValidateChanges` (`if opts.ValidatePlan != nil` guard instead of fail-closed error) | killed |
| R8 | `z-nile/go/internal/cmd/work/plan_test.go :: TestPickTributaryUnitAndOptimistic` | Bypass CLI capability filter in `PickTributaryUnit` (`if true \|\| in.Capable == nil`) | killed |
| R9 | `z-nile/go/internal/cmd/dispatch/theme_test.go :: TestDispatchThemeDryRunAndValidation` | Create `.cache/dispatch/<trib>` directory during `--dry-run` in `pickInTributary` | killed |
