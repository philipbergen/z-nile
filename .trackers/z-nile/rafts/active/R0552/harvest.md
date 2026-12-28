# Harvest: R0552

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: pause state wiring in internal/cmd/work was missed during initial build
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: QF.open toggle and river-card stale claim badges were omitted during initial build
- final-review-001 F3 (erred zz-execute): one-off: BuildQueueFacts passed unmerged in instead of baseIn to Queue
- final-review-001 F4 (erred zz-execute, upstream zz-arch): one-off: focused unit tests for edge/security boundaries and savePausedState error return were omitted during initial build
- final-review-001 F5 (erred zz-execute): one-off: duplicate paint calls, redundant RefreshQueue, and two unused helpers
- final-review-002 F1 (erred zz-execute): one-off: skipCategory checked owner before paused, misclassifying paused by owner
- final-review-002 F2 (erred zz-execute): one-off: new web unit tests omitted Handler.Addr and req.Host required by DNS-rebinding guard
- final-review-002 F3 (erred zz-execute): one-off: river-card claim-release click was shadowed by .gv-node handler and refreshQueueFacts did not repaint river cards
- final-review-002 F4 (erred zz-execute): one-off: final-review-001 fixes landed after finish commit 1dc733aeba without re-running zn finish because outer sandbox blocks signal-jail
