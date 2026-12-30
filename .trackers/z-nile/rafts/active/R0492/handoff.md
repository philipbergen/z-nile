## 2026-12-25, d0426, step

### Decided and why
- Implemented the full `d0426` design on layer `R0492/1/d0426` following `d0426.md` and `kzone-mockup.html` (zero purple, `data.kalloc.1024:` on `stderr` for `zn work next` Stops messages keeping stdout pure, no new HTTP route, no new `board.html` placeholder, `renderTop()` untouched in `index.html`).
- Minimal fixture adaptation in `.trackers/z-nile/issues/active/d0426/acceptance/d0426_acceptance_test.go` (`TestD0426AC3_SpecRunnerGuard`): added `z-nile/lib/fence.sh` copy and `fx/zn` symlink because `z-nile/tests/lib/fence.luau` invokes `pickman_fence_homes` (`$top/zn roots --projects`) before reaching the outer `ZN_MEASURED` guard block. Recorded as `G8` via `./zn guess d0426 --step build`. No assertion, invariant, or `Overrides:` entry changed.
- Added `z-nile/go/internal/cmd/kzone/kzone.go` and `z-nile/go/internal/kzone/kzone.go` to `z-nile/tests/tooling/live-cli.watch.txt` so `internal/modtest` `TestLiveSpecsWatchEveryGoSource` passes.
- Switched `#kzone-badge` tooltip assignment in `z-nile/app/live.js` to `setAttribute("title", ...)` because `app-page-harness.js` exposes a getter-only `title` property.
- Resolved `git` via `ZN_REAL_GIT` (and symlinked it into `fakeBin`) in `z-nile/go/internal/kzone/kzone_test.go` so dispatched runs do not invoke `z-nile/bin/git` without `ZN_REAL_GIT`.
- Stopped without running `./zn finish d0426` because `d0426/check.sh:30` hardcodes `export ZN_TEST_POOL=off`, and this Antigravity CLI outer sandbox denies nested `/usr/bin/sandbox-exec` (`sandbox_apply: Operation not permitted`, exit 71). `check.sh` is strictly immutable during execution.

### Done and left
- Done (all code and tests written and green when run via the `znlive` pre-jailed worker pool):
  - `AC1`, `AC2`, `AC4`, `AC5`, `AC6` passed in `./zn check d0426`.
  - `AC3` (`TestD0426AC3_SpecRunnerGuard`) passed (35.79s) via `znlive` pool after `G8` fixture fix.
  - `AC7` body verified via `znlive` pool: `TestD0426AC7_` (via short-circuit before line 33 of `check.sh`), `gofmt -l` empty, `go vet` clean, `sigguard` exit 0, and `go test -count=1` passed on all 9 packages (`internal/kzone` 8.935s, `internal/cmd/kzone` 0.422s, `internal/host` 98.826s, `internal/cmd/work` 2.880s, `internal/cmd/board` 1.297s, `internal/web` 0.600s, `internal/livecmd` 3.409s, `internal/modtest` 1.165s, `cmd/zn` 72.858s).
  - Regression checks passed: `app-live.node.js`, `app-surfaces.node.js`, `internal/porttest` (`TestPortGolden/work/nothing-ready`), `kzone.spec.luau`, `c0545/{concurrency,docs}.spec.luau`, `c0462/docs.spec.luau`, `f0578/surfaces.test.mjs`, and `f0630/godview.test.mjs` (14/14).
