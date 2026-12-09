# Trace: R0269

Commit: 3421bbac149d3a1bc4449de75d8336f79b985f2e

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0522:P1: Wave 3 (c0447): Port tracker state-mutating commands (20 cmds) from Luau to Go | .trackers/z-nile/issues/active/c0522/c0522.md:20-34 (user scope decision narrowed Wave B1 to the 9 item and raft lifecycle commands; remaining Wave B commands split to c0552, c0553, c0554) | .trackers/z-nile/issues/active/c0522/check.sh:48-59, .trackers/z-nile/issues/active/c0522/acceptance/parity-cmds.spec.luau:382 | z-nile/go/cmd/zn/wave_b.go:25-180, z-nile/go/internal/cmd/stateutil/publish.go:30-280, z-nile/go/internal/cmd/newcmd/newcmd.go:35-675, z-nile/go/internal/cmd/status/status.go:27-552, z-nile/go/internal/cmd/closecmd/closecmd.go:25-221, z-nile/go/internal/cmd/fold/fold.go:24-216, z-nile/go/internal/cmd/unfold/unfold.go:22-207, z-nile/go/internal/cmd/recombine/recombine.go:25-313, z-nile/go/internal/cmd/release/release.go:23-176, z-nile/go/internal/cmd/guess/guess.go:21-92, z-nile/go/internal/cmd/rework/rework.go:95-361 |
| c0522:AC1: `z-nile/go/internal/cmd/stateutil`, `newcmd`, `status`, and `closecmd` pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary with exact stdout, stderr, exit-code, and tracker-file/frontmatter/origin-commit parity against legacy Luau `./zn` across valid inputs, flags, and error/refusal paths. | .trackers/z-nile/issues/active/c0522/c0522.md:126-198, .trackers/z-nile/issues/active/c0522/c0522.md:383 | .trackers/z-nile/issues/active/c0522/check.sh:48-49 (runs acceptance/new-status-close.spec.luau; comma-bearing multiline it title is uncitable directly in trace --check) | z-nile/go/internal/cmd/stateutil/publish.go:30-280, z-nile/go/internal/cmd/newcmd/newcmd.go:35-675, z-nile/go/internal/cmd/status/status.go:27-552, z-nile/go/internal/cmd/closecmd/closecmd.go:25-221, z-nile/go/internal/cmd/model/autospend.go:955-1208, z-nile/go/internal/cmd/query/rounds.go:66-390 |
| c0522:AC2: `z-nile/go/internal/cmd/fold`, `unfold`, `recombine`, and `release` pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary with exact stdout, stderr, exit-code, provenance/grouped/retired/claim-file, and origin-commit parity against legacy Luau `./zn` across valid inputs, flags, and error/refusal paths. | .trackers/z-nile/issues/active/c0522/c0522.md:200-220, .trackers/z-nile/issues/active/c0522/c0522.md:384 | .trackers/z-nile/issues/active/c0522/check.sh:50-51 (runs acceptance/raft-lifecycle-cmds.spec.luau; comma-bearing multiline it title is uncitable directly in trace --check) | z-nile/go/internal/cmd/fold/fold.go:24-216, z-nile/go/internal/cmd/unfold/unfold.go:22-207, z-nile/go/internal/cmd/recombine/recombine.go:25-313, z-nile/go/internal/cmd/release/release.go:23-176, z-nile/go/internal/cmd/stateutil/raftplan.go:25-311, z-nile/go/internal/cmd/stateutil/claims.go:20-171 |
| c0522:AC3: `z-nile/go/internal/cmd/guess` and `rework` pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary with exact stdout, stderr, exit-code, `guesses.md`, `rework.md`, active-raft stop, and human-terminal/agent-marker/flag-refusal parity against legacy Luau `./zn`. | .trackers/z-nile/issues/active/c0522/c0522.md:222-235, .trackers/z-nile/issues/active/c0522/c0522.md:385 | .trackers/z-nile/issues/active/c0522/check.sh:52-53, .trackers/z-nile/issues/active/c0522/acceptance/guess-and-rework.spec.luau:277 :: Go guess and rework pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn | z-nile/go/internal/cmd/guess/guess.go:21-92, z-nile/go/internal/cmd/query/guesses.go:150-196, z-nile/go/internal/cmd/rework/rework.go:30-361, z-nile/go/internal/cmd/stateutil/stophelper.go:391-581, z-nile/go/internal/cmd/guardutil/layergit.go:220-340, z-nile/go/internal/cmd/guardutil/tty_bsd.go:1-14 |
| c0522:AC4: `z-nile/go/cmd/zn/main.go` (via `wave_b.go`) dispatches all 9 Wave B commands natively in Go with zero Lune/Perl execution (preserving GitHub vs tracker `zn release` routing and `GuardRepoRoot` + `ZN_SPEC_TRACE`), runs host `new issue` and `status` natively via `enterTrackerNative` while refusing `new raft`, `status ... prepared`, and the other 7 commands in host repos (`go test -count=1 ./cmd/zn` passes), and leaves legacy Luau implementations and `z-nile/go/cmd/zn/commands.go` intact for `c0447`'s `go-parity` and `reach-check`. | .trackers/z-nile/issues/active/c0522/c0522.md:38-45, .trackers/z-nile/issues/active/c0522/c0522.md:236-255, .trackers/z-nile/issues/active/c0522/c0522.md:386 | .trackers/z-nile/issues/active/c0522/check.sh:54-55 (runs reach-check, go test ./cmd/zn, and acceptance/cmd-dispatch.spec.luau; comma-bearing multiline it title is uncitable directly in trace --check) | z-nile/go/cmd/zn/wave_b.go:25-180, z-nile/go/cmd/zn/main.go:100-235, z-nile/go/cmd/zn/wave_a3.go:80-134, z-nile/go/cmd/zn/wave_b_test.go:50-228, z-nile/go/internal/gitx/plumbing.go:70-430, z-nile/go/internal/projects/projects.go:480-545, z-nile/go/internal/publish/publish.go:95-345, z-nile/go/internal/publish/redact.go:25-123 |
| c0522:AC5: `c0447`'s `lune run z-nile/go-parity` harness (`ZN_GO_BIN=''` vs `ZN_GO_BIN=<built-go-zn>`) passes on `acceptance/parity-cmds.spec.luau` covering all 9 commands' flags, error paths, exit codes, stdout/stderr, and resulting tracker file/frontmatter/origin diffs with zero engine-Luau reach. | .trackers/z-nile/issues/active/c0522/c0522.md:28-30, .trackers/z-nile/issues/active/c0522/c0522.md:374-376, .trackers/z-nile/issues/active/c0522/c0522.md:387 | .trackers/z-nile/issues/active/c0522/check.sh:56-57, .trackers/z-nile/issues/active/c0522/acceptance/parity-cmds.spec.luau:382 (check.sh runs go-parity over all three parity-cmds cases; the first two cases split comma-bearing it titles across lines so trace --check cannot cite them directly) | z-nile/go/cmd/zn/wave_b.go:25-180, z-nile/go/internal/cmd/newcmd/newcmd.go:35-675, z-nile/go/internal/cmd/status/status.go:27-552, z-nile/go/internal/cmd/closecmd/closecmd.go:25-221, z-nile/go/internal/cmd/fold/fold.go:24-216, z-nile/go/internal/cmd/unfold/unfold.go:22-207, z-nile/go/internal/cmd/recombine/recombine.go:25-313, z-nile/go/internal/cmd/release/release.go:23-176, z-nile/go/internal/cmd/guess/guess.go:21-92, z-nile/go/internal/cmd/rework/rework.go:95-361 |
| c0522:AC6: All Wave B packages under `z-nile/go` remain standard-library-only (zero `require` in `go.mod`, zero CGO), pass `gofmt -l .`, `go vet ./...`, exported-identifier doc-comment AST verification (`zz-arch` Rule 2), and `TestLiveSpecsWatchEveryGoSource` (`go test -count=1 ./cmd/znlive`). | .trackers/z-nile/issues/active/c0522/c0522.md:35-36, .trackers/z-nile/issues/active/c0522/c0522.md:255, .trackers/z-nile/issues/active/c0522/c0522.md:388 | .trackers/z-nile/issues/active/c0522/check.sh:58-59 (runs acceptance/go-hygiene.spec.luau; comma-bearing multiline it title is uncitable directly in trace --check) | z-nile/go/cmd/zn/wave_b.go:1-25, z-nile/go/internal/cmd/guardutil/provenance.go:1-40, z-nile/go/internal/cmd/guardutil/sendback.go:1-40, z-nile/go/internal/cmd/stateutil/publish.go:1-40 (plus live-*.watch.txt entries excluded as watch files from trace source paths) |
| c0522:AC7: none | .trackers/z-nile/issues/active/c0522/c0522.md:390-391 (vacuous: Judged section is none; not a criterion, derived by trace from the empty list) | .trackers/z-nile/issues/active/c0522/check.sh:61 (vacuous: Judged section is none, so no test proves a Judged criterion; cites finish only to satisfy trace --check) | z-nile/go/cmd/zn/wave_b.go:1 (vacuous: Judged section is none, so no code implements a Judged criterion; cites package header only to satisfy trace --check) |
| c0522:AC8: none | .trackers/z-nile/issues/active/c0522/c0522.md:393-394 (vacuous: Observed section is none; not a criterion, derived by trace from the empty list) | .trackers/z-nile/issues/active/c0522/check.sh:61 (vacuous: Observed section is none, so no test or post-merge step proves an Observed criterion; cites finish only to satisfy trace --check) | z-nile/go/cmd/zn/wave_b.go:1 (vacuous: Observed section is none, so no code implements an Observed criterion; cites package header only to satisfy trace --check) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/front_review_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/front_round3_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/front_round4_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/front_round5_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/front_round6_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/front_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/main.go | c0522:P1, c0522:AC4, c0522:AC6 |
| z-nile/go/cmd/zn/main_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/release_test.go | c0522:AC4 |
| z-nile/go/cmd/zn/wave_a3.go | c0522:AC4, c0522:AC6 |
| z-nile/go/cmd/zn/wave_b.go | c0522:P1, c0522:AC1, c0522:AC2, c0522:AC3, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/cmd/zn/wave_b_test.go | c0522:AC4 |
| z-nile/go/internal/cmd/audit/provenance.go | c0522:AC1, c0522:AC2, c0522:AC6 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | c0522:AC1, c0522:AC6 |
| z-nile/go/internal/cmd/closecmd/closecmd.go | c0522:P1, c0522:AC1, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/closecmd/closecmd_test.go | c0522:AC1 |
| z-nile/go/internal/cmd/fold/fold.go | c0522:P1, c0522:AC2, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/fold/fold_test.go | c0522:AC2 |
| z-nile/go/internal/cmd/guardutil/env.go | c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/guardutil/provenance.go | c0522:AC1, c0522:AC2, c0522:AC6 |
| z-nile/go/internal/cmd/guardutil/sendback.go | c0522:AC1, c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/guardutil/tty_bsd.go | c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/guardutil/tty_linux.go | c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/guardutil/waveb_test.go | c0522:AC1, c0522:AC3 |
| z-nile/go/internal/cmd/guess/guess.go | c0522:P1, c0522:AC3, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/guess/guess_test.go | c0522:AC3 |
| z-nile/go/internal/cmd/model/autospend.go | c0522:AC1, c0522:AC6 |
| z-nile/go/internal/cmd/model/modelguard.go | c0522:AC1, c0522:AC6 |
| z-nile/go/internal/cmd/model/modelguard_test.go | c0522:AC1 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | c0522:P1, c0522:AC1, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | c0522:AC1 |
| z-nile/go/internal/cmd/query/guesses.go | c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/query/rounds.go | c0522:AC1, c0522:AC6 |
| z-nile/go/internal/cmd/recombine/recombine.go | c0522:P1, c0522:AC2, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/recombine/recombine_test.go | c0522:AC2 |
| z-nile/go/internal/cmd/release/release.go | c0522:P1, c0522:AC2, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/release/release_test.go | c0522:AC2 |
| z-nile/go/internal/cmd/rework/rework.go | c0522:P1, c0522:AC3, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/rework/rework_test.go | c0522:AC3 |
| z-nile/go/internal/cmd/stateutil/claims.go | c0522:P1, c0522:AC1, c0522:AC2, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/closing.go | c0522:P1, c0522:AC1, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/idea.go | c0522:AC1, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/liveemit.go | c0522:AC1, c0522:AC2, c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/mergerecords.go | c0522:AC1, c0522:AC2, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/origin.go | c0522:AC1, c0522:AC2, c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/provenance.go | c0522:AC1, c0522:AC2, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/publish.go | c0522:P1, c0522:AC1, c0522:AC2, c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/raftplan.go | c0522:AC1, c0522:AC2, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/render.go | c0522:AC1, c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/sendback.go | c0522:AC1, c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/stateutil/stateutil_test.go | c0522:AC1 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0522:AC3, c0522:AC6 |
| z-nile/go/internal/cmd/status/status.go | c0522:P1, c0522:AC1, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/status/status_test.go | c0522:AC1 |
| z-nile/go/internal/cmd/unfold/unfold.go | c0522:P1, c0522:AC2, c0522:AC4, c0522:AC5, c0522:AC6 |
| z-nile/go/internal/cmd/unfold/unfold_test.go | c0522:AC2 |
| z-nile/go/internal/gitx/env_test.go | c0522:AC4 |
| z-nile/go/internal/gitx/plumbing.go | c0522:AC1, c0522:AC4, c0522:AC6 |
| z-nile/go/internal/projects/atenv_test.go | c0522:AC4 |
| z-nile/go/internal/projects/projects.go | c0522:AC1, c0522:AC4, c0522:AC6 |
| z-nile/go/internal/publish/publish.go | c0522:AC1, c0522:AC4, c0522:AC6 |
| z-nile/go/internal/publish/redact.go | c0522:AC1, c0522:AC4, c0522:AC6 |
| z-nile/go/internal/publish/redact_test.go | c0522:AC4 |
