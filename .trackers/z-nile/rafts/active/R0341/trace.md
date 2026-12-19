# Trace: R0341

Commit: 2c88a7d680fcd5959ec2cb69282bccb18a619069

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0643:P1: Cut product git subprocess starts (batched git cat-file --batch reader in gitx) so uncached go test ./... in z-nile/go finishes under 12 s | not met: "B — Bank `f0643` now with a `90 s` budget, and pursue Option A as a separate follow-up feature." |  |  |
| f0643:AC1: `gitx.Reader` starts nothing until its first request and then one `git cat-file --batch-command` for many reads (`Starts`), answers `Resolve` exactly as `git rev-parse --verify --quiet` for E3's revs and a missing full hex name, `Info` as `git cat-file -e`/`-t`, `Read` as `git cat-file <type>`, `Tree` and `Walk` as `git ls-tree -z` and `git ls-tree -r -z` (nil for an empty tree), sees a ref and an object written after it started, refuses a revision holding a newline, NUL or carriage return or naming the index, answers a revision starting with `-` as naming nothing without a process, errs outside a repository and is not blocked by git's messages on stderr, falls back to one process per read with the same answers when git cannot serve the batch command, ends its process when idle and on `Close`, and errors after `Close`; `gitx.Recall` answers a table query again without a process while its files are unchanged (at once on a fixture just written), gives git's fresh answer after each of E8's changes, always runs a query outside its table, and keeps two environments or folders apart; `gitx.StartSession` gives one shared Reader per folder and environment, nests without a second session, outlives the end of one call's context, and closes its Readers at its end; and the `internal/gitx` package tests pass. | .trackers/z-nile/issues/active/f0643/f0643.md:408 (sections 1 to 3: .trackers/z-nile/issues/active/f0643/f0643.md:53, .trackers/z-nile/issues/active/f0643/f0643.md:110, .trackers/z-nile/issues/active/f0643/f0643.md:129) | .trackers/z-nile/issues/active/f0643/check.sh:88 | z-nile/go/internal/gitx/reader.go:112, z-nile/go/internal/gitx/memo.go:24, z-nile/go/internal/gitx/session.go:29 |
| f0643:AC2: One profiled `go test -count=1 ./...` of z-nile/go (every start logged by `acceptance/starts.sh`'s overlay) passes every package and starts at most 15,000 `git` processes. | .trackers/z-nile/issues/active/f0643/f0643.md:409 (sections 4 to 6: .trackers/z-nile/issues/active/f0643/f0643.md:142, .trackers/z-nile/issues/active/f0643/f0643.md:148, .trackers/z-nile/issues/active/f0643/f0643.md:162) | .trackers/z-nile/issues/active/f0643/check.sh:89 | z-nile/go/internal/gitx/native.go:34, z-nile/go/internal/gitx/nativewrite.go:572, z-nile/go/internal/host/host.go:362, z-nile/go/cmd/zn/main.go:281 |
| f0643:AC3: `pickman_signal_jail -- go run ./cmd/gobudget` in z-nile/go (its default 90 s budget, at most 3 attempts, its load wait) exits 0, every package green, and its report is kept in `.cache/f0643-gobudget.txt` (the name removed first and created exclusively). | .trackers/z-nile/issues/active/f0643/f0643.md:410 (ruling B: .trackers/z-nile/issues/active/f0643/f0643.md:25) | .trackers/z-nile/issues/active/f0643/check.sh:90 | z-nile/go/cmd/gobudget/main.go:26, z-nile/go/internal/gitx/native.go:2709 |
| f0643:AC4: After a passing round and its slow tier (passed or failed), the watch net runs `gobudget --min-cpus 18` in its worktree: within budget it says so and opens nothing; over budget it opens exactly one `go-suite-over-budget` defect on the newest main (main having moved while it ran) whose problem holds gobudget's report, and says nothing more while that defect is open; exit 3 and a failing run say the budget is not judged and open nothing; with less than 3 minutes of its limit left it starts nothing; and none of them changes the round's exit code or its pass record. `gobudget --min-cpus n` above the machine's CPU count prints its line, exits 3 and starts no `go`. The `internal/cmd/watchcmd` and `cmd/gobudget` package tests pass. | .trackers/z-nile/issues/active/f0643/f0643.md:411 (section 7: .trackers/z-nile/issues/active/f0643/f0643.md:166) | .trackers/z-nile/issues/active/f0643/check.sh:91 | z-nile/go/internal/cmd/watchcmd/budget.go:36, z-nile/go/cmd/gobudget/main.go:57 |
| f0643:AC5: z-nile/go passes `gofmt -l`, `go vet ./...`, `go run ./cmd/sigguard .` and keeps a `go.mod` with no `require`; every exported name of `internal/gitx/reader.go`, `internal/gitx/memo.go` and `internal/gitx/session.go` has a doc comment; zz-arch names `gitx.Reader`, `cat-file --batch-command`, `gitx.Recall` and `StartSession`, and zz-test names `go-suite-over-budget` and `--min-cpus`; and the branch changes no file under `z-nile/go/internal/porttest` or `z-nile/tests/acceptance/c0594`, each of porttest's three test files still equal to its copy there. | .trackers/z-nile/issues/active/f0643/f0643.md:412 (section 8: .trackers/z-nile/issues/active/f0643/f0643.md:179) | .trackers/z-nile/issues/active/f0643/check.sh:92 | z-nile/go/internal/gitx/reader.go:112, z-nile/go/internal/gitx/memo.go:24, z-nile/go/internal/gitx/session.go:29 |
| f0643:AC6: none | .trackers/z-nile/issues/active/f0643/f0643.md:415 (vacuous: the Judged list is `none`) | .trackers/z-nile/issues/active/f0643/check.sh:94 (vacuous: no judged criterion to test; the line is `finish`) | z-nile/go/internal/gitx/reader.go:1 (vacuous: no code carries a judged criterion) |
| f0643:AC7: none | .trackers/z-nile/issues/active/f0643/f0643.md:418 (vacuous: the Observed list is `none`) | .trackers/z-nile/issues/active/f0643/check.sh:94 (vacuous: no observed criterion to test; the line is `finish`) | z-nile/go/internal/gitx/reader.go:1 (vacuous: no code carries an observed criterion) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/gobudget/main.go | f0643:AC3, f0643:AC4 |
| z-nile/go/cmd/gobudget/main_test.go | f0643:AC3, f0643:AC4 |
| z-nile/go/cmd/zn/main.go | f0643:AC2 |
| z-nile/go/cmd/zn/release_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/cmd/zn/wave_a3.go | f0643:AC2 |
| z-nile/go/cmd/zn/wave_b.go | f0643:AC2 |
| z-nile/go/cmd/zn/wave_b2.go | f0643:AC2 |
| z-nile/go/cmd/zn/wave_c.go | f0643:AC2 |
| z-nile/go/cmd/zn/wave_d1.go | f0643:AC2 |
| z-nile/go/cmd/znlive/review_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/cmd/affected/affected.go | f0643:AC2 |
| z-nile/go/internal/cmd/approve/walk.go | f0643:AC2 |
| z-nile/go/internal/cmd/audit/audit.go | f0643:AC2 |
| z-nile/go/internal/cmd/board/board.go | f0643:AC2 |
| z-nile/go/internal/cmd/busy/busy.go | f0643:AC2 |
| z-nile/go/internal/cmd/capture/capture.go | f0643:AC2 |
| z-nile/go/internal/cmd/check/check.go | f0643:AC2 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | f0643:AC2 |
| z-nile/go/internal/cmd/cli/env.go | f0643:AC2 |
| z-nile/go/internal/cmd/closecmd/closecmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/commit/commit.go | f0643:AC2 |
| z-nile/go/internal/cmd/compact/compact.go | f0643:AC2 |
| z-nile/go/internal/cmd/dispatch/cmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/dispatch/fixture_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/cmd/dispatch/gate_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | f0643:AC2 |
| z-nile/go/internal/cmd/dispatch/run_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/cmd/doctor/doctor.go | f0643:AC2 |
| z-nile/go/internal/cmd/done/done.go | f0643:AC2 |
| z-nile/go/internal/cmd/finish/finish.go | f0643:AC2 |
| z-nile/go/internal/cmd/fold/fold.go | f0643:AC2 |
| z-nile/go/internal/cmd/gostatus/gostatus.go | f0643:AC2 |
| z-nile/go/internal/cmd/guardutil/batch.go | f0643:AC2 |
| z-nile/go/internal/cmd/guess/guess.go | f0643:AC2 |
| z-nile/go/internal/cmd/hook/hook.go | f0643:AC2 |
| z-nile/go/internal/cmd/idea/cmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/land/land.go | f0643:AC2 |
| z-nile/go/internal/cmd/metrics/metrics.go | f0643:AC2 |
| z-nile/go/internal/cmd/migrate/migrate.go | f0643:AC2 |
| z-nile/go/internal/cmd/model/model.go | f0643:AC2 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/preflight/preflight.go | f0643:AC2 |
| z-nile/go/internal/cmd/proofcache/cmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/provenance/provenance.go | f0643:AC2 |
| z-nile/go/internal/cmd/query/options.go | f0643:AC2 |
| z-nile/go/internal/cmd/ready/ready.go | f0643:AC2 |
| z-nile/go/internal/cmd/reap/cmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/recombine/recombine.go | f0643:AC2 |
| z-nile/go/internal/cmd/record/record.go | f0643:AC2 |
| z-nile/go/internal/cmd/release/release.go | f0643:AC2 |
| z-nile/go/internal/cmd/remap/remap.go | f0643:AC2 |
| z-nile/go/internal/cmd/renumber/renumber.go | f0643:AC2 |
| z-nile/go/internal/cmd/restack/restack.go | f0643:AC2 |
| z-nile/go/internal/cmd/rework/rework.go | f0643:AC2 |
| z-nile/go/internal/cmd/run/run.go | f0643:AC2 |
| z-nile/go/internal/cmd/salvage/salvage.go | f0643:AC2 |
| z-nile/go/internal/cmd/settings/settings.go | f0643:AC2 |
| z-nile/go/internal/cmd/specs/specs.go | f0643:AC2 |
| z-nile/go/internal/cmd/spend/spend.go | f0643:AC2 |
| z-nile/go/internal/cmd/stack/stack.go | f0643:AC2 |
| z-nile/go/internal/cmd/stage/stage.go | f0643:AC2 |
| z-nile/go/internal/cmd/start/start.go | f0643:AC2 |
| z-nile/go/internal/cmd/stateutil/livesnapshot_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/cmd/staticcache/staticcache.go | f0643:AC2 |
| z-nile/go/internal/cmd/status/status.go | f0643:AC2 |
| z-nile/go/internal/cmd/stop/stop.go | f0643:AC2 |
| z-nile/go/internal/cmd/sync/sync.go | f0643:AC2 |
| z-nile/go/internal/cmd/trace/trace.go | f0643:AC2 |
| z-nile/go/internal/cmd/unfold/unfold.go | f0643:AC2 |
| z-nile/go/internal/cmd/vacuousexempt/vacuousexempt.go | f0643:AC2 |
| z-nile/go/internal/cmd/watchcmd/budget.go | f0643:AC4 |
| z-nile/go/internal/cmd/watchcmd/budget_test.go | f0643:AC4 |
| z-nile/go/internal/cmd/watchcmd/net.go | f0643:AC4 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | f0643:AC4 |
| z-nile/go/internal/cmd/watchtrace/watchtrace.go | f0643:AC2 |
| z-nile/go/internal/cmd/who/who.go | f0643:AC2 |
| z-nile/go/internal/cmd/work/cmd.go | f0643:AC2 |
| z-nile/go/internal/cmd/worktree/worktree.go | f0643:AC2 |
| z-nile/go/internal/cmd/wrap/wrap.go | f0643:AC2 |
| z-nile/go/internal/gitx/batch.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/gitx/export_test.go | f0643:AC1 |
| z-nile/go/internal/gitx/main_test.go | f0643:AC1 |
| z-nile/go/internal/gitx/memo.go | f0643:AC1, f0643:AC2, f0643:AC5 |
| z-nile/go/internal/gitx/memo_test.go | f0643:AC1 |
| z-nile/go/internal/gitx/native.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/gitx/native_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/gitx/nativewrite.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/gitx/nativewrite_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/gitx/plumbing.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/gitx/reader.go | f0643:AC1, f0643:AC2, f0643:AC5 |
| z-nile/go/internal/gitx/reader_test.go | f0643:AC1 |
| z-nile/go/internal/gitx/session.go | f0643:AC1, f0643:AC2, f0643:AC5 |
| z-nile/go/internal/gitx/session_test.go | f0643:AC1 |
| z-nile/go/internal/goaffected/goaffected.go | f0643:AC2 |
| z-nile/go/internal/gobudget/gobudget.go | f0643:AC3, f0643:AC4 |
| z-nile/go/internal/gobudget/gobudget_test.go | f0643:AC3, f0643:AC4 |
| z-nile/go/internal/host/host.go | f0643:AC2 |
| z-nile/go/internal/host/memo_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/host/settings.go | f0643:AC2 |
| z-nile/go/internal/proc/proc_test.go | f0643:AC2, f0643:AC3 |
| z-nile/go/internal/projects/projects.go | f0643:AC2 |
| z-nile/go/internal/statebus/validate.go | f0643:AC2 |
| z-nile/go/internal/trackerindex/trackerindex_test.go | f0643:AC2, f0643:AC3 |
