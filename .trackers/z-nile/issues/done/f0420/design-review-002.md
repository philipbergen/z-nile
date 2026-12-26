# Review 002: f0420 (design mode)
Inputs: HEAD a4b9012b6735d52cbe0f8e2df09476ab1fc18e5f; stage .cache/plumbing/f0420/.trackers/z-nile/issues/f0420/{design-review-001.md,design-refute-001.md,f0420.md,check.sh,explainer.html,acceptance/delta_test.go,acceptance/workers_live_test.go}

Round 1 F2, F3, F4, F5, and F6 are verified fixed in the staged design. The findings below cover only defects remaining or introduced in the Round 1 fixes to F1, F7, and F8.

### F1 [high] Round 1 F7 fix leaves sequestered `TestAC4` unsatisfiable on real `zn` (`addIssue`/`addRaft` write unrunnable `check.sh` files and `TestAC4` calls `zn finish`)
Where: `.trackers/z-nile/issues/f0420/acceptance/delta_test.go:259,316,440-467`
Evidence:
1. `addIssue` (`delta_test.go:259`) writes `#!/usr/bin/env bash\ncheck "AC1: works" true\n` and `addRaft` (`delta_test.go:316`) writes `#!/usr/bin/env bash\ncheck "RC1: ok" true\n`. Neither script sources `z-nile/lib/ac.sh` nor defines a `check` shell function, and `newFixture` never copies `z-nile/lib/ac.sh` into the fixture.
2. `TestAC4_MultiBaseRestackAndDoneOrder` (`delta_test.go:446`) runs `mustRun(t, wtR, f.env, f.zn, "finish", "f0030")`. Real `zn finish` (`z-nile/go/internal/cmd/finish/finish.go:185`) calls `deliveryutil.RunCheck` (`deliveryutil/checks.go:127`), which runs `bash .trackers/z-nile/issues/active/f0030/check.sh`. Executing `check "AC1: works" true` without `check` defined exits 127 (`check: command not found`), so `zn finish f0030` fails unconditionally with `f0030 check.sh failed; not finished`. (`zn finish` also runs `PreflightSteps()` and `WatchCapture`, which assume full-repo preflight scaffolding absent from `newFixture`.)
3. Even if layer 1 is finished without `zn finish`, `TestAC4` line 467 runs `zn done R0030`. Real `zn done` (`z-nile/go/internal/cmd/done/done.go:359`) runs `deliveryutil.RunCheck` on `R0030/check.sh` *before* reaching the unlanded-base refusal at `done.go:596` (`"not landed"`). With `addRaft`'s unrunnable `check.sh`, `zn done R0030` fails unconditionally with `R0030 check.sh failed; not done` and never prints `"not landed"`.
4. The Round 1 real-`zn` red run did not expose this because `TestAC4` failed earlier at `ready R0030 --on R0010 --on R0020`, while the E10 stub run bypassed real `zn finish` and `zn done`.
Critique: Because `acceptance/delta_test.go` is sequestered during execution, an executor with a 100% correct multi-base implementation will still deadlock on `TestAC4`. A tempted quick fix—skipping `zn finish` in `TestAC4` without fixing `addRaft`'s `check.sh`—still fails `zn done R0030` at `done.go:359`.
Consequences: Defining a minimal `check() { shift; "$@"; }` helper inside `addIssue`'s and `addRaft`'s fixture `check.sh` files makes both scripts exit 0 under `bash` while retaining the `check "AC1: works" true` / `check "RC1: ok" true` lines that `LintCheckItem` expects. Amending `zn start R0030`'s `tracker: start R0030` commit directly into a single commit `"f0030: Top R"` (matching `makeFinishedLayer` and `guardutil.Finished`) followed by the post-finish `final-review-001.md` commit (allowed by `guardutil.IsPostFinishPath`) avoids invoking `zn finish`'s full-repo preflight in a minimal unit fixture while exercising real `work next --one`, `restack`, and `done`.
Recommendation:
1. Update `addIssue` (`delta_test.go:259`) to write `#!/usr/bin/env bash\ncheck() { shift; "$@"; }\ncheck "AC1: works" true\n` and `addRaft` (`delta_test.go:316`) to write `#!/usr/bin/env bash\ncheck() { shift; "$@"; }\ncheck "RC1: ok" true\n`.
2. In `TestAC4` (`delta_test.go:440-450`), after `mustRun(t, wtR, f.env, f.zn, "start", "R0030")`, stage `r.txt` and run `git commit --amend -m "f0030: Top R"` (removing the separate `git commit` + `mustRun(..., "finish", "f0030")`), then commit `final-review-001.md` and push `R0030/1/f0030`.
3. Verify the exact `TestAC4` sequence (`ready --on R0010`, `start`, amend `"f0030: Top R"`, commit `final-review-001.md`, `done R0030`) against the real `./zn` binary on a single-base fixture in `.cache/.tmp/` so `done R0030` is observed printing `"not landed"` (and not `check.sh failed`), and record that observation in `Verification log`.
Lesson: z-design/experiment-records-what-the-script-prints
Erred: z-design
Upstream: none

