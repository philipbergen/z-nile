# Final refute 001: R0422

- F1: fixed be386abf7: guarded `isLive` with `!m` (`const isLive = !m && slot && slot.innerHTML.trim().length > 0;`) in `z-nile/tests/acceptance/f0630/godview.test.mjs:499` so any present mock element must still carry `data-owner="f0482"`; verified `./zn check c0746` passes (`1/1 criteria passed`); consequences: none.
- F2: refuted: already resolved on `origin/main` by `c0747` / `R0423` (`landed R0423`), which fixed `trace.go` to resolve `CapturedText` from the earliest commit with a non-empty `## Problem`; running `main`'s updated `zn trace R0422 --check` returned `ok: R0422`; consequences: none.
