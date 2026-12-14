# c0585 mutants

Specs are in `.trackers/z-nile/issues/active/c0585/acceptance/`. Each mutant was an uncommitted edit, run with `lune run tests/run -- <spec>` from `z-nile/`, then `git restore`d.

| rule | spec :: case | mutant | result |
| --- | --- | --- | --- |
| R1 | runner.spec.luau :: --time 129600 is accepted and hands the command a deadline 36 hours out | bounded.pl `$MAX_TIME` back to 3600 | killed |
| R2 | runner.spec.luau :: --cpu keeps its cap of 3600 | bounded.pl checks `--cpu` against `$MAX_TIME` | killed |
| R3 | runner.spec.luau :: an omitted --cpu takes --time only up to 3600 | bounded.pl omitted `--cpu` is `$time` | killed |
| R4 | runner.spec.luau :: --time 129600 is accepted and hands the command a deadline 36 hours out | bounded.pl exports a deadline of start plus at most 3600 | killed |
| R5 | go-runner.spec.luau :: internal/cmd/run and internal/proc take --time up to 129600 and keep --cpu at 3600 | `proc.MaxTimeout` left at 3600 s | killed |
| R6 | runner.spec.luau :: the PreToolUse hook's refusals name the new limit | the loop refusal in boundcmd.luau left at `up to 3600` | killed |
| R7 | monitor.spec.luau :: exits 3 at once, before any poll, when the deadline has passed | the arm's loop condition replaced by `while true` | killed |
| R8 | monitor.spec.luau :: exits 0 once every id passes, and never approves anything itself | the arm also runs `./zn approve "$id"` without `--check` | killed |
| R9 | monitor.spec.luau :: exits 2 with no deadline, a deadline that is not a whole number, or no ids | the `case` check on the deadline dropped | killed |
| R10 | monitor.spec.luau :: the first arm's deadline is now + 129600, and the arm names it first | the `echo` of the deadline dropped | killed |
| R11 | docs.spec.luau :: AGENTS.md: a subagent's command stops at most after 36 hours, and the monitor re-arms 7200-second arms | AGENTS.md left at `--time 1800` | killed |
| R5 | go-runner.spec.luau :: internal/cmd/run and internal/proc take --time up to 129600 and keep --cpu at 3600 | run.go checks `--cpu` against `MaxTime` | killed |
| R5 | go-runner.spec.luau :: internal/cmd/run and internal/proc take --time up to 129600 and keep --cpu at 3600 | run.go omitted `--cpu` is `timeVal` | killed |
| R6 | z-nile/tests/tooling/boundcmd-cap.spec.luau :: a follower | the follower refusal in boundcmd.luau left at `up to 3600` | killed |
| R6 | z-nile/tests/tooling/boundcmd-cap.spec.luau :: a for ((;;)) loop | the `for ((;;))` refusal in boundcmd.luau left at `up to 3600` | killed |
| R6 | z-nile/tests/tooling/boundcmd-cap.spec.luau :: an unbounded background call | the unbounded background refusal in boundcmd.luau left at `up to 3600` | killed |
| R6 | z-nile/tests/tooling/boundcmd-cap.spec.luau :: a job started with & | the `&` job refusal in boundcmd.luau left at `up to 3600` | killed |
