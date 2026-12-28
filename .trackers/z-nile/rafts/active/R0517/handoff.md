# Handoff: R0517

## 2026-12-26, c0139, step

### Decided and why
- `R0517` (`c0139`) passed `final-review-001.md` (`Verdict: approve`, `Acceptance audit: c0139 pass`), `trace-001.md` (`ok: R0517`), and `./zn done R0517 --stage` (`3933203741`).
- Build guess `G1` (`guesses.md`) updated the contract hash from `04b34352f530` to `b565df8a7031242807fb3634f139d72bbcab4d10591c98fd25a646e247ddcee1`, so `.trackers/z-nile/issues/active/c0139/explainer.html` needs its contract hash updated (and a brief `G1` bullet added to `#choices`) before owner `./zn approve c0139`.

### Done and left
- Done: implementation, `zn finish c0139`, `trace-001.md`, `final-review-001.md` (`approve`), `staged.md` (`3933203741`).
- Left (ONLY action for this run — do NOT re-run `zn finish`, `final-review`, or `zn done --stage`, because `explainer.html` is in `postIssueFileRe`):
  1. Edit `.trackers/z-nile/issues/active/c0139/explainer.html`: update `<meta name="zn-contract" content="...">` to `b565df8a7031242807fb3634f139d72bbcab4d10591c98fd25a646e247ddcee1` and add a concise bullet for build guess `G1` (`ZN_LAUNCHER_TOP=plain` in `acceptance/conflicts_test.go:454` `cleanEnv`, audited `pass`) in `#choices`.
  2. Verify `./zn explain c0139` exits `0` (`ok`).
  3. Commit both `explainer.html` and this `handoff.md` via `./zn commit -m "R0517: refresh c0139 explainer for build guess G1" --phase deliver`, push `origin R0517/1/c0139`, and stop cleanly for owner `./zn approve c0139`.

### Key files
- `.trackers/z-nile/issues/active/c0139/explainer.html`
- `.trackers/z-nile/issues/active/c0139/guesses.md`

### Tried and failed
- none
