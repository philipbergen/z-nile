# Mutants: d0535

| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 | d0535/done-own-diff :: both done cases | `done.luau` passes `--base forkBase` to the gate | killed |
| R2 | c0488/done-cas-skip :: AC3 tracker-only and unrelated-project skips | `skipGate` forced false | killed |
| R3 | d0535/bounded-own-status :: --own-status keeps status 1 | the status-1 arm ignores `$own_status` | killed |
| R4 | d0535/bounded-own-status :: 128+SIGXCPU is still the limit | the xcpu arm also requires no `--own-status` | killed |
| R5 | d0535/bounded-own-status :: the same failure without the option is the limit's | the status-1 arm removed | killed |
| R6 | d0535/own-status-callers :: the gate's own bounded run | `check.sh` drops `--own-status` | killed |
| R7 | d0535/runner-failed-recap :: failed: lines before the summary | every `printFailed` call removed | killed |
| R1 (Go) | done/landing_test :: TestDoneGatesOnlyTheRaftsOwnChanges | `done.go` passes `--base forkBase` | killed |
| R7 (serial, exempt) | tooling/run-failed-recap :: the serial runner names an exempt-item failing file | the exempt branch records no failed file | killed |
| R7 (concurrent) | tooling/run-failed-recap :: names each failing file exactly once | `--report-seconds` workers print their recap too | killed |
| `--own-status` twice | tooling/run-failed-recap :: refuses --own-status given twice; run_test :: TestParseArgsOwnStatusTwiceRefused | the `given twice` check removed (Perl, Go) | killed |
