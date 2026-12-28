# Handoff

## 2026-12-27, f0745, step
### Decided and why
- Fixed `review-001.md` F1, F3, F4, F5, and F6 in `b39e6fd30c` (recorded in `.trackers/z-nile/issues/active/f0745/refute-001.md`).
- Kept `timelineWindow("all")` returning `{ start: -Infinity, end: Infinity, label: "All" }` in `z-nile/app/live.js` while keeping `GV_PRESETS` at its pinned 10 entries, so `layout === "grand-plan" && tl.preset === "all"` includes undated `done` units.
- Escalated `review-001.md` F2 via `questions.md` Q1 instead of editing `z-nile/tests/acceptance/c0821/band_order_narrow_test.go`: `f0745` cannot modify another ticket's promoted acceptance spec outside `Overrides:`.

### Done and left
- Done: all 10 `Touched modules` implemented, unit-tested, and formatted; initial `./zn finish f0745` passed 5/5 ACs + full Go suite + `app page (node)` (`92a7f40d30`); per-layer `review-001.md` completed on `agy/gemini-4-neon-high`; F1, F3, F4, F5, F6 fixed and verified in `b39e6fd30c`.
- Left: (1) Resolve F2 (`c0821/band_order_narrow_test.go:278` asserts pre-`f0745` 5-band `GV_PLACEMENTS` literal) via a chore PR or approved `Overrides:` amendment; (2) Re-run `./zn finish f0745` on `b39e6fd30c` (note: previous finishes needed a retry when host load spiked `TestHotIndexLatency` above 5ms p95); (3) Move/commit `refute-001.md` (draft saved at `z-nile/.cache/refute-001.draft.md`; `./zn commit` enforces Rule 9 requiring `f0745` finished first); (4) Run per-layer `review-002.md` for `f0745`, `trace-001.md`, `final-review-001.md`, and `./zn done R0569`.
- Note: gate warned `data.kalloc.1024` at `5038058` elements (warning `5000000`, refuse `10000000`).

### Key files
- `z-nile/app/live.js`
- `z-nile/app/index.html`
- `z-nile/go/internal/trackerindex/{types,index,webviews,itemview,trackerindex_test}.go`
- `z-nile/go/internal/web/{units,units_test}.go`
- `z-nile/tests/tooling/app-live.node.js`
- `.trackers/z-nile/issues/active/f0745/{review-001.md,refute-001.md,f0745.md}`
- `z-nile/tests/acceptance/c0821/band_order_narrow_test.go`

### Tried and failed
- `./zn finish f0745` failed twice with `TestHotIndexLatency` exceeding 5ms p95 (`33.95ms`, `72.90ms`) under host load `48.73`; succeeded (`5/5`, full Go suite green) on retry when load dropped to `~29`.
- `./zn check c0821` inside this worktree failed with `signal-jail: signal confinement could not be enforced on macOS` (pre-existing outer sandbox limit on nested `sandbox-exec`); `review-001.md` confirmed `c0821` AC2 fails at `band_order_narrow_test.go:280`.

## 2026-12-27, f0745, step
### Decided and why
- Re-finished `f0745` at `b82d9c827e` (incorporating F1/F3/F4/F5/F6 fixes from `b39e6fd30c`), and committed stamped `refute-001.md` (`8c608eecaa`).
- Verified `origin/R0573/1/c0827`'s narrowed `z-nile/tests/acceptance/c0821/band_order_narrow_test.go` passes against `R0569`'s finished `b82d9c827e` (`TestAC1`, `TestAC2` 8/8 negative subtests, `TestAC3`, `0.871s` in a `.cache/.tmp/` throwaway Go module).
- Did NOT launch `review-002.md` or `final-review-001.md`: although `002-answer.md` stated `c0827` (`R0573`) had landed on `origin/main`, `origin/main` is still at `cb65b1417b` (`R0572: bind c0824`). `R0573` (PR #1731, `d2b442eb00`) is approved and staged (`staged R0573`, `2026-12-28T04:50:04Z`) awaiting owner `./zn done R0573`. Running `review-002.md` against un-landed `origin/main` would waste a `risky` review round on an unresolved F2.

### Done and left
- Done: `./zn finish f0745` (`b82d9c827e`: 5/5 ACs PASS, full Go suite PASS, `app page (node)` PASS); `refute-001.md` committed and stamped (`8c608eecaa`); `c0827` spec compatibility verified against `b82d9c827e` (`PASS 0.871s`).
- Left: (1) Owner runs `./zn done R0573` so `c0827` lands on `origin/main`; (2) Next `R0569` run fetches `origin/main`, confirms `c0827` is on `origin/main`, runs `review-002.md` for `f0745`, `trace-001.md`, `final-review-001.md`, and stages/readies `R0569`.
- Note: gate warned `data.kalloc.1024` at `5202800` elements (warning `5000000`, refuse `10000000`).

### Key files
- `.trackers/z-nile/issues/active/f0745/{review-001.md,refute-001.md,f0745.md}`
- `.trackers/z-nile/rafts/active/R0569/handoff.md`
- `z-nile/app/live.js`
- `origin/R0573/1/c0827:z-nile/tests/acceptance/c0821/band_order_narrow_test.go`

### Tried and failed
- `./zn run --time 30 -- ./zn work next R0569` timed out at `--time 30 s` (`exit=124`).
- `git fetch -q origin main` confirmed `R0573` (`c0827`) is still not on `origin/main` (`cb65b1417b`).
