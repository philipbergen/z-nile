## 2026-12-28, f0843, step

### Decided and why
- Implemented the full `f0843` design across `trackerindex`, `web`, `livecmd/busindex.go`, and `z-nile/app/{index.html,live.js}`.
- Made one minimal 1-line fixture adaptation in `.trackers/z-nile/issues/active/f0843/acceptance/sidepane_explainer_full_test.go:648` changing `[data-gp-act="open-trib"]` to `[data-gp-open-trib]` (matching `z-nile/app/live.js:3272,7182`), recorded as guess `G1` (`--step build`) and decision `D4` in `decisions.md`.
- Did not bypass or modify `z-nile/lib/fence.sh`, `check.sh`, or `signal-jail`.

### Done and left
- Done: All code changes committed on `R0584/1/f0843`. `gofmt -l`, `go vet`, `go test ./internal/{trackerindex,web,livecmd,modtest}`, `TestAC1`–`TestAC5` (run directly outside `signal-jail`), and all app node regressions (except `f0630` AC3's `signal-jail` Go sub-check) passed.
- Left: Run `zn check f0843` and `zn finish f0843` in an environment where `pickman_signal_jail` / `znlive pool-exec` has `can_sandbox: true` (outside this nested macOS outer sandbox), then run `zn trace R0584`, final review (auditing `G1` with an unfenced `Acceptance audit:` line), owner `zn approve f0843`, and `zn done R0584`.

### Key files
- `z-nile/go/internal/trackerindex/{types.go,index.go,webviews.go,itemview.go}`
- `z-nile/go/internal/web/{web.go,approvals.go,item.go,approvals_test.go,approvals_scoped_test.go,item_test.go}`
- `z-nile/go/internal/livecmd/busindex.go`
- `z-nile/app/{index.html,live.js}`
- `.trackers/z-nile/issues/active/f0843/{acceptance/sidepane_explainer_full_test.go,guesses.md,decisions.md,f0843.md}`

### Tried and failed
- `zn check f0843` and `zn finish f0843`: all 6 ACs failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`. `zn live pool-status` reports `"can_sandbox":false` (daemon pid 61948 restarted during this session inside the outer sandbox).
- `node --test z-nile/tests/acceptance/f0630/godview.test.mjs`: 11/12 passed; AC3 failed at line 359 for the same `signal-jail` refusal.
