# Harvest

- design-review-001 F1 (erred z-design): one-off: omitted `finish.go`'s `!readyRec.Lands` `ApprovalRefusal` check and reversed approval order in AC1 fixture (related: zz-test/a-test-must-fail-with-the-feature-deleted)
- design-review-001 F2 (erred z-design): one-off: did not bind post-approval edits to unhashed `*_test.go` acceptance files or test unapproved refusal in AC1 (related: zz-arch/records-cover-what-was-reviewed)
- design-review-001 F3 (erred z-design): z-design/one-reader-for-equal-views
- design-review-001 F4 (erred z-design): one-off: conflated `AllMemberIDs` with `TargetIDs` and left `tipRef` `gitx.Reader` reads implicit in `CollectAcceptanceSummary`
- design-review-001 F5 (erred z-design): one-off: duplicated `checkdesign.OverridesOf` without multi-line sub-bullets and omitted case-variant and `D`+`A` mode checks in `AcceptanceDiff`
- design-review-001 F6 (erred z-design): z-design/split-term-every-reader
- design-review-001 F7 (erred z-design): one-off: AC2 baseline silence check used substring negation on `guesses` alone instead of exact single-line assertions on `guesses` and `approve --check`
- design-review-002 F1 (erred z-design): z-design/a-gate-names-where-its-fix-is-committed
- design-review-002 F2 (erred z-design): z-design/new-refusals-reach-every-caller
- design-review-002 F3 (erred z-design): one-off: `CollectAcceptanceSummary` passed unfiltered multi-member raft diffs with single-issue `TargetIDs` instead of filtering per-issue summaries to `issue.ID`
- design-review-002 F4 (erred z-design): one-off: specified stdout writes inside `approve.checkOne`, which runs concurrently in `checkBatch` instead of returning `extra []string`
- review-001 F1 (erred zz-execute, upstream z-design): one-off: adaptation summary printed after confirm prompt and lacked mid-prompt acceptance dirty check
- review-001 F2 (erred zz-arch, upstream z-design): one-off: git/read errors in acceptance audit guards swallowed instead of failing closed
- review-001 F3 (erred zz-execute, upstream z-design): one-off: CollectAcceptanceSummary called on backlog prep branches without StateActive guard
- review-001 F4 (erred zz-execute, upstream z-design): one-off: stale local backlog paths, checked-out HEAD vs topLayer, and hardcoded minRound=1 in CollectAcceptanceSummary callers
- review-001 F5 (erred zz-execute): zz-execute/a-pure-case-does-not-prove-the-command
