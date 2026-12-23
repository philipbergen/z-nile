# Refutation 001: R0422 (final mode)

- **F1 [medium]**: Fixed. Guarded `isLive` with `!m` (`const isLive = !m && slot && slot.innerHTML.trim().length > 0;`) in `z-nile/tests/acceptance/f0630/godview.test.mjs:499` so any present mock element must still carry `data-owner="f0482"`.
- **F2 [high]**: Already resolved on `origin/main` by `c0747` / `R0423` (`landed R0423`), which fixed `trace.go` to resolve `CapturedText` from the earliest commit with a non-empty `## Problem`. Running the updated `zn` binary from `main` returns `ok: R0422`.
