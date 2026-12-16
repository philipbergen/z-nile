# Review NNN: R0300 (final mode)
Inputs: HEAD 5b9344575 (trace skeleton) over 14874d5e8 (d0607 build), `git diff origin/main...HEAD`; d0607.md, guesses.md, approval.md, mutants.md, check.sh, acceptance/controls-run.spec.luau, acceptance/control-env-each.spec.luau; `./zn capture d0607` (ec67699b6); R0300 check.sh; `z-nile/go/internal/gittest`.

Runs by this reviewer (this dispatched session carries `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_COUNT=3`, i.e. the hostile shape):
- `go test ./internal/host -count=1` (through `./zn run --time 900`): ok, 73.6 s.
- `./zn check d0607`: 2/2.
- `z-nile/check.sh --affected`: GATE PASSED (affected), 272 s; `go test (z-nile/go)` ok, `znile/internal/host` 74.2 s.
- `./zn promote-check R0300`: 7 passed, 0 failed.
- `./zn trace R0300 --check`: ok, after filling the table (no stale line).
- `gofmt -l z-nile/go/internal/host`: empty.
- Mutant spot-runs in a `.cache` copy of `z-nile/go`, through `./zn run`: `plainGit` put back on origin/main's `append(os.Environ(), ..., GIT_CONFIG_GLOBAL=...)` shape is killed (`/all/TestInitCheckoutIsOfTheScannedCommit/*` fail at "proves nothing"); the hooks control of `TestInitRunsNoGlobalHooks` put back on origin/main's shape survives all three new tests (F2).
- origin/main's three Init tests in this session: ok (6.3 s) (F1).

