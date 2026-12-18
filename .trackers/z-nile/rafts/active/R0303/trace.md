# Trace: R0303

Commit: 73ce6cae109b65ded90daa997150fbb0249efc6d

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0615:P1: Any edit under z-nile/go triggers go test ./... across every package in the module, and serial subprocess-heavy tests in internal/host and internal/porttest stretch Go test stages past 100 seconds. | .trackers/z-nile/issues/active/f0615/f0615.md:20-23, .trackers/z-nile/issues/active/f0615/f0615.md:153-158 | .trackers/z-nile/issues/active/f0615/check.sh:96-101 (ac1, ac2_gate_test.go, ac3, leaf_and_checkpoint, ac6) | z-nile/check.sh:328-362, z-nile/go/internal/goaffected/goaffected.go:196-276, z-nile/go/internal/gittest/template.go:43-101, z-nile/go/internal/gobudget/gobudget.go:46-174 |
| f0615:S1: Compute the exact transitive reverse-dependency closure of changed z-nile/go files via go list -deps (plus any package whose testdata or watched root scripts changed) so check.sh --affected tests only affected Go packages. | .trackers/z-nile/issues/active/f0615/f0615.md:29, .trackers/z-nile/issues/active/f0615/f0615.md:50-151 | .trackers/z-nile/issues/active/f0615/check.sh:92, .trackers/z-nile/issues/active/f0615/check.sh:96-97 (TestF0615AC1_*, TestF0615AC2_TheGateNarrowsGoTests, suites ./internal/goaffected ./internal/modtest) | z-nile/go/internal/goaffected/goaffected.go:56-90, z-nile/go/internal/goaffected/goaffected.go:112-276, z-nile/go/cmd/goaffected/main.go:29-62, z-nile/check.sh:328-362 |
| f0615:S2: Refactor independent slow test cases in z-nile/go/internal/host, cmd/zn, and internal/porttest to use isolated per-subtest temp directories and t.Parallel() so full Go test runs (including edits touching shared upstream dependencies, fixtures, or scripts that fan out to all packages) finish in under 12 seconds and incremental runs scoped to a single leaf package finish in under 3 seconds. | .trackers/z-nile/issues/active/f0615/f0615.md:30-32, .trackers/z-nile/issues/active/f0615/f0615.md:153-239 (12s full-suite verdict split by owner decision to f0643; f0615 delivers <3s leaf run, gobudget, gittest.Template, and module-wide parallel campaign) | .trackers/z-nile/issues/active/f0615/check.sh:93-94, .trackers/z-nile/issues/active/f0615/check.sh:98, .trackers/z-nile/issues/active/f0615/check.sh:100-101 (TestF0615AC3_*, leaf_and_checkpoint, TestF0615AC6_*) | z-nile/go/internal/gittest/template.go:43-118, z-nile/go/internal/cmd/dispatch/fixture_test.go:127-148, z-nile/go/internal/modtest/rules_test.go:160-279, z-nile/go/internal/gobudget/gobudget.go:116-174, z-nile/go/cmd/gobudget/main.go:43-165 |
| f0615:AC1: `cmd/goaffected` selects exactly the reverse-dependency closure of a change through `go list -deps` (imports, test imports, external test imports, transitive dependencies and `cmd/zn`'s runtime edges), scopes `_test.go` and `testdata` changes to their own package, seeds the packages of a watched file's row, adds `internal/modtest` for any `.go` change, gives `./...` for `go.mod`, `go.sum`, a module-root `.go` file and a `.go` file in a folder that is no package, exits 1 naming `go list -deps` when the module does not load and 2 on a bad flag, prints nothing for an unrelated path, and reads the changed paths from git when given none; `internal/modtest`'s `TestOutsideReadsAreWatched` names an unwatched outside read, walk-up start or build; and the `internal/goaffected` and `internal/modtest` package tests pass. | .trackers/z-nile/issues/active/f0615/f0615.md:50-142, .trackers/z-nile/issues/active/f0615/f0615.md:343 | .trackers/z-nile/issues/active/f0615/check.sh:92, .trackers/z-nile/issues/active/f0615/check.sh:96 (ac1_goaffected_test.go TestF0615AC1_*, suites ./internal/goaffected ./internal/modtest) | z-nile/go/internal/goaffected/goaffected.go:56-276, z-nile/go/internal/goaffected/goaffected_test.go:68-222, z-nile/go/cmd/goaffected/main.go:29-62, z-nile/go/internal/modtest/reads_test.go:32-227 |
| f0615:AC2: `z-nile/check.sh` runs the Go test stage in `--affected` and `--static` on exactly the selector's packages (shown on `--plan`'s `go test:` line, and end to end: an unaffected failing package is skipped, an affected one fails the gate), runs it narrowed for a change to only a watched file, runs none for an unrelated change, keeps `./...` in `--full`, and keeps the old rule (`./...` exactly when the change touches `z-nile/go`) when the selector fails (saying so on stderr with the selector's first error line) or is absent (silently). | .trackers/z-nile/issues/active/f0615/f0615.md:143-151, .trackers/z-nile/issues/active/f0615/f0615.md:344 | .trackers/z-nile/issues/active/f0615/check.sh:20-21, .trackers/z-nile/issues/active/f0615/check.sh:97 (ac2_gate_test.go TestF0615AC2_TheGateNarrowsGoTests; passes --project z-nile only) | z-nile/check.sh:328-362, z-nile/check.sh:432-435, z-nile/check.sh:687-708, z-nile/go/internal/watchmap/select.go:200-233, z-nile/go/internal/proofcache/proofcache.go:84, z-nile/go/internal/proofcache/proofcache.go:347-392, z-nile/go/internal/proofcache/cli_support.go:66-74 |
| f0615:AC3: `internal/modtest`'s `TestEveryTestIsParallelOrSaysWhy` and `TestTemplateUsersCleanUp` pass on the real module and name each injected violation (a test or subtest with no `t.Parallel()` and no non-empty `// serial:` reason, a non-literal subtest function with no reason, a package using `gittest.Template` with no cleaning `TestMain`); `gittest.Template` behaves as R9 states; porttest builds its fixture template once and runs `TestPortGolden` and `TestPortHostRefusal` (each command a subtest) in parallel, `newRig` builds through `gittest.Template`, and each of porttest's three test files equals its promoted copy under `z-nile/tests/acceptance/c0594/` byte for byte (c0644 delivers porttest's facts; f0615 changes neither copy); and the `internal/gittest` and `internal/modtest` package tests pass. | .trackers/z-nile/issues/active/f0615/f0615.md:136-142, .trackers/z-nile/issues/active/f0615/f0615.md:159-193, .trackers/z-nile/issues/active/f0615/f0615.md:345 | .trackers/z-nile/issues/active/f0615/check.sh:93, .trackers/z-nile/issues/active/f0615/check.sh:98 (ac3_parallel_test.go TestF0615AC3_*, suites ./internal/gittest ./internal/modtest) | z-nile/go/internal/modtest/rules_test.go:160-279, z-nile/go/internal/gittest/template.go:43-177, z-nile/go/internal/gittest/template_test.go:1-265, z-nile/go/internal/gittest/main_test.go:1-13, z-nile/go/internal/cmd/dispatch/fixture_test.go:127-148, z-nile/go/internal/cmd/dispatch/main_test.go:1-15 |
| f0615:AC4: `z-nile/go` passes `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .` and keeps a `go.mod` with no `require`; every exported name of `internal/goaffected`, `cmd/goaffected`, `internal/gobudget`, `cmd/gobudget`, `internal/modtest` and `internal/gittest/template.go` has a doc comment and each package a package doc; zz-test names the selector, `go list -deps`, `internal/modtest`, `// serial:`, `// affected:`, `gittest.Template` and `cmd/gobudget`, and says where it describes `--plan` that the plan runs `cmd/goaffected`; zz-arch's `z-nile/go/` layout row names the five new packages beside `module znile` and `standard library only`. | .trackers/z-nile/issues/active/f0615/f0615.md:240-242, .trackers/z-nile/issues/active/f0615/f0615.md:346 | .trackers/z-nile/issues/active/f0615/check.sh:20-21, .trackers/z-nile/issues/active/f0615/check.sh:99 (ac4_docs_hygiene_test.go TestF0615AC4_*) | z-nile/go/internal/goaffected/goaffected.go:1-90, z-nile/go/cmd/goaffected/main.go:1-27, z-nile/go/internal/gobudget/gobudget.go:1-35, z-nile/go/internal/gobudget/wrap.go:14-51, z-nile/go/cmd/gobudget/main.go:1-27, z-nile/go/internal/modtest/doc.go:1-6, z-nile/go/internal/gittest/template.go:34-43 |
| f0615:AC5: The single-leaf affected Go run, timed as the gate runs it (`cmd/goaffected` on `z-nile/go/cmd/sigguard/main.go` selecting exactly `./cmd/sigguard` and `./internal/modtest`, `go run ./cmd/sigguard .`, then `pickman_signal_jail -- go test -count=1` of the selection, warm build cache), finishes in under 3 seconds; and one `pickman_signal_jail -- go run ./cmd/gobudget --cpu --attempts 1` over the whole uncached module runs every package green and prints its full report (attempt line with the CPU count, slowest by elapsed and by CPU), kept in `.cache/f0615-gobudget.txt` (the name removed first and created exclusively, never written through a link) for the Verification log (the checkpoint; the 12-second verdict is f0643's). | .trackers/z-nile/issues/active/f0615/f0615.md:46, .trackers/z-nile/issues/active/f0615/f0615.md:258, .trackers/z-nile/issues/active/f0615/f0615.md:347 | .trackers/z-nile/issues/active/f0615/check.sh:54-89, .trackers/z-nile/issues/active/f0615/check.sh:100 (leaf_and_checkpoint) | z-nile/go/cmd/goaffected/main.go:29-62, z-nile/go/internal/goaffected/goaffected.go:196-276, z-nile/go/cmd/gobudget/main.go:43-165, z-nile/go/internal/gobudget/gobudget.go:136-174 |
| f0615:AC6: `cmd/gobudget` warms the build untimed, stops at the first attempt within budget, runs exactly `--attempts` attempts when over budget, exits 0 within budget and 1 over budget or on a failing package (naming each, including a package with no final action, and never a passing one), lists the slowest packages by elapsed with the CPU count on the attempt line, waits for the load only as `--load-max`, `--load-wait` and `--load-poll` say, passes `-exec "<self> --wrap <log>"` with `--cpu`, runs the given packages, and exits 2 on a bad flag without starting `go`; `--wrap` exits with the wrapped binary's code and appends one CPU line; and the `internal/gobudget` package tests pass. | .trackers/z-nile/issues/active/f0615/f0615.md:195-238, .trackers/z-nile/issues/active/f0615/f0615.md:348 | .trackers/z-nile/issues/active/f0615/check.sh:94, .trackers/z-nile/issues/active/f0615/check.sh:101 (ac6_gobudget_test.go TestF0615AC6_*, suites ./internal/gobudget) | z-nile/go/internal/gobudget/gobudget.go:46-253, z-nile/go/internal/gobudget/wrap.go:18-89, z-nile/go/internal/gobudget/gobudget_test.go:1-226, z-nile/go/cmd/gobudget/main.go:28-181 |
| f0615:AC7: none | .trackers/z-nile/issues/active/f0615/f0615.md:350-351 (vacuous: ### Judged is none) | .trackers/z-nile/issues/active/f0615/check.sh:103 (vacuous: criterion is none; finish closes Checked suite with no Judged criterion) | z-nile/go/internal/modtest/doc.go:1-6 (vacuous: criterion is none; no separate Judged implementation) |
| f0615:AC8: none | .trackers/z-nile/issues/active/f0615/f0615.md:353-354 (vacuous: ### Observed is none) | .trackers/z-nile/issues/active/f0615/check.sh:103 (vacuous: criterion is none; finish closes Checked suite with no Observed criterion) | z-nile/go/internal/modtest/doc.go:1-6 (vacuous: criterion is none; no separate Observed implementation) |

## Source files

| file | claims |
|---|---|
| z-nile/check.sh | f0615:P1, f0615:S1, f0615:AC2, f0615:AC5 |
| z-nile/go/cmd/goaffected/main.go | f0615:P1, f0615:S1, f0615:AC1, f0615:AC4, f0615:AC5 |
| z-nile/go/cmd/gobudget/main.go | f0615:P1, f0615:S2, f0615:AC4, f0615:AC5, f0615:AC6 |
| z-nile/go/cmd/zn/commands_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/front_round3_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/home_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/install_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/login_within_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/main_test.go | f0615:P1, f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/cmd/zn/release_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/wave_b2_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/cmd/zn/wave_b_test.go | f0615:P1, f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/cmd/znlive/bench_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/cmd/znlive/budget_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/cmd/znlive/review_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/cmd/znlive/watch_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/cmd/znlive/znlive_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/assets/assets_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/affected/affected_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/approve/approve_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/audit/audit_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/board/board_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/busy/busy_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/capture/capture_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/check/check_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/check/proof_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/checkdesign/checkdesign_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/cli/cli_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/cli/status_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/closecmd/closecmd_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/commit/commit_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/deliveryutil/blast_mounts_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/deliveryutil/stages_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/dispatch/fixture_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/dispatch/main_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/dispatch/run_test.go | f0615:P1, f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/doctor/doctor_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/done/done_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/done/guards_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/done/landing_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/done/prsync_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/finish/finish_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/finish/guards_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/focus/focus_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/fold/fold_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/guardbash/guardbash_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/guardutil/waveb_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/guess/guess_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/hook/hook_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/idea/idea_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/idutil/idutil_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/land/land_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/livefacts/livefacts_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/locallimit/locallimit_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/metrics/metrics_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/model/model_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/model/modelguard_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/preflight/preflight_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/proofcache/cmd_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/provenance/provenance_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/frontcache_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/guesses_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/list_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/query_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/rounds_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/rounds_verdict_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/tributaryfacts_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/query/workstreams_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/reachcheck/reachcheck_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/ready/ready_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/recombine/recombine_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/record/record_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/release/release_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/replacefile/replacefile_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/restack/restack_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/rework/rework_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/salvage/rollback_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/salvage/salvage_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/specs/specs_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/spend/spend_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/spendutil/historycache_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/spendutil/ported_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/spendutil/spendutil_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/stack/stack_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/start/guards_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/start/start_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/stateutil/liveemitter_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/stateutil/livesnapshot_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/stateutil/raiseguard_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/staticcache/staticcache_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/status/status_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/stop/stop_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/sync/sync_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/trace/trace_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/unfold/unfold_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/watchtrace/watchtrace_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/who/who_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/work/edge_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/cmd/worktree/worktree_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/cmd/wrap/wrap_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/dispatch/dispatch_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/frontmatter/frontmatter_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/fsx/fsx_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/gittest/gittest_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/gittest/main_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/gittest/template.go | f0615:P1, f0615:S2, f0615:AC3, f0615:AC4 |
| z-nile/go/internal/gittest/template_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/gitx/env_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/gitx/gitx_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/goaffected/goaffected.go | f0615:P1, f0615:S1, f0615:AC1, f0615:AC4, f0615:AC5 |
| z-nile/go/internal/goaffected/goaffected_test.go | f0615:S1, f0615:AC1 |
| z-nile/go/internal/gobudget/gobudget.go | f0615:P1, f0615:S2, f0615:AC4, f0615:AC5, f0615:AC6 |
| z-nile/go/internal/gobudget/gobudget_test.go | f0615:S2, f0615:AC6 |
| z-nile/go/internal/gobudget/wrap.go | f0615:S2, f0615:AC4, f0615:AC6 |
| z-nile/go/internal/host/control_env_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/front_review_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/front_round3_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/front_round4_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/front_round5_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/front_round_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/front_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/gitindex_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/gitplaces_test.go | f0615:P1, f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/host/hardening_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/home_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/host_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/init_answers_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/init_review_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/init_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/localconfig_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/host/unusual_test.go | f0615:P1, f0615:S2, f0615:AC3 |
| z-nile/go/internal/live/live_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/live/progress_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/livecmd/livecmd_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/livecmd/notify_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/livecmd/pool_review_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/livecmd/pool_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/livecmd/term_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/modtest/doc.go | f0615:S1, f0615:AC1, f0615:AC3, f0615:AC4 |
| z-nile/go/internal/modtest/reads_test.go | f0615:S1, f0615:AC1 |
| z-nile/go/internal/modtest/rules_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/modtest/twins_test.go | f0615:S1, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/notify/notify_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/proc/proc_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/proc/signal_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/projects/atenv_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/projects/projects_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/proofcache/blast_mounts_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/proofcache/cli_support.go | f0615:S1, f0615:AC2 |
| z-nile/go/internal/proofcache/gokey_test.go | f0615:S1, f0615:AC2 |
| z-nile/go/internal/proofcache/proofcache.go | f0615:S1, f0615:AC2 |
| z-nile/go/internal/proofcache/proofcache_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/proofcache/stages_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/proofcache/tree_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/publish/publish_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/publish/redact_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/raftcheck/raftcheck_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/release/publish_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/release/sums_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/scratch/scratch_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/setup/setup_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/sigguard/sigguard_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/slowtier/slowtier_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/store/store_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/store/tracker_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/testpool/pool_review_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/testpool/pool_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/trackerstate/bindvet_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/trackerstate/trackerstate_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/watchmap/places_rev_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/watchmap/places_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/watchmap/select.go | f0615:S1, f0615:AC2 |
| z-nile/go/internal/watchmap/select_test.go | f0615:S1, f0615:S2, f0615:AC2, f0615:AC3 |
| z-nile/go/internal/watchmap/watch_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/web/approvals_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
| z-nile/go/internal/web/limits_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/web/page_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/web/themes_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/web/units_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/web/web_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/where/where_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/wire/pool_wire_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/wire/wire_test.go | f0615:S2, f0615:AC3 |
| z-nile/go/internal/wrapper/wrapper_test.go | f0615:S1, f0615:S2, f0615:AC1, f0615:AC3 |
