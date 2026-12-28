# Review 001: R0581 (final mode)
Inputs: 3de491c0f5 (top layer 0d0ef5eca4), git diff origin/main...HEAD, .trackers/z-nile/rafts/active/R0581/R0581.md, .trackers/z-nile/issues/active/c0837/c0837.md, .trackers/z-nile/issues/active/c0837/check.sh, .trackers/z-nile/issues/active/c0837/acceptance/c0837_test.go, .trackers/z-nile/issues/active/c0837/explainer.html, trace.md, ZN_PROOF_CACHE=off zn check c0837

### F1 [high] `PorttestPackages()` omits three subprocess-exercised `internal/cmd/*` packages (`run`, `worktree`, `wrap`), letting edits to them skip `internal/porttest`
Where: z-nile/go/internal/goaffected/goaffected.go:109-145
Evidence: Running `go run -C z-nile/go ./cmd/goaffected --repo-root "$PWD" -- <file>` for `z-nile/go/internal/cmd/run/run.go`, `z-nile/go/internal/cmd/wrap/wrap.go`, and `z-nile/go/internal/cmd/worktree/worktree.go` selects only `./cmd/zn`, the package itself, and `./internal/modtest` — excluding `./internal/porttest`. Yet `internal/porttest` exercises all three through the compiled `cmd/zn` binary via subprocesses:
1. `internal/cmd/run`: `watch-kick/off-and-on` (`z-nile/go/internal/porttest/testdata/port/golden-watch-kick__off-and-on.txt`) invokes `zn watch-kick`, which runs `reap.NetScript` (`z-nile/go/internal/cmd/reap/reap.go:22`: `./zn run --time 3600 -- ./zn watch-net ...`).
2. `internal/cmd/wrap`: `dispatch/tripwire-main`, `dispatch/chain-design`, `dispatch/chain-ready`, `dispatch/gate-refuses`, and `dispatch/head-moved` (`z-nile/go/internal/porttest/port_cases_run_test.go:373-378,454,500,578`) run `git add`/`git commit`/`git push` inside dispatched steps with `z-nile/bin` first on `PATH`, where `z-nile/bin/git:87` executes `exec "$zn" wrap -- git "$@"`.
3. `internal/cmd/worktree`: `dispatch/chain-design` (`z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt:9`) and raft dispatches (`z-nile/go/internal/cmd/dispatch/step.go:469,1494` -> `z-nile/go/internal/cmd/dispatch/gate.go:513`) invoke `./zn worktree <name>`.
Critique: `c0837.md`'s Solution and Steelman require `internal/porttest` to remain selected for every package it actually exercises with zero regression blind spot. Listing only directly invoked and `golden-*` commands misses handlers invoked via subprocesses from `watch-kick`, `dispatch`, and `z-nile/bin/git`. A tempted fix is to add only one of the three or revert `RuntimeEdges()["cmd/zn"]` to transitive.
Consequences: Adding `internal/cmd/run`, `internal/cmd/worktree`, and `internal/cmd/wrap` to `PorttestPackages()` closes all three subprocess blind spots without breaking AC1 (verified with `go list -C z-nile/go -f '{{.ImportPath}}: {{.Deps}}' ./internal/cmd/run ./internal/cmd/wrap ./internal/cmd/worktree`: none import `dream`, `pdi`, or `eval`). The `PorttestPackages()` doc comment should note these subprocess-exercised handlers beside the golden/direct ones, and unit tests should pin them so they cannot regress.
Recommendation: Add `"internal/cmd/run"`, `"internal/cmd/worktree"`, and `"internal/cmd/wrap"` in sorted order to `PorttestPackages()` in `z-nile/go/internal/goaffected/goaffected.go`, update its doc comment to name the subprocess-exercised handlers, and add a case in `TestSelectNarrowsCmdZnRuntimeEdge` (`z-nile/go/internal/goaffected/goaffected_test.go`) asserting that changes to `internal/cmd/run`, `internal/cmd/worktree`, and `internal/cmd/wrap` select `./internal/porttest` without `./internal/cmd/sync`.
Erred: z-design
Upstream: none

