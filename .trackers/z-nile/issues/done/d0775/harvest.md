# harvest

- design-review-001 F1 (erred z-design): one-off: missed that non-early raft `*.spec.luau` promotion has no `watch.txt` producer in the pipeline (`finish` is issue-only and `IsPostFinishPath` rejects post-finish `acceptance/` edits), now synthesized via `watchmap.CaptureFolder` in `done.go` and validated in `bindvet.go` and `donevalidate.go`.
- design-review-001 F2 (erred zz-test, upstream z-design): zz-test/a-test-must-fail-with-the-feature-deleted
- design-review-001 F3 (erred z-design): one-off: `promotecheck.go` compared `ZN_BIND_MEMBERS` against all members rather than non-done members and left proof-cache enabled on early/partial runs that omit `*raft`.
- design-review-001 F4 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-001 F5 (erred zz-test, upstream z-design): zz-test/a-test-must-fail-with-the-feature-deleted
- design-review-001 F6 (erred z-design): one-off: rollback dir tracking ran only in the raft block after `git mv`, missing shared-home member creation and failures between `MkdirAll` and `git mv`.
- review-001 F1 (erred z-design, upstream zz-review): one-off: `query.AcceptanceDiff` treats promoting an unpromoted `done/` raft `acceptance/` spec out of `.trackers/` as a sequestered deletion of an unrelated item; added `AcceptanceDiffWithRegistry` allowing only pure `R100` done-item promotions.
- review-001 F2 (erred zz-execute, upstream z-design): one-off: `watchmap.CaptureFolder` non-interference/fallback and two `verifyPromotedPair` synthesized-`watch.txt` negative cases lacked dedicated unit tests; added `capture_test.go` and extended `tree_test.go`.
