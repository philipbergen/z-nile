## 2026-12-23, f0744, step

### Decided and why
- Implemented `f0744` strictly per `f0744.md` Design: pure Go package `z-nile/go/internal/decisions`, CLI command `z-nile/go/internal/cmd/decision`, registered in `commands.go` (94 commands; `commands_test.go` updated 93 -> 94 because `main` had 93), `wave_b.go`, `main.go`, `land/scope.go`, `guardutil/layergit.go`, `guardutil/trail.go`, `trace/trace.go`, `trackerstate/bindvet.go`, both `live-*.watch.txt` files, and the five skills (`z-idea`, `z-design`, `zz-execute`, `zz-review`, `zz-rules`).
- Did **not** touch sequestered `check.sh` or `acceptance/decisions_test.go` (Hard Rule 3).

### Done and left
- Done: all implementation files, unit tests, watch files, and skill updates. `gofmt -l .` is empty; `go vet ./...`, `sigguard`, `internal/decisions`, `internal/cmd/decision`, `internal/cmd/land`, `internal/cmd/guardutil`, `internal/cmd/trace`, `internal/trackerstate`, `internal/modtest`, `TestNativeGoCommands`, `TestOnlyWhatIsBuiltRunsInAHost`, `TestLiveSpecsWatchEveryGoSource`, and AC4 all PASS.
- Done (confirmed passing directly): `TestF0744AC1_DecisionCLI` (0.60s) and `TestF0744AC3_SkillsDocumentWalkthrough` (0.00s) print `--- PASS:`.
- Left / Blocked: two bugs in sequestered prep files block `./zn check f0744` from turning green (see `questions.md` Q1):
  1. `.trackers/z-nile/issues/active/f0744/check.sh:18` runs `grep -qE -- "^--- PASS: ${want#^}" "$log"` where `want` ends with `$` (`^TestF0744AC1_DecisionCLI$`), so it never matches Go's `--- PASS: TestF0744AC1_DecisionCLI (0.60s)` line.
  2. `.trackers/z-nile/issues/active/f0744/acceptance/decisions_test.go` (`initFixtureRepo`) omits `.cache/` from `.gitignore`; the first `./zn land` writes `.cache/measure.tsv` in `wt`, the next `git add -A` stages it, and line 347 fails on `not a capture change: A .cache/measure.tsv` instead of the rewritten-D1 append-only refusal.
- Left: once the sequestered files are fixed, re-run `./zn check f0744`, write `mutants.md`, finish the layer (`./zn finish f0744`), run `trace.md`, and run final review.

### Key files
- `z-nile/go/internal/decisions/{decisions,decisions_test}.go`
- `z-nile/go/internal/cmd/decision/{decision,decision_test}.go`
- `z-nile/go/cmd/zn/{commands.go,commands_test.go,wave_b.go,main.go}`
- `z-nile/go/internal/cmd/land/{scope,land_test}.go`
- `z-nile/go/internal/cmd/guardutil/{layergit.go,trail.go,guardutil_test.go}`
- `z-nile/go/internal/cmd/trace/{trace,trace_test}.go`
- `z-nile/go/internal/trackerstate/bindvet.go`
- `z-nile/tests/tooling/live-{cli,events}.watch.txt`
- `z-nile/skills/{z-idea,z-design,zz-execute,zz-review,zz-rules}/SKILL.md`

### Tried and failed
- `./zn start R0436` failed with `error: could not lock config file /Users/philipbergen/code/pickman/.git/config: Operation not permitted` (the branch ref `R0436/1/f0744` was created; `git switch R0436/1/f0744` succeeded).
- `./zn work next R0436` hung with no output and was cancelled.
- `./zn check f0744` exited 1 (1/4 criteria passed: AC4 PASS, AC1/AC3 passed Go tests but failed `check.sh` grep regex, AC2 failed on staged `.cache/measure.tsv`).
