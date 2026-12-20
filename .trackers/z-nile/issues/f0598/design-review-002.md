# Review 002: f0598 (design mode)
Inputs: stage `.cache/plumbing/f0598` (base `bb37a8c20527`), `.trackers/z-nile/issues/f0598/{design-review-001.md,design-refute-001.md,f0598.md,check.sh,harvest.md,guesses.md,acceptance/wait_test.go}`, `z-nile/go/internal/cmd/sync/sync.go`, `z-nile/go/internal/cmd/approve/walk.go`, `z-nile/go/cmd/zn/{main,wave_b3,wave_b3_test}.go`, `z-nile/go/internal/porttest/port_golden_test.go`, `z-nile/go/internal/modtest/twins_test.go`

Round 1 fixes verified: F1 (`live-cli.watch.txt`, `golden-approve__walk.txt`, `cmd/zn/main.go`, `./zn --help`, and `check.sh` `./cmd/zn` + `-run '^TestPortGolden/approve/' ./internal/porttest`), F2 (between-tick `IsMainWithAdvance` -> `Sync` + `prevSnap` refresh, offline `git merge --ff-only` fallback, sibling-worktree `refs/remotes/origin/main` AC3 test, and between-tick fake-clock AC4 test), F3 (`tooFar` margin + `--time 1`, empty `ZN_DISPATCH=1` stdout, exported `ParseWaitBounds` + deterministic fake-clock boundary/tie cases, `fetches != 1` / `pulls != 0`, and equal-length `os.Chtimes` same-mtime AC3 test), F4 (explicit `signal.Notify` + owned canceller goroutine before line 1 and line-1-synchronized `ExitCode() == 143` check), F5 part 1 (`sync.Run(c, e, []string{"--sync-board"})`), and F6 (`tracker.Registry.PromotedDir`). One defect remains in the F5 `TestMain` change below.

### F1 [medium] `defer os.RemoveAll(tmp)` inside `TestMain` never executes because `os.Exit` bypasses defers
Where: `.trackers/z-nile/issues/f0598/acceptance/wait_test.go:26-64`
Evidence:
- `TestMain` creates `tmp, err := os.MkdirTemp("", "f0598-zn-*")`, registers `defer os.RemoveAll(tmp)` at line 32, and then terminates via `os.Exit(2)` (lines 48, 57) or `os.Exit(m.Run())` (line 63).
- In Go, `os.Exit` terminates the process immediately without running deferred functions. As a result, `defer os.RemoveAll(tmp)` is dead code and never removes `tmp`.
- Because `check.sh` runs `gotest` six times (`AC1` through `AC6`), every `./zn check f0598` invocation still leaks six `f0598-zn-*` directories (~90 MB of compiled `zn` binaries) in `$TMPDIR`, and `acceptance/wait_test.go` is sequestered once `f0598` is readied.
Critique: The author followed round 1 F5's recommendation (`move buildZN into TestMain with defer os.RemoveAll(tmp)`, citing `f0709/batch_test.go:29-50`, which carries the same bug) verbatim without noticing that `os.Exit` skips `defer`.
Consequences: Splitting `TestMain` into `func TestMain(m *testing.M) { os.Exit(runMain(m)) }` and running `defer os.RemoveAll(tmp)` inside `runMain(m *testing.M) int` guarantees `tmp` is removed on every normal and error return path (including `go build` failure) before `os.Exit` runs. (Optionally skipping the `go build` or still cleaning `tmp` in `runMain` leaves zero leaked directories in `$TMPDIR` across all six `gotest` calls.)
Recommendation: Update `acceptance/wait_test.go:26-64` so `TestMain` delegates to a helper `runMain(m *testing.M) int` that returns exit codes (`return 2`, `return m.Run()`) while `defer os.RemoveAll(tmp)` runs before `TestMain` calls `os.Exit(code)`.
Erred: zz-review
Upstream: none

Verdict: changes
