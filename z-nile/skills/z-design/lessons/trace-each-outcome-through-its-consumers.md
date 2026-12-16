---
title: Trace each outcome through every command that consumes the value it changes
when: design
tags: [outcomes, wiring, consumers]
check: For each captured outcome that depends on a value the design changes (where a session's model comes from, a flag, a list), has every command and filter that reads that value been named, with what it answers before and after, and does at least one case run the user's action end to end to the outcome?
---
A design that changes where a value comes from can leave every consumer of the value answering as before, so the outcome the capture asks for never happens, and specs that grep the documents for the new sentence pass anyway.

**Why:** f0459's first design read an agy session's model from its transcript instead of a variable, and told the documents to hand a mismatched activity to `./zn dispatch`. But `./zn model` still filtered by the session's model and exited 1 on a mismatch, and `work next` filtered the same way, so the case the documents delegated on could not occur (design-review-001 F1). The design had changed the source, not the consumers.

**How to apply:** list the consumers of the changed value (`grep` its reader's callers: here `sessionModel`, `canList`, `resolveIn`'s filter, `workcan.of`, `models.waiting`), write for each what it answers before and after, and add one case that runs the command the user (or agent) runs and checks the outcome itself, not a document's word for it.

**Note** (R0161 final-review-001 F1, 2026-11-28): f0459 said "`sessionread.span` has no caller and is left alone", but `./zn spend` reads its span through it, so an agy session's spend rows kept the typed model and lost the `(declared)` mark that had said so. Before writing "has no caller", grep for the function's name across the engine (`grep -n 'sessionread.span' z-nile/engine/*.luau`), and trace each row-writing command (`spend`, `commit`, `finish`, `done`) through the outcome.

**Also** (f0533 design review 002 F5): a design that sets a step's limits by filling a spec's fields (`MaxCalls = 1`, `MaxMinutes = 20`) must read where the runner uses them: `modelstep.Drive` applies those two only to call-capped runtimes, so on claude the 20 minutes bound nothing. State each bound per runtime, and put a bound every runtime honours (a context deadline) where the design needs one for all.
