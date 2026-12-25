## 2026-12-22, f0482, step

### Decided and why
- Kept `stateutil.Guarded` strictly fail-closed when `z-nile/lib/fence.sh` is missing (`TestGuardedFailsClosedWithoutFence`, `z-nile/go/internal/cmd/stateutil/stateutil_test.go:248-256`) and did not edit sequestered `.trackers/z-nile/issues/active/f0482/acceptance/post_actions_test.go`. Escalated via `questions.md` and PR `#1575` `BLOCKED:` comment with 3 concrete alternatives.
- In `z-nile/go/internal/livecmd/appd.go`, added `pages()` so named test daemons (`a.named == true`) use `web.Pages{Root: "", ExtraRoot: a.appRoot}` (matching `appd.go:19` contract that `f0617` accidentally overrode), while `isCanonicalPage` still rejects non-canonical pages for `owner: true` and clears the owner token on non-canonical swaps.
- In `z-nile/go/internal/web/actions.go`, removed the premature `approvals.json` hash short-circuit in `handleApprove` so `POST /api/approve` always runs full eligibility checks (`draft`, `done`/`closed`, unruled `## Open to the human`, open rework) before comparing the live contract hash (R6).
- In `z-nile/go/internal/web/approvals.go`, extended `hasScopedFacts()` to `Scope != "" || len(Questions) > 0` so hot `trackerindex` does not shadow `questions[]` served from `approvals.json`.
- Did not touch `mutants.md` or harvest files because `z-nile/settings.toml` sets `mutants = "suspended"` and `lessons_harvest = "suspended"`.

### Done and left
- Done (committed & pushed on `R0427/1/f0482`, PR `#1575` draft): full native Go + God View SPA implementation (`agentenv`, `tty`, `questions`, `publish`, `where`, `wire`, `web`, `livecmd`, `boundcmd`, `livefacts`, `approve`, `rework`, `newcmd`, `board`, `work`, `deliveryutil`, `cmd/zn`, `z-nile/app/{index.html,live.js}`, `live-cli.watch.txt`, `zz-rules/SKILL.md`, `cachepaths.luau`).
- Verified: `./zn check f0482` is **4/5 PASS** (`AC1`, `AC2`, `AC4`, `AC5` PASS). `z-nile/check.sh --affected` passed every non-Go check and 80+ Go packages; the only 2 failures (`livecmd_test.go:191` `// affected: local`, `cache-paths` for `owner.go`/`appd.go`/`files.go`) are fixed and verified (`modtest`, `livecmd`, and `TestCachePaths` PASS).
- Left: once the user rules on and lands the `post_actions_test.go` fixture fix (adding `z-nile/lib/fence.sh`), re-run `./zn check f0482` (confirm 5/5 PASS), `./zn finish f0482`, Phase 3 checks (`R0427/check.sh`, `z-nile/check.sh --affected`, `./zn promote-check R0427`, sequestration check), trace (`trace-001.md` since `R0427` has `layers: reviewed` and `risk: risky`), and adversarial final review (`./zn dispatch zz-review R0427 --mode final`).

### Key files
- `z-nile/go/internal/agentenv/`, `z-nile/go/internal/tty/`, `z-nile/go/internal/questions/`
- `z-nile/go/internal/livecmd/{appd.go,engine.go,client.go,livecmd.go,serve.go,livecmd_test.go,owner_test.go}`
- `z-nile/go/internal/web/{actions.go,actions_test.go,approvals.go,approvals_test.go,web.go}`
- `z-nile/go/internal/cmd/approve/{owner.go,walk.go}`, `z-nile/go/internal/cmd/rework/rework.go`, `z-nile/go/internal/cmd/newcmd/newcmd.go`
- `z-nile/app/{index.html,live.js}`, `z-nile/tests/lib/cachepaths.luau`, `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0482/acceptance/post_actions_test.go` (sequestered; line 355-361 missing `z-nile/lib/fence.sh`)

