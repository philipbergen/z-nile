# decisions

## D1 | design | 2026-12-25 | Pass cleanTestEnv to WriteBusSpend and RowsForItem in bus_test.go
- Trigger: choice
- Choice: Reuse spendutil_test.go's cleanTestEnv(t) and runGit(t, tmp, env, ...) and pass env into WriteBusSpend and RowsForItem.
- Alternatives: Only swap exec.Command("git", ...) for gitx.PreferRealGit while leaving env=nil in WriteBusSpend/RowsForItem.
- Pros: Isolates both the test's git setup and statebus git calls from wrapper/fence PATH shims and global git config.
- Cons: None; reuses existing package helpers with fewer lines than a local closure.
- Ref: none
