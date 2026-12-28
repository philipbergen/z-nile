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

## D5 | implementation | 2026-12-27 | Pass ZN_LAUNCHER_TOP in AC3 non-git audit fixture
- Trigger: guess
- Choice: Pass ZN_LAUNCHER_TOP=plain in cleanEnv on line 453 of acceptance/conflicts_test.go
- Alternatives: Weaken host.Locate rule N8 to allow .trackers without .git | Escalate and block
- Pros: Preserves host.Locate N8 security guard and tests audit.Run -> RunConflicts -> OutsideRepo directly in a non-git dir with conflict markers
- Cons: Requires one build guess (G1) and an Acceptance audit line in final-review-001.md
- Ref: G1

## D6 | implementation | 2026-12-27 | Run checkConflicts inside each wave dispatcher after trace and GuardRepoRoot
- Trigger: choice
- Choice: Invoke checkConflicts after RecordSpecTrace, outsideZNile, and each wave's own GuardRepoRoot check, and allow exact work --ui
- Alternatives: Run GuardRepoRoot and conflicts.Refusal unconditionally at the top of runLocal
- Pros: Preserves exit 2 on bad spec traces, exit 4 outside z-nile, watch-trace exemption from GuardRepoRoot, and read-only work --ui on empty repos
- Cons: Spreads one-line checkConflicts call across 7 dispatchers instead of 1
- Ref: none
