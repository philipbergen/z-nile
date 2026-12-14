# Harvest: c0546

- design-review-001 F1 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
- design-review-001 F2 (erred z-design): one-off: overlooked lenient frontmatter (`store.frontOf`) vs strict `c0520` `frontmatter.Parse` and `originTree` error mapping in Go port of `list`/`prompt`/`contract`
- design-review-001 F3 (erred zz-test, upstream z-design): one-off: generated `approval.md` hashes with Go's own `BuildContract` in AC3 and omitted approved/drifted `approval.md` cases from AC4 `cli-parity.spec.luau`
- design-review-001 F4 (erred z-design): one-off: missed `main.luau`'s unreachable `"--"` branch in `ParseFlags` and `host.TerminalSafe`/`host.CleanPath`/`d.lowerCPU` parity in `enterTrackerNative` and normal native dispatch
- design-review-001 F5 (erred z-design): one-off: tested `ParseModelsRounds` only on a 3-line `[rounds]` snippet instead of the repository's real `.models.toml` syntax and `[order]` refusal
