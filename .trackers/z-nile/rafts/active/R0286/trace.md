# Trace: R0286

Commit: 74351b2cc2396196cb13d6ce7cde814bbd2384f4

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0594:P1: Splitting the remaining Luau-to-Go command ports into four waves (`c0553`–`c0556`) adds a design review, a mutation pass and an approval round-trip per wave, although the ports can be built and tested in one batch once `c0552`, `c0523` and `c0581` are on `main`. | .trackers/z-nile/issues/active/c0594/c0594.md:30 (one pass over what is left of the four designs), .trackers/z-nile/issues/active/c0594/c0594.md:34 (G1: the approved designs are the specification), .trackers/z-nile/issues/active/c0594/c0594.md:52 (A7: one review, one mutants.md) | .trackers/z-nile/issues/active/c0594/check.sh:151 (AC1), .trackers/z-nile/issues/active/c0594/check.sh:154 (AC4), .trackers/z-nile/issues/active/c0594/check.sh:155 (AC5), .trackers/z-nile/issues/active/c0594/check.sh:158 (AC7: the four tickets' own 22 specs as one gate) | z-nile/go/cmd/zn/main.go:238 (one front door for all 24), z-nile/go/cmd/zn/wave_d1.go:71, z-nile/go/cmd/zn/wave_b3.go:11, z-nile/go/cmd/zn/wave_b4.go:19, z-nile/go/cmd/zn/wave_d1.go:36, z-nile/go/cmd/zn/wave_d2.go:13 |
| c0594:S1: Port every command that `zn` runs from Luau and has no Go entry in `z-nile/go/cmd/zn`, which is the set `c0553`–`c0556` name (`sync`, `land`, `approve`, `go-status`, `renumber`, `compact`, `remap`, `migrate`, `board`, `work`, `idea`, `watch-bootstrap`/`watch-kick`/`watch-net`, `affected`/`roots`, `local-limit`/`reach-check`/`watch-check`/`watch-trace`/`vacuous-exempt`, and `dispatch`), counting a command as ported only when a Go test runs it on fixtures under `.cache/` and its output matches a golden file captured once from the Luau original, and finish only when `go build ./...`, `go vet ./...` and `go test ./...` pass with no listed command unported. | .trackers/z-nile/issues/active/c0594/c0594.md:36-43 (command, specification, package), .trackers/z-nile/issues/active/c0594/c0594.md:46 (A1), .trackers/z-nile/issues/active/c0594/c0594.md:55 (the dispatcher's runtime), .trackers/z-nile/issues/active/c0594/c0594.md:106-107 (local-limit, watch-trace), .trackers/z-nile/issues/active/c0594/c0594.md:116-119 (the golden proof) | .trackers/z-nile/issues/active/c0594/check.sh:151 (AC1: 74 goldens, each must print PASS), .trackers/z-nile/issues/active/c0594/check.sh:155 (AC5: gofmt, build, vet, test on ./...), .trackers/z-nile/issues/active/c0594/check.sh:156 (AC6: no command left in both lists) | z-nile/go/internal/cmd/sync/sync.go:29, z-nile/go/internal/cmd/land/land.go:96, z-nile/go/internal/cmd/approve/walk.go:106, z-nile/go/internal/cmd/gostatus/gostatus.go:75, z-nile/go/internal/cmd/renumber/renumber.go:27, z-nile/go/internal/cmd/compact/compact.go:26, z-nile/go/internal/cmd/remap/remap.go:36, z-nile/go/internal/cmd/migrate/migrate.go:30, z-nile/go/internal/cmd/board/board.go:205, z-nile/go/internal/cmd/work/cmd.go:34, z-nile/go/internal/cmd/idea/cmd.go:44, z-nile/go/internal/cmd/watchcmd/bootstrap.go:37, z-nile/go/internal/cmd/watchcmd/kick.go:50, z-nile/go/internal/cmd/watchcmd/net.go:49, z-nile/go/internal/cmd/affected/affected.go:60, z-nile/go/internal/cmd/roots/roots.go:17, z-nile/go/internal/cmd/guardbash/guardbash.go:21, z-nile/go/internal/cmd/watchcheck/watchcheck.go:15, z-nile/go/internal/cmd/preflight/preflight.go:112, z-nile/go/internal/cmd/reachcheck/reachcheck.go:18, z-nile/go/internal/cmd/vacuousexempt/vacuousexempt.go:39, z-nile/go/internal/cmd/specs/specs.go:74, z-nile/go/internal/cmd/locallimit/locallimit.go:56, z-nile/go/internal/cmd/watchtrace/watchtrace.go:35, z-nile/go/internal/cmd/dispatch/cmd.go:104 |
| c0594:AC1: Every listed command's Go form matches the goldens captured from the Luau original, without starting `lune` or `perl` (except where starting Lune is the command's job). | .trackers/z-nile/issues/active/c0594/c0594.md:116-119 (cases, portWords, the decoy lune and perl), .trackers/z-nile/issues/active/c0594/c0594.md:122 (a golden is never edited) | .trackers/z-nile/issues/active/c0594/check.sh:151 (AC1: TestPortGolden on the sequestered files against a plain go build; every golden must print PASS and 74 are counted) | z-nile/go/internal/porttest/port_golden_test.go:745 (TestPortGolden), z-nile/go/internal/porttest/port_golden_test.go:979 (portWords), z-nile/go/cmd/zn/wave_d1.go:112 (the front door each case goes through), z-nile/go/internal/host/front.go:222 (the owner's answer to Q1: the fixture is z-nile's own repository) |
| c0594:AC2: Every listed command is refused with exit 4 in a host repository and writes nothing there. | .trackers/z-nile/issues/active/c0594/c0594.md:113 (every one of the 24 is refused with exit 4 in a host repository) | .trackers/z-nile/issues/active/c0594/check.sh:152 (AC2: TestPortHostRefusal) | z-nile/go/cmd/zn/main.go:145 (isPortedCmd sends the command to the host check), z-nile/go/cmd/zn/wave_d1.go:75 (refuseInHost), z-nile/go/cmd/zn/wave_d1.go:82 (outsideZNile), z-nile/go/internal/porttest/port_golden_test.go:927 (TestPortHostRefusal) |
| c0594:AC3: Both forms of the read-only commands print the same on this checkout, and the board holds the same data. | .trackers/z-nile/issues/active/c0594/c0594.md:120 (TestPortBothForms: seven read-only commands and the board, inside the fence) | .trackers/z-nile/issues/active/c0594/check.sh:153 (AC3: TestPortBothForms with ZN_PORT_BOTH=1; a SKIP fails it) | z-nile/go/internal/porttest/port_golden_test.go:838 (TestPortBothForms), z-nile/go/internal/cmd/board/board.go:205, z-nile/go/internal/cmd/gostatus/gostatus.go:75, z-nile/go/internal/cmd/affected/affected.go:60, z-nile/go/internal/cmd/roots/roots.go:17 |
| c0594:AC4: Each rule R1 to R19 has the Go tests named for it in the Test plan, and they pass; the mutants in `mutants.md` show that each test can fail. | .trackers/z-nile/issues/active/c0594/c0594.md:73-74 (R1, R2), .trackers/z-nile/issues/active/c0594/c0594.md:77-79 (R3 to R5), .trackers/z-nile/issues/active/c0594/c0594.md:82-84 (R6 to R8), .trackers/z-nile/issues/active/c0594/c0594.md:87 (R9), .trackers/z-nile/issues/active/c0594/c0594.md:90 (R10), .trackers/z-nile/issues/active/c0594/c0594.md:93-94 (R11, R12), .trackers/z-nile/issues/active/c0594/c0594.md:97-101 (R13 to R17), .trackers/z-nile/issues/active/c0594/c0594.md:106-107 (R18, R19), .trackers/z-nile/issues/active/c0594/c0594.md:227-231 (the tests named for them) | .trackers/z-nile/issues/active/c0594/check.sh:154 (AC4: the 28 named Go tests each print PASS; the mutants are in mutants.md, not in this check) | z-nile/go/internal/cmd/dispatch/state.go:161 (R1), z-nile/go/internal/cmd/dispatch/state.go:184 (R2), z-nile/go/internal/cmd/dispatch/gitguard.go:225 (R3), z-nile/go/internal/cmd/dispatch/gitguard.go:188 (R4), z-nile/go/internal/cmd/dispatch/gitguard.go:119 (R5), z-nile/go/internal/cmd/dispatch/step.go:420 (R6), z-nile/go/internal/cmd/dispatch/credential.go:59 (R7), z-nile/go/internal/cmd/dispatch/step.go:640 (R8), z-nile/go/internal/cmd/dispatch/broker.go:56 (R9), z-nile/go/internal/cmd/dispatch/gate.go:89 (R10), z-nile/go/internal/cmd/dispatch/spend.go:230 (R11), z-nile/go/internal/dispatch/chain.go:159 (R12, R15), z-nile/go/internal/modelstep/runner.go:325 (R13), z-nile/go/internal/cmd/dispatch/cmd.go:251 (R14), z-nile/go/internal/cmd/dispatch/state.go:239 (R16), z-nile/go/internal/cmd/dispatch/state.go:275 (R17), z-nile/go/internal/cmd/locallimit/locallimit.go:56 (R18), z-nile/go/internal/cmd/watchtrace/watchtrace.go:35 (R19) |
| c0594:AC5: The golden tests run in the module unchanged, and `gofmt`, `go build`, `go vet` and `go test` pass on `./...`. | .trackers/z-nile/issues/active/c0594/c0594.md:116 (the files are copied into internal/porttest and run by go test ./... from then on), .trackers/z-nile/issues/active/c0594/c0594.md:137 (what to rerun after every edit) | .trackers/z-nile/issues/active/c0594/check.sh:155 (AC5: cmp of the three test files and every golden with their copies, then gofmt -l, go build, go vet and go test on ./...) | z-nile/go/internal/porttest/port_golden_test.go:745, z-nile/go/internal/porttest/port_cases_test.go:1, z-nile/go/internal/porttest/port_cases_run_test.go:1, z-nile/go/internal/gittest/gittest.go:100 (no background maintenance in a fixture), z-nile/go/internal/cmd/run/run.go:291 (G15: the module builds for Linux) |
| c0594:AC6: The Luau original, its helpers, the command list and `go.mod` are untouched, and `reach-check` passes. | .trackers/z-nile/issues/active/c0594/c0594.md:110 (G5, G11: wired in the wave files, not listed in nativeGoCommands), .trackers/z-nile/issues/active/c0594/c0594.md:127 (no behaviour change) | .trackers/z-nile/issues/active/c0594/check.sh:156 (AC6: no difference from the merge base in commands.go, go.mod, check.sh, engine, lib, zn and every .luau; then reach-check) | z-nile/go/cmd/zn/wave_d1.go:71 (isPortedCmd: the 24 are named here and commands.go is not touched), z-nile/go/cmd/zn/wave_d2.go:13 |
| c0594:AC7: The 22 sequestered specs of `c0553` to `c0556` pass unchanged, their parity files on the Luau original and on the Go binary. | .trackers/z-nile/issues/active/c0594/c0594.md:124 (G7: the folded specs are a gate), .trackers/z-nile/issues/active/c0594/c0594.md:46 (A1: the names c0553's spec calls stay), .trackers/z-nile/issues/active/c0594/c0594.md:49 (A4: names that never landed) | .trackers/z-nile/issues/active/c0594/check.sh:158 (AC7: 22 specs pinned by checksum; 19 on the Go packages, the 3 parity files through go-parity on both forms; a SKIP fails it) | z-nile/go/internal/cmd/land/watchkick.go:23 (Kick and its neighbours forward to watchcmd), z-nile/go/internal/cmd/sync/sync.go:22 (Options.BoardHTML), z-nile/go/internal/cmd/busy/busy.go:326 (BusyRefs), z-nile/go/internal/cmd/trace/trace.go:169 (RenderResults), z-nile/go/internal/cmd/preflight/preflight.go:112, z-nile/go/cmd/zn/wave_b4.go:19, z-nile/go/cmd/zn/wave_d1.go:36 |
| c0594:AC8: none | .trackers/z-nile/issues/active/c0594/c0594.md:250 (Judged: none; the tool derives a claim from the word, it is no criterion) | .trackers/z-nile/issues/active/c0594/check.sh:160 (vacuous: nothing is judged, so nothing is tested; the line is the file's finish, cited only because the cell needs a reference) | z-nile/go/cmd/zn/wave_d2.go:13 (vacuous: no code answers an empty list; cited only because the cell needs a reference) |
| c0594:AC9: none | .trackers/z-nile/issues/active/c0594/c0594.md:253 (Observed: none; the tool derives a claim from the word, it is no criterion) | .trackers/z-nile/issues/active/c0594/check.sh:160 (vacuous: nothing is observed, so nothing is tested; the line is the file's finish, cited only because the cell needs a reference) | z-nile/go/cmd/zn/wave_d2.go:13 (vacuous: no code answers an empty list; cited only because the cell needs a reference) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/front_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/main.go | c0594:S1, c0594:AC1, c0594:AC2, c0594:AC6, c0594:AC7 |
| z-nile/go/cmd/zn/main_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/wave_b3.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/cmd/zn/wave_b3_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/wave_b4.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/cmd/zn/wave_b4_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/wave_d1.go | c0594:S1, c0594:AC1, c0594:AC2, c0594:AC6, c0594:AC7 |
| z-nile/go/cmd/zn/wave_d1_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/wave_d2.go | c0594:S1, c0594:AC1, c0594:AC2, c0594:AC5 |
| z-nile/go/cmd/zn/wave_d2_test.go | c0594:S1, c0594:AC1, c0594:AC2, c0594:AC5 |
| z-nile/go/cmd/zn/wave_ported_test.go | c0594:AC2, c0594:AC5, c0594:AC7 |
| z-nile/go/cmd/zn/workui.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/boundcmd/boundcmd.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/boundcmd/hook.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/boundcmd/markers.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/boundcmd/split.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/boundcmd/testdata/verdicts.json | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/affected/affected.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/affected/affected_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/approve/apply.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/approve.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/approve_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/gather.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/place.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/run.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/waiting.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/approve/walk.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/audit/audit.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/board/board.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/board_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/boardprov.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/boardview.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/chart.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/collect.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/depgraph.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/encode.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/facts.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/liveview.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/model.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/read.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/render.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/board/stats.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/busy/busy.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/compact/compact.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/compact/compact_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/deliveryutil/deliveryutil_test.go | c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/deliveryutil/guesscheck.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/deliveryutil/recording.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/deliveryutil/treehash.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/broker.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/chain.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/cmd.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/credential.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/fixture_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/gate.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/gate_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/guard_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/run_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/spend.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/state.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/dispatch/step.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/cmd/doctor/doctor.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/gostatus/goreach.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/gostatus/gostatus.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/gostatus/load.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/gostatus/scan.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/guardbash/guardbash.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/guardbash/guardbash_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/guardutil/ids.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/guardutil/livebeat.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/guardutil/models.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/guardutil/sessionread.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/guardutil/trail.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/idea/cmd.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/idea/idea.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/idea/idea_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/idutil/apply.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/idutil/ids.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/idutil/idutil_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/idutil/keeprecords.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/land/land.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/land/land_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/land/scope.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/land/watchkick.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/approvalfacts.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/codemap.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/jsoncompat.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/livefacts_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/model.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/refresh.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/sections.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/themefacts.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/livefacts/unitsfacts.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/locallimit/locallimit.go | c0594:S1, c0594:AC1, c0594:AC4 |
| z-nile/go/internal/cmd/locallimit/locallimit_test.go | c0594:S1, c0594:AC1, c0594:AC4 |
| z-nile/go/internal/cmd/migrate/migrate.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/migrate/migrate_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/model/autospend.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/preflight/preflight.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/preflight/preflight_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/query/approval.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/query/guesses.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/query/rounds.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/query/tributaryfacts.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/query/tributaryfacts_test.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/reachcheck/reachcheck.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/reachcheck/reachcheck_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/reap/cmd.go | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/cmd/reap/reap_test.go | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/cmd/remap/remap.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/remap/remap_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/renumber/renumber.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/renumber/renumber_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/roots/roots.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/roots/roots_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/run/run.go | c0594:AC5 |
| z-nile/go/internal/cmd/specs/specs.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/specs/specs_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/spendutil/dispatchpending.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/spendutil/history.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/spendutil/historycache_test.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/gitrun.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/liveemit.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/liveemitter.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/livesnapshot.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/livesnapshot_test.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/mergerecords.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/provenance.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/raftplan.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/render.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/stateutil/sendback.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/sync/sync.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/sync/sync_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/trace/trace.go | c0594:S1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/vacuousexempt/vacuousexempt.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/vacuousexempt/vacuousexempt_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/watchcheck/watchcheck.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcheck/watchcheck_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/bootstrap.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/defect.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/git.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/kick.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/lock.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/net.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/nopass.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchcmd/watchcmd_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/watchtrace/watchtrace.go | c0594:S1, c0594:AC1, c0594:AC4 |
| z-nile/go/internal/cmd/watchtrace/watchtrace_test.go | c0594:S1, c0594:AC1, c0594:AC4 |
| z-nile/go/internal/cmd/work/carriers.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/cmd.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/edge_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/livecall.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/skill_fallback.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/testdata/decisions.jsonl | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/work.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/work_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/workcan.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/workerlive.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/workgraph.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/workpick.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/workread.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/cmd/work/workwalk.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/dispatch/chain.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/dispatch/dispatch_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/dispatch/filing.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/dispatch/prompt.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/dispatch/report.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/dispatch/steps.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/gittest/gittest.go | c0594:AC5 |
| z-nile/go/internal/gittest/gittest_test.go | c0594:AC5 |
| z-nile/go/internal/host/front.go | c0594:AC1, c0594:AC2 |
| z-nile/go/internal/host/front_test.go | c0594:AC1, c0594:AC2 |
| z-nile/go/internal/modelstep/adapters.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/modelstep/kimisession.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/modelstep/modelstep.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/modelstep/modelstep_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/modelstep/runner.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/porttest/port_cases_run_test.go | c0594:AC1, c0594:AC2, c0594:AC3, c0594:AC5 |
| z-nile/go/internal/porttest/port_cases_test.go | c0594:AC1, c0594:AC2, c0594:AC3, c0594:AC5 |
| z-nile/go/internal/porttest/port_golden_test.go | c0594:AC1, c0594:AC2, c0594:AC3, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-affected__own-acceptance.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-affected__paths.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__check.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__queue.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__refused.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__starts-the-walk.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__walk.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-board__default-and-open.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-board__out.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-compact__busy-branch.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-compact__refused.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-compact__renumbers.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__cap.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-ready.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__conflict.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__dry-run.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__fails.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__files-a-review.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__flushes-a-run-row.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__gate-refuses.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__head-moved.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__nested-review.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__no-token.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__quota.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__rafting-gate.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refs-are-swept.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__second-run-and-stop.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__unfilable-review.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-go-status__lists.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-guard-bash__verdicts.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-guard__foreign-git-dir.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-idea__draft-and-challenge.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-idea__refused.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__a-design.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__behind.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__capture.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__message.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__red-gate.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-land__refused.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-local-limit__over-and-under.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-migrate__legacy.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-reach-check__sound-and-dual.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-remap__after-compaction.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-remap__nothing-compacted.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-renumber__copy.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-renumber__given.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-renumber__next.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-renumber__refused.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-roots__lists.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-specs__scope-and-run.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-sync__behind.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-sync__fetch-only.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-sync__in-a-worktree.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-vacuous-exempt__write-and-check.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-bootstrap__adds-watch-files.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-check__sound-and-broken.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-kick__off-and-on.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-kick__starts-nothing.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-net__off-and-on.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-watch-trace__dry-and-written.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-work__takes-a-ready-raft.txt | c0594:AC1, c0594:AC5 |
| z-nile/go/internal/publish/publish.go | c0594:S1, c0594:AC7 |
| z-nile/go/internal/raftcheck/raftcheck.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/raftcheck/raftcheck_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/trackerstate/trackerstate.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/trackerstate/trackerstate_test.go | c0594:S1, c0594:AC1, c0594:AC4, c0594:AC7 |
| z-nile/go/internal/watchmap/capture.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/context.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/cpulimit.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/git.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/graph.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/procstart_darwin.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/procstart_linux.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/select.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/select_test.go | c0594:S1, c0594:AC1, c0594:AC5, c0594:AC7 |
| z-nile/go/internal/watchmap/vacuous.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/watch.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/watch_test.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/watchmap/watchrewrite.go | c0594:S1, c0594:AC1, c0594:AC7 |
| z-nile/go/internal/web/approvals_test.go | c0594:AC5 |
