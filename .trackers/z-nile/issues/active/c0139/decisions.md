# decisions

## D1 | design | 2026-12-27 | Drop retired c0115 Luau scripts and redesign in Go
- Trigger: choice
- Choice: Build the conflict guard purely in Go (internal/conflicts, cmd/zn, internal/cmd/audit) and leave done/c0115/experiments/*.luau untouched
- Alternatives: Keep c0115 scripts with an early conflict check before broken imports | Port both one-off scripts to Go or close c0139
- Pros: Follows Go-only tooling rule (f0512) and zn reach-check; keeps change small and tests live code only
- Cons: Drops literal c0115 scripts from scope, authorized by owner Scope decision (2026-12-26)
- Ref: none

## D2 | design | 2026-12-27 | Ignore standalone ======= lines in marker detection
- Trigger: assumption
- Choice: Require a line starting with '<<<<<<< ' followed later by a line starting with '>>>>>>> '; ignore standalone '=======' lines
- Alternatives: Also treat standalone '=======' lines as conflict markers
- Pros: Avoids false positives on Markdown heading underlines made of seven equals signs
- Cons: Does not flag a truncated conflict that lost its opener and closer
- Ref: none

## D3 | design | 2026-12-27 | Allow reap and restack --abort mid-merge
- Trigger: choice
- Choice: Include reap (process cleanup) and restack --abort (rollback) in conflictOk; refuse restack --continue and --cascade
- Alternatives: Refuse all restack and reap forms whenever conflicts exist
- Pros: Prevents leaked processes during conflicted sessions and lets users abort a conflicted restack with zn
- Cons: Adds one extra form-gated rule to conflictOk
- Ref: none

## D4 | design | 2026-12-27 | Keep audit conflict scan outside RunAuditTree
- Trigger: choice
- Choice: Call RunConflicts from audit.Run alongside RunTributaries and RunPlans instead of changing RunAuditTree
- Alternatives: Add conflict scanning directly into RunAuditTree
- Pros: Keeps RunAuditTree pure over in-memory Tree and preserves TestRunAuditTreeMatchesRunAuditAndHandlesEdgeCases
- Cons: Pure Tree callers outside audit.Run do not run disk/git conflict scanning
- Ref: none
