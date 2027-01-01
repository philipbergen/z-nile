# Idea review 001

## Findings

- F1: Escalate `approval:` to `pre-code`: this chore narrows a promoted `z-nile` acceptance spec (`z-nile/tests/acceptance/d0855/reopen_epoch_test.go` AC2–AC4) that pins the design-review round-cap guard specifically for `d0882` (which is `approval: pre-code`), so leaving it at default `auto` would allow weakening the promoted regression guard on `main` before the owner approves `d0882`.

## Verdict

revise
