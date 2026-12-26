# Harvest: f0420

- design-review-001 F1 (erred z-design): one-off: keeping legacy Luau acceptance spec on a redesigned Go ticket caused banned fence token and dead pre-c0524 path failures; ported to Go `workers_live_test.go` and verified 7/7 pass
- design-review-001 F2 (erred z-design): one-off: planned usage strings would have changed pins in c0546/c0523/c0594 specs; kept error usage strings backward-compatible and documented new flags in help and SKILL.md
- design-review-001 F3 (erred z-design): one-off: missed `trackerindex` and `workread.readHolders` duplicate parsers and multi-base `RaftBase`/`BuildBase`/`merge-tree` details; consolidated on `trackerfmt.ParseReadyTrailers` and updated all consumers
- design-review-001 F4 (erred z-design): one-off: `--cli none` vs `activityOf["ready"]`, `cli.ParseFlags` boolean entries, `[workers]` in `allowedModelsTables`, and `work release` details fixed in design
- design-review-001 F5 (erred z-design): one-off: `work wait` must bypass `RunLiveBin`'s 2 s budget and `work run` needs explicit stand-in/check-mode guard contract; specified in design
- design-review-001 F6 (erred z-design): one-off: `issueAnswer` needed closure-scoped clustering wired and `Host:` helper/regex aligned across writer and reader
- design-review-001 F7 (erred z-design): one-off: `delta_test.go` needed `idea-review-001.md`, `check "..."` lines, finished layer + final review in `TestAC4`, and tighter non-vacuous assertions across AC1/3/5/8/9/10/11
- design-review-001 F8 (erred z-design): one-off: `explainer.html` was scheduled after design fixes so its contract hash matches final `f0420.md`
- design-review-002 F1 (erred z-design): one-off: fixture `check.sh` in `delta_test.go` lacked `check()` helper and `TestAC4` called `zn finish`; fixed and verified `done` prints `not landed` against real `zn`
- design-review-002 F2 (erred z-design): one-off: `explainer.html` carried `origin/main`'s contract hash instead of the staged folder's; recomputed and verified exit 0 on an isolated copy of the staged folder
- design-review-002 F3 (erred z-design): one-off: `workers_live_test.go` port weakened AC42 and omitted AC45's default-folder refusal; restored all three AC42 clauses, added AC45 refusal under `ZN_BOUNDED_DEADLINE`, and updated stale refs in `f0420.md`
- design-review-002 F4 (erred z-design): one-off: `check.sh` called `ensure_zn` inside `ac.sh`'s command-substitution subshell; moved single `ensure_bins` build to top level guarded by `AC_LIST`
