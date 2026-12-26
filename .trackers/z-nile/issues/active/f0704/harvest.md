# Harvest: f0704

- design-review-001 F1 (erred z-design): one-off: live Go suite `porttest` and tooling spec `stack-land.spec.luau` were overlooked during the override audit (which checked only `tests/acceptance/`); both are now in `Touched modules` and `Implementation steps`.
- design-review-001 F2 (erred z-design): z-design/run-the-other-rafts-specs
- design-review-001 F3 (erred z-design): one-off: missed that `rework --stage design` reuses `HashContract` for open/closed detection; fixed by keeping `BuildDesignReworkContract` on `DisplayHeads()` separately from approval hashing.
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: `cleanEnv()` used blanket `GIT_*`/`PICKMAN_*` prefix drops instead of the explicit step-variable drop map; fixed to match `f0690/distributed_test.go`.
- design-review-001 F5 (erred zz-test, upstream z-design): one-off: AC2 lacked pre-edit check and trailing period, and AC4 pinned an unrelated `trackerindex` test name while missing `## Test plan`; fixed via exact check and black-box `zn board` `approvals.json` assertion.
- design-review-001 F6 (erred z-design): one-off: stub-fixture sanity check (`c0665`) was not run before Round 1 review; executed and recorded as E7.
- design-review-001 F7 (erred z-design): one-off: `explainer.html` was deferred until after Round 1; now generated and passing `./zn explain f0704`.
- design-review-002 F1 (erred z-design): one-off: `ResealRework` needed separate old/new hash pairs for `idea` vs `design` plus pre-rewrite capture in `keeprecords.go`, `designHash` retention in `preparePendingItem`/`publishPending`, and `"", true` in `workread.go:1116`.
- design-review-002 F2 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- review-001 F1 (erred z-design, upstream zz-review): z-design/run-the-other-rafts-specs
- review-001 F2 (erred zz-execute, upstream z-design): one-off: `BacklogReworkAt` passed unfiltered `promoted` files via `ReadyCheckSpecs` to `BuildDesignReworkContract` instead of sharing `query.PartsOf`'s `.spec.luau` filter via `query.DesignReworkPartsOf`.
- review-001 F3 (erred zz-execute): one-off: `approve/place.go` added a duplicate `designHashInTree` filesystem walk swallowing read errors instead of extracting `collectContractInputs` / `query.CollectContracts` in `query/guesses.go`.
- questions.md Q1 (erred z-design, upstream zz-review): z-design/run-the-other-rafts-specs