### F2 [medium] `TestPorttestPackagesCoverGoldens` marks its cross-package `testdata/port` read `// affected: local`, so adding a new golden file does not run the guard under `--affected`
Where: z-nile/go/internal/goaffected/goaffected_test.go:332-335
Evidence: `TestPorttestPackagesCoverGoldens` reads `filepath.Join("..", "porttest", "testdata", "port")` under `// affected: local (reads sibling package testdata/port inside the z-nile/go module)`. Running `go run -C z-nile/go ./cmd/goaffected --repo-root "$PWD" -- z-nile/go/internal/porttest/testdata/port/golden-pdi__new.txt` outputs only `./internal/porttest` and omits `./internal/goaffected`.
Critique: `c0837.md` relies on `TestPorttestPackagesCoverGoldens` as the guard that fails when a new `golden-*` command prefix is added without updating `PorttestPackages()`. Because `testdata` edits select only their own package (`internal/porttest`) and tooling PRs gate with `--affected`, marking the cross-package read `// affected: local` satisfies `internal/modtest`'s `TestOutsideReadsAreWatched` syntactically while leaving the guard unwired when new goldens land. A tempted fix is to move the test into `internal/porttest` and import `internal/goaffected`, which would unnecessarily trigger slow `internal/porttest` runs on `internal/goaffected` edits.
Consequences: Adding `{"z-nile/go/internal/porttest/testdata/port", []string{"internal/goaffected"}}` to `WatchedScripts()` (matching the existing `{"z-nile/go/cmd/zn/commands.go", []string{"internal/cmd/gostatus"}}` pattern at `goaffected.go:91`) selects fast `./internal/goaffected` whenever a golden file is added or edited under `testdata/port`, without making `internal/goaffected` edits trigger `internal/porttest`. `TestOutsideReadsAreWatched` will verify the `// affected: z-nile/go/internal/porttest/testdata/port` directive, and `f0615/ac1_goaffected_test.go` will verify the row targets an existing directory and valid package.
Recommendation: Add `{"z-nile/go/internal/porttest/testdata/port", []string{"internal/goaffected"}}` to `WatchedScripts()` in `z-nile/go/internal/goaffected/goaffected.go`, replace `// affected: local (...)` at `z-nile/go/internal/goaffected/goaffected_test.go:332` with `// affected: z-nile/go/internal/porttest/testdata/port`, and add a case in `TestSelectNarrowsCmdZnRuntimeEdge` asserting that `z-nile/go/internal/porttest/testdata/port/golden-pdi__new.txt` selects both `./internal/goaffected` and `./internal/porttest`.
Erred: zz-test
Upstream: z-design

## Code & design mode checks
- **Correctness**: F1 and F2 above. `ZN_PROOF_CACHE=off zn check c0837` passed 4/4 (AC1–AC4, including `gofmt`, `go vet ./internal/goaffected ./internal/modtest`, `cmd/sigguard ./internal/goaffected`, `go test -count=1 ./internal/goaffected ./internal/modtest`, and `f0615` `TestF0615AC1_RowsEdgesAndTheAlwaysRunPackageOnTheRealModule`).
- **Sequestration**: pass (`git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` lists only `A .trackers/z-nile/issues/active/c0837/acceptance/watch.txt` written by `zn finish`; `check.sh` and `acceptance/c0837_test.go` are unchanged).
- **Weak tests**: unit tests are parallel, deterministic, and assert public behavior (aside from F2).
- **Design adherence**: matches `c0837.md`; the `reverseWith` extraction for testing non-`"cmd/zn"` `RuntimeEdges()` is recorded in `Verification log`.
- **Architecture rules (`zz-arch`)**: stdlib-only Go, no CGO, `gofmt`/`go vet` clean, exported `PorttestPackages()` documented in one line, pure core over data.
- **Performance**: O(|PorttestPackages()|) slice iteration in `reverseWith`, negligible.
- **Repository safety**: no real-repo writes, no guard weakening, no signal/kill changes; `c0837_test.go` builds its binary under `.cache/c0837-bin`.
- **Lessons**: checked `zn lessons --for R0581 --diff --mode final --when build --full`; `[gate] lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Ruling line**: none in diff.
- **Bounded commands**: all experiments E1–E4 bounded (`zn run --time 60` or `zn check`); no unbounded commands in diff.
- **Overrides**: `Overrides: none`; no promoted acceptance specs modified.
- **Mutants**: skipped per `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Avoid list & Taste**: checked `z-nile/README.md` Avoid section and `taste.md`; compliant.
- **Unreviewed design (`c0837`, `risk: normal`, no `design-review-NNN.md`)**: audited against Design mode checks (scope fidelity vs `zn capture c0837`, Producer/Consumer/Lifecycle Matrix, `zn explain c0837` ok, E1–E4 including stub-fixture sanity check). F1 and F2 are fixable in one build revision without touching sequestered files or redesigning; no `Level:` raise required.
- **Traceability**: `zn trace R0581 --check --file .../trace.md` returned `ok: R0581`.

## Judged criteria (final mode)
- none

Verdict: changes
