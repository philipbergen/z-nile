# Harvest

- design-review-001 F1 (erred z-design): one-off: `explainer.html` hash went stale after subsequent edits to `check.sh` and `f0836.md` before launching the review
- design-review-001 F2 (erred zz-test, upstream z-design): one-off: drafted `rework.md` fixture keys from memory (`- note:` and 12-hex hash) instead of checking `trackerfmt.ParseRework`
- design-review-001 F3 (erred z-design): z-design/every-state-a-placed-command-meets
- design-review-001 F4 (erred z-design): z-design/every-state-a-placed-command-meets
- design-review-001 F5 (erred zz-test, upstream z-design): one-off: forgot `GIT_CONFIG_GLOBAL=/dev/null` and `XDG_CONFIG_HOME` in `noUserEnv` and omitted negative `"run: zn approve"` assertion on already-approved output
- design-review-001 F6 (erred z-design): one-off: missed `z-approve/SKILL.md` step 7 and `zz-rules/SKILL.md` `## Worktrees` item 1 read-only list when specifying doc updates
- review-001 F1 (erred zz-execute, upstream z-design): one-off: `case "pushed"` checked `HEAD` with `requireRemote: false` and skipped `checkHigherRemoteLayer`
- review-001 F2 (erred zz-execute, upstream z-design): one-off: `dryRunWorktreePublish` discarded `matched` from `w.approvedRow` and skipped `origin/main` publish-guard checks
