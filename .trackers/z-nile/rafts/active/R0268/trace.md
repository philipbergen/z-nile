# Trace: R0268

Commit: d97cafb09dff660c937156236e0ece8c82a476a3

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0560:P1: Require agents waiting on ./zn approve to launch a bounded approval monitor (cron/poll) so sessions resume immediately when approved | .trackers/z-nile/issues/active/c0560/c0560.md:31-50 | .trackers/z-nile/issues/active/c0560/check.sh:10, .trackers/z-nile/issues/active/c0560/check.sh:12, .trackers/z-nile/issues/active/c0560/check.sh:14 | none |
| c0560:AC1: `AGENTS.md` contains the `**Approval monitor on wait:**` rule pointing to `z-nile/skills/zz-rules/SKILL.md`, and `z-nile/skills/zz-rules/SKILL.md` defines `## Approval monitor on wait` (between `## Autonomy Matrix` and `## Headless`) with the canonical `./zn run --time 1800` poll command, placement rules, host-CLI equivalents, interactive-only/non-self-approval boundaries, and timeout/wakeup handling. | .trackers/z-nile/issues/active/c0560/c0560.md:34-50, .trackers/z-nile/issues/active/c0560/c0560.md:118 | .trackers/z-nile/issues/active/c0560/check.sh:10 (runs `docs.spec.luau`: `AGENTS.md states the approval monitor on wait rule and points to zz-rules`; `zz-rules defines ## Approval monitor on wait with canonical command, placement, and boundaries`) | none |
| c0560:AC2: The exact canonical poll command extracted from `z-nile/skills/zz-rules/SKILL.md` passes the PreToolUse hook (`z-nile/guard-bash`) for Claude Code background `Bash`, Antigravity background `run_command`, and Claude Code `Monitor`, while an unwrapped `while true` loop is refused. | .trackers/z-nile/issues/active/c0560/c0560.md:41-48, .trackers/z-nile/issues/active/c0560/c0560.md:54, .trackers/z-nile/issues/active/c0560/c0560.md:119 | .trackers/z-nile/issues/active/c0560/check.sh:12 (runs `hook.spec.luau`: `accepts the documented command for Claude bg, agy bg, and Claude Monitor, and refuses bare loops`) | none |
| c0560:AC3: The exact canonical poll command extracted from `z-nile/skills/zz-rules/SKILL.md` runs through `./zn run` in a fixture repository, exiting 2 with no issue IDs, exiting 124 on `--time` expiry while unapproved or only 1/2 approved, syncing `main` and exiting 0 once 2/2 pending issues are approved on `origin/main`, and exiting 124 then 0 in a non-`main` worktree without merging `origin/main`. | .trackers/z-nile/issues/active/c0560/c0560.md:41-49, .trackers/z-nile/issues/active/c0560/c0560.md:55-57, .trackers/z-nile/issues/active/c0560/c0560.md:120 | .trackers/z-nile/issues/active/c0560/check.sh:14 (runs `poll-fixture.spec.luau`: `fails closed on empty ids, waits until all pending issues pass, and keeps worktrees unmerged`) | none |
| c0560:AC4: Existing promoted, tooling, and meta doc specs covering `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md` remain green. | .trackers/z-nile/issues/active/c0560/c0560.md:35, .trackers/z-nile/issues/active/c0560/c0560.md:40, .trackers/z-nile/issues/active/c0560/c0560.md:99-106, .trackers/z-nile/issues/active/c0560/c0560.md:121 | .trackers/z-nile/issues/active/c0560/check.sh:16, z-nile/tests/tooling/ruling-wording.spec.luau:37, z-nile/tests/tooling/ruling-wording.spec.luau:55 | none |
| c0560:AC5: none | .trackers/z-nile/issues/active/c0560/c0560.md:123-124 (vacuous: empty Judged criteria list, not a claim; derived from `none`) | .trackers/z-nile/issues/active/c0560/check.sh:27 (vacuous: empty Judged criteria list, no Judged check to run) | none |
| c0560:AC6: none | .trackers/z-nile/issues/active/c0560/c0560.md:126-127 (vacuous: empty Observed criteria list, not a claim; derived from `none`) | .trackers/z-nile/issues/active/c0560/check.sh:27 (vacuous: empty Observed criteria list, no Observed step to run) | none |

## Source files

| file | claims |
|---|---|
