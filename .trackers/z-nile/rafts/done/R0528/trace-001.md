# Trace: R0528

Commit: f4eced7273d1c040fa96ef03bd69da31f449c11f

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0794:P1: Promoted Go acceptance test `z-nile/tests/acceptance/c0316/c0316_test.go :: TestC0316AC4_GatesAndTrace` (lines 579–670) runs generic `harvest.md`, `approval.md`, `redesign 2`, and `design-review-001` pass assertions on a `type: defect` fixture `d0020` whose `## Design` has no `Siblings` answer and whose `harvest.md` has only a single `- escape rework 1` line, blocking `f0448` ("Defect path proven and root caused"). | .trackers/z-nile/issues/active/c0794/c0794.md:40 | .trackers/z-nile/issues/active/c0794/check.sh:10 | z-nile/tests/acceptance/c0316/c0316_test.go:579 |
| c0794:S1: Narrow `z-nile/tests/acceptance/c0316/c0316_test.go :: TestC0316AC4_GatesAndTrace` so `d0020` keeps asserting the defect-missing-`reworks:` refusal (precedence step 1) while a `type: chore` fixture `c0020` (matching `c0021` in the same test) carries the `harvest.md`, `approval.md`, `redesign 2`, and `design-review-001` pass assertions so `c0316` stays green both before and after `f0448` lands. | .trackers/z-nile/issues/active/c0794/c0794.md:41 | .trackers/z-nile/issues/active/c0794/check.sh:10 | z-nile/tests/acceptance/c0316/c0316_test.go:601 |
| c0794:AC1: `z-nile/tests/acceptance/c0316/c0316_test.go` passes with `TestC0316AC4_GatesAndTrace` keeping the `d0020` `reworks:` refusal and moving generic `harvest.md`, `approval.md`, `redesign 2`, and `design-review-001` pass assertions to `type: chore` fixture `c0020`. | .trackers/z-nile/issues/active/c0794/c0794.md:41 | .trackers/z-nile/issues/active/c0794/check.sh:10 | z-nile/tests/acceptance/c0316/c0316_test.go:579 |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0316/c0316_test.go | c0794:P1, c0794:S1, c0794:AC1 |
