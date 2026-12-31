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

## 2026-12-31, c0869, step

### Decided and why
- Posted retry note on PR #1811 before retrying checks (`znlive pool-status` returned exit 0 with `"can_sandbox":true` and `daemon.log` showed clean `pid 13481` with 5 env vars).
- Verified `c0869` acceptance, affected gate (with `ZN_LUAU_SPECS=run`), and `c0476/agents-md.spec.luau` regression spec all green, finished layer `R0607/1/c0869` (`3ab1ebd215`), passed `R0607/check.sh` (3/3 RCs PASS) and sequestration check, committed final verification log (`--phase deliver`) and `trace-001.md` skeleton (`layers: reviewed`).
- Stopped before running `zn dispatch zz-review R0607 --mode final` because `zn work next R0607` returned `wait - R0607 waits for approval before final review: c0869 (no approval (1 guesses)); walk them with ./zn approve R0607.` (`f0423` Q2 Option A intentionally pauses before final review when a member has unapproved guesses). Verified `zn approve --dry-run c0869` exits 0 (`contract: 823fab6715e4; action: approve`).
- Did not exit silently without `questions.md`, because `dispatch/cmd.go`'s `raftFinish` requires an approved final review before returning `awaiting-approval`; writing `questions.md` stops the dispatched step cleanly with `ExitUser` until the owner approves and retries.

### Done and left
- Done: PR #1811 retry comment, `zn check c0869` (1/1 PASS), `ZN_LUAU_SPECS=run ./z-nile/check.sh --affected` (GATE PASSED, 25.2s, 15/0 across 4 specs), `c0476/agents-md.spec.luau` (2/0 PASS), `c0869.md` Verification log, `zn finish c0869` (`3ab1ebd215`), `R0607/check.sh` (3/3 PASS), sequestration diff clean, `R0607.md` Addressed during execution (`None.`), `trace-001.md` skeleton committed, `zn explain c0869` ok, `zn approve --dry-run c0869` ok.
- Left: Owner approves `c0869` (`zn approve c0869` or `zn approve R0607`) and runs `zn dispatch retry R0607`; next worker runs `zn dispatch zz-review R0607 --mode final` (on `gemini-4-neon-medium` per `zn model final-review --for R0607`), commits `final-review-001.md` + filled `trace-001.md`, runs `zn trace R0607 --check`, harvests `001-question.md` (`Escape: host`) and any review findings into `harvest.md`, and stops ready to merge (`outcome: "awaiting-land"`).

### Key files
- `AGENTS.md:25` (new `**Answering your own questions:**` paragraph)
- `z-nile/tests/tooling/agents-self-answer-rule.spec.luau` and `.watch.txt`
- `.trackers/z-nile/issues/active/c0869/{c0869.md,guesses.md,decisions.md,explainer.html}`
- `.trackers/z-nile/rafts/active/R0607/{R0607.md,trace-001.md,handoff.md}`

### Tried and failed
- First `zn check c0869` retry (task-28, ~18:32:44-18:33:34Z) exited 1 with only the `data.kalloc.1024` warning and CPU limit lines during the `znlive` restart to `pid 13481`; direct spec run and second `zn check c0869` immediately passed.
- Note: `data.kalloc.1024` is ~6.33M elements (5M warning, 10M refuse).
