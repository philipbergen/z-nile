# Trace: R0410

Commit: f7621ce796647c9eb2a93d338b5916f70d064413

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0713:P1: Add negation assertions to promoted z-nile/tests/acceptance/c0692/docs_test.go (final-review-001 F3) | .trackers/z-nile/issues/active/c0713/c0713.md:30 | .trackers/z-nile/issues/active/c0713/check.sh:44 | z-nile/tests/acceptance/c0692/docs_test.go:128 |
| c0713:AC1: `TestC0692AC1_AgentsMdParagraph` rejects removed, inverted, or unnegated prohibited instructions in `AGENTS.md`. | .trackers/z-nile/issues/active/c0713/c0713.md:57 | .trackers/z-nile/issues/active/c0713/check.sh:44 | z-nile/tests/acceptance/c0692/docs_test.go:192 |
| c0713:AC2: `TestC0692AC1_ZzRulesSection` rejects removed, inverted, or unnegated prohibited instructions in `zz-rules/SKILL.md`. | .trackers/z-nile/issues/active/c0713/c0713.md:61 | .trackers/z-nile/issues/active/c0713/check.sh:45 | z-nile/tests/acceptance/c0692/docs_test.go:243 |
| c0713:AC3: `z-nile/tests/acceptance/c0692/docs_test.go` is `gofmt`-clean and keeps 3 passing `TestC0692AC1_*` tests on the real repository. | .trackers/z-nile/issues/active/c0713/c0713.md:40 | .trackers/z-nile/issues/active/c0713/check.sh:46 | z-nile/tests/acceptance/c0692/docs_test.go:155 |
| c0713:AC4: none | .trackers/z-nile/issues/active/c0713/c0713.md:142 | .trackers/z-nile/issues/active/c0713/check.sh:46 | z-nile/tests/acceptance/c0692/docs_test.go:155 |
| c0713:AC5: none | .trackers/z-nile/issues/active/c0713/c0713.md:145 | .trackers/z-nile/issues/active/c0713/check.sh:46 | z-nile/tests/acceptance/c0692/docs_test.go:155 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0692/docs_test.go | c0713:P1, c0713:AC1, c0713:AC2, c0713:AC3, c0713:AC4, c0713:AC5 |