### Tried and failed
- Sandbox refuses writes to `/Users/philipbergen/code/pickman/.git/config` (`Operation not permitted`): `./zn start` and `git push -u` fail there; plain `git switch <branch>`, `git commit`, and `git push origin R0427/1/f0482` work cleanly.
- Running `go test` inside `pickman_signal_jail` directly outside `ac.sh`/`check.sh` fails in this nested macOS sandbox (`sandbox-exec` unavailable / cannot nest); run `check.sh` or non-jailed targeted Go tests (`TestCachePaths`, `modtest`, `livecmd`).
- Earlier doc comment on `engine.go`'s `Answer` method named `questions.md`, which tripped `TestNoGoSourceRecordsAnApproval`; reworded to `question files`.
- Early `409` hash short-circuit in `handleApprove` shadowed AC3 A3 (`c0004` unruled `## Open to the human`); removed so `ownerApply` enforces eligibility-before-hash.

## 2026-12-23, f0482, step

### Decided and why
- Kept `"z-nile/lib/fence.sh",` in `.trackers/z-nile/issues/active/f0482/acceptance/post_actions_test.go` (applied by the owner per Q1 Option 1 before `./zn finish` squashed it into `31567515a`); cannot push to `origin/main` headless and reverting breaks AC3 because `stateutil.Guarded` fails closed.
- Did not rule on `review-001.md` F1: `./zn dispatch zz-review f0482 --mode code` refused round 2 until `F1` is listed under `## Open to the human` with `Ruled (user, YYYY-MM-DD):`. Wrote the F1 bullet to `f0482.md` with two plain-English options (Option 1 recommended: land the one-line fixture fix on `origin/main` and restack; Option 2: accept the exception on this branch) and stopped cleanly.
- Fixed every code/test finding from `review-001.md` (`F2`–`F6`) before stopping so round 2 only has to verify those fixes once the owner rules on F1.

### Done and left
- Done (squashed on `R0427/1/f0482` at `31567515a`, pushed to `origin/R0427/1/f0482`, PR `#1575`):
  - Fixed AC3 A5 (`owner.go`: mapped `c.place` exit `1` to `3` / HTTP `409`), AC3 C3 (`workwalk.go`: `i.Questions` check in `issueAnswer`; `hot.go`: `it.HasQuestions` + `questions.IsUnanswered`).
  - Passed `./zn check f0482` **5/5 PASS**, `./zn promote-check R0427` OK, and `./zn finish f0482` (**`GATE PASSED (static)`**, all affected Go packages PASS, all 5 Node app tests + AC4 PASS).
  - Ran `review-001.md` (`gemini-4-neon-high`, 451,146 tokens; committed via `--phase code-review --model gemini-4-neon-high`).
  - Addressed `F2`–`F6` (`rework.go` live hash check before `StopActiveRaft` + `Options.RefreshApprovals` wired in `cmd/zn/wave_b.go` + exit codes `2`/`3`; `trackerindex` `IsUnanswered` + `projects[]`/`questions[]` + `web.CollectWaitingWithIndex` disk merge; `live.js` optionless `<textarea data-q-text>`, `OWN.busy`, post-POST refresh, modal guard, dispatch questions in `waitingItems`, initial-paint owner Sidepane, unanswered-first `selectedQuestion`, bare `#t=` -> `#/god`; `autostart.go` `ZN_LIVE_ROOT` fallback; `approve` `ownerWantHash` TOCTOU fix; `PullMain` warnings; `--owner-idea` exit `3`; unit tests in `rework/owner_test.go`, `trackerindex/questions_test.go`, `web/approvals_test.go`, `boundcmd/owner_test.go`).
  - Committed `review-001.md`, `refute-001.md`, and re-finished layer `f0482` at `31567515a` (5/5 ACs PASS, `GATE PASSED`).
- Left: owner rules on `F1` under `## Open to the human` in `.trackers/z-nile/issues/active/f0482/f0482.md`, then retry runs per-layer `review-002`, Phase 3 (`R0427/check.sh`), `trace.md`, and final review (`./zn dispatch zz-review R0427 --mode final`).

