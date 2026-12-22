# Harvest: f0706

- design-review-001 F1 (erred z-design): one-off: missed `trackerstate.VetWatchNetCommit` and `watchcmd/budget.go` call site of `n.write` when designing `watch-net` outcome writes
- design-review-001 F2 (erred z-design): one-off: Design Rule 7 contradicted AC1's orphan handling and E4 stopped at compile/vet instead of runtime checks
- design-review-001 F3 (erred z-design): one-off: AC2/AC3/AC6 skipped `cmd/zn` dispatch, `RunNet`, and `origin/main` `settings.toml` wiring
- design-review-001 F4 (erred z-design): one-off: `watch-net` passed tip `head` instead of walking `prevPassed..head` for the newest qualifying commit
- design-review-001 F5 (erred z-design): one-off: omitted member `review-NNN.md`, item-qualified finding IDs, `%B` body parsing, and partial-bind rules
- design-review-001 F6 (erred z-design): one-off: `QualifyingPath` did not exclude `watch.txt`/`*.watch.txt`, `watch-net:`, and `tracker: compact` commits
- design-review-001 F7 (erred z-design): one-off: forgot `z-nile/tests/tooling/live-cli.watch.txt` required by `TestLiveSpecsWatchEveryGoSource`
- design-review-001 F8 (erred z-design): one-off: refusal cases omitted rule anchor assertions, state immutability checks, and pushing `noFindSHA` to `origin/main`
- design-review-001 F9 (erred z-design): one-off: omitted exact Go struct/constant declarations and serialization/CLI output defaults in Design
- design-review-002 F1 (erred z-design, upstream zz-review): one-off: rewritten `acceptance/outcome_cmd_test.go` omitted an initial `init` commit so `qualSHA` was a root commit
- design-review-002 F2 (erred z-design, upstream zz-review): one-off: `acceptance/outcome_cmd_test.go` asserted `"main checkout"` instead of `cli.RefuseInMainCheckout`'s `"worktree"` anchor
- design-review-002 F3 (erred z-design): one-off: E4 stopped at compile+vet instead of running fixture/existing-helper probes at runtime; running them also caught missing `[tracker] mode = "in-repo"` in `outcomefacts_test.go`
