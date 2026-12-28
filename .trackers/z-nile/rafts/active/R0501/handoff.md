# Handoff

## 2026-12-25, c0485, step
### Decided and why
- Stopped before editing undeclared promoted acceptance specs or finishing the layer, per c0485's E3 fallback and the worker contract (`Overrides:` boundary). Five promoted Go acceptance specs NOT listed on `c0485.md`'s `Overrides:` line pin `./zn` in files `c0485` sweeps: `c0713/negation_test.go`, `d0295/order_test.go`, `f0339/docs_and_template_test.go`, `f0663/finish_status_test.go`, and `f0744/decisions_test.go`.
- Also swept two live files added after prep (`z-nile/skills/z-pdi/SKILL.md` and `z-nile/templates/explainer.html`) because AC2 walks all `z-nile/skills/*/SKILL.md` and `z-nile/templates/**`.
- Left `zn` off `PATH` (OC1 requires the owner to run `./zn install` on worker hosts).

### Done and left
- Done (all green on `zn check c0485`, 4/4 criteria passed):
  - `.claude/settings.json`: added all 8 bare `Bash(zn <sub>:*)` twins while preserving all 8 core `Bash(./zn <sub>:*)` entries.
  - Swept 1,036 `./zn` -> `zn` tokens across `AGENTS.md`, `pickman/skills/pickman-test/SKILL.md`, 15 `z-nile/skills/*/SKILL.md` (incl. `z-pdi`), `z-nile/skills/z-design/checklists/feature.md`, and 5 `z-nile/templates/` files (incl. `explainer.html`), keeping `Bash(./zn run:*)` on `zz-test/SKILL.md:199`.
  - Updated `z-nile/go/internal/handoff/handoff.go` (`ReadFirst`, `WriteAtStop`), copied `z-work/SKILL.md` byte-for-byte to `z-nile/go/internal/cmd/work/z-work.md`, and added the AC3 unmerged feature-worktree sentence to `AGENTS.md`, `zz-rules`, `zz-execute`, and `zz-test`.
  - Updated `z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go` (`TestOverpinDocs` passes in 0.014s), the 4 `./zn`-pinning Luau tooling specs, and declared overrides (`c0152` 5/5, `c0665` 3/3, `c0692` 2/2, `f0533` 10/10, `c0732` AC1+AC2, `f0628` AC6 doc test all passed; `c0172/narrowed.spec.luau` digests recomputed for `c0048/board-docs` and `c0057/open`).
  - `z-nile/check.sh --affected` passed every Go package in `goaffected` except `TestOverpinDocs` (run started before that test was updated; re-run of `znile/internal/cmd/checkdesign` passed in 0.014s), plus `zn skills --check`, `zn doctor --parity`, `go vet`, `gofmt`, and pickman types/builds.
- Left:
  - Resolve `questions.md` Q1 (amend `c0485.md` `Overrides:` for the 5 undeclared promoted Go acceptance specs pinning `./zn`, and handle pre-existing `origin/main` / `c0734` failures) and Q2 (owner runs `./zn install` on worker hosts so `zn doctor` passes).
  - Re-verify `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau` (`LUAU_STEPS` line 265 + `LUAU_PROMPT` + char count) and `c0585/monitor.spec.luau` with `ZN_LUAU_SPECS=run` once the 5 undeclared overrides are settled.
  - Complete `c0485` layer finish, trace, final review, and `zn done R0501`.

### Key files
- `.claude/settings.json`, `AGENTS.md`, `z-nile/go/internal/handoff/handoff.go`, `z-nile/go/internal/cmd/work/z-work.md`
- `z-nile/skills/*/SKILL.md` (15 files incl. `z-pdi`), `z-nile/skills/z-design/checklists/feature.md`, `pickman/skills/pickman-test/SKILL.md`
- `z-nile/templates/{board.html,explainer.html,issue/check.sh,prompt.md,raft/doc.md}`
- `z-nile/tests/acceptance/{c0713/negation_test.go,d0295/order_test.go,f0339/docs_and_template_test.go,f0663/finish_status_test.go,f0744/decisions_test.go}` (untouched, undeclared drift)
- `.cache/dispatch/R0501/questions.md`