- Left:
  - Run `./zn check d0426` on a host shell or CLI that allows `/usr/bin/sandbox-exec` (so `AC7`'s `ZN_TEST_POOL=off` passes) — or apply owner's choice in `questions.md`.
  - Append `Verification log`, run `./zn finish d0426`, `z-nile/check.sh --affected`, `trace.md`, final review (including `Acceptance audit:` for `G8`), harvest, and `./zn done R0492`.

### Key files
- `z-nile/go/internal/host/settings.go`, `z-nile/go/internal/host/settings_test.go`
- `z-nile/go/internal/kzone/kzone.go`, `z-nile/go/internal/kzone/kzone_test.go`
- `z-nile/go/internal/cmd/kzone/kzone.go`, `z-nile/go/internal/cmd/kzone/kzone_test.go`
- `z-nile/go/cmd/zn/{commands.go,commands_test.go,front.go,main.go}`
- `z-nile/go/internal/cmd/work/cmd.go`
- `z-nile/go/internal/cmd/board/{model.go,facts.go,collect.go}`, `z-nile/templates/board.html`
- `z-nile/go/internal/web/web.go`, `z-nile/go/internal/livecmd/{appd.go,kzone_cache_test.go}`
- `z-nile/app/{index.html,live.js}`, `z-nile/tests/tooling/{app-live.node.js,live-cli.watch.txt}`
- `z-nile/lib/kzone.sh`, `z-nile/tests/run.luau`, `z-nile/scripts/kzone-leak-check.sh`
- `z-nile/skills/{zz-execute,zz-review}/SKILL.md`
- `.trackers/z-nile/issues/active/d0426/acceptance/d0426_acceptance_test.go`, `guesses.md` (`G8`)

### Tried and failed
- `./zn check d0426` inside Antigravity CLI outer sandbox: `AC7` failed with `signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start` because `d0426/check.sh:30` hardcodes `export ZN_TEST_POOL=off` and `sandbox-exec` fails with `sandbox_apply: Operation not permitted` (exit 71).
- `f0507/runner.spec.luau` under `ZN_LUAU_SPECS=run`: failed 6/6 on `mktemp: mkdtemp failed on /tmp/f0507-ac*.XXXXXX: Operation not permitted` (unrelated to `d0426`; spec jail forbids `/tmp` writes).
- `live.js` setting `el.title = title`: threw `TypeError: Cannot set property title of [object Object] which has only a getter` in `app-page-harness.js`; fixed by using `setAttribute("title", ...)`.
- `kzone_test.go` running bare `git` with custom `env`: failed under dispatch wrapper without `ZN_REAL_GIT`; fixed by resolving `ZN_REAL_GIT` and symlinking it into `fakeBin`.
- Initial `pickman_signal_jail` manual call in `zsh`: failed because `fence.sh` expects `bash` (`BASH_SOURCE`); ran subsequent checks via `bash -c`.

## 2026-12-26, d0426, step

### Decided and why
- Kept `d0426/` untouched at clean commit `7cb0e28bd1` so proof-cache receipt `item-check d0426 (97668e68894c)` remained valid (did not edit `explainer.html` or `gostatus_test.go` before resolving the `c0594` block).
- Escalated `TestPortGolden/board/out` to `questions.md` Q1 rather than editing promoted acceptance spec `z-nile/tests/acceptance/c0594/port_cases_test.go` or altering `Model.Kzone` (`d0426` Design §5 / `AC5` / `TestD0426AC5_`).
- Restored and removed `acceptance/watch.txt` left by the failed `./zn finish d0426` so the layer stays clean.

### Done and left
- Done:
  - Confirmed `znlive` daemon restarted (`pid 9521`, `can_sandbox: true`) after its `16:56` binary replacement.
  - Ran `./zn finish d0426`: hit `proof-cache: hit item-check d0426 (97668e68894c)` and passed `stylua`, `selene`, `luau-lsp`, `skills --check`, `doctor --parity`, `app page`, `gofmt`, `go vet`, `znlive`/`zn` builds, and all Go test packages except `internal/cmd/gostatus` and `internal/porttest`.
- Left:
  - Resolve Q1 (`c0594/port_cases_test.go` `portBoard` deleting volatile `"kzone"` when `!dated`, mirroring `c0769`).
  - Update `z-nile/go/internal/cmd/gostatus/gostatus_test.go:392-393` (`99` → `100`, adding `d0426: kzone`).
  - Update `.trackers/z-nile/issues/active/d0426/explainer.html` `<meta name="zn-contract">` from `9e42e3bd26a5` to post-`f0704` (`R0494`) hash `10ecc56612d4`.
  - Run `./zn finish d0426`, `trace.md`, per-layer/final review (with `Acceptance audit:` for `G8`), harvest, and stage `R0492`.

### Key files
- `z-nile/go/internal/porttest/port_cases_test.go:463-494`
- `z-nile/tests/acceptance/c0594/port_cases_test.go:463-494`
- `z-nile/go/internal/porttest/testdata/port/golden-board__out.txt` (line 311)
- `z-nile/go/internal/cmd/gostatus/gostatus_test.go:392-393`
- `.trackers/z-nile/issues/active/d0426/explainer.html` (contract hash `9e42e3bd26a5` vs `10ecc56612d4`)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md` (Q1)

### Tried and failed
- `./zn finish d0426` (first attempt): `== go test (z-nile/go)` failed with `signal-jail: signal confinement could not be enforced on macOS` while `znlive` was briefly stopped after binary replacement at `16:56`.
- `./zn finish d0426` (second attempt, after `znlive` `pid 9521` came back up): `preflight static` failed on two Go tests: (1) `TestAfterTheCutoverEveryCommandIsGo` (`gostatus_test.go:393`: `commands.go lists 100 commands, want 99`), and (2) `TestPortGolden/board/out` (`port_golden_test.go:1483`: `golden-board__out.txt` line 311 `"problems": []` vs `"kzone": { "available": true, "count": 3457973, ... }`).
- `./zn explain d0426`: exited 1 (`explains contract 9e42e3bd26a5, not 10ecc56612d4` after `f0704` landed on `origin/main`).

## 2026-12-26, d0426, step

### Decided and why
- Option 1 is complete: prerequisite chore `c0793` (`R0522`, `narrow-port-board-kzone`, `approval: auto`) has LANDED on `origin/main` at `498530d16a`, adding `delete(data, "kzone")` inside `if !dated` in `portBoard` in both `z-nile/go/internal/porttest/port_cases_test.go` and `z-nile/tests/acceptance/c0594/port_cases_test.go`.

### Done and left
- Left:
  1. Merge `origin/main` (`498530d16a`, including `c0793`, `R0494`/`f0704`, `R0490`/`c0316`, etc.) cleanly into `R0492/1/d0426` (resolving any conflicts cleanly and bumping `commands_test.go` & `gostatus_test.go` command count for `origin/main` + `kzone`).
  2. Update `d0426.md` `depends_on:` and `Overrides:` (`z-nile/tests/acceptance/c0594/port_cases_test.go (c0793)`) — outside the 3-section contract hash after `f0704`.
  3. Update `.trackers/z-nile/issues/active/d0426/explainer.html` `<meta name="zn-contract" ...>` so `./zn explain d0426` exits `0` (`ok`), verify `go test -count=1 ./internal/porttest ./internal/cmd/gostatus ./cmd/zn` pass, and commit all changes cleanly on `R0492/1/d0426`.
  4. If `./zn finish d0426` blocks on `AC7` (`ZN_TEST_POOL=off` nested `sandbox-exec`), leave the working tree 100% clean (remove any unstaged `watch.txt`) with the commit pushed, write a brief `questions.md` noting the new clean commit SHA needs an unsandboxed `./zn check d0426` proof receipt, and stop so the host shell can run `./zn check d0426` in 20s and resume you!

### Key files
- `z-nile/go/internal/cmd/gostatus/gostatus_test.go`, `z-nile/go/cmd/zn/commands_test.go`, `.trackers/z-nile/issues/active/d0426/{d0426.md,explainer.html}`

### Tried and failed
- none

## 2026-12-26, d0426, step

### Decided and why
- Merged `origin/main` (`ca87778357`, including `c0793` at `498530d16a`, `c0189`, `f0729`) into `R0492/1/d0426` at `8b333084cc` and pushed to `origin/R0492/1/d0426`.
- Resolved the two merge conflicts cleanly (`z-nile/go/cmd/zn/commands_test.go`, `z-nile/go/cmd/zn/main.go`) and bumped `commands_test.go` and `gostatus_test.go` expected native command count to `102` (`origin/main` had `101` + `d0426: kzone`).
- Updated `d0426.md` frontmatter `depends_on: [c0769, c0793]` and `Overrides: z-nile/tests/acceptance/c0594/port_golden_test.go (c0769), z-nile/tests/acceptance/c0594/port_cases_test.go (c0793)` (restoring the prose mentions inside `## Design`/`## Regression guard`).
- Updated `.trackers/z-nile/issues/active/d0426/explainer.html` `<meta name="zn-contract">` to `1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8` (`./zn explain d0426` exits `0`, `ok`).
- Verified every AC and affected package we can run inside the Antigravity CLI outer sandbox; stopped cleanly before `./zn finish d0426` could pass because `d0426/check.sh:33` hardcodes `export ZN_TEST_POOL=off`, disabling the `znlive` pre-jailed worker pool (`z-nile/lib/fence.sh:617`) so `AC7` fails with `signal-jail: signal confinement could not be enforced on macOS` (nested `sandbox-exec` denied by outer sandbox).

### Done and left
- Done on `8b333084cc`:
  - Merged `origin/main` (`ca87778357`, incl. `c0793`), verified all `kzone` hunks survived auto-merge in `commands.go`, `work/cmd.go`, `tests/run.luau`.
  - `./zn explain d0426` -> `ok` (exit `0`).
  - `./zn promote-check R0492` -> `promote-check OK` (exit `0`).
  - Targeted tests passed: `TestPortBoard`, `TestPortGolden/board/out` (6.85s), `TestAfterTheCutoverEveryCommandIsGo` (0.01s), `TestNativeGoCommands` (0.19s), `TestOnlyWhatIsBuiltRunsInAHost` (3.95s).
  - `./zn finish d0426` ran `d0426 check.sh`: `AC1`–`AC6` all PASS; `AC7` failed solely at `pickman_signal_jail` due to `ZN_TEST_POOL=off`.
  - `gofmt -l` clean, `go vet` clean, `TestD0426AC7_SkillGuidanceAndNoLuauAcceptance` PASS (0.03s), and `go test -count=1` passed on all 9 packages (`internal/kzone` 0.106s, `internal/cmd/kzone` 0.032s, `internal/host` 52.682s, `internal/cmd/work` 4.866s, `internal/cmd/board` 3.578s, `internal/web` 0.896s, `internal/livecmd` 4.309s, `cmd/zn` 51.104s, `internal/modtest` 1.754s).
  - Zero `syscall.Kill` / `.Signal(` calls in `git diff origin/main...HEAD -- 'z-nile/go/**/*.go'`.
- Left:
  - Run `./zn check d0426` from an unsandboxed host shell (or CLI allowing `/usr/bin/sandbox-exec`) on this clean commit SHA to record the `item-check d0426` proof-cache receipt (covering `AC7`'s `sigguard` and `ZN_TEST_POOL=off` run).
  - Resume `R0492` to run `./zn finish d0426` (will hit the proof-cache receipt), `trace.md`, final/per-layer review (including `Acceptance audit:` for `G8`), harvest, and `./zn approve d0426` / `./zn done R0492`.

### Key files
- `z-nile/go/cmd/zn/commands_test.go`, `z-nile/go/cmd/zn/main.go`, `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `.trackers/z-nile/issues/active/d0426/{d0426.md,explainer.html,check.sh}`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md`

### Tried and failed
- `./zn commit` while `MERGE_HEAD` was active: failed with `cannot delete or rename committed .trackers/z-nile/issues/f0420/refute-003.md` (normal for `git merge origin/main`); committed the merge with `git commit` (`8b333084cc`).
- `./zn finish d0426` on `8b333084cc`: `AC1`–`AC6` passed, `AC7` failed with `signal-jail: signal confinement could not be enforced on macOS` because `d0426/check.sh:33` sets `export ZN_TEST_POOL=off` inside the outer sandbox.
- `pickman_signal_jail -- go run ./cmd/sigguard .`: failed with the same nested `sandbox-exec` denial in the outer sandbox.

## 2026-12-26, d0426, step

### Decided and why
- Restored `handoff.md` and ran `GOFLAGS=-p=2 ./zn finish d0426`: hit `proof-cache: hit item-check d0426 (cd4475934ac2)`, passed `GATE PASSED (static)` (363.9s), and finished `R0492/1/d0426` at `d6d37df5b7`.
- Dispatched per-layer code review (`./zn dispatch zz-review d0426 --mode code`, `gemini-4-neon-high`): wrote and committed `review-001.md` (`Verdict: changes`, 1 high, 2 medium, 2 low, `Acceptance audit: d0426 pass` covering `G8`).
- Fixed all 5 findings (`F1`–`F5`) at `39d8ee07c3` (red→green tests for `F2`, `F3`, `F4`), reverted `Overrides:` in `d0426.md` to match `origin/main`, appended dated `## Verification log`, recorded `D6` (`G8`) in `decisions.md`, and harvested `review-001 F1–F5` in `harvest.md`. Posted summary on PR #1630 (`#issuecomment-8109972545`).
- Stopped before `./zn finish d0426` and `refute-001.md`: `d0426/check.sh:33` (`AC7`) hardcodes `export ZN_TEST_POOL=off`, disabling the `znlive` pool so nested `/usr/bin/sandbox-exec` cannot run inside this Antigravity CLI outer sandbox (`sandbox_apply: Operation not permitted`). Removed untracked `refute-001.md` because `./zn commit` Rule 9 refuses committing a new `refute-NNN.md` on an unfinished layer.

### Done and left
- Done on `39d8ee07c3` (+ this handoff commit):
  - `Overrides:` diff against `origin/main...HEAD` is empty; `./zn explain d0426` exits `0` (`1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`).
  - `TestD0426AC[1-7]_` (via `znlive` pool): PASS 7/7 (`2.733s`).
  - `TestKzoneGuardFromOutsideRepo` (3.77s), `TestKzoneCacheCanceledContextDoesNotPoison` (0.00s), `internal/kzone`, `internal/livecmd`, `internal/cmd/board`, `internal/cmd/kzone`, `internal/web`: all PASS.
  - `app-live.node.js` (exit `0`), `app-surfaces.node.js` (`ok`), `stylua --check z-nile/tests/run.luau` (exit `0`), `gofmt -l`, `go vet`, `sigguard` (via pool): all PASS.
  - `./zn lessons --uncovered R0492`, `--unattributed R0492`, `--check`: SKIP/pass (harvest suspended).
- Left:
  1. Run `./zn check d0426` from an unsandboxed host shell on this clean commit SHA to record the fresh `item-check d0426` proof-cache receipt (covering `AC7`'s `ZN_TEST_POOL=off`).
  2. Resume `R0492`: run `GOFLAGS=-p=2 ./zn finish d0426` (hits proof-cache), write and commit `refute-001.md` (citing `39d8ee07c3` and `consequences:` for `F1`–`F5`, details in PR #1630 `#issuecomment-8109972545`), dispatch `zz-review d0426 --mode code` round 2 (delta-only, verifying `F1`–`F5` + `Acceptance audit: d0426 pass`), then run `trace`, final review, and `./zn done R0492 --stage`.

### Key files
- `.trackers/z-nile/issues/active/d0426/{review-001.md,d0426.md,decisions.md,harvest.md}`
- `z-nile/lib/kzone.sh`, `z-nile/tests/run.luau`, `z-nile/go/internal/kzone/kzone_test.go`
- `z-nile/go/internal/livecmd/{appd.go,kzone_cache_test.go}`
- `z-nile/app/live.js`, `z-nile/templates/board.html`, `z-nile/tests/tooling/app-live.node.js`

### Tried and failed
- `./zn commit -m "d0426: refute-001" --phase code-review` before `./zn finish d0426`: refused by `commit.go:328` (`d0426 is not finished: zn finish d0426`) because Rule 9 stamps `refute-NNN.md` from the layer's finish commit.
- `d0426/check.sh:33` (`AC7` with `ZN_TEST_POOL=off`) inside Antigravity CLI outer sandbox: nested `/usr/bin/sandbox-exec` denied (`sandbox_apply: Operation not permitted`, exit 71).

## 2026-12-26, d0426, step

### Decided and why
- Ran unsandboxed `./zn check d0426` on clean commit `3caee8a870`: `AC1`–`AC6` PASSED and all 8 packages in `AC7` PASSED, but `AC7` failed `znile/internal/modtest :: TestOutsideReadsAreWatched` on two lines in the newly-added `F2`/`F3`/`F4` test in `z-nile/go/internal/kzone/kzone_test.go`:
  - `internal/kzone/kzone_test.go:270`: `os.Getwd may read outside internal/kzone; say what covers it in a "// affected: <list>" comment on its line or the line above`
  - `internal/kzone/kzone_test.go:274`: `filepath.Join may read outside internal/kzone; say what covers it in a "// affected: <list>" comment on its line or the line above`

### Done and left
- Left:
  1. Add the required `// affected:` comments (or keep the test read local / watched) on `z-nile/go/internal/kzone/kzone_test.go:270` and `:274`, and verify `go test -count=1 ./internal/modtest ./internal/kzone` PASSES!
  2. Commit and push cleanly (leave working tree 100% clean, with no unstaged files), then stop cleanly in `questions.md` asking for unsandboxed `./zn check d0426` on the new clean commit so we can immediately record the proof-cache receipt and let you run `./zn finish d0426` -> `refute-001.md` -> delta `review-002` -> `trace` -> `final-review` -> stage!

### Key files
- `z-nile/go/internal/kzone/kzone_test.go:270,274`

### Tried and failed
- Unsandboxed `./zn check d0426` on `3caee8a870`: 6/7 passed; `AC7` failed solely on `internal/modtest :: TestOutsideReadsAreWatched` (`kzone_test.go:270,274`).

## 2026-12-26, d0426, step

### Decided and why
- Registered `{"z-nile/lib/kzone.sh", []string{"internal/kzone"}}` in `z-nile/go/internal/goaffected/goaffected.go` (alphabetical, matching the existing `z-nile/lib/fence.sh` -> `internal/proc` pattern) instead of a `local (...)` annotation, because `TestKzoneGuardFromOutsideRepo` genuinely sources `z-nile/lib/kzone.sh` outside `internal/kzone`.
- Annotated both `os.Getwd()` and `filepath.Join(..., "lib", "kzone.sh")` in `z-nile/go/internal/kzone/kzone_test.go` with `// affected: z-nile/lib/kzone.sh`.
- Confirmed via `./zn run --time 5 -- /usr/bin/sandbox-exec -p '(version 1)(allow default)' /usr/bin/true` that this Antigravity CLI outer sandbox still denies nested `sandbox-exec` (`sandbox_apply: Operation not permitted`, `rc=71`), so did not retry `./zn check d0426` (`d0426/check.sh:33` hardcodes `ZN_TEST_POOL=off`).

### Done and left
- Done (clean commit pushed on `R0492/1/d0426`):
  - `gofmt -l` empty across all 9 `AC7` packages + `internal/goaffected` + `d0426_acceptance_test.go`.
  - `go vet` clean on all 10 packages; `sigguard` exit `0`.
  - `go test -count=1` (via `znlive` pool): `internal/modtest` PASS (`1.059s`), `internal/kzone` PASS (`2.784s`), `internal/goaffected` PASS (`0.053s`), `internal/proofcache` PASS (`2.964s`), `internal/watchmap` PASS (`0.338s`), `cmd/goaffected` (no test files), `TestD0426AC7_SkillGuidanceAndNoLuauAcceptance` PASS (`0.03s`).
  - `./zn explain d0426`: `ok` (`1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`).
- Left:
  1. Run unsandboxed `./zn check d0426` from a host shell on this clean commit SHA to record the fresh `item-check d0426` proof-cache receipt (all 7 ACs, incl. `AC7` `ZN_TEST_POOL=off`).
  2. Resume `R0492`: run `GOFLAGS=-p=2 ./zn finish d0426` (hits proof-cache), write and commit `refute-001.md` (`F1`–`F5` from `39d8ee07c3` + this `modtest` fix), dispatch `zz-review d0426 --mode code` round 2 (delta-only), then run `trace`, final review, harvest, and `./zn done R0492 --stage`.

### Key files
- `z-nile/go/internal/goaffected/goaffected.go`
- `z-nile/go/internal/kzone/kzone_test.go`
- `.trackers/z-nile/issues/active/d0426/d0426.md`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md`

### Tried and failed
- Nested `/usr/bin/sandbox-exec` probe inside Antigravity CLI outer sandbox: `sandbox_apply: Operation not permitted` (`rc=71`).

## 2026-12-26, d0426, step

### Decided and why
- Restored `handoff.md` at clean `eda02b63b0` and ran `GOFLAGS=-p=2 ./zn finish d0426`: hit `proof-cache: hit item-check d0426 (0951985b9481)`, passed `GATE PASSED (static)`, and squashed/finished `R0492/1/d0426` at `07f9d43160`.
- Committed and pushed `refute-001.md` (`d85941a2d8`, stamped `Commit: 07f9d43160`, `Patch: e42e9410a25c`), answering `review-001.md` `F1`–`F5`. Per-layer code review is settled and current (`dispatch zz-review d0426 --mode code` confirmed no second round is allowed while current).
- Committed and pushed `trace-001.md` skeleton (`d1b731cdb1`) and dispatched final review round 1 (`./zn dispatch zz-review R0492 --mode final`, `gemini-4-neon-high`, 11m32s, 482,286 tokens). Committed and pushed `final-review-001.md` + filled `trace-001.md` at `fa3da0c5b7`.
- `final-review-001.md` returned `Verdict: changes` with 1 high finding (`F1`), `Acceptance audit: d0426 pass`, `check-review rc=0`, and `trace-check rc=0`. Every other check passed (14 Go packages, `TestD0426AC1..AC7`, Node tests, targeted Luau specs, sequestration, taste, avoid list).
- Stopped with `questions.md` Q1 rather than weakening `kzone.FormatLine` (breaks `TestD0426AC4_WorkerStopMessage` line 529 and Design §1/§4) or editing promoted `z-nile/tests/acceptance/c0594/port_golden_test.go` inside defect raft `R0492` (forbidden and rejected by `CheckAcceptanceAdaptations`).

### Done and left
- Done:
  - `R0492/1/d0426` finished at `07f9d43160`, `refute-001.md` at `d85941a2d8`, `trace-001.md` + `final-review-001.md` at `fa3da0c5b7`, and `harvest.md` (`final-review-001 F1`).
- Left:
  1. Resolve `questions.md` Q1: land a prerequisite narrowing chore (`reworks: c0769`, `Overrides: z-nile/tests/acceptance/c0594/port_golden_test.go`) widening `portKzoneLine` in both byte-identical `port_golden_test.go` files to accept the optional exact `warn`/`refuse` suffixes (plus warn/refuse/malformed-suffix tests in `z-nile/go/internal/porttest/kzone_stderr_test.go`).
  2. Resume `R0492`: merge/rebase onto that landed chore, add its ID to `d0426.md` `depends_on:` (leaving `Overrides:` verbatim so `CheckAcceptanceAdaptations` passes), write `final-refute-001.md` answering `F1` (`fixed`, citing the chore and `consequences:`), run delta `zz-review R0492 --mode final` round 2, verify `./zn explain d0426` and `./zn trace R0492 --check`, and run `./zn done R0492 --stage` / owner approval.

### Key files
- `.trackers/z-nile/rafts/active/R0492/{final-review-001.md,trace-001.md,harvest.md}`
- `.trackers/z-nile/issues/active/d0426/{refute-001.md,d0426.md,acceptance/d0426_acceptance_test.go}`
- `z-nile/go/internal/porttest/{port_golden_test.go,kzone_stderr_test.go}`
- `z-nile/tests/acceptance/c0594/port_golden_test.go`
- `z-nile/tests/acceptance/c0769/kzone_stderr_test.go`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md`

### Tried and failed
- `./zn dispatch zz-review d0426 --mode code` after `refute-001.md`: refused because `completion.Current` returns `true` when `refute-001.md` answers findings `fixed` on the finish commit (`07f9d43160`).
- `./zn work next R0492 --one` in this outer sandbox: timed out after >1m without output (killed); used `./zn rounds` directly instead.

## 2026-12-26, d0426, step

### Decided and why
- Option 1 is complete: prerequisite narrowing chore `c0804` (`R0532`, `reworks: c0769`) has LANDED on `origin/main` at `37cbbeb60b`, widening `portKzoneLine` in both byte-identical copies of `port_golden_test.go` to accept `d0426`'s exact `warn` and `refuse` suffixes (while still failing closed on malformed trailing errors).

### Done and left
- Left:
  1. Run `git merge origin/main` in `.worktree/R0492` (do NOT use `zn restack`; do NOT edit `Overrides:` or sequestered `d0426/check.sh`). Note: you do not need to edit `d0426.md` `depends_on:` if doing so would invalidate the contract hash unnecessarily; only update `d0426.md` if required (and if updated, refresh `explainer.html` so `./zn explain d0426` exits `0`).
  2. Verify `internal/porttest` (`TestKzoneStderr` and `TestPortGolden/work/nothing-ready` with fake `zprint` at `5123456` / `10000000`) passes cleanly.
  3. Commit and push cleanly. If `GOFLAGS=-p=2 ./zn finish d0426` is needed after the merge and hits `d0426/check.sh:33` (`ZN_TEST_POOL=off` nested `sandbox-exec`), stop cleanly with a clean committed tree in `questions.md` so we can run unsandboxed `./zn check d0426` (39s) for its proof-cache receipt!
  4. Write & commit `final-refute-001.md` answering `final-review-001` F1 as fixed by landed `c0804` (`R0532`, `37cbbeb60b`), update `trace` (`./zn trace R0492 --check` `ok`), run delta `zz-review R0492 --mode final` (`final-review-002.md`), verify `./zn explain d0426` = `ok`, push `origin R0492/1/d0426`, and run `./zn done R0492 --stage`.

### Key files
- `z-nile/go/internal/porttest/port_golden_test.go`, `z-nile/tests/acceptance/c0594/port_golden_test.go` (updated on `origin/main` at `37cbbeb60b`)

### Tried and failed
- none

## 2026-12-26, d0426, step

### Decided and why
- Merged `origin/main` (`37cbbeb60b`, incl. `c0804` / `R0532`) cleanly into `R0492/1/d0426` at `9408d40956` (zero conflicts; `port_golden_test.go` byte-identical with `c0594/port_golden_test.go`; `Overrides:` unchanged; `R0492` stack stayed `complete`).
- Verified `internal/porttest` (`TestKzoneStderr` + `TestPortGolden/work/nothing-ready` at `13203`, `5123456`, `10000000`), committed and pushed `final-refute-001.md` at `adf0fe07bf`, and posted update + Review 002 start on PR #1630 (`#issuecomment-8111454724`).
- Dispatched delta final review round 2 (`./zn dispatch zz-review R0492 --mode final`, `gemini-4-neon-high`, 4m54s, 144,739 tokens): returned `Verdict: approve`, 0 findings, `Acceptance audit: d0426 pass`. Committed and pushed `final-review-002.md` + `trace-002.md` at `19589a59fa` and posted verdict on PR #1630 (`#issuecomment-8111551153`).
- Stopped with `questions.md` Q1 rather than editing `z-nile/go/internal/cmd/done/done.go` inside `R0492` or rewriting history with `zn restack`: `GOFLAGS=-p=2 ./zn done R0492 --stage` refused because `done.go:349` passes `preOntoBase` (`ca87778357`) instead of `""` (merge-base `37cbbeb60b`) when `preOntoPr == "main"`, sweeping in 34 unrelated `origin/main` items (`R0530`–`R0535`, `c0256`, `c0795`–`c0797`, `c0800`–`c0801`, `c0804`, `d0798`–`d0799`, `f0448`, `f0670`, `f0802`–`f0803`).

### Done and left
- Done (clean and pushed on `R0492/1/d0426`):
  - `final-refute-001.md` (`adf0fe07bf`), `final-review-002.md` + `trace-002.md` (`19589a59fa`, `Verdict: approve`, 0 findings, `Acceptance audit: d0426 pass`).
  - `./zn trace R0492 --check` (`ok: R0492`), `./zn rounds R0492 --kind final` (`settled at round 2`), `./zn explain d0426` (`ok`, `1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`), `./zn promote-check R0492` (`promote-check OK`), `./zn lessons --check` (`SKIP harvest`).
- Left:
  - Resolve `questions.md` Q1 (recommended: land a tiny defect fix in `z-nile/go/internal/cmd/done/done.go:349` passing `""` when `preOntoPr == "main"`, matching `workread.go:1239-1243` and `approve/land.go:114,215`).
  - Run `GOFLAGS=-p=2 ./zn done R0492 --stage` (on an unsandboxed host shell if `d0426/check.sh:33`'s `ZN_TEST_POOL=off` needs nested `sandbox-exec`), human `./zn approve d0426` (re-approval owed for `G8` + contract change), and `./zn done R0492`.

### Key files
- `z-nile/go/internal/cmd/done/done.go:349` (vs `workread.go:1239-1243`, `approve/land.go:114,215`)
- `.trackers/z-nile/rafts/active/R0492/{final-refute-001.md,final-review-002.md,trace-002.md}`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md`

### Tried and failed
- `GOFLAGS=-p=2 ./zn done R0492 --stage` on `19589a59fa`: exited `1` with `R0492 acceptance adaptation refused:` listing 34 unrelated `origin/main` items because `done.go:349` passes `preOntoBase` (`ca87778357`) instead of `""` (`merge-base` `37cbbeb60b`).
- Nested `/usr/bin/sandbox-exec` probe inside Antigravity CLI outer sandbox: `sandbox_apply: Operation not permitted` (`rc=71`).

## 2026-12-26, d0426, step

### Decided and why
- Confirmed prior blocker (`done.go:349` acceptance merge base) is fixed on `origin/main` (`d0805`, merged in `22d3a5a0e2`) and `d0426` is approved (`9efeebf82c`, contract `1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`).
- Stopped with `questions.md` Q1 rather than rewriting pushed history, weakening `guardutil.SyncMergePaths`, or running `./zn finish d0426` (which squashes post-finish review/approval commits and cannot pass `AC7` in this sandbox).
- Two blocks remain on `22d3a5a0e2`:
  1. `22d3a5a0e2` merged `origin/main` (`256acd027f`, incl. `f0750: tributary-describe`) with a manual conflict resolution in `z-nile/go/cmd/zn/commands_test.go` and `z-nile/go/internal/cmd/gostatus/gostatus_test.go` (`102` -> `103`). Because `git merge-tree --write-tree 9efeebf82c 256acd027f` exits `1`, `guardutil.SyncMergePaths` (`layergit.go:430-476`) returns `false, nil`, so both `LayerFinished` (`layergit.go:622-633`, `done.go:707`) and `./zn trace R0492 --check` (`trace.go:580`) refuse `22d3a5a0e2`.
  2. `d0426/check.sh:33` sets `export ZN_TEST_POOL=off`, and this Antigravity CLI outer sandbox denies nested `/usr/bin/sandbox-exec` (`sandbox_apply: Operation not permitted`, `rc=71`), so `AC7` cannot pass here and `staged.md` (`main: eb348b759d`) is stale against `origin/main` (`256acd027f`).

### Done and left
- Done (verified live on `22d3a5a0e2`):
  - `./zn approve d0426 --check`: `d0426 approved 1621f6420ed0... at 2026-12-27T06:21:11Z by Phil Bergen` (`G8` audit pass in `final-review-002.md`).
  - `./zn explain d0426`: `ok`; `./zn rounds R0492 --kind final`: `settled at round 2`; `./zn promote-check R0492`: `promote-check OK`; `./zn lessons --check|--uncovered|--unattributed`: `SKIP harvest`.
  - `go test -count=1 ./cmd/zn -run TestNativeGoCommands` PASS (`0.094s`); `go test -count=1 ./internal/cmd/gostatus -run TestAfterTheCutoverEveryCommandIsGo` PASS (`0.010s`).
  - `./zn kzone`: `data.kalloc.1024: 3975958 (warn 5000000, refuse 10000000)`.
- Left:
  - Resolve `questions.md` Q1: recommended Option 1 resets `R0492/1/d0426` and `origin/R0492/1/d0426` back to `9efeebf82c` (`refs/zn/pushed/R0492/1/d0426`), runs `./zn restack R0492` on an unsandboxed host shell (resolving the 2 command-count test lines to `103`), refreshes review/trace currency if `PatchID` changes, and runs `./zn done R0492`.

### Key files
- `z-nile/go/internal/cmd/guardutil/layergit.go:430-476,622-633`
- `z-nile/go/internal/cmd/trace/trace.go:580,1352`
- `z-nile/go/internal/cmd/done/done.go:349-356,397-412,707,720`
- `z-nile/go/internal/cmd/finish/finish.go:107-143,409`
- `z-nile/go/cmd/zn/commands_test.go`, `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `.trackers/z-nile/issues/active/d0426/{check.sh,approval.md}`, `.trackers/z-nile/rafts/active/R0492/{staged.md,trace-002.md,final-review-002.md}`
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md`

### Tried and failed
- `./zn trace R0492 --check`: exit `1` (`row Commit, commit: table is stale (commit 22d3a5a0e270 added to R0492/1/d0426 after trace.md)`).
- `./zn run --time 5 -- /usr/bin/sandbox-exec -p '(version 1)(allow default)' /usr/bin/true`: `sandbox_apply: Operation not permitted`, `rc=71`.
- `./zn work next R0492 --one`: hung/canceled (same outer-sandbox behavior noted previously).
- `./zn done R0492 --stage`: started `=== R0492 check.sh` because `staged.md` (`eb348b759d`) no longer matches `origin/main` (`256acd027f`); canceled immediately before leaking kzone or hitting `AC7` nested `sandbox-exec`.

## 2026-12-28, d0426, step

### Decided and why
- Followed `exchange/002-answer.md`: verified installed `/Users/philipbergen/.local/bin/zn` (built Dec 27 22:09, includes `d0834` PR #1737 and `c0832` PR #1736) and confirmed zero diff on `approval.md` and `acceptance/` between `9efeebf82c` and `18e8fa61b9`, so `d0834` (`findPreservableApproval`) will preserve `tracker: approve d0426` (`9efeebf82c`) as a trailing commit across `zn finish d0426`.
- Ran `GOFLAGS=-p=2 zn finish d0426` on `18e8fa61b9`: AC1–AC6 all passed via the `znlive` pre-jailed worker pool (`workers: 2`), and only AC7 failed because `d0426/check.sh:33` hardcodes `export ZN_TEST_POOL=off`, disabling the pool so nested `/usr/bin/sandbox-exec` fails inside this Antigravity CLI outer macOS sandbox (`sandbox_apply: Operation not permitted`, `rc=71`).
- Verified the entire AC7 body plus `internal/cmd/gostatus` and both live-app Node tests via the `znlive` pool on `18e8fa61b9` — all green.
- Stopped with `questions.md` Q1 rather than editing sequestered `d0426/check.sh` or attempting to bypass the outer sandbox; `R0492/check.sh` also runs `d0426/check.sh` directly, so both `zn finish d0426` and `zn done R0492` require an environment where `/usr/bin/sandbox-exec` is permitted.

### Done and left
- Done (verified live on `18e8fa61b9`):
  - `zn approve d0426 --check`: `rc=0` (`1621f6420ed0b1ce4df160d8735fda4afa1208bdd6a04a7a4a49255607f412d8`, 2026-12-27T06:21:11Z by Phil Bergen).
  - `zn explain d0426`: `ok` (`rc=0`); `zn rounds R0492 --kind final`: `settled at round 2` (`rc=0`).
  - `GOFLAGS=-p=2 zn finish d0426`: `AC1`–`AC6` PASS (6m37s); only `AC7` failed on `ZN_TEST_POOL=off` nested `sandbox-exec`.
  - AC7 body via `znlive` pool: `gofmt` clean, `go vet` clean, `sigguard` OK, `TestD0426AC7_SkillGuidanceAndNoLuauAcceptance` PASS (`0.18s`), and all 10 Go packages PASS (`internal/kzone` 10.685s, `internal/cmd/kzone` 0.127s, `internal/host` 97.532s, `internal/cmd/work` 17.158s, `internal/cmd/board` 14.275s, `internal/web` 1.713s, `internal/livecmd` 12.129s, `cmd/zn` 95.077s, `internal/modtest` 4.482s, `internal/cmd/gostatus` 1.142s).
  - `app-live.node.js` OK, `app-surfaces.node.js` OK.
- Left:
  - From an unsandboxed host shell in `/Users/philipbergen/code/pickman/.worktree/R0492`: run `GOFLAGS=-p=2 zn finish d0426` (preserves `tracker: approve d0426`), refresh `trace-002.md` if `zn trace R0492 --check` asks after the squash, and run `GOFLAGS=-p=2 zn done R0492`.

### Key files
- `.trackers/z-nile/issues/active/d0426/{check.sh,approval.md}`
- `.trackers/z-nile/rafts/active/R0492/{check.sh,trace-002.md,final-review-002.md,handoff.md}`
- `/Users/philipbergen/.local/bin/zn` (`d0834`, PR #1737)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0492/questions.md`

### Tried and failed
- `zn run --time 5 -- /usr/bin/sandbox-exec -p '(version 1)(allow default)' /usr/bin/true`: `sandbox_apply: Operation not permitted`, `rc=71`.
- `GOFLAGS=-p=2 zn finish d0426`: exited `1` (`6/7 criteria passed`; `AC7` failed with `signal-jail: signal confinement could not be enforced on macOS` because `d0426/check.sh:33` sets `export ZN_TEST_POOL=off`).
