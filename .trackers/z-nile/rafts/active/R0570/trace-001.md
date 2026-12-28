# Trace: R0570

Commit: b5fce4fbd0e4ad628f26b04694ece2527c659b91

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0823:P1: Status updates and approval-monitor re-armed log lines frequently say "waiting on approval" without repeating the exact copy-pasteable `./zn approve <id>...` command, forcing the owner to scroll back or ask for it. | .trackers/z-nile/issues/active/c0823/c0823.md:44 | .trackers/z-nile/issues/active/c0823/check.sh:54 | none |
| c0823:S1: Update `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md` (`## Approval monitor on wait`) so every status update, wait message, and approval-monitor re-armed log line emitted while any issue awaits owner approval writes out the exact single-line `./zn approve <id1> [<id2> ...]` command (keeping lines short enough to copy-paste cleanly without wrapping). | .trackers/z-nile/issues/active/c0823/c0823.md:46 | .trackers/z-nile/issues/active/c0823/check.sh:54 | none |
| c0823:AC1: `AGENTS.md` (`**Approval monitor on wait:**`) and `z-nile/skills/zz-rules/SKILL.md` (`## Approval monitor on wait`) instruct agents to repeat the exact single-line `./zn approve <id1> [<id2> ...]` command in every status update, wait message, and approval-monitor re-armed log line while any issue awaits owner approval, preserving the canonical fenced monitor command, section/paragraph ordering, and safety fences. | .trackers/z-nile/issues/active/c0823/c0823.md:57 | .trackers/z-nile/issues/active/c0823/check.sh:54 | none |
| c0823:AC2: Existing `AGENTS.md` and `zz-rules/SKILL.md` promoted and affected tooling doc specs (`c0692/docs_test.go`, `f0598/wait_test.go` `TestF0598AC6_DocsUpdated`, `c0476/agents-md.spec.luau`, `c0560/docs.spec.luau`, `c0585/docs.spec.luau`, `rounds-skills.spec.luau`, `ruling-wording.spec.luau`) stay green. | .trackers/z-nile/issues/active/c0823/c0823.md:60 | .trackers/z-nile/issues/active/c0823/check.sh:55 | none |

## Source files

| file | claims |
|---|---|
