## 2026-12-24, c0132, step

### Decided and why
- Built the Design as written (REAPER report, PICKMAN_REAP_TOP, fencerules entry, zz-test Sweeper bullet). No deviation.
- Stopped before `./zn finish`: AC7 cannot run in a dispatched step (the dispatcher starts the model under `sandbox-exec`,
  `z-nile/go/internal/modelstep/runner.go:434`, and macOS cannot nest sandboxes). Guess G2 withdraws G1.

### Done and left
- Done: code committed on R0440/1/c0132; `./zn check c0132` 6/7 (AC1-AC6); six at-risk specs 53/0 with ZN_LUAU_SPECS=1.
- Left: AC7 and `./zn finish c0132` outside any sandbox; then trace skeleton, final review, done.
- `z-nile/check.sh --affected` is red here in `go test` only; the same 12 cases fail on a clone of origin/main here.

### Key files
- `z-nile/tests/lib/fence.luau` (REAPER), `z-nile/tests/lib/fencerules.luau`, `z-nile/skills/zz-test/SKILL.md`

### Tried and failed
- `./zn check c0132` with the Bash tool's sandbox override off: AC7 still "already inside a sandbox".

## 2026-12-26, c0132, step

### Decided and why
- Owner ran `./zn finish c0132` (`69f8cdbb1d`); `trace-001.md` and `final-review-001.md` (`Verdict: approve`, 0 findings) passed and were pushed at `7fa6e27dda`.
- Main checkout's `./zn approve c0132` requires `.trackers/z-nile/issues/active/c0132/explainer.html` matching the post-`f0704` (`R0494`) 3-section contract hash `c60cf463aaae79c5de864b0e8bd21dce23c042a9b725b76ccf6710d81fc87ac3`.

### Done and left
- Done: build, `zn finish`, `trace-001.md`, `final-review-001.md` (`approve`).
- Left (ONLY action for this run — do NOT re-run `zn finish`, `final-review`, or `zn done --stage`):
  1. Read `/Users/philipbergen/code/pickman/z-nile/templates/explainer.html` and write `.trackers/z-nile/issues/active/c0132/explainer.html` for `c0132` ("Sweeper killed under load": `fence.luau`, `fencerules.luau`, `zz-test/SKILL.md`, plus guesses G1/G2 in `#choices`) with `<meta name="zn-contract" content="c60cf463aaae79c5de864b0e8bd21dce23c042a9b725b76ccf6710d81fc87ac3">`.
  2. Verify `/Users/philipbergen/code/pickman/.cache/bin/zn explain c0132` exits `0` (`ok`).
  3. Commit both `explainer.html` and this `handoff.md` via `./zn commit -m "R0440: add c0132 explainer" --phase deliver`, push `origin R0440/1/c0132`, and stop cleanly for owner `./zn approve c0132`.

### Key files
- `/Users/philipbergen/code/pickman/z-nile/templates/explainer.html`, `.trackers/z-nile/issues/active/c0132/explainer.html`

### Tried and failed
- Running `./zn done R0440 --stage` inside sandbox (fails on nested sandbox-exec and is unnecessary before owner approval).