## Code checks
- **Correctness**: `controlEnv` passes `HOME`, `XDG_CONFIG_HOME` and `GIT_CONFIG_GLOBAL` as extras; `gittest.Env` drops the inherited values of those names and of `GIT_CONFIG_SYSTEM`, `GIT_CONFIG_NOSYSTEM`, `GIT_CONFIG_COUNT`, `GIT_CONFIG_PARAMETERS`, then appends its own defaults before the extras, and `os/exec` keeps the last value of a duplicated name, so git sees the fixture home, its `.config` and its `.gitconfig`; with `GIT_CONFIG_COUNT` gone, leftover `GIT_CONFIG_KEY_n` are ignored. `inherit` uses `t.Setenv` then `os.Unsetenv`, restored at the end of each subtest; none of the wrapped tests calls `t.Parallel`, so the wrapper's `t.Setenv` is legal (the runs above pass). Pass.
- **Sequestration**: the three-dot name-status lists only `A .../d0607/acceptance/watch.txt`, the file `./zn finish` writes (lesson zz-review/finish-watch-is-generated); no `check.sh` or spec changed. Pass.
- **Weak tests**: the `xdg` case of `TestControlEnvReadsOnlyTheFixtureConfig` cannot fail while `GIT_CONFIG_GLOBAL` is set (git then ignores `$XDG_CONFIG_HOME/git/config`, and global attributes rank below the tree's own `.gitattributes`); the executor saw this and pinned the value in `TestControlEnvPinsXDGAndAllCaseHasEveryVariable` (mutants.md R5). That pin reads the env slice, an internal, but XDG has no observable effect on these controls, so it is the only possible check. The sequestered AC1 spec checks subtest names only (F3). No wall clock or randomness.
- **Design adherence**: the code is the Design's helper and tests, plus one test the build added for R5/R6 and recorded in the Verification log. The Design's Root cause and Reproduction no longer describe the base (F1). No outcome dropped.
- **Architecture rules**: test files only, in `internal/host`; the new import `znile/internal/gittest` is the test-only package made for this (zz-execute lesson go-test-fixtures-isolate-git-and-the-session), allowed by c0521 go-hygiene (green in the gate). Pass.
- **Performance**: the package grows by about 15 to 20 s (the wrapper reruns three tests twice); 67 s before, 74 s now in the gate. The size of the rerun is guess G1, which the human approved (approval.md, 2026-12-15, guesses hash). No product code changes.
- **Judged criteria**: none (Judged and Observed are `none`).
- **Repository safety**: the Go tests write only under `t.TempDir()`/`realTemp`; both specs write only under `<home>/.cache/d0607-controls-run` (and the sibling) and run `go test` with a spec-owned `HOME`, `TMPDIR`, `GOCACHE`; no git write outside a temp fixture, no signal or kill call, no guard file touched (`fence.luau`, `fence.sh`, `git-hooks/`, `ac.sh`, `repo-fence.spec.luau`, `sigguard`, `proc` all absent from the diff). The "Caught only by review" list: no `check.sh` command but `tests/run`; no process handed outside the jail; nothing pushes. Pass.
- **Everything in the first round**: the whole diff was judged; F1 to F3 are all of it.
- **Lessons**: `./zn lessons` for git config, mutants, drift: the Design follows go-test-fixtures-isolate-git-and-the-session and dry-run-promoted-specs-under-the-guard-scan (E6); no finding repeats a lesson. harvest.md's one note names an existing lesson, not a restated finding.
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, …)` line. Pass.
- **Bounded commands**: the Design's experiments ran through `./zn run --time`; no script or spec starts an unbounded process (`go test -timeout 300s` inside a runner spec). The build's Verification log does not say how the mutants ran (F2).
- **Overrides check**: `Overrides: none`; the diff changes no promoted spec. The design's grep of `z-nile/tests/acceptance` finds only specs that read product `.go` files as text, not these test files. Pass.
- **Mutants**: mutants.md has a row for each of R1 to R6, and each named case can fail on an assertion; R1's row covers the two filter-control sites, and one plausible R1 mutant is unlisted (F2).
- **Comprehension goldfish**: the capture's five variables, the Non-goal (no change to Init, `allowedEnv` or any assertion) and every control comment are kept; the d0477 comment is extended, not dropped. Pass.
- **Evidence verification**: the test, check, gate and promote-check claims reproduce (runs above); the Verification log's "same result" hides the base drift (F1).
- **Code simplification**: no dead code; the helper replaces three hand-built environments. `TestInitControlsUnderInheritedGitConfig/none` partly overlaps the tests' own top-level runs but is what AC1 names. Pass.

## Design (d0607: normal, no design review)
d0607 is a normal ticket whose designer ran no design review, so its design is judged here with design mode's checks. Rules are sentences, `Mutants: mutants.md` is set, and every unknown is an experiment that was run with a recorded result (E1 to E7). AC1 and AC2 are real checks. Scope against the capture: the capture asks that the controls run with each variable set and unset; AC2 proves each variable alone at the one helper every control step uses, and AC1 runs the whole tests under none and all. That split is guess G1, approved by the human with the design. Executable from the documents (the build applied it by hand after E1's patch drifted). The change is test-only and touches no guard, gate or data move, so normal is its level; no Level line.

### F1 [low] The Design's Root cause and Reproduction were already stale on the base it was built on, and the Verification log hides that
Where: .trackers/z-nile/issues/active/d0607/d0607.md:33 (Reproduction), :40 (Root cause), Verification log line "drifted ... (same result)"
Evidence: c0545 (9893a08b7, 2026-12-15 07:24 PST, before the ready at 42649f002) already added `GIT_CONFIG_GLOBAL=<home>/.gitconfig` to all three control sites, so on origin/main the inherited `GIT_CONFIG_GLOBAL` the Problem names is already overridden. origin/main's `go test ./internal/host -run '^(TestInitCheckoutIsOfTheScannedCommit|TestInitRunsNoGlobalHooks|TestInitHostileTracker)$'` passes in this session (ok, 6.3 s), even though the session carries both `GIT_CONFIG_GLOBAL` and `GIT_CONFIG_COUNT=3` (keys `core.quotePath`, `credential.helper`). The Design still says main fails "exactly as the Problem says" and that `GIT_CONFIG_GLOBAL` alone fails all four. What is still a live defect on the base is E2's other half: a `GIT_CONFIG_COUNT` (or `GIT_CONFIG_PARAMETERS`) naming `filter.evil.*` stops the two filter-control sites, which on main clear neither. The new tests catch exactly that (my plainGit-on-main's-shape mutant is killed by `all`).
Critique: anyone who reads the record later would think the change fixed a red main that, at build time, was already green for the named cause. The change is still right and worth having (it closes the COUNT/PARAMETERS half and all five variables are now pinned), so the fix is to the record, not the code. The tempting fix, rewriting the Problem, is not allowed: the capture stands.
Consequences: none beyond the record; no code or spec changes.
Recommendation: add one line to the Verification log (the issue document, not a sequestered file) saying c0545 (9893a08b7) had already set `GIT_CONFIG_GLOBAL` at the three sites before the build, that main's remaining failure is an inherited `GIT_CONFIG_COUNT`/`GIT_CONFIG_PARAMETERS` naming the filter (E2), and that this change replaces all three sites with `controlEnv`, which pins all five variables.
Erred: zz-execute
Upstream: none

### F2 [low] An R1 mutant at the hooks control survives every new test and is not listed in mutants.md
Where: z-nile/go/internal/host/init_review_test.go:339; .trackers/z-nile/issues/active/d0607/mutants.md (R1 row)
Evidence: with the hooks control of `TestInitRunsNoGlobalHooks` put back on origin/main's `append(os.Environ(), "HOME="+c.home, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=...", "GIT_CONFIG_COUNT=0", "GIT_CONFIG_PARAMETERS=")`, `go test -run '^(TestInitControlsUnderInheritedGitConfig|TestControlEnvReadsOnlyTheFixtureConfig|TestControlEnvPinsXDGAndAllCaseHasEveryVariable)$'` is ok (18.3 s). That shape already neutralises all five variables for a hooks-only control, so the mutant gives the same result for every variable the capture names. R1 says "never in an environment appended to `os.Environ()`", and the R1 row names only the filter control, with no word on this site. mutants.md also does not say how its mutants were run.
Critique: the mutant is equivalent for the five variables, so this is a record gap, not a hole in the tests. But R1 is written as a structural rule that no test can see at this site, and the next control step built by hand on `os.Environ()` with some other variable (`GIT_DIR`, `GIT_INDEX_FILE`) would not be caught. The tempting fix, a source-text pin on `os.Environ()` in the test files, brings the source-text-pin rules (comments, strings, helpers) for little gain.
Consequences: a pin would need to strip comments and strings and allow the product's own `os.Environ()` uses; listing the mutant as equivalent needs nothing more.
Recommendation: add a row to mutants.md: R1, hooks control on origin/main's shape, `survived (equivalent: that shape already clears COUNT/PARAMETERS and sets GLOBAL/NOSYSTEM; the five variables cannot reach it)`, and one line naming the command the mutants ran under (`./zn run --time ... -- go test ...` on a scratch copy). No spec change.
Erred: zz-execute
Upstream: none

### F3 [low] The sequestered AC1 spec checks subtest names, so a hollow `all` case would pass check.sh; only the executor's Go pin guards it
Where: .trackers/z-nile/issues/active/d0607/acceptance/controls-run.spec.luau:72-88; z-nile/go/internal/host/control_env_test.go:130
Evidence: AC1's spec asserts `--- PASS: TestInitControlsUnderInheritedGitConfig/all/<test>` and no "proves nothing". With `gitConfigCases` building an empty `all` (mutants.md R6), `/all/...` is just a second `none` run, and `./zn check d0607` would still pass 2/2. The build found this (R6 survived E1's tests) and added `TestControlEnvPinsXDGAndAllCaseHasEveryVariable`, which kills it, but that test runs only in the gate's `go test ./...`, not in either acceptance spec. The same holds for the R5 XDG pin.
Critique: an acceptance criterion that a wrong test implementation can pass is the kind of hole the design review should have caught. It is low here because the raft's check.sh RC0 runs the project gate, whose `go test ./...` runs the pin, so nothing reaches main that way. Sequestered files cannot be edited now (zz-execute), and the guard that closes the hole is in place.
Consequences: the pin must stay in the package. If someone later deletes it as "tests of test data", AC1 is hollow again with nothing to say so.
Recommendation: keep the pin, and name `TestControlEnvPinsXDGAndAllCaseHasEveryVariable` in the Regression guard's "New permanent regression cases" line (issue document) as the guard for AC1's `all` case and for R5. No change to check.sh or the specs.
Erred: zz-test
Upstream: z-design

## Judged criteria (final mode)
- none: d0607 has no Judged or Observed criterion.

Verdict: approve