### F2 [high] Round 1 F8 fix stamps the unstaged `origin/main` contract hash into `explainer.html`, failing `zn explain f0420` against the staged contract
Where: `.trackers/z-nile/issues/f0420/explainer.html:5`, `.trackers/z-nile/issues/f0420/design-refute-001.md` (F8)
Evidence:
1. `explainer.html:5` contains `<meta name="zn-contract" content="73c16411f1517a777d91be150745da8395b0f9d78ef51493ff1d6c6f48706d0c">`.
2. That hash is the contract hash of the *old, unstaged* `origin/main` `.trackers/z-nile/issues/f0420/` (because `z-nile/go/internal/cmd/explain/explain.go:75` opens `env.RepoRoot` and ignores `ZN_STAGE_DIR`, so running `./zn explain f0420` in the main checkout prints `contract 73c16411f151...` and `has no explainer page`).
3. Running `.cache/bin/zn explain f0420` on an isolated copy of the staged folder (`.cache/plumbing/f0420/.trackers/z-nile/issues/f0420` plus `z-nile/projects.toml`, with `ZN_TOP`/`ZN_LAUNCHER_TOP`/`ZN_STAGE_DIR`/`ZN_STAGE_ROOT` unset) exits 1 with:
   `contract 2eb5684df3240a5c30267085edc208f4d157046cb538a06b6be37f6e0a0620cd`
   `- .trackers/z-nile/issues/f0420/explainer.html: explains contract 73c16411f151, not 2eb5684df324`
4. `design-refute-001.md` F8 claimed `contract hash matching ./zn explain f0420 (exit 0)` without having observed exit 0 on either checkout.
Critique: As soon as this prep PR merges to `main`, `./zn explain f0420` and `./zn approve f0420` will immediately fail on the mismatched contract hash, blocking approval and readying. A tempted fix—updating `explainer.html` before closing F1, F3, and F4—will produce another stale hash because editing `check.sh`, `acceptance/*.go`, or `f0420.md` changes the contract hash again.
Consequences: Because `./zn explain` reads `RepoRoot` rather than `ZN_STAGE_DIR`, verifying a staged explainer requires running `.cache/bin/zn explain f0420` against a throwaway copy in `.cache/.tmp/` *after* all edits to `f0420.md`, `check.sh`, and `acceptance/*.go` are finished.
Recommendation: After fixing F1, F3, and F4, create a scratch tree with `./zn tmp new explain-check`, copy `z-nile/projects.toml` and the final staged `.trackers/z-nile/issues/f0420` into it, run `git init -q` inside it, run `env -u ZN_TOP -u ZN_LAUNCHER_TOP -u ZN_STAGE_DIR -u ZN_STAGE_ROOT /Users/philipbergen/code/pickman/.cache/bin/zn explain f0420` to obtain the exact final contract hash, update `<meta name="zn-contract" content="...">` in `.trackers/z-nile/issues/f0420/explainer.html`, re-run `.cache/bin/zn explain f0420` in the scratch tree until it prints `ok` with exit 0, and remove the scratch tree with `./zn tmp rm`.
Erred: z-design
Upstream: none