### Key files
- `.trackers/z-nile/issues/active/f0482/{f0482.md,review-001.md,refute-001.md}`
- `z-nile/go/internal/cmd/rework/{rework.go,owner_test.go}`, `z-nile/go/cmd/zn/wave_b.go`
- `z-nile/go/internal/cmd/approve/{owner.go,walk.go,approve.go,plumbing.go}`, `z-nile/go/internal/cmd/newcmd/newcmd.go`
- `z-nile/go/internal/cmd/work/{workwalk.go,hot.go}`, `z-nile/go/internal/livecmd/autostart.go`
- `z-nile/go/internal/trackerindex/{types.go,index.go,webviews.go,questions_test.go}`, `z-nile/go/internal/web/{approvals.go,approvals_test.go}`
- `z-nile/go/internal/boundcmd/owner_test.go`, `z-nile/app/live.js`

### Tried and failed
- `z-nile/go` `go test` output pauses at `? znile/cmd/goaffected [no test files]` while `cmd/zn` runs under heavy load (took 1587s total in the second `finish`, passed completely); wait for it rather than assuming a hang.
- `./zn dispatch zz-review f0482 --mode code` round 2 refuses until `review-001.md` F1 is recorded and ruled under `## Open to the human` in `f0482.md`.

## 2026-12-24, f0482, step

### Decided and why
- Restored `Option` (not `SectionOption`) in `z-nile/go/internal/questions/questions.go` regexes/labels and `questions_test.go` literals (the `096d8b8458` merge resolution accidentally renamed them), and ran `gofmt -w` on `internal/cmd/work/work.go` and `internal/questions/questions.go`. (`internal/questions/map_test.go` already matched `origin/main:questions_test.go` in `096d8b8458`.)
- In `z-nile/go/internal/cmd/approve/owner.go` (`ownerApply`), bypassed only `f0339`'s browser-open and `/dev/tty` `[y/N]` prompt (`OpenPage` no-op, `ReadTerminal` returning `"y"`) while keeping `f0339`'s `explainer.html` validation and TOCTOU check fail-closed, because the owner already confirmed via the TTY-issued token and contract hash in the browser UI.
- Did not edit sequestered `.trackers/z-nile/issues/active/f0482/acceptance/post_actions_test.go` and did not disable `f0339`'s `explainer.html` requirement on `origin/main`; escalated via `questions.md` and PR `#1575` `BLOCKED:` comment with 3 alternatives (Option 1 recommended: add valid `explainer.html` fixtures to `post_actions_test.go` for `c0001`, `c0007`, and `c0008` on `origin/main`).

### Done and left
- Done (committed & pushed on `R0427/1/f0482`, PR `#1575` draft): merge-regression fixes (`questions.go`, `questions_test.go`, `work.go`), `ownerApply` non-interactive explainer hook (`approve/owner.go`), Verification log update (`f0482.md`).
- Verified: `./zn check f0482` is **4/5 PASS** (`AC1`, `AC2`, `AC4`, `AC5` PASS; `AC3` fails only at `post_actions_test.go:601` because `c0001`, `c0007`, and `c0008` lack `explainer.html`). All 10 targeted Go packages PASS (`questions`, `approve`, `work`, `guardutil`, `livecmd`, `rework`, `newcmd`, `web`, `trackerindex`, `boundcmd`).
- Sequestration check (`origin/main...HEAD`) shows only `A .trackers/z-nile/issues/active/f0482/acceptance/watch.txt`.
- Left: owner rules on `questions.md` (AC3 `explainer.html` fixture vs `f0339`), then retry runs `./zn finish f0482`, per-layer `review-002`, Phase 3 (`R0427/check.sh`, `z-nile/check.sh --affected`, `./zn promote-check R0427`), `trace.md`, and final review (`./zn dispatch zz-review R0427 --mode final`).

### Key files
- `z-nile/go/internal/cmd/approve/owner.go` (lines 357-372), `z-nile/go/internal/cmd/approve/page.go`, `z-nile/go/internal/cmd/approve/approve.go`, `z-nile/go/internal/cmd/approve/plumbing.go`
- `z-nile/go/internal/questions/{questions.go,questions_test.go,map_test.go}`, `z-nile/go/internal/cmd/work/work.go`
- `.trackers/z-nile/issues/active/f0482/acceptance/post_actions_test.go` (sequestered; `c0001`, `c0007`, `c0008` lack `explainer.html`)

### Tried and failed
- none
