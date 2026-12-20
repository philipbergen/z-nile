# Idea review 001

## Findings

- F1: "Every pair of doc lines that cannot both be followed is listed" promises complete recall from one bounded model step. A run can't show this is true, so the claim should cover only the pairs that step reports, or be tested against named seeded contradictions such as the README per-layer review case.
- F2: "The same cause", "owner correction" and "recurs" have no matching rule. Two readers given the same harvest records or transcripts could disagree on whether a lesson or taste candidate must be listed, so those sentences can't be found true or false.
- F3: "The window" decides what counts for taste candidates and all three eval-case sources, but its start and end are never defined, including for the first run and for a run after missed nights.
- F4: The problem names "failed runs worth keeping as eval cases", but the solution collects done defect tickets, changed guess rulings and changed review verdicts. None of those has to be a failed run, and a failed run on an open ticket is missed, so the solution doesn't match the stated problem. "Worth keeping" is also not testable.
- F5: This is not the smallest solution. Nightly install/remove/status is separable from an on-demand `dream` command that solves every detection problem, and "in a single pass" prescribes an implementation that no stated problem needs. Cut both or split scheduling into its own ticket, along with its problem line.
- F6: No sentence says where the listed candidates are written or how the owner sees them, so a run that computes every list and discards it satisfies the solution, especially when it runs nightly and unattended.
- F7: The non-goals leave the privacy fence open. Owner correction lines may be quoted from private transcripts, with no rule against writing them into a tracked file, commit or pull request, or sending them to the model provider in the model step. "Does not apply any proposal automatically" also only repeats the last solution bullet and fences nothing new.

## Verdict

revise
