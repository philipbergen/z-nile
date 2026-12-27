# Final refute 001: R0561

- F1: revised — moved `checkEnv := SanitizeEnv(e.Environ, scratchTmp)` above `git clone --shared --no-checkout` and passed `checkEnv` to `clone`, `remote remove origin`, and both `checkoutCommit` calls; added `TestRunIgnoresInheritedGitDir` asserting inherited `GIT_DIR` / `GIT_WORK_TREE` leave a sentinel repo's `origin`, `HEAD`, and files untouched.
- F2: revised — changed `runCheck` to return `(backtest.CheckRun, error)` on `proc.RunBounded` errors and `res.StarterGone`, and checked the error in `Run` (writing to `e.Stderr` and exiting `1`); added `TestRunCheckCancelledContextReturnsError` and `TestRunCheckUnstartableShellReturnsError`.
