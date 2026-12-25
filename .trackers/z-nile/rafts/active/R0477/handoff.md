## 2026-12-24, c0766, step

### Decided and why
- Kept production 5-section contract hashing (`trackerfmt/contract.go` and `sealcore.luau`'s `CONTRACT_HEADS`) untouched per `c0766` Non-goals.
- Exported `sealcore.contractHash` and `sealcore.approvalRecord` from `z-nile/tests/lib/sealcore.luau`, using `(nil :: any)` when clearing `parts.risk` to satisfy strict Luau (`luau-lsp analyze`).
- Updated `z-nile/tests/acceptance/c0283/active-layer.spec.luau:157` to accept `complete` or `finished` from `./zn stack`: `c0248` (`6fbe78aa36`) makes `ready` stamp `layers: reviewed` and prints `complete` (which strictly implies `FinishStamp` ok) for non-risky finished layers; the spec was stale while `luau_specs` was suspended. Recorded as `D3` in `decisions.md` and in `c0766.md` Verification log.
- Stopped at `questions.md` because `./zn finish c0766` cannot finish its watch-map Luau spec step inside this sandbox (`cannot jail this run (already inside a sandbox, and macOS can't nest them)` / `results file missing`).

### Done and left
- Done:
  - All 40 `Touched modules` edited and committed on `R0477/1/c0766` (PR #1614).
  - `c0766/check.sh`: 4/4 criteria passed (`AC1`, `AC2`, `AC3` including `gofmt`, `porttest`, and all 14 Luau specs with `ZN_LUAU_SPECS=run`, `AC4`).
  - `z-nile/check.sh --static`: `GATE PASSED (static)` (`stylua`, `selene`, `luau-lsp`, `skills`, `doctor --parity`, `gofmt`, `go vet`, all 33 Go test packages including `modtest` and `porttest`, `znlive`, `zn`).
  - `port_cases_test.go` and `port_golden_test.go` twins verified byte-identical via `cmp`.
  - `c0766.md` Verification log updated; `decisions.md` updated with `D3`.
  - All 12 watch-map Luau specs printed `PASS` in the first `./zn finish c0766` run (`task-167`).
- Left:
  - Run `./zn finish c0766` outside the nested macOS sandbox (or with a runner that can execute `fence.preflightJail`), then run Phase 3–5 (`trace.md`, final review, `./zn done R0477`).

### Key files
- `z-nile/tests/lib/sealcore.luau`
- `z-nile/tests/acceptance/c0283/active-layer.spec.luau`
- `z-nile/tests/acceptance/c0283/approve.spec.luau`
- `z-nile/tests/acceptance/c0546/cli-parity.spec.luau`
- `z-nile/tests/acceptance/c0546/guesses-and-rounds.spec.luau`
- `z-nile/tests/acceptance/c0594/port_cases_test.go` (and `go/internal/porttest/port_cases_test.go`)
- `z-nile/tests/acceptance/c0594/port_golden_test.go` (and `go/internal/porttest/port_golden_test.go`)
- `z-nile/tests/acceptance/f0465/approve-apply-rework.spec.luau`
- `z-nile/tests/acceptance/f0618/ac3_approve_test.go`
- `z-nile/tests/acceptance/f0690/distributed_test.go`
- `.trackers/z-nile/issues/active/c0766/c0766.md`
- `.trackers/z-nile/issues/active/c0766/decisions.md`

### Tried and failed
- `./zn finish c0766` (`task-159`): failed on 2 `luau-lsp` strict-mode errors in `sealcore.luau` (`string?` assigned to `string` map value) — fixed and committed.
- `./zn finish c0766` (`task-167`): `check.sh` 4/4 PASS, `GATE PASSED (static)`, all 5 guard specs PASS, all 12 watch-map Luau specs printed `PASS`, then `specs.go` exited with `results file missing` / `c0766: a spec the watch map selects is red`.
- `./zn finish c0766` (`task-193`): `item-check` hit proof cache, `GATE PASSED (static)`, `c0193/tree.spec.luau` hit spec cache (`5 passed, 0 failed`), then the watch-map Luau run failed with `cannot jail this run (already inside a sandbox, and macOS can't nest them)` and `results file missing`.
- `cd z-nile && lune run tests/run -- tests/acceptance/c0193/tree.spec.luau`: failed with the same `cannot jail this run` error.
