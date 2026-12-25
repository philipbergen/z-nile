# Trace: R0477

Commit: 388020afd3cc6847982b7ec17afe23a750068e95

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0766:P1: Nineteen promoted acceptance test files and eight `c0594` golden files under `z-nile/tests/acceptance/` either edit `## Design`/`## Test plan` expecting approval invalidation or duplicate/hardcode the five-section approval contract hash (`Problem`, `Solution`, `Design`, `Acceptance criteria`, `Test plan`) instead of computing it through `trackerfmt.BuildContract` / `sealcore.contractHash`. | .trackers/z-nile/issues/active/c0766/c0766.md:48 | .trackers/z-nile/issues/active/c0766/check.sh:59 | z-nile/tests/lib/sealcore.luau:229 |
| c0766:P2: Because `f0704` performs a pure cutover to the three-section approval contract hash (`Problem`, `Solution`, `Acceptance criteria`) with zero legacy five-section fallback (owner ruling Q1-1 + Q2-2, 2026-12-24), those promoted specs break when `f0704` lands unless narrowed first. | .trackers/z-nile/issues/active/c0766/c0766.md:48 | .trackers/z-nile/issues/active/c0766/check.sh:65 | z-nile/go/internal/porttest/port_golden_test.go:1408 |
| c0766:S1: Narrow the three promoted acceptance tests that edit `## Design` or `## Test plan` to test approval invalidation (`z-nile/tests/acceptance/f0618/ac3_approve_test.go`, `z-nile/tests/acceptance/f0690/distributed_test.go`, and `z-nile/tests/acceptance/c0283/approve.spec.luau`) so they edit `## Solution` (or `## Problem`) instead, preserving the exact invalidation behavior under both 5-section and 3-section contracts. | .trackers/z-nile/issues/active/c0766/c0766.md:78 | .trackers/z-nile/issues/active/c0766/check.sh:61 | z-nile/tests/acceptance/f0618/ac3_approve_test.go:201 |
| c0766:S2: Update the remaining sixteen promoted test files (`c0283/active-layer.spec.luau`, `c0523/commit-finish-restack-salvage-done.spec.luau`, `c0523/parity-cmds.spec.luau`, `c0546/cli-parity.spec.luau`, `c0546/guesses-and-rounds.spec.luau`, `c0594/port_cases_test.go`, `d0487/restack_test.go`, `d0759/restack_test.go`, `f0465/pre-code-ready.spec.luau`, `f0465/pre-code-work.spec.luau`, `f0465/rework-code.spec.luau`, `f0465/rework-design-idea.spec.luau`, `f0465/rework-guards.spec.luau`, `f0512/approve_autoland_test.go`, `f0598/wait_test.go`, `f0709/batch_test.go`) to compute `approval.md` and `explainer.html` contract digests dynamically via `trackerfmt.BuildContract`/`trackerfmt.HashContract` (Go) or `sealcore` (Luau) instead of hardcoding the five-section list, and normalize the 12-hex contract digest token in the eight `c0594/golden-*.txt` files (`golden-approve__apply.txt`, `golden-approve__publish.txt`, `golden-approve__records.txt`, `golden-dispatch__chain-ready.txt`, `golden-dispatch__flushes-a-run-row.txt`, `golden-dispatch__other-review-modes.txt`, `golden-dispatch__rafting-gate.txt`, `golden-work__takes-a-ready-raft.txt`) so the entire promoted suite stays green both before and after `f0704` lands. | .trackers/z-nile/issues/active/c0766/c0766.md:107 | .trackers/z-nile/issues/active/c0766/check.sh:59 | z-nile/go/internal/porttest/port_cases_test.go:64 |
| c0766:AC1: All 19 hash-building promoted acceptance test files and `go/internal/porttest/port_cases_test.go` derive contract headings dynamically via `trackerfmt/contract.go` or `sealcore` (`query.BuildContract`/`query.HashContract` in `c0546/guesses-and-rounds.spec.luau`) with zero hardcoded 5-section heading lists or `c0546` SHA-256 digests. | .trackers/z-nile/issues/active/c0766/c0766.md:51 | .trackers/z-nile/issues/active/c0766/check.sh:59 | z-nile/tests/lib/sealcore.luau:229 |
| c0766:AC2: The 6 invalidation/drift tests (including `f0465/approve-apply-rework.spec.luau`) mutate `## Solution` instead of `## Design` or `## Test plan`, `c0283/approve.spec.luau` preserves the `"contract.hash("` anchor, all 8 `c0594` and 8 `porttest` golden files mask the 12-hex contract digest as `contract <CONTRACT12>`, and both `port_golden_test.go` and `port_cases_test.go` twins stay byte-identical with `portContractDigest` and `c0716`'s `portIdeaHint` intact. | .trackers/z-nile/issues/active/c0766/c0766.md:122 | .trackers/z-nile/issues/active/c0766/check.sh:61 | z-nile/go/internal/porttest/port_golden_test.go:1408 |
| c0766:AC3: Production 5-section hashing (`trackerfmt/contract.go` and `sealcore.luau`) remains untouched and all affected Go/Luau suites plus `c0369/docs.spec.luau` and `c0716/narrowed.spec.luau` pass on current `main` (with `ZN_LUAU_SPECS=run` and `gofmt -l` clean). | .trackers/z-nile/issues/active/c0766/c0766.md:51 | .trackers/z-nile/issues/active/c0766/check.sh:63 | z-nile/tests/lib/sealcore.luau:293 |
| c0766:AC4: Simulating `f0704`'s 3-section `contractHeads` cutover in a throwaway copy passes `TestPortGolden/approve/records`, `TestPortGolden/approve/apply`, and `TestF0618AC3_ApproveStalePendingRef`. | .trackers/z-nile/issues/active/c0766/c0766.md:107 | .trackers/z-nile/issues/active/c0766/check.sh:65 | z-nile/tests/acceptance/f0618/ac3_approve_test.go:68 |
| c0766:AC5: none | .trackers/z-nile/issues/active/c0766/c0766.md:285 | .trackers/z-nile/issues/active/c0766/check.sh:59 | z-nile/tests/lib/sealcore.luau:229 |
| c0766:AC6: none | .trackers/z-nile/issues/active/c0766/c0766.md:288 | .trackers/z-nile/issues/active/c0766/check.sh:59 | z-nile/tests/lib/sealcore.luau:229 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_cases_test.go | c0766:AC1, c0766:AC2, c0766:AC4 |
| z-nile/go/internal/porttest/port_golden_test.go | c0766:AC2, c0766:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt | c0766:AC2, c0766:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt | c0766:AC2 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt | c0766:AC2, c0766:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-ready.txt | c0766:AC2 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__flushes-a-run-row.txt | c0766:AC2 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | c0766:AC2 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__rafting-gate.txt | c0766:AC2 |
| z-nile/go/internal/porttest/testdata/port/golden-work__takes-a-ready-raft.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-approve__apply.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-approve__publish.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-approve__records.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-ready.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-dispatch__flushes-a-run-row.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-dispatch__other-review-modes.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-dispatch__rafting-gate.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/golden-work__takes-a-ready-raft.txt | c0766:AC2 |
| z-nile/tests/acceptance/c0594/port_cases_test.go | c0766:AC1, c0766:AC2 |
| z-nile/tests/acceptance/c0594/port_golden_test.go | c0766:AC2 |
| z-nile/tests/acceptance/d0487/restack_test.go | c0766:AC1 |
| z-nile/tests/acceptance/d0759/restack_test.go | c0766:AC1 |
| z-nile/tests/acceptance/f0512/approve_autoland_test.go | c0766:AC1 |
| z-nile/tests/acceptance/f0598/wait_test.go | c0766:AC1 |
| z-nile/tests/acceptance/f0618/ac3_approve_test.go | c0766:AC1, c0766:AC2, c0766:AC4 |
| z-nile/tests/acceptance/f0690/distributed_test.go | c0766:AC1, c0766:AC2 |
| z-nile/tests/acceptance/f0709/batch_test.go | c0766:AC1 |
| z-nile/tests/lib/sealcore.luau | c0766:AC1, c0766:AC3 |
