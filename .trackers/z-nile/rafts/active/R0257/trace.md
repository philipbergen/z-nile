# Trace: R0257

Commit: 86995b12410afb5bf7ef46ffe67e922153899bba

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0544:P1: Dispatched agy-cli runs that wait on background `run_command` or subagent tasks emit `"root agent idle; waiting for <N> background task(s) to finish"` on stderr, which matches `"waiting for"` in `adapters.WAITING` ([adapters.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-agy-idle-not-quota/z-nile/engine/adapters.luau#L78)) and causes [runner.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-agy-idle-not-quota/z-nile/engine/runner.luau#L80) to latch `waitingPhrase` and falsely kill healthy runs as `"quota"` after `runner.QUOTA_WAIT_SECONDS` (60s). | .trackers/z-nile/issues/active/d0544/d0544.md:32 | .trackers/z-nile/issues/active/d0544/check.sh:12; .trackers/z-nile/issues/active/d0544/acceptance/agy-idle-not-quota.spec.luau:69 ("classifies a stall during agy background-task idle as stalled at toolSeconds, not quota") | z-nile/engine/adapters.luau:203, z-nile/engine/runner.luau:193 |
| d0544:S1: Update [runner.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-agy-idle-not-quota/z-nile/engine/runner.luau) and [adapters.luau](file:///Users/philipbergen/code/pickman/.worktree/capture-agy-idle-not-quota/z-nile/engine/adapters.luau) so agy background-task idle stderr lines (`"root agent idle; waiting for <N> background task(s) to finish"`) never match `adapters.WAITING` or latch `waitingPhrase`, and instead count as background tool activity under `toolSeconds` until cleared by the next JSON progress event. | .trackers/z-nile/issues/active/d0544/d0544.md:33 | .trackers/z-nile/issues/active/d0544/acceptance/agy-idle-not-quota.spec.luau:69 ("classifies a stall during agy background-task idle as stalled at toolSeconds, not quota"); .trackers/z-nile/issues/active/d0544/acceptance/agy-idle-not-quota.spec.luau:90 ("clears agy background-task idle on next JSON progress so a later pause uses stallSeconds") | z-nile/engine/adapters.luau:192, z-nile/engine/adapters.luau:196, z-nile/engine/adapters.luau:218, z-nile/engine/runner.luau:304 |
| d0544:AC1: `acceptance/agy-idle-not-quota.spec.luau` — agy background-task idle stderr lines never match `adapters.WAITING` or latch `waitingPhrase`, and instead count as background tool activity under `toolSeconds` until cleared by the next JSON progress event. | .trackers/z-nile/issues/active/d0544/d0544.md:44 | .trackers/z-nile/issues/active/d0544/check.sh:12 | z-nile/engine/adapters.luau:203, z-nile/engine/runner.luau:193 |

## Source files

| file | claims |
|---|---|
| z-nile/engine/adapters.luau | d0544:P1, d0544:S1, d0544:AC1 |
| z-nile/engine/runner.luau | d0544:P1, d0544:S1, d0544:AC1 |
| z-nile/tests/lib/loops.luau | d0544:S1, d0544:AC1 |
