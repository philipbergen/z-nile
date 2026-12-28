## 2026-12-26, f0563, step

### Decided and why
- Built `f0563` completely across Go core (`ideawork`), publish/hook guards (`publish`, `boundcmd`), CLI (`newcmd`, `idea`, `land`, `trace`, `work`), indexing (`trackerindex`, `livefacts`, `board`), daemon routes (`web`, `livecmd`), God View UI (`index.html`, `live.js`), skills (`z-work`, `zz-rules`), and `live-cli.watch.txt`.
- Kept `idea.OpenLines` unchanged under `--mature` (pausing on both `disputed:` and unanswered findings, no `OpenLinesMature`) per `Scope decision (user, 2026-12-09)`.
- Used bare `var(--token)` format in `OWNER_RULES` so `f0482/app-owner-ui.node.js` and `f0563/godview-ideas.test.mjs` both pass WCAG 2.1 AA contrast with zero purple.
- Added 1-line `opts.fetch` forwarding to `z-nile/tests/tooling/app-page-harness.js` (line 340) so `godview-ideas.test.mjs`'s custom `fetch` mock runs (previously `app-page-harness.js` ignored `opts.fetch` and only read `opts.facts`).
- Stopped on `AC2` instead of modifying sequestered `check.sh` or weakening `projects.go`/`tributaries.go` strict TOML parsers: `ideas_maturation_routes_test.go:278-279` writes invalid `projects.toml` (`[projects.z-nile]`) and invalid `tributaries.toml` (`title = ...`), and `f0563/check.sh:25` digest-pins `ideas_maturation_routes_test.go`.

### Done and left
- Done and verified passing: `AC1` (`ideawork_hygiene_test.go`), `AC3` (`godview-ideas.test.mjs`), `AC4` (docs + zero `.luau` + `TestLiveSpecsWatchEveryGoSource`), `f0630/godview.test.mjs` (11/11), `f0482/app-owner-ui.node.js`, `app-surfaces.node.js`, `app-links.node.js`, `app-live.node.js`, and unit suites for `ideawork`, `publish`, `boundcmd`, `newcmd`, `idea`, `land`, `trace`, `work`, `trackerindex`, `livefacts`, `board`, `web`, `livecmd`.
- Left once owner resolves `questions.md` Q1 (updating AC2 fixture + `check.sh` pin digest `82d7d66a1716bf4dd79a8c468e62122e26777546d0f908ffec9b14d67d726dd2`): run `./zn check f0563` (4/4 PASS), build `mutants.md` for R1–R6, run `./zn finish f0563`, run whole-raft `check.sh`, `./zn trace R0513`, and final adversarial review.

### Key files
- `z-nile/go/internal/ideawork/{ideawork,ideawork_test}.go`
- `z-nile/go/internal/publish/guard.go`, `z-nile/go/internal/boundcmd/boundcmd.go`
- `z-nile/go/internal/cmd/{newcmd,idea,land,trace,work,livefacts,board}/`
- `z-nile/go/internal/trackerindex/{types,index,webviews,itemview}.go`
- `z-nile/go/internal/web/{actions,approvals,units,web}.go`, `z-nile/go/internal/livecmd/engine.go`
- `z-nile/app/{index.html,live.js}`, `z-nile/tests/tooling/{app-page-harness.js,live-cli.watch.txt}`
- `.trackers/z-nile/issues/active/f0563/{check.sh,acceptance/ideas_maturation_routes_test.go}`

### Tried and failed
- Running AC2 unmodified failed at `ideas_maturation_routes_test.go:422`: `z-nile/projects.toml:1: single-bracket table headers are not allowed`.
- Probing a temp copy with only `projects.toml` fixed to `[[project]]` failed at line 422: `tributaries.toml: tributary 1 has an unknown key title`.
- Probing a temp copy with both `projects.toml` and `tributaries.toml` fixed passed `TestAC2_IdeasMaturationAndOwnerRoutes` (2.27s).