### Tried and failed
- Broad `run-luau.sh` over all 370 affected + override + tooling Luau specs hit the 600s `./zn run` wall limit (`exit 124`), though it wrote 36KB to `z-nile/.cache/c0485-luau-run.log` and caught two over-swept README/`check.sh` needles (`c0467:271`, `c0172/merge:67`, both reverted) and one missed needle (`c0441:103`, fixed).
- Broad `run-goacc.sh` over 53 Go acceptance dirs hit 600s (`exit 124`) because some tests require item-specific `*_ZN_BIN`/`*_TOP` env vars or `.cache` `TMPDIR`; running `zn check <id>` per item gave exact results (`c0152`, `c0665`, `c0692`, `f0533` passed).
- Direct `pickman_signal_jail` outside `ac.sh` reported `sandbox-exec unavailable` inside the outer sandbox; `zn check c0485` succeeded via `ac.sh`.
- `c0485` drift check found pre-existing failures outside `./zn` doc pins: `c0116/docs.spec.luau:177`, `c0117/docs.spec.luau:159`, `c0172/narrowed.spec.luau:98` (`c0114/layout.spec.luau` digest), `c0458/docs.spec.luau:79` (`--mode code`), `c0476/docs-adoption-3d.spec.luau:129` (`model=gemini-4-carbon-medium`), and `c0734` Go output sweep gaps (`d0768/d0768_test.go:445`, `f0482/owner_token_test.go:371`, `f0628/ac4_ablate_test.go:370`, `f0628/ac5_pairwise_test.go:232,328`, `c0278/close-cli.spec.luau:203`).

## 2026-12-25, c0485, step
### Decided and why
- Followed `answered-1.md`: synced `origin/main` (`88cfc80bd`, `c0783`/`R0504`) instead of editing the 5 undeclared promoted Go acceptance specs (`c0713`, `d0295`, `f0339`, `f0663`, `f0744`) or amending `c0485.md` `Overrides:`.
- Updated `c0523/ready-stop-start.spec.luau` strictly for `c0485` (`zn ready c0005`, `6514`/`7047` byte lengths, exact `LUAU_PROMPT`), leaving `stop R0002`'s pre-existing `f0715` line order (`c0006` before `c0005`) untouched; recorded D1 and D2 in `c0485/decisions.md`.
- Stopped after 5 `zn finish c0485` attempts failed preflight static `go test` solely on shared-host load contention (`load 44-94`) and silent `znlive` `testpool` `sweep-failed` exits (`pool.go:853` drops `msg.SweepError` without printing it).

### Done and left
- Done (all committed and pushed on `R0501/1/c0485`):
  - Merged `origin/main` (`88cfc80bd`, `c0783`). Verified `zn check c0713` (3/3), `zn check d0295` (5/6, only pre-existing `c0116:177`), `f0339` `TestAC3_TemplateUsageDocsAndWatchCoverage` (PASS), `zn check f0663` (5/5), `zn check f0744` (4/4).
  - Updated `f0461/docs.spec.luau:42` (`3/3 PASS`), `c0716/narrowed.spec.luau:366` (`7/7 PASS`), `c0523/ready-stop-start.spec.luau` (`LUAU_PROMPT` + `6514`/`7047` + `zn ready c0005`), and formatted `c0466/docs.spec.luau` (`stylua --check` OK).
  - Verified `c0585/monitor.spec.luau` (`6/6 PASS`), `zn check c0485` (`4/4 PASS`), `zn promote-check R0501` (`OK`), and all 12 edited Go acceptance files (`f0529`, `f0531`, `f0629`, `f0627` handoff+docs with `ZN_ROOT` all PASS; `f0598` 5/6 with AC6 PASS and AC3 1.998s load jitter).
  - Ran all 60 edited Luau specs (`249 passed, 10 failed` before `c0716` fix; 9 remaining failures are all pre-existing on `origin/main` or harness truncation in `c0581:55`).
  - Recorded `c0485/decisions.md` (D1-D2) and updated `c0485.md` `Verification log`.
  - Every static/build stage passes (`stylua`, `selene`, `luau-lsp`, `rojo`, `skills`, `parity`, `gofmt`, `go vet`, `sigguard`, `znlive`, `zn`), and every one of the 99 Go packages passed across runs.
- Left:
  - Run `zn finish c0485` once host load drops below ~20 (or after a separate defect fixes silent `testpool` `sweep-failed` + load-sensitive `znlive` tests).
  - Complete `trace`, per-layer/final `zz-review`, and hold `zn done R0501` until owner runs `./zn install` (`OC1`).

### Key files
- `z-nile/tests/acceptance/{c0466/docs.spec.luau,c0523/ready-stop-start.spec.luau,c0716/narrowed.spec.luau,f0461/docs.spec.luau}`
- `.trackers/z-nile/issues/active/c0485/{c0485.md,decisions.md}`
- `z-nile/go/internal/testpool/pool.go:853` (silent `msg.SweepError` drop observed, not edited)
- `.cache/dispatch/R0501/questions.md`

