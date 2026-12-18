# Harvest: f0643
- design-review-001 F1 (erred z-design, upstream none): one-off: a memo was scoped to a struct value that every host entry point makes afresh; the measured callers were in hand but not traced to their lifetimes
- design-review-001 F2 (erred z-design, upstream none): one-off: one Repo runs git config under two environments (pinned reads and inherited writes); the memo's key left the environment out
- design-review-001 F3 (erred z-design, upstream none): zz-rules/exhaustive-lists-name-new-things
- design-review-001 F4 (erred z-design, upstream none): one-off: a dispatcher-wide Reader assumed one folder, but gitRaw takes a folder per call (main, the raft worktree, scratch repositories)
- design-review-001 F5 (erred z-design, upstream none): one-off: the memo's forgetting rule assumed every git write passes through three runners, and session Readers had no end; replaced by a stat-checked memo and an explicit end
- design-review-001 F6 (erred z-design, upstream none): one-off: edge cases of git's batch line protocol (\r, leading -, unchecked hex names in rev-parse) and the fallback's exit codes were not traced
- design-review-001 F7 (erred z-design, upstream none): one-off: the watch net's new step was not traced against its stale worktree, its red slow tier and its time limit
- design-review-001 F8 (erred z-design, upstream none): z-design/experiments-run-where-the-executor-runs
