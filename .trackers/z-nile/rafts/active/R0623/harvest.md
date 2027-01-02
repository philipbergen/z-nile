# Harvest: R0623

## zz-test
- final-review-001 F1 (erred zz-test, upstream z-design): one-off: AC4 acceptance test exercised the leaf helper rather than the fence/pool adapters; added editable AC5 regression tests for both adapters.

## zz-execute
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: missed `!st.HasNoIndex` in `PlanPrivilegedCommands`/`WriteConfig`/`runInitScratch` exit code and shell quoting for paths with spaces.
- final-review-001 F4 (erred zz-execute): one-off: added injectable `ScratchInit` seam for `wizard.go` tests and aligned `pool.go` `--scratch-dir=""` handling with `live_launcher.go`.
- final-review-001 F5 (erred zz-execute, upstream z-design): one-off: rejected incompatible tracker/harness flags when combined with `--scratch`.

## zz-arch
- final-review-001 F3 (erred zz-arch, upstream z-design): one-off: replaced `strconv.Unquote` with explicit 5-escape scan to match shell/Luau readers and checked `test -e` in `scratch.luau` for non-regular files.

## host
- questions.md Q1 (erred host): one-off: rotated expired GitHub push credential (`~/.config/zn/agent-token`) on host.
