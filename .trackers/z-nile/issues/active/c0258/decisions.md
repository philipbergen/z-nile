# decisions

## D1 | design | 2026-12-31 | Preserve self-help commands while centralizing subcommand -h/--help
- Trigger: choice
- Choice: Keep an explicit selfHelpCommands set for commands with promoted custom or subcommand-aware help (approve, eval, gocache, hook, kzone, merge-ready, outcome, questions, release, replace-file, rework, run, tmp, upgrade) and handle -h/--help centrally in cmd/zn/main.go before the remaining switch args[0] cases for all remaining commands
- Alternatives: Intercept -h/--help uniformly for every command in main.go; Handle -h/--help only inside land and run
- Pros: Zero promoted spec overrides, every command in nativeGoCommands prints usage on -h/--help and runs nothing
- Cons: Maintains a small 14-entry selfHelpCommands allowlist in main.go
- Ref: none

## D2 | design | 2026-12-31 | Share pure race.go state machine across capture and staged publish
- Trigger: choice
- Choice: Extract PushTries=10, Next, Touched, and ClassifyStart into z-nile/go/internal/cmd/land/race.go and wire into both land.go and staged.go
- Alternatives: Inline retry and regate logic only in land.go
- Pros: Exhaustive fast unit tests for all race branches and consistent behavior across worktree and staged publish
- Cons: Adds one small pure file in internal/cmd/land
- Ref: none