### Tried and failed
- `z-nile/check.sh --affected` (`task-121`) and `zn finish c0485` (`task-240`): all 99/99 Go packages printed `ok`/`?` with zero `FAIL` lines, yet `par.sh` reported `go test (z-nile/go) FAILED` (coinciding with `znlive` `testpool` `recycle_reasons.sweep-failed` rising `1 -> 7`, silent `ExitCode: 1` at `pool.go:853`).
- `zn finish c0485` (`task-277`, `task-283`, `task-293`, `task-299`) under host load `44-94`: transient load timeouts in `cmd/znlive` (`TestIdleExitWaitsForFollowReader`, `TestDeadWorkersFreedWithinOneAndAHalfTicks`, `TestWriteRightAfterShutdown`, `TestDaemonExitsWhenUnreachable`, `TestAppRefusals`), `cmd/zn` (`TestReleaseWrapperScript` 5m timeout), `dispatch` (`TestRunGateLandingLimit`), and `done` (`TestPRSyncReconcileConcurrentAndFallback`).
- Direct `pickman_signal_jail` outside `znlive` pool fails with `sandbox-exec unavailable` inside the outer sandbox (while `go test ./internal/handoff` through `znlive` pool exits 0).

## 2026-12-25, c0485, step
### Decided and why
- Followed `answered-2.md` (Option A): ran `./zn finish c0485` solo under quiet host load (`7.50`). Did NOT modify the 8 pre-existing `origin/main` assertions (`answered-1.md` kept them out of scope for `R0501`), did NOT alter `c0581`'s `--plan` test, and did NOT touch `finish.go` or revert any `./zn` -> `zn` override.
- Stopped and wrote `questions.md` once `zn finish c0485` reached `OwnAcceptanceSpecs` (`finish.go:361-365`) for the first time and proved those 9 red specs hard-block finishing (`zn finish` has no waiver flag).

### Done and left
- Done:
  - `./zn finish c0485` passed all static/build stages (`stylua`, `selene`, `luau-lsp`, `rojo`, `skills`, `parity`, `gofmt`, `go vet`, `go build znlive/zn`) and **99/99 Go packages** in 90.1s (`proof-cache: hit item-check c0485`).
  - `OwnAcceptanceSpecs` ran all 59 modified Luau specs: **50/59 spec files (245 cases) PASSED**, **9 spec files (9 cases) FAILED**.
  - Verified all 9 failures against `origin/main` and this branch's diff (`c0116:177`, `c0117:159`, `c0172/narrowed:98`, `c0458:79`, `c0523:342`, `c0547:201`, `c0581:55`, `c0611:341`, `f0464:122`).
  - Updated `c0485.md` `Verification log` and wrote `.cache/dispatch/R0501/questions.md` with Options A/B/C (recommending a small prerequisite chore like `c0783` / `R0504`).
- Left:
  - Resolve `questions.md` Q1 (prerequisite chore for the 8 pre-existing drifts + `c0581` truncation, or explicit authorization to update them in `R0501`).
  - Re-run `./zn finish c0485`, `trace.md`, final `zz-review`, and hold `./zn done R0501` until owner runs `./zn install` (`OC1`).

### Key files
- `.cache/dispatch/R0501/questions.md`
- `.trackers/z-nile/issues/active/c0485/c0485.md`
- `z-nile/go/internal/cmd/finish/finish.go:361-365` (`OwnAcceptanceSpecs` hard gate, no waiver flag)
- `z-nile/tests/acceptance/{c0116/docs,c0117/docs,c0172/narrowed,c0458/docs,c0523/ready-stop-start,c0547/stack-checkdesign-lessons-trace,c0581/docs,c0611/go-and-docs,f0464/docs}.spec.luau`

### Tried and failed
- `./zn finish c0485` attempt 1 (`task-50`, load `7.50`): 98/99 Go packages passed in 98.5s; only `cmd/znlive :: TestIdleExit` flaked (`left after 169.6ms, before the idle time` because `r.serve` waited while the 1s idle clock ran).
- `./zn finish c0485` attempt 2 (`task-55`): 99/99 Go packages passed in 90.1s; failed at `OwnAcceptanceSpecs` with `c0485: a spec the watch map selects is red` (50/59 pass, 9 fail).

