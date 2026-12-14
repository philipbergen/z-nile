# Harvest: f0482

- design-review-001 F1 (erred z-design): z-design/quote-other-preps-before-promising
- design-review-001 F2 (erred zz-test, upstream z-design): z-design/confirmations-bind-what-they-confirm
- design-review-001 F3 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-001 F4 (erred z-design): z-design/trace-each-outcome-through-its-consumers
- design-review-001 F5 (erred z-design): one-off: approvewalk.ownerApply design omitted prep-<slug> worktree recording and contractDirty checks already present in approveplace/cmd.approve
- design-review-001 F6 (erred z-design): one-off: appPage AppRoot precedence and named-only --repo test seam were specific to f0480/f0482 livecmd wiring
- design-review-001 F7 (erred z-design): one-off: POST /api/ideas slug grammar, main.luau 200-local cap, and zz-rules row pins are one-off wiring details
- design-review-001 F8 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
- design-review-002 F1 (erred zz-test, upstream z-design): zz-test/pin-call-site-arguments
- design-review-002 F2 (erred zz-test, upstream z-design): z-design/a-ported-design-re-derives-its-predicates
- note owner_token_test.go and post_actions_test.go waited for a socket at sockDir/sock that znlive serve never creates, found by `f0563` design-review-003 finding 1, not by a review of this ticket (erred zz-test): one-off: the daemon binds where.SocketPathIn's zl-uid-hex.sock in --sock-dir or a /tmp path over 100 bytes and names it in stateDir/socket; f0482's AC2 and AC3 had never run past their daemon start, and the tests now poll that pointer from a short sock dir of their own, as f0563's do
- note post_actions_test.go seeded no .gitignore, so its .worktree/ worktrees and .cache/dispatch/ questions left the main checkout dirty and AC3's clean-tree assertion failed for any implementation, found by `f0563` design-review-003 finding 2, not by a review of this ticket (erred zz-test): one-off: the seed commit now carries .gitignore with .cache/ and .worktree/, as the real repository does and as f0563's fixture does
