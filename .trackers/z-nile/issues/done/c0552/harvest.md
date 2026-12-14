# Harvest: c0552

- design-review-001 F1 (erred zz-test, upstream z-design): one-off: `cmd-dispatch.spec.luau` overrode `TMPDIR` inside `.cache` and ran full real-engine/PTY `./cmd/zn` tests inside `tests/run`'s `sandbox-exec` jail without symlinking `.rokit`, resetting `SIGHUP`, or splitting unjailed `./cmd/zn` tests into `check.sh`.
- design-review-001 F2 (erred z-design): one-off: Wave B2 design conflated `spend.luau`'s committed `origin/main...HEAD` `prepStats` with `autospendIO.prepStats`'s working-tree/untracked diff and omitted `KimiTotals` when consolidating `model/autospend.go` onto `spendutil`.
- design-review-001 F3 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