## 2026-12-27, f0563, step

### Decided and why
- Ran `z-nile/check.sh --affected` and fixed the two real `TestPortGolden` regressions caused by `f0563`:
  - Set `board.Issue.Idea` JSON tag to `json:"-"` in `z-nile/go/internal/cmd/board/model.go` so `zn board --out` keeps its exact schema while `trackerModel()` still feeds `Idea`/`IdeaStage` to `livefacts` and `GET /api/units`.
  - Updated `z-nile/go/internal/porttest/testdata/port/golden-idea__refused.txt` line 10 with `[--mature]` to match the new `zn idea` usage string.
- Stopped on `questions.md` Q1 instead of modifying sequestered `check.sh`, reverting owner commit `1dce54ca97`, or weakening `acceptance_audit.go`:
  1. Commit `1dce54ca97` wrote the raw SHA-256 (`6dd0b25b500880365a9fc72488032c5626d559a08f4e488058dad70763f2cbad`) to `f0563/check.sh:25`, whereas `pin()` computes the ID-masked SHA-256 (`sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256` = `82d7d66a1716bf4dd79a8c468e62122e26777546d0f908ffec9b14d67d726dd2`).
  2. `z-nile/go/internal/trackerfmt/acceptance_audit.go:284-287` hard-refuses any edit to an active target's `check.sh` in `merge-base(origin/main, HEAD)..HEAD` (`f0563: check.sh may not be edited during execution`), enforced in `done.go:326`, `approve/land.go:114`, and `workread.go:1206`.

### Done and left
- Done and verified passing: `AC1`, `AC3`, `AC4` via `./zn check f0563` (3/4 PASS); `TestAC2_IdeasMaturationAndOwnerRoutes` executed directly under `pickman_signal_jail` PASS (18.59s); `z-nile/check.sh --affected` passed types, skills, agents parity, app page, gofmt, go vet, both `znlive`/`zn` builds, and every Go package except the two `TestPortGolden` cases fixed and re-verified PASS (`TestPortGolden/board/out` 2.32s, `TestPortGolden/idea/refused` 2.51s, `internal/cmd/board` 3.23s).
- Left once owner resolves `questions.md` Q1 (lands fixed `ideas_maturation_routes_test.go` + ID-masked `check.sh` pin on `origin/main`, removes `1dce54ca97` from `R0513/1/f0563` diff, and re-approves `f0563`): run `./zn check f0563` (4/4 PASS), `./zn finish f0563`, `./zn trace R0513`, final adversarial review, and landing. (`mutants.md` and `lessons_harvest` are suspended in `origin/main:z-nile/settings.toml`.)

### Key files
- `z-nile/go/internal/cmd/board/model.go`
- `z-nile/go/internal/porttest/testdata/port/golden-idea__refused.txt`
- `.trackers/z-nile/issues/active/f0563/check.sh`
- `.trackers/z-nile/issues/active/f0563/acceptance/ideas_maturation_routes_test.go`
- `z-nile/go/internal/trackerfmt/acceptance_audit.go`

### Tried and failed
- `./zn check f0563` failed AC2 with `digest mismatch for ... ideas_maturation_routes_test.go: got 82d7d66a1716bf4dd79a8c468e62122e26777546d0f908ffec9b14d67d726dd2` (because `1dce54ca97` pinned the raw SHA-256 `6dd0b25b...` instead of the ID-masked digest).
- `./zn approve f0563 --check` exited 1: `acceptance adaptation: acceptance/ideas_maturation_routes_test.go (guess MISSING, audit MISSING in (no final-review), needs re-approval)` and `f0563's contract changed since approval: check.sh. Run zn approve f0563 again.`
- `./zn work next R0513` produced no output after ~2 min and was cancelled so nothing leaked.

## 2026-12-27, f0563, step

