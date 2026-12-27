# Trace: R0547

Commit: 0083f85a2b91e00ac338a07a9aa8d1ab7cce2cb2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0256:P1: dispatch: a headless step that stops with questions.md gets the user's answer back when the run is retried | .trackers/z-nile/issues/active/c0256/c0256.md:110 | .trackers/z-nile/issues/active/c0256/check.sh:82 | z-nile/go/internal/cmd/dispatch/cmd.go:454 |
| c0256:P2: c0117 (`./zn dispatch`) stops a step that needs the user with `.cache/dispatch/<id>/questions.md`; the user answers and retries, but c0117 defines no input that carries the answer into the re-run step. c0247 (z-ticket confirms intent) needs it: a headless z-ticket (`dispatch new "<words>"`) writes its restatement as a question and stops, and the user's approval or correction must reach the retried step. | .trackers/z-nile/issues/active/c0256/c0256.md:110 | .trackers/z-nile/issues/active/c0256/check.sh:84 | z-nile/go/internal/cmd/dispatch/exchange.go:196 |
| c0256:S1: `./zn dispatch retry <id>` accepts the user's answer to the questions.md the step wrote (a file or text) and hands it to the re-run step with the question, so the step reads both. | .trackers/z-nile/issues/active/c0256/c0256.md:118 | .trackers/z-nile/issues/active/c0256/check.sh:82 | z-nile/go/internal/cmd/dispatch/cmd.go:162 |
| c0256:S2: It works for any step that stops with questions, not only z-ticket. | .trackers/z-nile/issues/active/c0256/c0256.md:133 | .trackers/z-nile/issues/active/c0256/check.sh:83 | z-nile/go/internal/cmd/dispatch/cmd.go:638 |
| c0256:AC1: the exchange names, renders, parses and orders messages; a loose date, a stray name, a gap, a repeat, a broken alternation, the 999 cap, seal tampering, and blank/oversized/NUL answers are refused. | .trackers/z-nile/issues/active/c0256/c0256.md:50 | .trackers/z-nile/issues/active/c0256/check.sh:80 | z-nile/go/internal/dispatch/exchange.go:62 |
| c0256:AC2: a re-run's prompt names the exchange folder and files in order for ask-only, asker re-run, no-reply and other-step forms, and a first run with no exchange is unchanged. | .trackers/z-nile/issues/active/c0256/c0256.md:85 | .trackers/z-nile/issues/active/c0256/check.sh:81 | z-nile/go/internal/dispatch/prompt.go:205 |
| c0256:AC3: retry `--answer`/`--answer-file` (including relative outside checkout) and edited `questions.md` store the answer, move `questions.md` aside, refuse unsafe inputs before moving, support `--forget-exchange`, recover answering half-state, and withdraw deleted questions. | .trackers/z-nile/issues/active/c0256/c0256.md:118 | .trackers/z-nile/issues/active/c0256/check.sh:82 | z-nile/go/internal/cmd/dispatch/cmd.go:454 |
| c0256:AC4: a by-hand step while a question waits starts nothing, and a nested review step stopping with questions tells the author to ask and reads its parent exchange read-only. | .trackers/z-nile/issues/active/c0256/c0256.md:133 | .trackers/z-nile/issues/active/c0256/check.sh:83 | z-nile/go/internal/cmd/dispatch/cmd.go:638 |
| c0256:AC5: `dispatch new --dry-run` records nothing, keeps words dated, stops as needs the user naming `retry new`, rejects overwrite, clears legacy captures, and adopts pushed issues joining existing exchanges. | .trackers/z-nile/issues/active/c0256/c0256.md:144 | .trackers/z-nile/issues/active/c0256/check.sh:84 | z-nile/go/internal/cmd/dispatch/exchange.go:391 |
| c0256:AC6: a second round appends, earlier messages stay byte for byte, and the third run's prompt names all files in order. | .trackers/z-nile/issues/active/c0256/c0256.md:110 | .trackers/z-nile/issues/active/c0256/check.sh:85 | z-nile/go/internal/cmd/dispatch/exchange.go:196 |
| c0256:AC7: the usage help lines, `zz-rules` Dispatch section, `z-idea` step 2 and `README.md` name the answer input and the ask-before-creating rule. | .trackers/z-nile/issues/active/c0256/c0256.md:155 | .trackers/z-nile/issues/active/c0256/check.sh:86 | z-nile/go/cmd/zn/main.go:163 |
| c0256:AC8: on verified quota, an attempt that already pushed or left `questions.md` ends the step's tries without invoking a fallback CLI. | .trackers/z-nile/issues/active/c0256/c0256.md:136 | .trackers/z-nile/issues/active/c0256/check.sh:87 | z-nile/go/internal/cmd/dispatch/step.go:1031 |
| c0256:AC9: touched Go packages are gofmt-clean, vet-clean, and their tests pass (including updated `c0594` porttest goldens). | .trackers/z-nile/issues/active/c0256/c0256.md:189 | .trackers/z-nile/issues/active/c0256/check.sh:88 | z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt:33 |
| c0256:AC10: `c0256/acceptance` holds Go tests only (no `.luau`) and is gofmt-clean. | .trackers/z-nile/issues/active/c0256/c0256.md:236 | .trackers/z-nile/issues/active/c0256/check.sh:89 | z-nile/go/internal/dispatch/exchange.go:1 |
| c0256:AC11: None. | .trackers/z-nile/issues/active/c0256/c0256.md:265 | .trackers/z-nile/issues/active/c0256/check.sh:89 | z-nile/go/internal/dispatch/exchange.go:1 |
| c0256:AC12: None. | .trackers/z-nile/issues/active/c0256/c0256.md:268 | .trackers/z-nile/issues/active/c0256/check.sh:89 | z-nile/go/internal/dispatch/exchange.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | c0256:AC4, c0256:AC7 |
| z-nile/go/cmd/zn/wave_d1.go | c0256:AC3 |
| z-nile/go/internal/cmd/dispatch/broker.go | c0256:AC5, c0256:AC8 |
| z-nile/go/internal/cmd/dispatch/brokerland.go | c0256:AC5, c0256:AC8 |
| z-nile/go/internal/cmd/dispatch/chain.go | c0256:AC3, c0256:AC5, c0256:AC6 |
| z-nile/go/internal/cmd/dispatch/cmd.go | c0256:P1, c0256:S1, c0256:S2, c0256:AC3, c0256:AC4, c0256:AC5, c0256:AC6 |
| z-nile/go/internal/cmd/dispatch/exchange.go | c0256:P2, c0256:AC1, c0256:AC3, c0256:AC5, c0256:AC6 |
| z-nile/go/internal/cmd/dispatch/exchange_test.go | c0256:AC1, c0256:AC5, c0256:AC9 |
| z-nile/go/internal/cmd/dispatch/state.go | c0256:AC1, c0256:AC3, c0256:AC5 |
| z-nile/go/internal/cmd/dispatch/step.go | c0256:AC2, c0256:AC3, c0256:AC4, c0256:AC5, c0256:AC8 |
| z-nile/go/internal/cmd/guardutil/env.go | c0256:AC3 |
| z-nile/go/internal/cmd/stateutil/render.go | c0256:AC7 |
| z-nile/go/internal/dispatch/chain.go | c0256:AC5 |
| z-nile/go/internal/dispatch/exchange.go | c0256:AC1, c0256:AC3, c0256:AC10 |
| z-nile/go/internal/dispatch/exchange_test.go | c0256:AC1, c0256:AC2, c0256:AC9 |
| z-nile/go/internal/dispatch/prompt.go | c0256:AC2, c0256:AC4, c0256:AC6 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | c0256:AC9 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | c0256:AC9 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt | c0256:AC9 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt | c0256:AC9 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt | c0256:AC9 |
| z-nile/tests/acceptance/c0594/golden-dispatch__questions.txt | c0256:AC9 |
