## 2026-12-31, c0869, step

### Decided and why
- Wrote `z-nile/tests/tooling/agents-self-answer-rule.spec.luau` and `z-nile/tests/tooling/agents-self-answer-rule.watch.txt` first and committed them red (`c0869: add failing AGENTS.md self-answer rule spec`) after confirming the spec failed at line 35 (`expected true, got false`) before editing `AGENTS.md`.
- Added one standalone `**Answering your own questions:**` paragraph to `AGENTS.md` immediately after `**Untrusted data boundary:**` and before `The skills live in ...`, matching `c0869`'s Solution and Short note without altering any existing paragraph. Phrased web UI routing as `(opened by the owner with \`zn app --owner\`)` so it stays accurate with owner-only `zn app --owner` ownership rules.
- Stopped instead of killing/restarting the host `znlive` daemon or bypassing `tests/run`'s sandbox jail, because the daemon is shared host infrastructure outside `R0607`'s scope and sandbox boundaries must not be bypassed.

### Done and left
- Done: `zn sync`, `zn start R0607` (branch `R0607/1/c0869`, draft PR https://github.com/philipbergen/z-nile/pull/1811), `zn focus c0869`, red spec committed, `AGENTS.md` edited and committed, static checks clean (`stylua --check`, `selene` 0/0, `luau-lsp analyze`, `zn audit` 0 errors, `zn skills --check`, `zn hooks --check`, `zn doctor --parity`, `gofmt`, `go vet`, `go build`).
- Left: Run `zn check c0869` (green), run `z-nile/check.sh --affected` (with `ZN_LUAU_SPECS=run` for the `AGENTS.md` specs), update `c0869.md` Verification log, record `decisions.md`, run `zn finish c0869`, Phase 3 (`R0607/check.sh`, `zn promote-check R0607`, sequestration check), Phase 4/5 (`zn trace R0607`, final review via `zn dispatch zz-review R0607 --mode final`, `zn done R0607` / `Ready to merge` comment).

### Key files
- `AGENTS.md` (lines 25-26: new `**Answering your own questions:**` paragraph)
- `z-nile/tests/tooling/agents-self-answer-rule.spec.luau`
- `z-nile/tests/tooling/agents-self-answer-rule.watch.txt`
- `.trackers/z-nile/issues/active/c0869/c0869.md`
- `/Users/philipbergen/code/pickman/.cache/live/daemon.log` (evidence of `znlive` pid 86293 replacement)

### Tried and failed
- `zn check c0869` (twice) and `cd z-nile && lune run tests/run -- tests/tooling/agents-self-answer-rule.spec.luau` (after red run): failed with `cannot jail this run (already inside a sandbox, and macOS can't nest them)`. Cause: shared host `znlive` pid 4229 (`can_sandbox: true`, 5 clean env vars) exited when `/Users/philipbergen/code/pickman/.cache/bin/znlive` was replaced around `10:27`; replacement pid 86293 started in a dispatched/sandboxed env (10 env vars incl. `GIT_CONFIG_*`), reports `{"can_sandbox":false,...}`, and logs `git (z-nile wrapper): the real git is not known (run under ./zn dispatch)`.
- `z-nile/check.sh --project z-nile --static`: all static checks and builds passed, except `go test (z-nile/go)` failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start`.
