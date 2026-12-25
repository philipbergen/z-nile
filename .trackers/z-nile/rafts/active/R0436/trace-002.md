# Trace: R0436

Commit: 97df04af66b4f3590e55f889206d6b1183ebbfc2

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0744:P1: Agents that update a z-nile ticket during idea, design or implementation leave no structured, didactic record of their non-boilerplate choices, guesses and assumptions, with the pros, cons and alternatives a reviewer needs to approve with confidence. | .trackers/z-nile/issues/active/f0744/f0744.md:68 | .trackers/z-nile/issues/active/f0744/check.sh:45 | z-nile/go/internal/decisions/decisions.go:174 |
| f0744:S1: Every ticket update at idea, design or implementation records an entry for each choice, guess or assumption whose alternatives would change behaviour, cost or scope, giving its concrete pros, cons and alternatives in one fixed set of fields that reads as Markdown and that the UI can parse (exact syntax is design's), and a ticket with none says "No interesting choices."; this ticket is proposed for Tier 3 approval because it changes every agent's duties. | .trackers/z-nile/issues/active/f0744/f0744.md:68 | .trackers/z-nile/issues/active/f0744/check.sh:45 | z-nile/go/internal/cmd/decision/decision.go:36 |
| f0744:AC1: `./zn decision add/none/show/check` manages canonical `decisions.md` with sentinel semantics, `--ref` validation, typed JSON output, and strict refusals. | .trackers/z-nile/issues/active/f0744/f0744.md:128 | .trackers/z-nile/issues/active/f0744/check.sh:45 | z-nile/go/internal/cmd/decision/decision.go:36 |
| f0744:AC2: `./zn land` accepts valid append-only `decisions.md`, refuses malformed or rewritten entries, and leaves `guesses.md` independent. | .trackers/z-nile/issues/active/f0744/f0744.md:142 | .trackers/z-nile/issues/active/f0744/check.sh:46 | z-nile/go/internal/cmd/land/scope.go:165 |
| f0744:AC3: `z-idea`, `z-design`, `zz-execute`, `zz-review`, and `zz-rules` document `decisions.md` with the fixed fields and preserve `guesses.md`, Choice prompts, and `explainer.html`. | .trackers/z-nile/issues/active/f0744/f0744.md:145 | .trackers/z-nile/issues/active/f0744/check.sh:47 | z-nile/go/internal/decisions/decisions.go:22 |
| f0744:AC4: Go formatting, `go vet`, `sigguard`, `decision`/`land`/`guardutil`/`trace`/`trackerstate` suites, `TestNativeGoCommands`, and `TestLiveSpecsWatchEveryGoSource` pass with no Luau in `acceptance/`. | .trackers/z-nile/issues/active/f0744/f0744.md:151 | .trackers/z-nile/issues/active/f0744/check.sh:48 | z-nile/go/cmd/zn/commands.go:18 |
| f0744:AC5: none | .trackers/z-nile/issues/active/f0744/f0744.md:276 | .trackers/z-nile/issues/active/f0744/check.sh:48 | z-nile/go/internal/decisions/decisions.go:1 |
| f0744:AC6: none | .trackers/z-nile/issues/active/f0744/f0744.md:279 | .trackers/z-nile/issues/active/f0744/check.sh:48 | z-nile/go/internal/decisions/decisions.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0744:AC1, f0744:AC4 |
| z-nile/go/cmd/zn/commands_test.go | f0744:AC4 |
| z-nile/go/cmd/zn/main.go | f0744:AC1, f0744:S1 |
| z-nile/go/cmd/zn/wave_b.go | f0744:AC1 |
| z-nile/go/internal/cmd/decision/decision.go | f0744:P1, f0744:S1, f0744:AC1 |
| z-nile/go/internal/cmd/decision/decision_test.go | f0744:AC1, f0744:AC4 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0744:AC4 |
| z-nile/go/internal/cmd/guardutil/guardutil_test.go | f0744:AC4 |
| z-nile/go/internal/cmd/guardutil/layergit.go | f0744:AC2, f0744:AC4 |
| z-nile/go/internal/cmd/guardutil/trail.go | f0744:AC2, f0744:AC4 |
| z-nile/go/internal/cmd/land/land_test.go | f0744:AC2, f0744:AC4 |
| z-nile/go/internal/cmd/land/scope.go | f0744:AC2 |
| z-nile/go/internal/cmd/trace/trace.go | f0744:AC2, f0744:AC4 |
| z-nile/go/internal/cmd/trace/trace_test.go | f0744:AC4 |
| z-nile/go/internal/decisions/decisions.go | f0744:P1, f0744:S1, f0744:AC1, f0744:AC3 |
| z-nile/go/internal/decisions/decisions_test.go | f0744:AC1, f0744:AC4 |
| z-nile/go/internal/trackerstate/bindvet.go | f0744:AC2, f0744:AC4 |