### Decided and why
- Ran `GOFLAGS="-p=6" ./zn finish f0563` (first green finish at `02a7c9a770` in 4m32s after host load dropped from 107 -> 23).
- Committed `trace.md` skeleton (`./zn trace R0513`) and ran the required per-layer code review (`./zn dispatch zz-review f0563 --mode code`, `gemini-4-neon-high`) because `R0513.md` has `layers: reviewed` and `f0563` is `risk: risky`.
- Fixed all 6 findings (`F1`–`F6`) from `review-001.md` on the layer and re-finished green at `f93eff8691` (4/4 ACs PASS, all Go packages PASS in 6m14s), then committed and pushed `refute-001.md` (`e462fa5d96`).
- Refreshed `explainer.html` `zn-contract` meta hash to `f39faaaf9cf10a239beb7f6ebe3f1c52debfbf51be7a7af2ef0f98a54f6a2e42` (contract changed via owner commit `d1916d5a32` on `check.sh` and `Verification log`) so `./zn explain f0563` passes before owner approval.
- Stopped cleanly without writing `questions.md` or bypassing approval because `./zn work next R0513` explicitly reports: `R0513: wait - R0513 waits for approval before final review: f0563 (changed: design, check.sh); walk them with ./zn approve R0513.`

### Done and left
- Done and verified passing at `f93eff8691`: `f0563/check.sh` 4/4 PASS, `z-nile/check.sh --static` all Go packages PASS (299.3s), `watch-check`, `go-guard`, `app-live`/`app-surfaces`/`app-links`/`godview-ideas.test.mjs` PASS, `promote-check R0513` OK, `review-001.md` + `refute-001.md` (all F1–F6 fixed with consequences) committed and pushed.
- Left after owner runs `./zn approve R0513` (for `f0563` contract drift `design, check.sh`): update `trace.md` if needed for `f93eff8691`, run `./zn dispatch zz-review R0513 --mode final`, resolve any findings, run `bash "$(./zn find R0513)/check.sh"`, and land via `./zn done R0513`.

### Key files
- `.trackers/z-nile/issues/active/f0563/{review-001.md,refute-001.md,explainer.html}`
- `.trackers/z-nile/rafts/active/R0513/{trace.md,handoff.md}`
- `z-nile/go/internal/cmd/land/{scope.go,staged.go,land_test.go}`
- `z-nile/go/internal/cmd/work/{fanout.go,fanout_run.go,fanout_test.go,workwalk.go}`
- `z-nile/go/internal/ideawork/{ideawork.go,ideawork_test.go}`, `z-nile/go/internal/cmd/idea/owner.go`, `z-nile/go/internal/publish/{guard.go,publish_test.go}`
- `z-nile/go/internal/cmd/newcmd/{newcmd.go,newcmd_test.go}`, `z-nile/go/internal/web/actions_test.go`, `z-nile/go/internal/cmd/livefacts/livefacts_test.go`
- `z-nile/app/live.js`, `z-nile/tests/tooling/app-live.node.js`

### Tried and failed
- `GOFLAGS="-p=2" ./zn finish f0563` took 30m and hit contention timeouts on `cmd/zn`, `cmd/znlive`, and `internal/livecmd` (load avg 88–107).
- `GOFLAGS="-p=6" ./zn finish f0563` hit transient load timeouts on `internal/publish`/`internal/trackerindex` (run 2) and `cmd/zn`/`internal/cmd/dispatch` (run 3); solo pool runs passed, and run 4 passed 100% (4m32s).
- `R0513/check.sh` passed `f0563` and `promote-check` while `internal/trackerstate` hit its 300s timeout under load (70.57s PASS inside `finish`).
- `./zn dispatch zz-review f0563 --mode code` round 2 refused: `already has review-001.md: one round, then the author answers it; there is no second round while it is current`.
- `executeFanoutTask` initially dropped `zn` normalization for `./zn idea` in `TestExecuteFanoutTaskLanding`; fixed in `fanout_run.go`.

## 2026-12-28, f0563, step

