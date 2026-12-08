# Trace: R0267

Commit: e3815d7aed2ca58579fe0396130f6b6637b3859c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0547:P1: Wave A3 (c0521): Port 10 read-only git, guard, and audit commands (audit, skills, doctor, model, capture, stack, busy, check-design, lessons, trace) to Go | .trackers/z-nile/issues/active/c0547/c0547.md:20-41 | .trackers/z-nile/issues/active/c0547/check.sh:47-58 | z-nile/go/cmd/zn/main.go:222-241, z-nile/go/cmd/zn/wave_a3.go:25-98, z-nile/go/internal/cmd/audit/audit.go:790-818, z-nile/go/internal/cmd/doctor/doctor.go:999-1049, z-nile/go/internal/cmd/model/model.go:280-551, z-nile/go/internal/cmd/capture/capture.go:19-79, z-nile/go/internal/cmd/stack/stack.go:85-202, z-nile/go/internal/cmd/busy/busy.go:347-466, z-nile/go/internal/cmd/checkdesign/checkdesign.go:783-927, z-nile/go/internal/cmd/trace/trace.go:1065-1409 (plus internal/cmd/skills and internal/cmd/lessons) |
| c0547:AC1: `z-nile/go/internal/cmd/guardutil`, `audit`, `skills` (both `--check` and `.claude/skills/` symlink + `.agents/skills.json` write mode), and `doctor` (default, `--parity`, `--models`) pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary with exact stdout, stderr, exit-code, and filesystem-effect parity against legacy Luau `./zn` across valid inputs, flags, and error/refusal paths. | .trackers/z-nile/issues/active/c0547/c0547.md:81-125, .trackers/z-nile/issues/active/c0547/c0547.md:293 | .trackers/z-nile/issues/active/c0547/check.sh:47-48 (runs acceptance/audit-skills-doctor.spec.luau) | z-nile/go/internal/cmd/audit/audit.go:1-818, z-nile/go/internal/cmd/audit/provenance.go:1-126, z-nile/go/internal/cmd/audit/rework.go:1-51, z-nile/go/internal/cmd/doctor/doctor.go:1-1049, z-nile/go/internal/cmd/guardutil/models.go:1-120, z-nile/go/internal/cmd/guardutil/modelpreflight.go:512-606, z-nile/go/cmd/zn/wave_a3.go:77-81 (plus internal/cmd/skills) |
| c0547:AC2: `z-nile/go/internal/cmd/model`, `capture`, and `busy` pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary with exact stdout, stderr, and exit-code parity against legacy Luau `./zn` across valid inputs, flags, and error/refusal paths. | .trackers/z-nile/issues/active/c0547/c0547.md:127-144, .trackers/z-nile/issues/active/c0547/c0547.md:294 | .trackers/z-nile/issues/active/c0547/check.sh:49-50 (runs acceptance/model-capture-busy.spec.luau) | z-nile/go/internal/cmd/model/model.go:1-551, z-nile/go/internal/cmd/model/autospend.go:1-120, z-nile/go/internal/cmd/capture/capture.go:19-79, z-nile/go/internal/cmd/busy/busy.go:1-466, z-nile/go/internal/cmd/guardutil/trail.go:1-536, z-nile/go/internal/cmd/guardutil/sessionread.go:1-120 |
| c0547:AC3: `z-nile/go/internal/cmd/stack`, `checkdesign`, `lessons`, and `trace` pass `go test -count=1` and execute natively in a payload-less `go build ./cmd/zn` binary with exact stdout, stderr, and exit-code parity against legacy Luau `./zn` across valid inputs, flags, and error/refusal paths. | .trackers/z-nile/issues/active/c0547/c0547.md:136-139, .trackers/z-nile/issues/active/c0547/c0547.md:145-158, .trackers/z-nile/issues/active/c0547/c0547.md:295 | .trackers/z-nile/issues/active/c0547/check.sh:51-52 (runs acceptance/stack-checkdesign-lessons-trace.spec.luau) | z-nile/go/internal/cmd/stack/stack.go:38-202, z-nile/go/internal/cmd/checkdesign/checkdesign.go:1-927, z-nile/go/internal/cmd/trace/trace.go:1-1409, z-nile/go/internal/cmd/guardutil/layergit.go:1-534, z-nile/go/cmd/zn/wave_a3.go:86-96 (plus internal/cmd/lessons) |
| c0547:AC4: `z-nile/go/cmd/zn/main.go` (via `wave_a3.go`) dispatches all 10 commands natively in Go with zero Lune/Perl execution, runs host `audit` natively inside `runNativeAuditInTracker` while refusing the other 9 commands in host repos (`go test -count=1 ./cmd/zn` passes), and leaves legacy Luau implementations and `z-nile/go/cmd/zn/commands.go` intact for `c0447`'s `go-parity` and `reach-check`. | .trackers/z-nile/issues/active/c0547/c0547.md:36-39, .trackers/z-nile/issues/active/c0547/c0547.md:160-176, .trackers/z-nile/issues/active/c0547/c0547.md:296 | .trackers/z-nile/issues/active/c0547/check.sh:10-36, .trackers/z-nile/issues/active/c0547/check.sh:53-54 (runs run_cmd_dispatch and acceptance/cmd-dispatch.spec.luau) | z-nile/go/cmd/zn/main.go:144, z-nile/go/cmd/zn/main.go:222-241, z-nile/go/cmd/zn/main.go:268-270, z-nile/go/cmd/zn/main.go:568-596, z-nile/go/cmd/zn/wave_a3.go:25-131, z-nile/go/cmd/zn/wave_a3_test.go:1-307, z-nile/go/cmd/zn/front_review_test.go:86-120 |
| c0547:AC5: `c0447`'s `lune run z-nile/go-parity` harness (`ZN_GO_BIN=''` vs `ZN_GO_BIN=<built-go-zn>`) passes on `acceptance/parity-cmds.spec.luau` covering all 10 commands' flags, filesystem effects, and error paths with zero engine-Luau reach. | .trackers/z-nile/issues/active/c0547/c0547.md:27, .trackers/z-nile/issues/active/c0547/c0547.md:284-286, .trackers/z-nile/issues/active/c0547/c0547.md:297 | .trackers/z-nile/issues/active/c0547/check.sh:38-45, .trackers/z-nile/issues/active/c0547/check.sh:55-56 (runs go-parity on acceptance/parity-cmds.spec.luau) | z-nile/go/cmd/zn/main.go:222-241, z-nile/go/cmd/zn/wave_a3.go:41-98, z-nile/go/internal/cmd/query/rounds.go:597-661 |
| c0547:AC6: All Wave A3 packages under `z-nile/go` remain standard-library-only (zero `require` in `go.mod`, zero CGO), pass `gofmt -l .`, `go vet ./...`, exported-identifier doc-comment AST verification (`zz-arch` Rule 2), and `TestLiveSpecsWatchEveryGoSource` (`go test -count=1 ./cmd/znlive`). | .trackers/z-nile/issues/active/c0547/c0547.md:33-34, .trackers/z-nile/issues/active/c0547/c0547.md:177, .trackers/z-nile/issues/active/c0547/c0547.md:298 | .trackers/z-nile/issues/active/c0547/check.sh:57-58 (runs acceptance/go-hygiene.spec.luau) | z-nile/go/internal/cmd/guardutil/env.go:1-20, z-nile/go/internal/cmd/guardutil/toml.go:1-30, z-nile/go/internal/cmd/query/tributaries.go:1-151, z-nile/go/internal/web/approvals_test.go:210-213, z-nile/go/cmd/zn/wave_a3.go:1-31 |
| c0547:AC7: none | .trackers/z-nile/issues/active/c0547/c0547.md:300-301 (vacuous: "none" under ### Judged; not a criterion, tool derives a claim from it) | .trackers/z-nile/issues/active/c0547/check.sh:60 (vacuous: "none" under ### Judged; no judged criterion to test) | z-nile/go/cmd/zn/wave_a3.go:25-31 |
| c0547:AC8: none | .trackers/z-nile/issues/active/c0547/c0547.md:303-304 (vacuous: "none" under ### Observed; not a criterion, tool derives a claim from it) | .trackers/z-nile/issues/active/c0547/check.sh:60 (vacuous: "none" under ### Observed; no observed criterion to test) | z-nile/go/cmd/zn/wave_a3.go:25-31 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/front_review_test.go | c0547:P1, c0547:AC4, c0547:AC6 |
| z-nile/go/cmd/zn/main.go | c0547:P1, c0547:AC4, c0547:AC5, c0547:AC6 |
| z-nile/go/cmd/zn/wave_a3.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC3, c0547:AC4, c0547:AC5, c0547:AC6 |
| z-nile/go/cmd/zn/wave_a3_test.go | c0547:P1, c0547:AC4, c0547:AC6 |
| z-nile/go/internal/cmd/audit/audit.go | c0547:P1, c0547:AC1, c0547:AC4, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/audit/audit_test.go | c0547:AC1, c0547:AC6 |
| z-nile/go/internal/cmd/audit/provenance.go | c0547:P1, c0547:AC1, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/audit/rework.go | c0547:P1, c0547:AC1, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/busy/busy.go | c0547:P1, c0547:AC2, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/busy/busy_test.go | c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/capture/capture.go | c0547:P1, c0547:AC2, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/capture/capture_test.go | c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | c0547:P1, c0547:AC3, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/checkdesign/checkdesign_test.go | c0547:AC3, c0547:AC6 |
| z-nile/go/internal/cmd/doctor/doctor.go | c0547:P1, c0547:AC1, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/doctor/doctor_test.go | c0547:AC1, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/env.go | c0547:P1, c0547:AC1, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | c0547:AC1, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/ids.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0547:P1, c0547:AC1, c0547:AC3, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/livebeat.go | c0547:P1, c0547:AC1, c0547:AC4, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/modelconsent.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/modelpreflight.go | c0547:P1, c0547:AC1, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/models.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/sessionread.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/toml.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/guardutil/trail.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC3, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/model/autospend.go | c0547:P1, c0547:AC2, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/model/model.go | c0547:P1, c0547:AC2, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/model/model_test.go | c0547:AC2, c0547:AC6 |
| z-nile/go/internal/cmd/query/rounds.go | c0547:P1, c0547:AC1, c0547:AC2, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/query/tributaries.go | c0547:P1, c0547:AC1, c0547:AC6 |
| z-nile/go/internal/cmd/stack/stack.go | c0547:P1, c0547:AC3, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/stack/stack_test.go | c0547:AC3, c0547:AC6 |
| z-nile/go/internal/cmd/trace/trace.go | c0547:P1, c0547:AC3, c0547:AC5, c0547:AC6 |
| z-nile/go/internal/cmd/trace/trace_test.go | c0547:AC3, c0547:AC6 |
| z-nile/go/internal/web/approvals_test.go | c0547:AC1, c0547:AC6 |
