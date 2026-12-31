## 2026-12-31, f0851, step

### Decided and why
- Fixed `final-review-001 F1` by extracting shared `isUnitsOk`/`isThemesOk` helpers in `z-nile/app/live.js` (exported on `R.plan`), updating `normSourceInfo` so malformed `rawSt === "ok"` and error-overriding-active states return `refreshing` while `busy === true` (hiding stale `phase`/`startedAt` on error retries), guarding `prevActive` with `!err && !old`, and passing `wasOld` into `refreshUnits(forceRefreshing)` so HTTP 404 retries force an immediate active `loading` repaint.
- Fixed `final-review-001 F2` using its first recommendation: added a self-contained offline clickable mockup at `.trackers/z-nile/issues/active/f0851/mockup/index.html` matching `z-nile/app/index.html` gold-e light/dark tokens (no external URLs, no forbidden hue words). Left `explainer.html`, `guesses.md`, and `approval.md` untouched so the owner's `2026-12-31T19:52:12Z` approval and `zn explain f0851` stay valid.
- Did not bypass `signal-jail` when `zn finish f0851` failed `go test (z-nile/go)` inside this session's outer macOS sandbox.
- Did not update `trace-001.md` yet so its `Commit:` line is updated once to the post-squash `zn finish f0851` commit sha.

### Done and left
- Done: `F1` fix and pure + mounted Retry lifecycle tests committed at `f35b412b59`; `F2` post-build mockup committed at `f35b412b59`; `final-refute-001.md` answers both `F1` and `F2` with `consequences:`.
- Done: Verified inline `NODE_SCRIPT` (`ok`), `app-live.node.js` (`ok`), `app-surfaces.node.js` (`ok`), `colours.test.mjs` (`AC11` pass), `godview.test.mjs` (`AC1`-`AC12` pass), mockup syntax/hue/offline check (`mockup ok`), `zn check f0851` (`1/1 PASS`), and `zn finish f0851` preflight static checks `stylua`, `selene` (`0 errors / 0 warnings`), `luau-lsp`, `skills`, `hooks`, `doctor --parity`, `app page (node)` (`contrast: 13 pairs in 2 themes, worst 5.72`), `gofmt`, `go vet`, `go build (znlive)`, and `go build (zn)`.
- Left: Run `zn finish f0851` from an unsandboxed shell (or with `znlive` serving `--kind signal`), update `trace-001.md`'s `Commit:` line (and `live.js` line numbers if shifted) and optionally `final-refute-001.md`'s short sha to the new finish commit, run `zn trace R0610 --check`, `bash "$(zn find R0610)/check.sh"`, and `zn work next R0610`, then push and post `Ready to merge` / land via `zn done R0610`.
- Left: Owner should confirm acceptance of the post-build timing of `mockup/index.html` (`taste.md` line 10) if they want to revisit it beyond the existing `2026-12-31T19:52:12Z` approval.

### Key files
- `z-nile/app/live.js`
- `z-nile/tests/tooling/ui-index-progress-indicators.spec.luau`
- `.trackers/z-nile/issues/active/f0851/mockup/index.html`
- `.trackers/z-nile/rafts/active/R0610/final-review-001.md`
- `.trackers/z-nile/rafts/active/R0610/final-refute-001.md`
- `.trackers/z-nile/rafts/active/R0610/trace-001.md`

### Tried and failed
- Bare `cd z-nile && lune run tests/run -- tests/tooling/ui-index-progress-indicators.spec.luau`: exited 1 with `cannot jail this run (already inside a sandbox, and macOS can't nest them)`.
- `zn finish f0851`: `f0851 check.sh` passed (`1/1`), and every preflight static stage passed except `go test (z-nile/go)`, which exited 1 with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` (`.cache/bin/znlive pool-status` reported `no answer in 2s: the live layer is unavailable`; `reap` reported `ps: Operation not permitted`). Note: `zn finish` also removed `results.txt` on failure; it was restored via `git restore`.
- First draft of the mounted Retry test used `elOf(".gv-banners")` for null checks (`elOf` returns a dummy `<div>`), causing Node `assert.strictEqual` formatting to stall; fixed in `f35b412b59` by using `doc.querySelector(".gv-banners")`.
- Running `colours.test.mjs` + `godview.test.mjs` together under `--time 60` timed out after `AC11` + `AC1`-`AC9` passed because `AC3` took 42.7 s and `AC12` took 48.6 s; re-ran `AC2`, `AC10`, `AC12` separately and all passed.
