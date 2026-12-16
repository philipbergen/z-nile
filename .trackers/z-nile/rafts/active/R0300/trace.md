# Trace: R0300

Commit: 14874d5e8e06bfeba4c982bd37fc3da91003e22d

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0607:P1: On clean main, `go test ./internal/host` fails in the control steps of TestInitCheckoutIsOfTheScannedCommit (both subtests), TestInitRunsNoGlobalHooks and TestInitHostileTracker/a_filter_driver, because the fixture writes its filter and `core.hooksPath` into the HOME `.gitconfig` while an inherited `GIT_CONFIG_GLOBAL` makes git read a different file, so the controls stop with "so the test proves nothing". |  |  |  |
| d0607:S1: The fixture sets up its control filter and hooks in the config file git actually reads, and clears or overrides inherited git config variables, so those control steps run and pass with `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_SYSTEM`, `GIT_CONFIG_NOSYSTEM`, `GIT_CONFIG_COUNT` and `XDG_CONFIG_HOME` each set and each unset. |  |  |  |
| d0607:AC1: with none of the session's git config variables set and with all five (`GIT_CONFIG_GLOBAL`, `GIT_CONFIG_SYSTEM`, `GIT_CONFIG_NOSYSTEM`, `GIT_CONFIG_COUNT`, `XDG_CONFIG_HOME`) set to hostile values, `TestInitCheckoutIsOfTheScannedCommit` (both subtests), `TestInitRunsNoGlobalHooks` and `TestInitHostileTracker/a_filter_driver` pass with every control step running (`TestInitControlsUnderInheritedGitConfig/none/...` and `/all/...`, and no "proves nothing"). |  |  |  |
| d0607:AC2: a control step's git reads only the fixture home's `.gitconfig` with none, each of the five alone, and all of them set (`TestControlEnvReadsOnlyTheFixtureConfig/none`, `global`, `system`, `nosystem`, `count`, `xdg`, `all`). |  |  |  |
| d0607:AC3: none |  |  |  |
| d0607:AC4: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/host/control_env_test.go |  |
| z-nile/go/internal/host/init_answers_test.go |  |
| z-nile/go/internal/host/init_review_test.go |  |
