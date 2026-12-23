# Harvest: f0727

- design-review-001 F1 (erred z-design): z-design/results-land-on-every-path
- design-review-001 F2 (erred z-design): one-off: touched-module path normalization across c0141 conventions is specific to concurrent fan-out overlap detection
- design-review-001 F3 (erred z-design): one-off: missed wiring existing work-package edge readers (Scope, DispatchOutcome, LiveSnapshot, LockHeld) and znlive's one-claim-per-worker constraint into the fan-out spec
- design-review-001 F4 (erred z-design): one-off: assumed board.DepUnits included rafted member issues without checking depgraph.go's skip loop
- design-review-001 F5 (erred z-design): one-off: dry-run-only acceptance specs left execution mode, active --on upstream, and all three runtime stop causes untested
- design-review-001 F6 (erred z-design): one-off: assumed --json and --fresh were in cli.ParseFlags defaultBoolFlags without reading flags.go
- design-review-001 F7 (erred z-design): one-off: --dry-run reused fetch-on-cold collect() and hardcoded ./zn without standalone fallback
- design-review-001 F8 (erred z-design): one-off: unguarded empty activity in Capable.Lacks, silent prepared-raftless drop, and coarse ExitGate label
- design-review-002 F1 (erred z-design): one-off: sequestered AC2/AC3 fixtures omitted raft-level check.sh, placed On: in frontmatter instead of tracker: ready trailer, and used concurrency 2 where R0017 outranks R0011
- design-review-002 F2 (erred z-design, upstream zz-review): one-off: AC1 fixture used an incomplete .models.toml that guardutil.Config rejects instead of verifying against the real parser
- design-review-002 F3 (erred z-design): one-off: NormalizeTouchedPaths cleaned entries after the whole-list prefix check and missed failing closed on "."; RunFanoutLoop omitted final transitive isolation for maxWaves == 1
- review-001 F1 (erred zz-execute, upstream z-design): one-off: unknown-path raft skip needed deferred solo fallback to avoid deadlocking active unknown-path rafts
- review-001 F2 (erred zz-execute, upstream z-design): one-off: fanout child execFn used RepoRoot instead of mainRoot when invoked from a linked worktree
- review-001 F3 (erred zz-execute, upstream z-design): one-off: multi-wave execution loop needed (id, kind) completion deduplication and best-effort inter-wave fetch
- review-001 F4 (erred zz-execute, upstream z-design): one-off: unrafted issues with open idea rework needed explicit recapture skip instead of z-design dispatch
- review-001 F5 (erred zz-execute): one-off: wave 1+ error path overwrote res.Isolated after opts.Isolated was reassigned to runtimeStops
- review-001 F6 (erred zz-execute): zz-test/a-test-must-fail-with-the-feature-deleted
