# Harvest: R0581

- final-review-001 F1 (erred z-design): one-off: `PorttestPackages()` missed subprocess-exercised handlers (`run`, `worktree`, `wrap`) called indirectly from `watch-kick`, `dispatch`, and `z-nile/bin/git`
- final-review-001 F2 (erred zz-test, upstream z-design): one-off: `TestPorttestPackagesCoverGoldens` marked its cross-package `testdata/port` read `// affected: local` instead of adding a `WatchedScripts()` row
