| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 | `TestInitControlsUnderInheritedGitConfig` / `TestControlEnvReadsOnlyTheFixtureConfig` | filter control back on `append(os.Environ(), ...)` | killed |
| R2 | `TestControlEnvReadsOnlyTheFixtureConfig` | `controlEnv` without `GIT_CONFIG_GLOBAL` | killed |
| R3 | `TestControlEnvReadsOnlyTheFixtureConfig` :: count, all | `controlEnv` passes `GIT_CONFIG_COUNT`/`KEY_n`/`VALUE_n` through | killed |
| R4 | `TestControlEnvReadsOnlyTheFixtureConfig` :: system, nosystem, all | `GIT_CONFIG_NOSYSTEM=0` and the session's `GIT_CONFIG_SYSTEM` | killed |
| R5 | `TestControlEnvPinsXDGAndAllCaseHasEveryVariable` | session's `XDG_CONFIG_HOME` passed through (own case added: git ignores XDG while `GIT_CONFIG_GLOBAL` is set, so the origin check cannot see it) | killed |
| R6 | `TestControlEnvPinsXDGAndAllCaseHasEveryVariable` | `all` case removed from `gitConfigCases` (own case added) | killed |