### F3 [high] Round 1 F1 port `acceptance/workers_live_test.go` drops AC45's default-state-folder refusal check and weakens AC42 to a single static fake-claim call
Where: `.trackers/z-nile/issues/f0420/acceptance/workers_live_test.go:88-99,154-171`, `.trackers/z-nile/issues/f0420/f0420.md` (`## Acceptance criteria` -> AC42, AC45)
Evidence:
1. Checked AC45 requires: `"An unsafe ZN_ACCOUNT label is not sent and a spec's ./zn work next in the default state folder registers no worker (step 4b regression)."` Round 1 F1 explicitly required `"verifying default-dir refusal without embedding banned fence tokens in Luau/shell"`. In `workers_live_test.go:154-171`, `TestAC45_UnsafeAccountNotSent` tests only `ZN_ACCOUNT=bad!acct@evil` and never tests default-state-folder refusal at all.
2. Checked AC42 requires: `"Two sessions with different pids on one tracker are both registered; the second is not given the unit the first holds, a named held unit answers wait naming the holder, and after the first releases the second takes it (step 4b regression)."` `TestAC42_TwoWorkersDoNotDoubleClaimHeldUnit` (`workers_live_test.go:88-99`) runs only a single named `work next f0010` against a hardcoded claim from `other-999@host`: it never tests unnamed pickup skipping the held unit or taking `f0010` after release.
Critique: Deleting `workers-live.spec.luau` without porting AC45's default-state-folder refusal and AC42's skip-and-takeover behavior silently drops Checked regression coverage that `f0420.md` promises. A tempted fix—setting `PICKMAN_FENCE_SPECS=1` in a shell wrapper—would trip `repo-fence` again.
Consequences: `z-nile/go/internal/livecmd/client.go:67` enforces default-state-folder refusal on `ZN_BOUNDED_DEADLINE` as well as fence markers, and `repo-fence` does not ban `ZN_BOUNDED_DEADLINE`, so `TestAC45` can run `znlive` (or `zn work next` with a built `znlive` or `ZN_LIVE=on`, `ZN_LIVE_DIR` unset, and `ZN_BOUNDED_DEADLINE=9999999999`) cleanly without any banned fence token.
Recommendation:
1. Extend `TestAC45_UnsafeAccountNotSent` (`workers_live_test.go:154-171`) to also build/run `znlive` (or run `zn work next` with `ZN_LIVE=on`, `ZN_LIVE_BIN` pointing at a temp-built `znlive`, `ZN_LIVE_DIR` unset, and `ZN_BOUNDED_DEADLINE=9999999999`) and assert that no worker is registered and no default `.cache/live` state is created in the fixture.
2. Extend `TestAC42_TwoWorkersDoNotDoubleClaimHeldUnit` (`workers_live_test.go:88-99`) with a stateful fake `znlive` (or two pids) covering all three clauses of AC42: named `work next f0010` waits naming the holder, unnamed `work next` skips held `f0010` and picks unheld `f0020`, and once `f0010` is released the second worker claims `f0010`.
3. Update the stale `workers-live.spec.luau` reference in `f0420.md` `## Regression guard` (line 288) and the stale `guardutil.ParseOnList` references in `### Maintainability` (line 216) and `## Implementation steps` step 2 (line 339) to match `workers_live_test.go` and `trackerfmt.ParseReadyTrailers`.
Lesson: zz-test/no-vacuous-pass
Erred: z-design
Upstream: none

### F4 [medium] Round 1 F1 `check.sh` calls `ensure_zn` inside `check`'s subshell, rebuilding `./cmd/zn` 18 times and leaking 18 temp binary directories per run
Where: `.trackers/z-nile/issues/f0420/check.sh:17-42`, `z-nile/lib/ac.sh:115`
Evidence:
1. `z-nile/lib/ac.sh:115` executes each `check` command inside a command substitution subshell: `if out=$("$@" 2>&1); then`.
2. `check.sh:39` calls `ensure_zn` inside `gotest`, which runs in that subshell. Setting `BUILD_TMP` and `ZN_BIN` inside the subshell never updates the parent shell's variables, so all 18 `check` invocations rebuild `./cmd/zn` from scratch into 18 separate `z-nile/.cache/f0420-bin.XXXXXX` directories.
3. Because bash does not run a parent shell's `trap cleanup_build EXIT` when a command-substitution subshell exits, none of the 18 `f0420-bin.XXXXXX` directories (each holding a full `zn` binary) are ever removed.
Critique: Every `./zn check f0420` run wastes 18 builds and leaves ~18 leaked `zn` binaries in `z-nile/.cache/`. A tempted fix—calling `ensure_zn` unconditionally at top level—would run `go build` during `AC_LIST=1`, violating `ac.sh`'s list-only contract.
Consequences: Guarding a single top-level build with `[[ -z ${AC_LIST:-} ]]` keeps `AC_LIST=1` completely free of builds/side effects, sets `BUILD_TMP` and `ZN_BIN` in the parent shell so all 18 `gotest` subshells reuse the single binary, and ensures the parent shell's `trap cleanup_build EXIT` removes `BUILD_TMP` on every exit.
Recommendation: In `check.sh`, call `if [[ -z ${AC_LIST:-} ]]; then ensure_zn || exit 1; fi` once before the `check "AC1: ..."` lines (after `trap cleanup_build EXIT`), and remove the `ensure_zn || return 1` call from inside `gotest` (or keep it only as a defensive guard when `$ZN_BIN` is empty). Record the green `./zn promote-check f0420` result in `Unknowns & experiments` / `Verification log`.
Erred: z-design
Upstream: none

Verdict: changes
