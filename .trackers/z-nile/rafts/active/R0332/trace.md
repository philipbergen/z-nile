# Trace: R0332

Commit: 67d2222d674bba9c4cd31e88e3d88746b7aea4f6

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0633:P1: The five promoted c0594 dispatch goldens pin the questions.md instruction byte for byte, and prepared ticket f0504 adds one sentence (its Choice prompts reference) while f0627 may add one read-first sentence, both landing after the sentence that names questions.md and before the sentence beginning 'A review that leaves a refutation', so a mask covering only the questions.md sentence leaves the goldens red. | .trackers/z-nile/issues/active/c0633/c0633.md:43 | .trackers/z-nile/issues/active/c0633/check.sh:153 | z-nile/go/internal/porttest/port_golden_test.go:1282 |
| c0633:S1: After c0524 lands, each of the five goldens and its porttest/testdata/port copy replaces exactly the span from the questions.md sentence up to the sentence beginning 'A review that leaves a refutation' with one fixed placeholder, every byte outside that span stays pinned, and Go tests prove that a change outside the span fails, that a missing anchor fails, and that the span still names questions.md, 2 to 3 alternatives with a recommendation (c0528) and a stop instruction. | .trackers/z-nile/issues/active/c0633/c0633.md:43 | .trackers/z-nile/issues/active/c0633/check.sh:152 | z-nile/go/internal/porttest/port_golden_test.go:1282 |
| c0633:AC1: Both copies of `port_golden_test.go` are their base text (the merge base with origin/main) with exactly the two insertions of `acceptance/insert-mask.txt` (before `// goldenName is the file of a case's golden.`) and `acceptance/insert-call.txt` (after `got := f.text()` in `TestPortGolden`); the five dispatch goldens in both folders are their base text with exactly the span from `When a decision still needs the user` up to `A review that leaves a refutation` replaced by `<QUESTIONS> `; no other file under `z-nile/go/internal/porttest` or `z-nile/tests/acceptance/c0594` changed; and the two copies of each edited file are byte-identical (the base comparison runs while the ticket is sequestered). | .trackers/z-nile/issues/active/c0633/c0633.md:43 | .trackers/z-nile/issues/active/c0633/check.sh:151 | z-nile/go/internal/porttest/port_golden_test.go:1262 |
| c0633:AC2: `portQuestions` turns each of the five records into its golden, also with a sentence added inside the span; a record changed outside the span (a byte or a sentence just before it, a byte just after its end anchor, a byte at the end of its line or in the first or last line, a line added or dropped after it) no longer matches; a missing, doubled or misplaced anchor, a span over two lines, and a span without `/questions.md\``, `2 to 3 concrete alternatives`, `recommendation` or `, and stop.` are errors; any other case's record is returned unchanged; exactly the five goldens hold the mask, once each, right before `A review that leaves a refutation`; and `TestPortGolden` masks every record right after `f.text()`, before it compares. | .trackers/z-nile/issues/active/c0633/c0633.md:57 | .trackers/z-nile/issues/active/c0633/check.sh:152 | z-nile/go/internal/porttest/port_golden_test.go:1282 |
| c0633:AC3: On a `zn` built from a copy of this tree, the five dispatch goldens pass with f0504's sentence inside the span, and `dispatch/new-in-a-project` passes as built and fails on its golden or its mask with a byte or a sentence added just before the span, a byte added just after it, or its start gone (the proof runs while the ticket is sequestered; AC4 runs every golden as built). | .trackers/z-nile/issues/active/c0633/c0633.md:69 | .trackers/z-nile/issues/active/c0633/check.sh:153 | z-nile/go/internal/porttest/port_golden_test.go:1340 |
| c0633:AC4: Both copies of `port_golden_test.go` and the acceptance `.go` files are gofmt-clean, `internal/porttest` is vet clean, every golden of `TestPortGolden` passes on a `zn` built from this tree, and the acceptance holds no Luau. | .trackers/z-nile/issues/active/c0633/c0633.md:29 | .trackers/z-nile/issues/active/c0633/check.sh:154 | z-nile/go/internal/porttest/port_golden_test.go:1262 |
| c0633:AC5: none | .trackers/z-nile/issues/active/c0633/c0633.md:193 | .trackers/z-nile/issues/active/c0633/check.sh:154 | z-nile/go/internal/porttest/port_golden_test.go:1262 |
| c0633:AC6: none | .trackers/z-nile/issues/active/c0633/c0633.md:196 | .trackers/z-nile/issues/active/c0633/check.sh:154 | z-nile/go/internal/porttest/port_golden_test.go:1262 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/port_golden_test.go | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC3, c0633:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC3, c0633:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC3, c0633:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__files-a-review.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC3, c0633:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC3, c0633:AC4 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC3, c0633:AC4 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC4 |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC4 |
| z-nile/tests/acceptance/c0594/golden-dispatch__files-a-review.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC4 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC4 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC4 |
| z-nile/tests/acceptance/c0594/port_golden_test.go | c0633:P1, c0633:S1, c0633:AC1, c0633:AC2, c0633:AC4 |