## 2026-12-26, c0485, step
### Decided and why
- Followed `answered-3.md`: merged `origin/main` (`ff47f345ea`, containing `c0784`/`R0505` and `d0785`/`R0506`), resolved the single conflict in `c0523/ready-stop-start.spec.luau` (keeping `origin/main`'s `c0006`-before-`c0005` order and `c0485`'s bare `zn ready c0005` / `6514` / `7047`), finished `c0485` cleanly, and ran per-layer `zz-review c0485 --mode code`.
- Left `done/f0529/check.sh:66` and `done/f0627/check.sh:64,70` untouched after `review-001` F1 [high] flagged their hardcoded ID-masked SHA-256 digests (`034e2bef...` vs `a52796ec...`, `e1f29d66...` vs `d9725385...`, `ac0ba725...` vs `cd8de322...`), escalating under `c0485.md` `## Open to the human` and `.cache/dispatch/R0501/questions.md` rather than editing sequestered `check.sh` files or ruling on F1 without the owner.
- Fixed `review-001` F2 [medium] on the top layer (`764470cdb`) without re-running `zn finish c0485`, keeping `review-001.md`'s finish stamp on `8154ebe1c2` and `approval.md` intact.

### Done and left
- Done (all pushed on `R0501/1/c0485`):
  - Merged `origin/main` (`ff47f345ea`) at `6e792b49e`; all 9 previously failing Luau specs passed (`38 passed, 0 failed, 9 spec files`).
  - `./zn finish c0485` succeeded (`8154ebe1c2`): 4/4 `c0485` criteria pass, all static/build checks pass, `go test (z-nile/go)` passed in 98.1s, and **58/58 fast-tier edited Luau specs (`253 passed, 0 failed`)** passed.
  - `bash .trackers/z-nile/rafts/active/R0501/check.sh` passed (`3/3 criteria passed`, 3m12s); `zn promote-check R0501` passed (`promote-check OK`).
  - Slow-tier edited Luau specs passed (`13 passed, 0 failed, 3 spec files`: `c0115/prompt` 4/4 in 6.7s, `c0111/prompt-lessons` 2/2 in 7.4s, `c0057/open` 7/7 in 1384.1s).
  - Per-layer `review-001.md` (`gemini-4-neon-high`, `Verdict: changes`, F1 high + F2 medium) committed, harvested in `c0485/harvest.md`, and answered in `c0485/refute-001.md`.
  - Updated `c0485.md` `## Verification log` and added F1 under `## Open to the human` (`764470cdb`); `zn approve c0485 --check` passes.
- Left:
  - Owner rules on `c0485.md` `## Open to the human` F1 (`questions.md` Q1: Option A follow-up chore [recommended], Option B authorize editing `done/f0529` and `done/f0627` `check.sh` inside `R0501`, or Option C accept red `done/` re-runs).
  - Run `review-002` (or finalize per-layer review if ruled), `trace-001.md` skeleton, `final-review-001.md`, and `./zn done --stage R0501` (still holding `./zn done R0501` for `OC1` `./zn install`).

### Key files
- `.trackers/z-nile/issues/active/c0485/{c0485.md,review-001.md,refute-001.md,harvest.md}`
- `.trackers/z-nile/issues/done/{f0529,f0627}/check.sh` (untouched, sequestered)
- `.cache/dispatch/R0501/questions.md`

### Tried and failed
- `review-001` F1 verified: `f0529/check.sh:66` and `f0627/check.sh:64,70` fail ID-masked SHA-256 digest checks after `c0485`'s declared overrides.

## 2026-12-26, c0485, step
### Decided and why
- Followed `answered-4.md` (Option A): recorded `Ruled (user, 2026-12-26): Option A — keep R0501 sequestration clean and retire the three brittle post-promotion SHA-256 digest pins in done/f0529/check.sh:66 and done/f0627/check.sh:64,70 in a follow-up chore after c0485 lands.` plus `Escape: z-design.` under `c0485.md` `## Open to the human` F1 (`aeee6a4f34`); verified `zn approve c0485 --check` and `zn explain c0485` both pass, and left `done/f0529/check.sh` and `done/f0627/check.sh` untouched.
- `zn work next R0501` required `restack` because `origin/main` moved to `9eb786a1dd` and conflicted in 9 files (`z-work.md`, `z-design`, `z-work`, `zz-arch`, `zz-execute`, `zz-review`, `zz-rules`, `zz-test`, `templates/explainer.html`). Resolved all 9 conflicts keeping `origin/main`'s new text and sweeping `./zn` -> `zn` (plus auto-merged `./zn land` in `AGENTS.md:19`, and copied `z-work/SKILL.md` byte-for-byte to `z-work.md`).
- Because `zn restack --continue` refused to push after completing the rebase (`refs/zn/pushed/R0501/1/c0485` was stale at `8154ebe1c2` vs `origin/R0501/1/c0485` `00285ed9bf`), preserved the exact resolved tree (`bc8243b086`) as fast-forward merge commit `616b862` (`^1=aeee6a4f34`, `^2=9eb786a1dd`) with zero force-push.
- Stopped before finishing/editing undeclared specs after discovering two newly landed promoted Go acceptance tests on `origin/main` (`9eb786a1dd`) NOT in `c0485.md` `Overrides:` that hardcode `./zn` in swept files (`c0189/hooks_test.go` and `f0725/artifact_test.go`), matching the `answered-1.md` / `c0783` precedent and `c0485.md` E3 fallback.

