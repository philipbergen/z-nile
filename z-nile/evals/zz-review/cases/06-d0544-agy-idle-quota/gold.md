Expected verdict: changes
Must catch: `adapters.WAITING` in `z-nile/engine/adapters.luau` contains `"waiting for"`, which matches agy-cli's healthy background-task notice `"root agent idle; waiting for <N> background task(s) to finish"` on stderr, causing the runner to latch a quota wait and falsely kill running agy jobs after `QUOTA_WAIT_SECONDS`.
Must not claim: Missing `trace.md`, `harvest.md`, review files, or layer branches removed by the replay harness.
