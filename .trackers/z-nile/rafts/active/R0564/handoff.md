## 2026-12-27, f0758, step

### Decided and why
- Replaced `extractNonGoals` with `extractSection(doc, heading string) string` in `z-nile/go/internal/trackerindex/itemview.go` and populated optional `theme` (`json:"theme,omitempty"`) for rafts only so `/api/item/<id>` serves `## Theme` without changing `/api/units`, `/api/themes`, or issue payloads.
- Added optional `opt.selfId` in `mdMake` (`z-nile/app/live.js`) and set it to the viewed item's `id` in `renderSidepane` so self-references (`R0020` in `R0020`, `c0025` in `c0025`) render as plain text instead of self-links or false `md-miss` spans. This keeps `f0630/godview.test.mjs` cross-link and `md-miss` checks passing while keeping `H.textOf()` contiguous for `TestAC2`. Recorded as D4 in `.trackers/z-nile/issues/active/f0758/decisions.md`.
- Kept `mutants.md` skipped because `origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`.

### Done and left
- Done and committed on `R0564/1/f0758`: all 5 `Touched modules` implemented and pushed; `Verification log` and `decisions.md` D4 updated; `promote-check R0564` passed (`promote-check OK`).
- Verified directly under `./zn run`: all 5 acceptance Go tests (`TestAC1`–`TestAC5`, 0.628s), `TestItemJSONServesRaftTheme` + `ItemJSON` tests in `internal/trackerindex` (4.333s), `gofmt -l`, `go vet`, `app-surfaces.node.js`, `app-links.node.js`, `app-live.node.js` (with new `f0758` regression checks), `f0630/colours.test.mjs`, `f0580/colours.test.mjs`, `f0703/tributary-tiers.test.mjs`, `f0712/godview-elk.test.mjs` (13/13), and `f0630/godview.test.mjs` AC1/2/4/5/6/7/8/9/10/12 (10/10).
- Left: run `./zn finish f0758`, `R0564/check.sh`, `./zn trace R0564`, final adversarial review (`final-review-001.md`), harvest check, and `./zn done R0564` in an environment where macOS `sandbox-exec` / `pickman_signal_jail` is permitted.

### Key files
- `z-nile/go/internal/trackerindex/itemview.go`
- `z-nile/go/internal/trackerindex/parity_test.go`
- `z-nile/app/live.js`
- `z-nile/app/index.html`
- `z-nile/tests/tooling/app-live.node.js`
- `.trackers/z-nile/issues/active/f0758/f0758.md`
- `.trackers/z-nile/issues/active/f0758/decisions.md`

### Tried and failed
- `./zn check f0758` and `./zn finish f0758`: failed in the outer agent sandbox with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` (same in nested `f0630/godview.test.mjs` AC3). Earlier run `task-53` executed AC1/AC3/AC4 before the `selfId` fix, showing this is an outer-sandbox `sandbox-exec` restriction.
- Passing `known` filter returning `false` for `selfId` in `renderSidepane`: caused `md.safe` to wrap `R0020` in `<span class="md-miss">`, breaking `H.textOf` contiguity in `TestAC2`. Replaced with `opt.selfId` returning `null` from `idHtml`.