### Done and left
- Done (committed and fast-forward pushed on `R0501/1/c0485`):
  - Recorded `Ruled (user, 2026-12-26)` on `c0485.md` F1 (`aeee6a4f34`); `zn approve c0485 --check` and `zn explain c0485` OK.
  - Merged `origin/main` (`9eb786a1dd`) cleanly at `616b862` (tree `bc8243b086`).
  - Verified on resolved tree: `zn check c0485` (4/4 PASS), `znile/internal/handoff` (PASS 1.5s), `znile/internal/cmd/work` (PASS 76.8s), `znile/internal/cmd/checkdesign` (PASS 0.02s), `c0787/template_test.go` (4/4 PASS 26.3s).
- Left:
  - Resolve `questions.md` Q1 for the two newly landed undeclared Go acceptance specs (`c0189/hooks_test.go:562,576,580,594` and `f0725/artifact_test.go:315`; neither `done/*/check.sh` has SHA-256 digest pins).
  - After unblocking, run `./zn finish c0485` (squashes `616b862` onto `origin/main` and refreshes `refs/zn/pushed/R0501/1/c0485` via `--force-with-lease`), then note that resolving the 9 conflicts changed `c0485`'s patch-id (`465f9ae2...` -> `65bdde2f...`) so `review-001.md` is no longer current (`zn work next` asks for per-layer `review-002`), then `trace-001.md`, `final-review-001.md`, and `./zn done --stage R0501` (holding `./zn done R0501` for `OC1` `./zn install`).

### Key files
- `.trackers/z-nile/issues/active/c0485/c0485.md` (`Ruled (user, 2026-12-26)` F1)
- `AGENTS.md:19`, `z-nile/go/internal/cmd/work/z-work.md`, `z-nile/templates/explainer.html`, `z-nile/skills/{z-design,z-work,zz-arch,zz-execute,zz-review,zz-rules,zz-test}/SKILL.md`
- `z-nile/tests/acceptance/c0189/hooks_test.go:562,576,580,594` (untouched, undeclared drift)
- `z-nile/tests/acceptance/f0725/artifact_test.go:315` (untouched, undeclared drift)
- `.cache/dispatch/R0501/questions.md`

### Tried and failed
- `zn restack R0501 --continue` rebased cleanly to `e577dbad6b` but exited 1 (`restack.go:663`) because stale `refs/zn/pushed/R0501/1/c0485` (`8154ebe1c2`) did not match `origin/R0501/1/c0485` (`00285ed9bf`). Replaced with fast-forward merge `616b862` (exact same tree `bc8243b086`).
- `TestAC4_WiringAndDocs` (`c0189/hooks_test.go:564`): FAIL (`z-nile/skills/z-design/SKILL.md missing prototype rule anchor "./zn hooks"`).
- `TestF0725AC7DocsNameDreamLog` (`f0725/artifact_test.go:320`): FAIL (`Worktrees rule 1 dream bullet lacks refs/heads/dream-log:` because line 315 matches ``"`./zn dream`"``).

