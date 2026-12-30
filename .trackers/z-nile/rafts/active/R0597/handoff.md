## 2026-12-30, c0857, step

### Decided and why
- Narrowed `plan.outbox-rulings` (AC6), `plan.sidepane-openers` and `plan.sidepane-triage` (AC8), and `idea.attach` (AC9) in `z-nile/tests/acceptance/f0630/godview.test.mjs` to accept either the mock marker or live non-empty content without `[data-not-live]`, matching the existing pattern in that file.
- Dropped the `<script data-mock="idea.attach">` assertion at line 145 of `z-nile/tests/acceptance/f0563/godview-ideas.test.mjs`.
- Recomputed the ID-masked SHA-256 digest `G=` in `.trackers/z-nile/issues/done/f0630/check.sh` to `9365db6d428a82963a528fe426420a1a29c5921032aa12d742da2e8b9746c96e`.
- Wrote `z-nile/tests/tooling/narrowed-godview-mock-pins.spec.luau` red-first, committed it red, then applied the edits and formatted with `stylua`.

### Done and left
- Done: all edits for `c0857` committed on `R0597/1/c0857`. `zn check c0857` passes 1/1. `stylua`, `selene`, `luau-lsp`, `skills`, `hooks`, `doctor --parity`, `go format`, `go vet`, and `go build` all pass. `f0630/check.sh` passes 11/12 (AC6, AC8, AC9 and digest check all pass).
- Left: `zn finish c0857` (then `trace.md`, final review, `zn done`).

### Key files
- `z-nile/tests/acceptance/f0630/godview.test.mjs`
- `z-nile/tests/acceptance/f0563/godview-ideas.test.mjs`
- `.trackers/z-nile/issues/done/f0630/check.sh`
- `z-nile/tests/tooling/narrowed-godview-mock-pins.spec.luau`
- `.trackers/z-nile/issues/active/c0857/c0857.md`

### Tried and failed
- `bash .trackers/z-nile/issues/done/f0630/check.sh`: AC3 failed with signal-jailed Go board/livefacts done-since test returning `null` after 127s (unrelated to `c0857`).
- `zn finish c0857` (twice): `preflight static` failed only in `go test (z-nile/go)` on `znile/cmd/znlive` daemon/socket timeout tests (`TestShutdownEndsOpenStreamQuickly`, `TestIdleExitWaitsForOpenStream`, `TestWriteRightAfterShutdown`, `TestAppKeepsItsPortAcrossRestart`, `TestAppServesAndIsIdempotent`), unrelated to `c0857`. Also noted kernel zone `data.kalloc.1024` warning (5.98M / 10M).

## 2026-12-30, c0857, step

### Decided and why
- Ran `zn work next R0597`, which instructed `zn finish c0857`.
- Ran `zn finish c0857`: all checks passed except `go test (z-nile/go)`, which failed immediately with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- Did not bypass `signal-jail` or retry further; escalating via `questions.md`.

### Done and left
- Done: `c0857` edits committed and `zn check c0857` proof-cached green (`718f7977b289`); all other `preflight static` checks pass.
- Left: `zn finish c0857` (from an environment where `signal-jail` / `sandbox-exec` is allowed), then `trace.md`, final review, and `zn done R0597`.

### Key files
- `.trackers/z-nile/rafts/active/R0597/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0597/questions.md`

### Tried and failed
- `zn finish c0857`: failed in `go test (z-nile/go)` with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.

## 2026-12-30, c0857, step

### Decided and why
- Retried `zn finish c0857` without `ZN_TEST_POOL=off` as instructed in `002-answer.md`. `signal-jail` no longer blocked execution.
- Both runs failed only in `go test (z-nile/go)` on unrelated `znile/cmd/znlive` daemon/socket timeout tests (`TestWriteRightAfterShutdown` on run 1; `TestAppPageSwapAndRefusals`, `TestAppServesAndIsIdempotent`, and `TestAppKeepsItsPortAcrossRestart` on run 2).
- Stopped without modifying `z-nile/go/` (outside `c0857` scope) and escalated via `questions.md`.

### Done and left
- Done: `c0857` edits committed; `zn check c0857` proof-cache hit (`718f7977b289`); all non-`znlive` `preflight static` checks pass (`stylua`, `selene`, `luau-lsp`, `skills`, `hooks`, `doctor --parity`, `gofmt`, `go vet`, `modtest`, `repoguards`, `go build`).
- Left: resolve `znile/cmd/znlive` test timeouts (reboot or fix separately), then run `zn finish c0857`, `trace.md`, final review, and `zn done R0597`.

### Key files
- `.trackers/z-nile/rafts/active/R0597/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0597/questions.md`

### Tried and failed
- `zn finish c0857` (run 1, without `ZN_TEST_POOL=off`): `TestWriteRightAfterShutdown` failed after 61.24s (iteration 33, daemon lock held but not answering).
- `zn finish c0857` (run 2, without `ZN_TEST_POOL=off`): `TestAppPageSwapAndRefusals` (8.46s), `TestAppServesAndIsIdempotent` (12.24s), `TestAppKeepsItsPortAcrossRestart` (19.37s) failed with daemon shutdown / unix socket i/o timeout.
- Kernel zone warning persists: `data.kalloc.1024 holds 6064824 elements` (warning 5M, refuse 10M).

## 2026-12-30, c0857, step

### Decided and why
Retried `zn finish c0857` twice after R0599 landed on `origin/main` (per `004-answer.md`), without setting `ZN_TEST_POOL=off`. Stopped after both runs failed in `preflight static` at `go test (z-nile/go)` due to `znlive` pool / `signal-jail` environment errors rather than any test failure in `c0857`.

### Done and left
- Done: `item-check c0857` proof-cache hit (`718f7977b289`); `format`, `lint`, `types`, `skills`, `lessons`, `hooks`, `agents parity`, `go format`, `go vet`, `go build (znlive)`, and `go build (zn)` all passed.
- Left: `zn finish c0857` (blocked at `go test (z-nile/go)`), `zn trace R0597`, final adversarial review, and `zn done R0597`.

### Key files
- `.trackers/z-nile/rafts/active/R0597/handoff.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0597/exchange/004-answer.md`

### Tried and failed
- `zn finish c0857` (run 1, 18s, exit 1): `go test (z-nile/go)` failed with `znlive pool-exec: refused error: context canceled` (5.4s).
- `zn finish c0857` (run 2, 12s, exit 1): `go test (z-nile/go)` failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` (0.8s).
- Kernel zone warning observed on both runs: `data.kalloc.1024` at `6117969` / `6118541` elements (warning 5000000, refuse 10000000).
