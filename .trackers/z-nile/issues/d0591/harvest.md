# Harvest: d0591

- design-review-001 F1 (erred z-design): one-off: `tripwire(before)` checked `after.head` against unvetted `d.guard.fresh` after `vetMain` returned `vetPausedMain`/`vetNetwork`
- design-review-001 F2 (erred z-design): one-off: `begin(st)` would overwrite latched `tripwire`/`paused-main` state with `OutcomeNetwork` and `retry()` return code was omitted from Design
- design-review-001 F3 (erred zz-test, upstream z-design): z-design/refusals-name-a-way-out-that-works
- design-review-001 F4 (erred z-design): one-off: missed promoted spec `f0612/go-parity.spec.luau` calling `d.vetMain()` with `(string, error)` signature
- design-review-001 F5 (erred z-design): one-off: referenced unexported `publish.parseCounters` without adding `publish/guard.go` to Touched modules, under-constrained watch/defect rules, and omitted `repo-fence` dry-run record
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: `ac4_paused_main_test.go` asserted exit 0 for chain-mode `retry` of a fake `z-design` that did not claim `c0010` on `origin/main`
- design-review-002 F2 (erred zz-test, upstream z-design): one-off: `ac3_network_retry_test.go` Part 2 ran `oneStep` (`modeStep`), letting `cmd/dispatch/chain.go:208` mask a missing `top()` `OutcomeNetwork` clear