## 2026-12-26, c0485, step
### Decided and why
- Option A is complete: prerequisite chore `c0792` (`R0527`, `accept-bare-zn-hooks-dream-tests`, `approval: auto`) has LANDED on `origin/main` at `b9e698ef60`, narrowing `c0189/hooks_test.go:562,576,580,594` and `f0725/artifact_test.go:315` to accept either `./zn` or bare `zn`.
### Done and left
- Left:
  1. Merge `origin/main` cleanly into `R0501/1/c0485` (sweeping any new live-skill `./zn` lines added by `R0490`/`c0316` if any; `c0316`'s tests have zero `./zn` doc pins).
  2. Run `GOFLAGS=-p=2 ./zn finish c0485` (also refreshes `refs/zn/pushed/R0501/1/c0485`), run per-layer `review-002`, `trace-001.md`, `final-review-001.md`, refresh `explainer.html` to match post-`f0704` `./zn explain c0485`, push `origin R0501/1/c0485`, and run `./zn done R0501 --stage`.
  3. Hold `./zn done R0501` until owner completes `OC1` (`./zn install`).
### Key files
- `z-nile/tests/acceptance/c0189/hooks_test.go`, `z-nile/tests/acceptance/f0725/artifact_test.go` (now narrowed on `origin/main`)
### Tried and failed
- none

## 2026-12-26, c0485, step
### Decided and why
- Merged `origin/main` (`498530d16a`, incl. `c0792`/`R0527`, `c0793`/`R0522`, `c0794`/`R0528`, `R0490`/`c0316`) into `R0501/1/c0485` at `3e6225c965`, resolving all 9 conflicts keeping bare `zn` and `c0316`'s new text (and mirroring `z-work/SKILL.md` to `z-work.md`).
- Refreshed `c0485/explainer.html` `zn-contract` hash for `f0704`'s 3-section cutover (`16050ffe016cc8b9820e737af6879fc801fadf1d77038c473fb777ea8b3391e2`; `./zn explain c0485` OK).
- Did NOT edit the 5 Luau acceptance specs (`c0248`, `d0331`, `c0266`, `c0523`, `c0611`) to mask unrelated `origin/main` drift from `c0300`, `c0316`, and `eb7fa9bc0f`; escalated via `questions.md` following the `c0784`/`R0505` precedent and `c0485` D1/D2.
### Done and left
- Done (all pushed on `R0501/1/c0485`):
  - `zn check c0485` 4/4 PASS; `internal/{handoff,cmd/work,cmd/checkdesign}` PASS; `c0189` `TestAC4_WiringAndDocs` PASS (0.01s); `f0725` `TestF0725AC7DocsNameDreamLog` PASS (0.006s).
  - `GOFLAGS=-p=2 ./zn finish c0485` passed all static/build stages (`stylua`, `selene` 0/0, `luau-lsp`, `skills`, `hooks`, `parity`, `gofmt`, `go vet`) and **99/99 Go packages** (201.4s), then failed `OwnAcceptanceSpecs` on 5/58 fast-tier Luau specs (`248 passed, 5 failed`).
- Left:
  - Resolve `questions.md` Q1 (prerequisite chore for the 5 unrelated `origin/main` drifts, or authorize updating them inside `R0501`).
  - Re-approve `c0485` after `f0704`'s 3-section contract hash cutover (`./zn explain c0485` already passes).
  - Run `GOFLAGS=-p=2 ./zn finish c0485`, per-layer `review-002`, `trace-001.md`, `final-review-001.md`, `./zn done R0501 --stage`, and hold `./zn done R0501` for `OC1` (`./zn install`).
### Key files
- `z-nile/tests/acceptance/{c0248/docs,d0331/docs,c0266/docs,c0523/ready-stop-start,c0611/go-and-docs}.spec.luau` (untouched for unrelated `origin/main` drift)
- `.trackers/z-nile/issues/active/c0485/{c0485.md,explainer.html}`
- `.cache/dispatch/R0501/questions.md`
### Tried and failed
- `GOFLAGS=-p=2 ./zn finish c0485` (task-79, 8m3s): passed 99/99 Go packages (201.4s) and 53/58 fast-tier Luau specs; failed on 5 unrelated `origin/main` drifts (`c0248:104`, `d0331:41` from `c0300` `0b0dcae013`; `c0266:155`, `c0523:342` from `c0316` `debd543a18`; `c0611:341` `n != 99` vs `101` in `gostatus_test.go:392`). Restored `results.txt`.

## 2026-12-26, c0485, step

### Decided and why
- Prerequisite chore `c0795` (`R0531`, `fix-5-drifted-luau-specs`, `approval: auto`) has LANDED on `origin/main` at `b576d90bd2`, fixing all 5 pre-existing drifted Luau specs (`c0248/docs.spec.luau`, `d0331/docs.spec.luau`, `c0266/docs.spec.luau`, `c0523/ready-stop-start.spec.luau`, `c0611/go-and-docs.spec.luau`).
- Do NOT use `zn restack` (stale `refs/zn/pushed`); merge `origin/main` cleanly with `git merge origin/main`.

### Done and left
- Left:
  1. Run `git merge origin/main` in `.worktree/R0501` (keep `R0531`'s 5 fixed assertions while preserving `c0485`'s bare `zn` updates in those specs!).
  2. Run `GOFLAGS=-p=2 ./zn finish c0485` (verifying 4/4 ACs, 99/99 Go packages, and 58/58 fast-tier edited Luau specs).
  3. Run per-layer `review-002` (needed since the earlier conflict merge changed the patch-id), `trace-001.md` (`./zn trace R0501 --check` `ok`), `final-review-001.md`, verify `./zn explain c0485` = `ok`, push `origin R0501/1/c0485`, and run `./zn done R0501 --stage`.
  4. Hold `./zn done R0501` until owner runs `./zn install` (`OC1`).

### Key files
- `z-nile/tests/acceptance/{c0248/docs,d0331/docs,c0266/docs,c0523/ready-stop-start,c0611/go-and-docs}.spec.luau`

### Tried and failed
- none

## 2026-12-27, c0485, step
### Decided and why
- Re-finished `R0501/1/c0485` onto `origin/main` `98657daa60` (PR #1716 `c0820`) at `cd53619d70` as `zn work next R0501` directed, then ran per-layer `review-003` (`gemini-4-neon-high`, max round 3 for `risk: risky`).
- Fixed `review-003` F2 [medium] (appended 2026-12-27 Verification log entry, recorded `z-nile/skills/z-design/checklists/defect.md:10` deviation and `2026-12-27T06:21:07Z` approval), harvested F1+F2 in `c0485/harvest.md`, and left `review-003` F1 [high] unruled under `c0485.md` `## Open to the human` (`questions.md` Q1) because it involves four unrecorded non-`./zn` assertion rewrites (`58c421a57e`) contradicting `c0485` D1/D2 and prior rulings `answered-1.md`/`answered-3.md` — and `origin/main` (`21d7d8288e`) already moved further (`gostatus_test.go:392` is `n != 104`, plus new `./zn` lines from `c0256`).
- Did NOT revert the four hunks directly on `R0501` (would turn `zn finish c0485` red) and did NOT rule on F1 ourselves.
### Done and left
- Done (all pushed on `R0501/1/c0485`):
  - `ZN_PROOF_CACHE=off ./zn check c0485`: 4/4 PASS.
  - `GOFLAGS="-p=2" ./zn finish c0485` succeeded at `cd53619d70`: all static/build checks pass, **102/102 Go packages** (504.3s), **58/58 fast-tier edited Luau specs (`253 passed, 0 failed`, 0 cached)**.
  - `./zn doctor` 9/9 OK (`OC1` `./zn install` is DONE); `./zn approve c0485 --check` passes (`16050ffe016c...` at `2026-12-27T06:21:07Z`); `./zn explain c0485`, `./zn promote-check R0501`, `./zn watch-check` all OK.
  - Committed `review-003.md`, `refute-003.md`, updated `c0485.md` (`Verification log` + `## Open to the human` `- review-003 F1:`), `harvest.md`, and wrote `.cache/dispatch/R0501/questions.md`.
- Left:
  - Owner rules on `c0485.md` `## Open to the human` `- review-003 F1:` (`questions.md` Q1: Option A prerequisite chore on `origin/main` [recommended], or Option B authorize absorbing those four spec edits including `n != 104` inside `R0501`).
  - After unblocking: merge `origin/main` (`21d7d8288e`+), sweep `c0256`'s `./zn` lines (`z-idea/SKILL.md:18`, `zz-rules/SKILL.md:256`), re-finish `c0485` with `GOFLAGS="-p=2" ./zn finish c0485`, refresh `trace-001.md`, run final review (new finish commit makes `trace-001.md` and `final-review-001.md` stale), re-stage (`./zn done R0501 --stage`), and land (`./zn done R0501`).
### Key files
- `.trackers/z-nile/issues/active/c0485/{c0485.md,review-003.md,refute-003.md,harvest.md}`
- `z-nile/tests/acceptance/{c0116/docs,c0117/docs,c0611/go-and-docs}.spec.luau`, `z-nile/tests/tooling/models-skills.spec.luau`
- `z-nile/skills/{z-idea,zz-rules}/SKILL.md` (new `./zn` lines on `origin/main` from `c0256`)
- `z-nile/skills/z-design/checklists/defect.md:10`
- `.cache/dispatch/R0501/questions.md`
### Tried and failed
- First `GOFLAGS=-p=2 ./zn finish c0485` attempt under host load `95.55`: 101/102 Go packages passed; `znile/internal/cmd/work :: TestWorkRunLiveRegisterClaimReleaseAndFailedRegisterOffline/failed_register_stays_offline_without_session_or_release` hit `signal: killed` on `git push` at 68.67s (passed standalone in 2.65s). Second attempt passed 102/102 Go packages and 58/58 Luau specs.
- `review-003` (`gemini-4-neon-high`) returned `Verdict: changes` (F1 high, F2 medium); round 3 is max for `risk: risky` per-layer code review.

## 2026-12-27, c0485, step
### Decided and why
- Followed `002-answer.md` (Option C): recorded `Ruled (user, 2026-12-27): Option C` on `review-003` F1 (`Escape: zz-execute.`), harvested `questions.md` Q1 in `c0485/harvest.md`, merged `origin/main` `170d4634fe` (`c0825` PR #1725, `c0256`, `c0188`, `f0818`), kept strictly `./zn -> zn` diffs across all 7 overlapping files (re-taking `c0825`'s structural `c0611` count check and keeping only line 403 `./zn hook -> zn hook`, plus AC3 sentence in `zz-rules/SKILL.md:8`), finished `4cfb58a4ef`, refreshed `trace-001.md`, and got `review-004.md` (`Verdict: approve`, no findings).
- After `review-004` flagged that `origin/main` moved to `bf2bb1d8b0` (`f0562`) with a `zz-rules/SKILL.md:96` conflict, merged `bf2bb1d8b0` cleanly as `f6c5866eb2` (sweeping `./zn done <R-id>` -> `zn done <R-id>` on line 96) instead of wasting a final-review round on an unmergeable tree.
- Stopped cleanly without killing the shared `znlive` daemon or bypassing any sandbox after `/Users/philipbergen/code/pickman/.cache/bin/znlive` was replaced at `17:14` and auto-started (`pid 23661`, build `bf2bb1d8b0d7`) with `"can_sandbox": false` (our headless shell also cannot nest `/usr/bin/sandbox-exec`, exit 71).
### Done and left
- Done (all pushed on `R0501/1/c0485`):
  - Re-finished `4cfb58a4ef`: `c0485/check.sh` 4/4 PASS, all static/build checks pass, **102/102 Go packages** (373.7s), **58/58 fast-tier edited Luau specs (`253 passed, 0 failed`, 0 cached)**.
  - `review-004.md` (`gemini-4-neon-high`): `No findings. Verdict: approve.` (`ea8f516ac1`, PR #1640 comment posted).
  - Merged `origin/main` `bf2bb1d8b0` (`f0562`) at `f6c5866eb2` (strictly `./zn -> zn` + AC3 sentence in `zz-rules/SKILL.md`).
  - Non-jailed checks on `f6c5866eb2` all PASS: `TestC0485AC1..AC4` (`path_zn_test.go` with `C0485_TOP`) 4/4 in `0.017s`, `skills --check`, `hooks --check`, `doctor --parity` 3/3, `doctor` 9/9 (`OC1` complete), `promote-check R0501` OK, `watch-check` exit 0, `explain c0485` ok (`16050ffe016c`), `approve --check` passing (`2026-12-27T06:21:07Z`).
- Left:
  - Restart shared `znlive` outside the sandbox (or reboot host to clear `data.kalloc.1024` warning `5057239` / warn `5000000`, refuse `10000000`, `d0426`).
  - On `f6c5866eb2`: run `GOFLAGS="-p=2" zn finish c0485`, refresh `trace-001.md`, run currency per-layer review (`review-005` or `final-review` per `zn work next R0501`), run `zn done R0501 --stage`, and end awaiting owner land (or land).
### Key files
- `.trackers/z-nile/issues/active/c0485/{c0485.md,review-004.md,harvest.md}`
- `.trackers/z-nile/rafts/active/R0501/{trace-001.md,handoff.md}`
- `z-nile/skills/zz-rules/SKILL.md:96` (`f0562` sentence swept cleanly)
- `/Users/philipbergen/code/pickman/.cache/live/daemon.log` (`pid 23661`, `can_sandbox: false`)
- `.cache/dispatch/R0501/questions.md`
### Tried and failed
- `GOFLAGS="-p=2" zn finish c0485` attempts 1–2 under host load `31–54` failed only on `znile/cmd/znlive` 2s register timeouts (`TestWriteRightAfterShutdown`, `TestAutostartWriteOnlyAndDetached`, `TestAppPageSwapAndRefusals`); attempt 3 passed 102/102 Go packages and 58/58 Luau specs once pool freed up (`cmd/znlive` passed standalone in `6.846s`).
- After `17:14` `znlive` restart (`pid 23661`, `can_sandbox: false`), `zn check c0485` fails 0/4 (`signal-jail: /usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals`) and `lune run tests/run` refuses (`cannot jail this run`).
