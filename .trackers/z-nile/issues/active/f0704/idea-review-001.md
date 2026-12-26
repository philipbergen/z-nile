# Idea review 001

## Findings

- F1: The Problem is false for the current approval gate. `./zn approve` records a hash of a ticket's design sections, acceptance specs, `check.sh` and `guesses.md`, not of a PR or its head commit, so a later push or design refresh that leaves those unchanged keeps the approval (`z-nile/skills/zz-rules/SKILL.md:88`). If a particular path does drop approval on any push, such as the code-stage rework rule or a GitHub review dismissal, the Problem should name it. Otherwise it should state the real complaint: edits to hashed text that change no meaning, such as rewording, force re-approval.
- F2: "Intent or shape" is defined nowhere, so no reader could decide whether a given change should invalidate an approval, or whether the Solution had been met. It should say which observable changes count and which do not, for example changes to Problem, Solution or acceptance criteria against changes to prose in Design or Test plan.
- F3: "The invalidation names what changed" is not new work, because `./zn approve <id> --check` already says which part changed (`z-nile/skills/zz-rules/SKILL.md:88`). The smallest solution is only to narrow what invalidates. Keep the naming as a requirement only if the current part-level answer is shown to be too coarse.
- F4: The non-goals leave the nearest boundaries open. Nothing says whether code-stage rework re-approval, or changes to acceptance specs, `check.sh` or `guesses.md`, are in scope. Without a fence, "intent or shape" could weaken the guard that stops `done` from landing a changed contract.

## Verdict

revise
