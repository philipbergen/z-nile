## 2026-12-27, f0756, step
### Decided and why
- Implemented `f0756` directly inside `z-nile/app/index.html` and `z-nile/app/live.js` following the approved design (`f0756.md` and `acceptance/cfd_metrics_test.go`):
  - Light/dark `--cfd-*` non-purple 6-digit hex tokens and token-only `.gp-phase-*`/`.gp-cfd-*`/`.gp-est-*` CSS rules (zero literal colors, zero purple names, zero `opacity:`/`filter:` dimming; `.gp-cfd-leg` wraps).
  - Pure `GV_CFD_LAYERS`, `buildCfdSeries(counts, startSec, endSec, points)`, and `estimatePhaseHours(counts)` exported on `R.god`.
  - `buildModel(a)` aggregates `cfdCounts` across all non-terminal `allTopUnits` via `classifyRung` (unaffected by `sixRungs`, `doneScope="related"`, or timeline window filtering) and tracks `earliestSince`/`latestSince` (including `themesResp.facts.themes[].units[].since`), attaching `cfdCounts`, `cfd`, and `phaseHours` onto each column.
  - `renderGrandPlanMetrics(c)` renders the 4-cell estimated phase-hours grid (`est.`) and 6-layer stacked-area SVG CFD (`est. history`, no `fill-opacity`, `var(--surface)` stroke) plus wrapping live-count legend between `.gp-xdep-row` and `.gp-card-nodes`.
- Skipped `mutants.md` because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.
- Did not bypass `pickman_signal_jail` or restart the shared `znlive` daemon (host service outside task scope).

### Done and left
- Done:
  - Layer `R0566/1/f0756` opened (draft PR #1723) and focused.
  - Red-first baseline confirmed via `./zn check f0756` (2/5: AC1, AC2, AC3 failed for expected missing exports/SVG/tokens; AC4, AC5 passed).
  - Code implemented in `z-nile/app/index.html` (+22/-0) and `z-nile/app/live.js` (+170/-2).
  - Direct `go test -count=1 -v -timeout 60s .` on `acceptance/cfd_metrics_test.go` in `.cache/.tmp` passed 4/4 in 1.468s (`TestAC1`–`TestAC4`).
  - Related node regression suites (`f0578/surfaces`, `f0580/colours`, `f0630/colours`, `f0630/godview`, `f0703/tributary-tiers`, `f0712/godview-elk`) passed 26/27; only `f0630/godview.test.mjs` AC3 failed on `signal-jail`.
- Left:
  - Re-run `./zn check f0756` once `znlive` runs with `can_sandbox: true` (or outside an outer sandbox where `/usr/bin/sandbox-exec` is permitted).
  - Finish `f0756` (`./zn finish f0756`), append Verification log, run Phase 3 checks, commit `trace.md`, run final review, confirm harvest, and run `./zn done R0566`.

### Key files
- `z-nile/app/index.html`
- `z-nile/app/live.js`
- `.trackers/z-nile/issues/active/f0756/f0756.md`
- `.trackers/z-nile/issues/active/f0756/acceptance/cfd_metrics_test.go`

### Tried and failed
- `./zn check f0756` failed AC1–AC4 (and AC3–AC4 on an earlier run right as `znlive` restarted with uptime 16s) with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
- Root cause: this session's outer sandbox rejects `/usr/bin/sandbox-exec` (`sandbox_apply: Operation not permitted`), and the shared `znlive` daemon (pid 3383) reports `"can_sandbox":false`.
