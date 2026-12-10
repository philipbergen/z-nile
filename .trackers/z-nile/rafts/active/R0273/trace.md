# Trace: R0273

Commit: 7bb4a5487a5f05645f600d57a585593b34c1fede

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0523:P1: Wave 4 (c0447): Port delivery lifecycle commands (13 cmds) from Luau to Go | .trackers/z-nile/issues/active/c0523/c0523.md:20-27, .trackers/z-nile/issues/active/c0523/c0523.md:87-223 | .trackers/z-nile/issues/active/c0523/check.sh:47-58 (runs AC1 to AC6: the five acceptance specs and the go-parity harness) | z-nile/go/cmd/zn/wave_c.go:78, z-nile/go/internal/cmd/worktree/worktree.go:50, z-nile/go/internal/cmd/worktree/prune.go:15, z-nile/go/internal/cmd/focus/focus.go:19, z-nile/go/internal/cmd/check/check.go:15, z-nile/go/internal/cmd/check/promotecheck.go:18, z-nile/go/internal/cmd/deliveryutil/checks.go:1, z-nile/go/internal/cmd/ready/ready.go:39, z-nile/go/internal/cmd/stop/stop.go:22, z-nile/go/internal/cmd/start/start.go:22, z-nile/go/internal/cmd/deliveryutil/readycheck.go:1, z-nile/go/internal/cmd/commit/commit.go:20, z-nile/go/internal/cmd/finish/finish.go:29, z-nile/go/internal/cmd/restack/restack.go:31, z-nile/go/internal/cmd/salvage/salvage.go:30, z-nile/go/internal/cmd/done/done.go:35, z-nile/go/internal/cmd/deliveryutil/recording.go:1047 |
| c0523:AC1: `z-nile/go/internal/cmd/deliveryutil`, `worktree` (`worktree`, `worktree-prune`), `focus`, and `check` (`check`, `promote-check` including copying & cleaning up passing and failing acceptance specs) pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary via `fixture.exec` with exact stdout, stderr, exit-code, and filesystem-effect parity against legacy Luau `./zn`. | .trackers/z-nile/issues/active/c0523/c0523.md:87-160, .trackers/z-nile/issues/active/c0523/c0523.md:164-170, .trackers/z-nile/issues/active/c0523/c0523.md:337 | .trackers/z-nile/issues/active/c0523/check.sh:47-48 (runs acceptance/worktree-focus-check.spec.luau case "Go worktree, worktree-prune, focus, check, and promote-check pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref) | z-nile/go/internal/cmd/worktree/worktree.go:50, z-nile/go/internal/cmd/worktree/prune.go:15, z-nile/go/internal/cmd/focus/focus.go:19, z-nile/go/internal/cmd/check/check.go:15, z-nile/go/internal/cmd/check/promotecheck.go:18, z-nile/go/internal/cmd/deliveryutil/checks.go:1 |
| c0523:AC2: `z-nile/go/internal/cmd/ready`, `stop` (including plain raft stop, `stop <issue>` orphan active give-back, and `c0435`/`c0458` raise-stop), and `start` pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary via `fixture.exec` with exact stdout, stderr, exit-code, and git/origin-publish parity against legacy Luau `./zn`. | .trackers/z-nile/issues/active/c0523/c0523.md:171-180, .trackers/z-nile/issues/active/c0523/c0523.md:338 | .trackers/z-nile/issues/active/c0523/check.sh:49-50 (runs acceptance/ready-stop-start.spec.luau case "Go ready, stop, and start pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref) | z-nile/go/internal/cmd/ready/ready.go:39, z-nile/go/internal/cmd/stop/stop.go:22, z-nile/go/internal/cmd/start/start.go:22, z-nile/go/internal/cmd/deliveryutil/readycheck.go:1 |
| c0523:AC3: `z-nile/go/internal/cmd/commit`, `finish`, `restack` (including conflict exit `3`, `--abort`, and `--continue` after resolution), `salvage` (including positive cherry-pick replay from a raise-stopped raft with excluded-path stripping and `check.sh`), and `done` (including full end-to-end landing, spec promotion, `done/` moves, `delivered` provenance, rewritten `check.sh`, `<raft>: bind` commit, and main-checkout fast-forward/prompt sweep) pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary via `fixture.exec` with exact stdout, stderr, exit-code, and git/tracker-lifecycle parity against legacy Luau `./zn`. | .trackers/z-nile/issues/active/c0523/c0523.md:181-202, .trackers/z-nile/issues/active/c0523/c0523.md:339 | .trackers/z-nile/issues/active/c0523/check.sh:51-52 (runs acceptance/commit-finish-restack-salvage-done.spec.luau case "Go commit, finish, restack, salvage, and done pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref) | z-nile/go/internal/cmd/commit/commit.go:20, z-nile/go/internal/cmd/finish/finish.go:29, z-nile/go/internal/cmd/restack/restack.go:31, z-nile/go/internal/cmd/salvage/salvage.go:30, z-nile/go/internal/cmd/done/done.go:35, z-nile/go/internal/cmd/deliveryutil/recording.go:1047 |
| c0523:AC4: `z-nile/go/cmd/zn/main.go` (via `wave_c.go`) dispatches all 13 delivery commands natively in Go (running `refreshAfterExit0` on `done` exit `0`, prepending embedded `<cache>/bin` via `withLuneFirst` only for the 6 Lune-spawning commands when `ok == true` while the 7 pure-Go commands never extract the payload), enforces `GuardRepoRoot` on the 12 guarded commands (exempting `promote-check`) and `ZN_SPEC_TRACE` exit-2 validation, preserves host-repo refusal (`exit 4`) across all 13 commands with or without an embedded payload (`go test -count=1 ./cmd/zn` passes including `TestWaveCGuardRepoRoot`, `TestWaveCDoneRefresh`, and `TestWaveCEmbeddedLunePath`), and leaves legacy Luau implementations and `z-nile/go/cmd/zn/commands.go` intact for `c0447`'s `go-parity` and `reach-check`. | .trackers/z-nile/issues/active/c0523/c0523.md:204-223, .trackers/z-nile/issues/active/c0523/c0523.md:340 | .trackers/z-nile/issues/active/c0523/check.sh:10-36, .trackers/z-nile/issues/active/c0523/check.sh:53-54 (runs acceptance/cmd-dispatch.spec.luau case "cmd/zn dispatches all 13 Wave C commands natively without Lune or Perl, enforces GuardRepoRoot and ZN_SPEC_TRACE, preserves done refresh and embedded-lune PATH and host-repo refusal, and keeps legacy Luau and commands.go clean"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref) | z-nile/go/cmd/zn/main.go:145, z-nile/go/cmd/zn/main.go:248-252, z-nile/go/cmd/zn/wave_c.go:25-44, z-nile/go/cmd/zn/wave_c.go:78 |
| c0523:AC5: `c0447`'s `lune run z-nile/go-parity` harness (`ZN_GO_BIN=''` vs `ZN_GO_BIN=<built-go-zn>`) passes on `acceptance/parity-cmds.spec.luau` covering all 13 delivery commands' flags, positive end-to-end lifecycle transitions (`promote-check` with passing/failing specs, `stop <issue>`, raise-`stop`, `restack --continue`, `salvage` replay, full `done` landing), and error paths with zero engine-Luau reach. | .trackers/z-nile/issues/active/c0523/c0523.md:226-239, .trackers/z-nile/issues/active/c0523/c0523.md:341 | .trackers/z-nile/issues/active/c0523/check.sh:38-45, .trackers/z-nile/issues/active/c0523/check.sh:55-56, .trackers/z-nile/issues/active/c0523/acceptance/parity-cmds.spec.luau:621 (the go-parity harness runs all three parity-cmds cases; the other two: (runs acceptance/parity-cmds.spec.luau case "worktree, worktree-prune, focus, check, and promote-check match expected outputs and exit codes under both forms"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref) and (runs acceptance/parity-cmds.spec.luau case "commit, finish, restack, salvage, and done match expected outputs and exit codes under both forms"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref)) | z-nile/go/cmd/zn/wave_c.go:46, z-nile/go/internal/cmd/worktree/worktree.go:50, z-nile/go/internal/cmd/worktree/prune.go:15, z-nile/go/internal/cmd/focus/focus.go:19, z-nile/go/internal/cmd/check/check.go:15, z-nile/go/internal/cmd/check/promotecheck.go:18, z-nile/go/internal/cmd/deliveryutil/checks.go:1, z-nile/go/internal/cmd/ready/ready.go:39, z-nile/go/internal/cmd/stop/stop.go:22, z-nile/go/internal/cmd/start/start.go:22, z-nile/go/internal/cmd/deliveryutil/readycheck.go:1, z-nile/go/internal/cmd/commit/commit.go:20, z-nile/go/internal/cmd/finish/finish.go:29, z-nile/go/internal/cmd/restack/restack.go:31, z-nile/go/internal/cmd/salvage/salvage.go:30, z-nile/go/internal/cmd/done/done.go:35, z-nile/go/internal/cmd/deliveryutil/recording.go:1047 |
| c0523:AC6: All Wave C packages under `z-nile/go` remain standard-library-only (zero `require` in `go.mod`, zero CGO), pass `gofmt -l .`, `go vet ./...`, exported-identifier doc-comment AST verification (`zz-arch` Rule 2), and `TestLiveSpecsWatchEveryGoSource` (`go test -count=1 ./cmd/znlive`). | .trackers/z-nile/issues/active/c0523/c0523.md:242-252, .trackers/z-nile/issues/active/c0523/c0523.md:342 | .trackers/z-nile/issues/active/c0523/check.sh:57-58 (runs acceptance/go-hygiene.spec.luau case "z-nile/go Wave C packages pass gofmt, go vet, stdlib-only/no-CGO, exported-doc-comment, and live-spec watch checks"; a comma-bearing it title split across lines, which trace --check cannot cite as a spec ref) | z-nile/go/internal/cmd/stateutil/liveemitter.go:70, z-nile/go/internal/cmd/deliveryutil/exec.go:1, z-nile/go/cmd/zn/wave_c.go:1 |
| c0523:AC7: none | .trackers/z-nile/issues/active/c0523/c0523.md:344-345 (vacuous: empty Judged criteria section; not a criterion, derived from "none") | .trackers/z-nile/issues/active/c0523/check.sh:60 (vacuous: empty Judged criteria section; not a criterion, derived from "none") | z-nile/go/cmd/zn/wave_c.go:78 (vacuous: empty Judged criteria section; not a criterion, derived from "none") |
| c0523:AC8: none | .trackers/z-nile/issues/active/c0523/c0523.md:347-348 (vacuous: empty Observed criteria section; not a criterion, derived from "none") | .trackers/z-nile/issues/active/c0523/check.sh:60 (vacuous: empty Observed criteria section; not a criterion, derived from "none") | z-nile/go/cmd/zn/wave_c.go:78 (vacuous: empty Observed criteria section; not a criterion, derived from "none") |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0523:P1, c0523:AC4 |
| z-nile/go/cmd/zn/wave_c.go | c0523:P1, c0523:AC4, c0523:AC6 |
| z-nile/go/cmd/zn/wave_c_test.go | c0523:AC4 |
| z-nile/go/internal/cmd/check/check.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/check/check_test.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/check/promotecheck.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/commit/commit.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/commit/commit_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliverytest/deliverytest.go | c0523:P1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/checkpaths.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/checks.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/exec.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/liveemit.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/mainguards.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/origin.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/promoted.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/publishguards.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/session_model.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/deliveryutil/treehash.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/done/done.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/done/done_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/done/guards_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/done/landing_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/finish/finish.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/finish/finish_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/finish/guards_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/focus/focus.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/focus/focus_test.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/guardutil/sessionread.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/query/rounds.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/query/rounds_verdict_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/ready/ready.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/ready/ready_test.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/restack/plan.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/restack/restack.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/restack/restack_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/salvage/plan.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/salvage/rollback_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/salvage/salvage.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/salvage/salvage_test.go | c0523:P1, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/start/guards_test.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/start/start.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/start/start_test.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/execenv.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/liveemit.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/liveemitter.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/liveemitter_test.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/publish.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/raiseguard_test.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stop/stop.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/stop/stop_test.go | c0523:P1, c0523:AC2, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/worktree/prune.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/worktree/worktree.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/cmd/worktree/worktree_test.go | c0523:P1, c0523:AC1, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/gittest/gittest.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
| z-nile/go/internal/gittest/gittest_test.go | c0523:P1, c0523:AC1, c0523:AC2, c0523:AC3, c0523:AC5, c0523:AC6 |
