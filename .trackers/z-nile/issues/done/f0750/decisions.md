# decisions

## D1 | implementation | 2026-12-26 | Wait for transient lock/work dirs at AC4 teardown
- Trigger: guess
- Choice: Add a bounded 15s teardown wait in TestF0750AC4 for *.lock and work/run-* to clear before t.TempDir() cleanup
- Alternatives: Leave acceptance test untouched
- Pros: Eliminates RemoveAll directory-not-empty race with detached refresh processes without altering AC invariants
- Cons: Modifies an existing acceptance test file (requires Acceptance audit in final review)
- Ref: G3
