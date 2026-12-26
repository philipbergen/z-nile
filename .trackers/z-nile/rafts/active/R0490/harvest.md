# R0490 harvest

- final-review-001 F1 (erred zz-execute): one-off: missed the `upkeep:` rejection check on `- note` entries and its unit test case while adding `upkeep:` checks to escapes and findings
- final-review-001 F2 (erred zz-execute): one-off: omitted the `active -> backlog` direction check in `stateutil.GuardOptions`'s `ValidateMovedDoc` and unit tests in `raiseguard_test.go`
- final-review-001 F3 (erred zz-execute): one-off: hardcoded `- escape <kind> <n>` as the default hint in `harvestProblemForDirs` when the first uncovered item is a review finding
- final-review-001 F4 (erred zz-execute): one-off: gated `PendingRedesignAt` inside `if any` in `lessons.Load` and left unused `PreparedIssueEscapeProblem` wrapper after switching callers to `PreparedIssueEscapeProblemAt`
- final-review-002 F1 (erred z-design, upstream zz-review): one-off: `c0316` updated `trace.go`'s post-finish allowlists for `<raftDir>/harvest.md` and skill lesson files but omitted the sibling post-finish allowlists in `guardutil.IsPostFinishPath` and `trackerstate.IsPostFinishPath`
