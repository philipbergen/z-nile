## 2026-12-27, f0562, step

### Decided and why
- Implemented pure Go `internal/explainer/extract.go` (`MaxSVGBytes`, `Choice`, `View`, `SanitizeSVG`, `Extract`) and `internal/stageproof/status.go` (`StagedStatus`, `EvaluateStatus`) with zero `os`/`os/exec`/`internal/cmd` imports.
- Added shared edge reader `internal/cmd/deliveryutil/staged.go` (`ReadStagedStatus`) and wired `ownerMode` staged-only `MaybeAutoLand` in `approve/{approve,owner,plumbing,land,walk,gather}.go`, keeping CLI `./zn approve` unchanged.
- Extended `livefacts/approvalfacts.go` (including `ExplainerDigest`/`StagedDigest` in `ApprovalPair`), `trackerindex/{types,webviews,index}.go` (including `explainer.html` in `shouldReadItemFile`/worktree scan and `evalWorktreeStaged` for active worktrees), `web/{approvals,actions}.go` (read-time `SanitizeSVG` defense-in-depth, `ApproveResp.{Landed,Raft}`), and `livecmd/engine.go` (trailing stdout JSON line).
- Deleted `<script data-mock="god.outbox-staged">` and `<script data-mock="god.sidepane-explainer">` from `z-nile/app/index.html`; registered both live at install in `z-nile/app/live.js`, added `LiveApp.sanitizeSvg`, repainted both slots in `paintOwnerSlot()`, added WCAG AA `OWNER_RULES`/`OWNER_CSS`, updated `z-nile/skills/zz-rules/SKILL.md` and `z-nile/tests/tooling/live-cli.watch.txt`.
- Recorded minimal fixture-only adaptations to sequestered acceptance specs as `G7`–`G16` in `guesses.md` (zero acceptance criterion invariants altered).
- `origin/main:z-nile/settings.toml` has `[gate] luau_specs = "suspended"`, `mutants = "suspended"`, and `lessons_harvest = "suspended"`.

### Done and left
- Done & passing:
  - `go test -count=1 ./internal/explainer ./internal/stageproof ./internal/trackerindex ./internal/web ./internal/livecmd ./internal/cmd/deliveryutil ./internal/cmd/approve ./internal/cmd/livefacts ./internal/cmd/done` (all 9 packages pass, pre-`evalWorktreeStaged`).
  - AC1 (`TestAC1_ExplainerExtractStageStatusAndGoHygiene`): PASS (51.23s).
  - AC3 (`app-explainer-staged.test.mjs` + all 6 UI regression suites): PASS (25.19s).
  - AC4 (docs, zero `.luau` in `acceptance/`, `TestLiveSpecsWatchEveryGoSource`): PASS.
  - AC2 sections 1–4 (`c0001` missing/scripted/valid explainer, `c0002` dirty/clean `prep-<slug>`, `R0010` unstaged, `R0015` stale): PASS.
- Left:
  - Verify `evalWorktreeStaged` in `trackerindex/index.go` makes AC2 section 5 (`R0020` `staged.state=staged ready=true gate=affected`) and sections 6–7 pass under `./zn check f0562`.
  - Run `./zn finish f0562`, `z-nile/check.sh --affected`, `./zn trace R0559`, final adversarial review (`final-review-001.md`), confirm harvest, and post `Ready to merge`.

### Key files
- `z-nile/go/internal/explainer/extract.go`, `extract_test.go`
- `z-nile/go/internal/stageproof/status.go`, `stageproof_test.go`
- `z-nile/go/internal/cmd/deliveryutil/staged.go`
- `z-nile/go/internal/cmd/approve/{approve,owner,plumbing,gather,land,walk}.go`
- `z-nile/go/internal/cmd/livefacts/approvalfacts.go`
- `z-nile/go/internal/trackerindex/{types,webviews,index}.go`
- `z-nile/go/internal/web/{approvals,actions}.go`, `z-nile/go/internal/livecmd/engine.go`
- `z-nile/app/{index.html,live.js}`, `z-nile/skills/zz-rules/SKILL.md`, `z-nile/tests/tooling/live-cli.watch.txt`
- `.trackers/z-nile/issues/active/f0562/{guesses.md,acceptance/app-explainer-staged.test.mjs,acceptance/web_approve_explainer_autoland_test.go}`

### Tried and failed
- Setting `HOME=tmp` in `fxEnvAC2` or on `done --stage` caused `finish c0010` / `done R0015 --stage` to time out; replaced with `PICKMAN_TEST_FENCE=tmp` in `fxEnvAC2` matching fenced runs.
- Copying `z-nile/tests/lib/{loops,scanners,fencerules,cachepaths}.luau` into the AC2 throwaway fixture failed `scanning-loops` because `loops.ALLOWED` lists repo files absent in the fixture; replaced with `PICKMAN_FENCE_SPECS=1` scoped to `zn finish` inside `seedReviewedActiveRaft` (`G14`).
- `task-339`, `task-347`, and `task-359` timed out after adding `evalWorktreeStaged` in `trackerindex/index.go` (`task-339` hit `Client.Timeout` on `POST /api/approve` for `c0001` before any active raft existed). Check for a lock/timeout in `znlive serve` / `trackerindex` or stray background processes when re-running AC2.

## 2026-12-27, f0562, step

