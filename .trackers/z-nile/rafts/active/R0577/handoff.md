## 2026-12-27, c0436, step

### Decided and why
- Kept stored dispatch step keys (`z-ticket`, `z-run`) unchanged while updating the 5 explicit user-facing message templates (`steps.go`, `chain.go`, `step.go`, `exchange.go`), matching Q3=C.
- Added `board.ClosedItem` and `Model.Closed` populated from `r.dropped` instead of altering `livefacts.Dropped`, keeping `unitsfacts.go` unaffected.
- Added collapsible `#closed-items` section in `board.html` rendered from `model.closed` with neutral `.s-closed` CSS (zero purple), renamed `GROUP_LABEL.done` to `"Landed"`, kept `COLUMN_LABEL.ready` as `"Ready"`.
- Aligned `README.html` Status row/legend with Q1=C and added `## The seven stages` table plus terminal `closed` to `zz-rules/SKILL.md`.
- Did not edit sequestered `c0436/check.sh` or bypass `pickman_signal_jail` when it refused nested `sandbox-exec` under Antigravity's outer sandbox (same E3 documented in `c0436.md`).

### Done and left
- Done and committed on `R0577/1/c0436` (draft PR #1739):
  - All production code, unit tests, and 10 golden files (`porttest` + `c0594`).
  - `board.html`, `README.html`, `zz-rules/SKILL.md`, and `c0436.md` Verification log.
  - Verified directly: `gofmt`, `go vet ./...`, Go tests for `dispatch`, `cmd/dispatch`, `cmd/board`, `cmd/skills`, `cmd/lessons` (PASS); `TestPortGolden/dispatch/*` (25/25 PASS); `stage_names_test.go` AC1–AC3 (3/3 PASS in `4.014s`); `zn promote-check R0577` (PASS).
- Left:
  - Run `zn finish c0436` outside Antigravity's outer sandbox (where `pickman_signal_jail` can run `sandbox-exec`).
  - Generate and commit `trace.md`, run final adversarial review (`zz-review` final mode), confirm harvest, and land with `zn done R0577`.

### Key files
- `z-nile/go/internal/dispatch/steps.go`, `chain.go`
- `z-nile/go/internal/cmd/dispatch/step.go`, `exchange.go`, `run_test.go`
- `z-nile/go/internal/cmd/board/model.go`, `collect.go`, `board_test.go`
- `z-nile/go/internal/porttest/testdata/port/golden-dispatch__*.txt` (5 files)
- `z-nile/tests/acceptance/c0594/golden-dispatch__*.txt` (5 files)
- `z-nile/templates/board.html`, `z-nile/README.html`, `z-nile/skills/zz-rules/SKILL.md`
- `.trackers/z-nile/issues/active/c0436/c0436.md`

### Tried and failed
- `zn check c0436` and `zn finish c0436` inside Antigravity's outer macOS sandbox both failed AC1–AC3 with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` (AC4 passed `1/4`). Do not retry `zn finish c0436` inside the same nested Antigravity sandbox without running on an unnested host or CLI (such as Claude).

## 2026-12-28, c0436, step

### Decided and why
- Committed final verification log and `trace-001.md` skeleton (`00a4e8e802`), then dispatched `final-review-001` (`gemini-4-neon-medium`).
- Fixed both `final-review-001` findings in `3b53532c4a` (red-first `TestBoardClosedItemsRenderJS` in `board_test.go`, `model.closed.filter(function (it) { return it.project === project; })` in `board.html:386`, moved `## The seven stages` above `## Lifecycle: the directory and the status` in `zz-rules/SKILL.md`).
- Dispatched `final-review-002` (`gemini-4-neon-medium`, delta round 2 of 2): verified both Round 1 code findings closed and all tests green (`board`, `dispatch`, `cmd/dispatch`, `go vet`, `stage_names_test.go` AC1–AC3 in `3.200s`).
- Did not retry `zn finish c0436` inside Antigravity's outer macOS sandbox (same host block as `001-question.md`).

### Done and left
- Done: all code, tests, docs, `final-review-001.md`, `final-refute-001.md`, `final-review-002.md`, `harvest.md`, and `R0577.md` (`## Open to the human`) committed on `R0577/1/c0436`.
- Left:
  - Run `zn finish c0436` from a plain host shell outside Antigravity's nested sandbox to squash `3b53532c4a` into the single finish commit on `R0577/1/c0436` and push it to `origin/R0577/1/c0436`.
  - Regenerate `trace-001.md` via `zn trace R0577`, confirm `zn trace R0577 --check`, resolve the `## Open to the human` entry for `final-review-002 F1`, and land with `zn done R0577`.

### Key files
- `z-nile/templates/board.html:386`
- `z-nile/go/internal/cmd/board/board_test.go:540-681`
- `z-nile/skills/zz-rules/SKILL.md:86-101`
- `.trackers/z-nile/rafts/active/R0577/final-review-001.md`, `final-refute-001.md`, `final-review-002.md`, `harvest.md`, `R0577.md`

### Tried and failed
- `zn trace R0577 --check` fails because fix commit `3b53532c4a` sits above finish commit `dc4d78e505` (must run `zn finish c0436` outside the nested Antigravity sandbox to re-finish).