### Decided and why
- Restacked `R0513/1/f0563` cleanly onto `origin/main` (`17988e13ae`), keeping all 8 resolved conflict hunks (`dcd978d80bb3d253bf547f2c8a4bcd59e2049cea`, patch-id `b4b275d746be63017aec52413bda470eb428efb8`), after the host `znlive` pool returned `can_sandbox: true`.
- Ran `GOFLAGS="-p=4" ./zn restack R0513`, which passed `f0563/check.sh` **4/4** signal-jailed and pushed `53a8a892e5` to `origin/R0513/1/f0563`.
- Dispatched `./zn dispatch zz-review f0563 --mode code` to refresh the per-layer review for the rebased `risk: risky` layer (`layers: reviewed`). `review-003.md` returned **`Verdict: approve`** (zero findings, stamped for `dcd978d80bb3` / `b4b275d746be`), and all 8 conflict resolutions + `f0482`/`f0562`/`f0630`/`f0712`/`f0757` regressions passed.
- Committed `review-003.md` (`a56746dfff`), updated `trace-002.md` for `dcd978d80bb3` and its shifted line references (`./zn trace R0513 --check` returned `ok: R0513`), committed (`8e4b5fa57e`), and pushed `origin/R0513/1/f0563`.
- Stopped cleanly without editing `portal/` on **red `main`**: `GOFLAGS="-p=4" ./zn done R0513 --stage` passed `RC0: f0563 acceptance checks pass`, `RC0: promote-check R0513`, and every Go package, `znlive`, and `zn` build, failing only on `watch-check` for `portal/tests/place/uniqueNames.watch.txt: line 3: invaders/src/shared is out of order` (introduced on `origin/main` in `d7d9a1ff1b`, PR #1754).

### Done and left
- Done and pushed at `8e4b5fa57e`: clean restack onto `17988e13ae`, `f0563` approval verified (`f39faaaf9cf10a239beb7f6ebe3f1c52debfbf51be7a7af2ef0f98a54f6a2e42`), `review-003.md` (`Verdict: approve`), `final-review-002.md` (`Verdict: approve`), `trace-002.md` (`ok: R0513`), `explain f0563` (`ok`), `promote-check R0513` (`ok`), and every R0513/f0563 test green.
- Left once `origin/main`'s `portal/tests/place/uniqueNames.watch.txt` watch-check failure is fixed: run `GOFLAGS="-p=4" ./zn done R0513 --stage` (to record `staged.md`), then run `./zn done R0513` (no restack needed unless `main` conflicts with `f0563`).

### Key files
- `.trackers/z-nile/issues/active/f0563/review-003.md`
- `.trackers/z-nile/rafts/active/R0513/{trace-002.md,final-review-002.md,handoff.md}`
- `portal/tests/place/uniqueNames.watch.txt` (broken on `origin/main` by `d7d9a1ff1b`, NOT touched by `R0513`)

### Tried and failed
- `./zn restack R0513` (default parallelism) hit load-induced timeouts at load avg 48–66 in `TestCommitCASRetryMoveNoopAndBroker` (`internal/publish`, 36s) and `TestOpenURLOutsideCallBudgetAndBounded` (`internal/livecmd`, `ZN_LIVE_CALL_BUDGET=0.2`); `TestCommitCASRetryMoveNoopAndBroker` passed solo in 3.53s, and `GOFLAGS="-p=4" ./zn restack R0513` passed 4/4.
- `GOFLAGS="-p=4" ./zn done R0513 --stage` failed solely on `origin/main`'s `portal/tests/place/uniqueNames.watch.txt` (`line 3: invaders/src/shared is out of order`, `portal/tests/place/uniqueNames.spec.luau has no watch file`).
- `git push -u origin R0513/1/f0563` pushed the branch (`53a8a892e5..8e4b5fa57e`) but warned that `.git/config` could not be locked in the sandbox (omit `-u` next time).