### Decided and why
- Verified `evalWorktreeStaged` and completed initial `./zn finish f0562` (all 4 ACs, `types`, `skills`, `hooks`, `agents parity`, `app page`, `gofmt`, `go vet`, full `go test (z-nile/go)` passed).
- Ran `final-review-001` via `./zn dispatch zz-review R0559 --mode final` (`gemini-4-neon-medium`, `Verdict: changes`, 4 findings: `F1` high, `F2` medium, `F3` low, `F4` low).
- Fixed all 4 findings:
  - `F4`: restored append-only `G16` and added `G17` in `guesses.md` (`PICKMAN_TEST_FENCE=tmp`, `120s` timeout).
  - `F1`: updated `explainer.html` `<meta name="zn-contract">` to `75f2ea0bbbdc3984fa2b53faa80e3893c6f2ca244ad29b30a2b01a9449457713` (`./zn explain f0562` -> `ok`).
  - `F2`: updated `trackerindex.evalWorktreeStaged` to read effective gate via `workprofile.FromEnv` and check clean tree, top-layer branch, open member rework (`trackerfmt.ParseRework`/`EvalReworkState`), resolved final review (`trackerfmt.VerdictOf`/`VerdictPasses` to satisfy `TestNoGoSourceRecordsAnApproval`), and `trace.md`; added `z-nile/go/internal/trackerindex/staged_test.go`.
  - `F3`: removed dead `<!--` comment branch and added `svgEscAttr` in `z-nile/app/live.js`.
- Did not bypass `signal-jail` when the shared `znlive` daemon (`pid 87226`, `build 16f38eb7b6e6`) restarted mid-session with `"can_sandbox": false`.

### Done and left
- Done & passing at HEAD `0f734148bf`:
  - `AC1`–`AC4` (`f0562 check.sh`): 4/4 PASS (`proof-cache: hit item-check f0562 (a3d7b0e2f64b)`).
  - `./zn explain f0562`: `ok`.
  - `TestEvalWorktreeStaged_ReadinessAndGateMode`: PASS (`0.34s`).
  - `app-explainer-staged.test.mjs`: PASS (`6.3s`).
  - `preflight static`: `skills`, `lessons`, `hooks`, `agents parity`, `app page`, `gofmt`, `go vet`, `go build (znlive)`, `go build (zn)` all PASS.
- Left:
  - Once shared `znlive` has `"can_sandbox": true` (or running outside the outer sandbox), re-run `./zn finish f0562`.
  - Update `trace.md` `Commit:` line to the new finish SHA, write `final-refute-001.md` answering `F1`–`F4` with `consequences:`, commit with `--phase code-review`.
  - Run Round 2 final review (`./zn dispatch zz-review R0559 --mode final`).
  - When approved, post `Ready to merge` comment (owner still runs `./zn approve f0562` because `G7`–`G17` changed guesses).

### Key files
- `.trackers/z-nile/rafts/active/R0559/{final-review-001.md,trace.md,handoff.md}`
- `.trackers/z-nile/issues/active/f0562/{explainer.html,guesses.md,f0562.md,acceptance/watch.txt}`
- `z-nile/go/internal/trackerindex/{index.go,staged_test.go}`
- `z-nile/app/live.js`

### Tried and failed
- Editing `G16` in place was refused by `./zn finish` (`guesses.md` is append-only); resolved by restoring `G16` verbatim and appending `G17`.
- Local `v == "approve"` check in `trackerindex/index.go` failed `TestNoGoSourceRecordsAnApproval`; resolved by reusing `trackerfmt.VerdictOf`/`trackerfmt.VerdictPasses`.
- `./zn finish f0562` failed `preflight static -> go test (z-nile/go)` with `signal-jail: signal confinement could not be enforced on macOS` after shared `znlive` (`pid 87226`) restarted with `"can_sandbox": false`.

## 2026-12-27, f0562, step

### Decided and why
- Confirmed all 4 fixes from `final-review-001.md` (`F1`–`F4`) are committed in finish commit `595c92ff94` (pushed to `origin/R0559/1/f0562`).
- Verified `./zn explain f0562` (`contract 75f2ea0bbbdc3984fa2b53faa80e3893c6f2ca244ad29b30a2b01a9449457713`, `ok`), `TestEvalWorktreeStaged_ReadinessAndGateMode` (`PASS`, 25.50s), and `app-explainer-staged.test.mjs` (`pass 1, fail 0`, 3090.15ms).
- Updated `trace.md` skeleton to `595c92ff942b62796375deeb3488be9398ff754c` (including `z-nile/go/internal/trackerindex/staged_test.go`), wrote `final-refute-001.md` answering `F1`–`F4` with `consequences:`, committed with `--phase code-review`, and posted `Review 001 addressed` on PR #1712.
- Did not launch Round 2 final review because `./zn work next R0559` returns `wait - R0559 waits for approval before final review: f0562 (changed: guesses); walk them with ./zn approve R0559.`

### Done and left
- Done:
  - `f0562` finished at `595c92ff94`, `explainer.html` valid (`./zn explain f0562` ok).
  - `final-review-001.md` answered in `final-refute-001.md` and `trace.md` updated to `595c92ff94`.
- Left:
  - Human runs `./zn approve f0562` (or `./zn approve R0559`) to approve build-step guesses `G7`–`G17` and the audited acceptance fixture adaptations.
  - After approval, resume `z-code` to run final review Round 2 (`./zn dispatch zz-review R0559 --mode final`), confirm harvest, and land via `./zn done R0559`.

### Key files
- `.trackers/z-nile/rafts/active/R0559/{final-review-001.md,final-refute-001.md,trace.md,handoff.md}`
- `.trackers/z-nile/issues/active/f0562/{explainer.html,guesses.md,f0562.md}`
- `z-nile/go/internal/trackerindex/{index.go,staged_test.go}`
- `z-nile/app/live.js`

### Tried and failed
- Running `node --test` on `app-explainer-staged.test.mjs` without `./zn run --time` was refused by the pre-tool hook, and running from repo root failed to resolve `tests/tooling/app-page-harness.js`; succeeded from `z-nile/` via `../zn run --time 60 -- node --test ...`.
