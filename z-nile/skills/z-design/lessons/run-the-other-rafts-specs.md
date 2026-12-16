---
title: A rule handed to another raft is run against that raft's specs
when: design
tags: [rafts, conflicts, specs]
check: When this raft hands another prepared raft a rule ("whoever lands second does X"), has X been checked against that raft's sequestered and promoted specs, and do both rafts' specs pass with both changes in, whichever lands second? When the other side is a chore that narrows the specs, does the chore's own Problem and Solution name every change, per spec, in the form that ran (and that its idea review allows)?
---
A rule that looks easy from this raft's side can be impossible from the other's: the other raft's sequestered specs pin what it builds, and its executor may not edit them, so a rule that breaks one of them stops that raft.

**Why:** R0047 design review 005 F1: R0047 told R0039 to write a `start-<pid>` file beside its launcher's record, but R0039's sequestered `launcher-lock.spec` expects the lock to list exactly `pid-<launcher>`, so whichever raft landed second had to turn one of the two rafts' specs red. The user chose to put the id inside the record instead. f0158 design review 002 F2: f0126's prototype PICK rectangle, added to f0158's clearance spec, failed on seven screens that f0158's own prototype never drew.

**How to apply:** read the other raft's acceptance specs for every file, name or output your rule touches, and pick a rule they already allow; if none exists, put the choice to the user before either raft is readied.

**Note** (f0143 design review 001 F3, and the rerun after it): run the other issue's sequestered specs on a tree with both changes, not only your own. f0146's controls.spec read "the second-to-last intent" after pressing DPadUp then W on a stub clock of 0, so f0143's boost made it red; and the order of f0126's pick cap and the boost was semantic but unchecked until a case named both. When one issue lands after another, depend on it and prove the pair on a merged prototype.

**Note** (c0265 design review 011 F1): before adding a positional parameter to a shared function (`board.build`), search the sequestered specs of every active raft for calls to it; R0083 (c0118) had already given that slot to `facts`. Prefer a new function (`board.withVerdicts`) over a new parameter when another raft is in flight on the same module.

**Note** (f0550 design review 002 F1 and 003 F1): a chore in `depends_on` is designed from its own text, not from the hand-off. f0550's Overrides line handed c0559 six spec changes and an unconditional "own id or shared id" helper; c0559's captured Solution named one change, and its idea review had refused the unconditional form. Write the narrowed forms the way the chore's text and challenge allow (here: the entry's own place when `Games.LIST` names one, else `GamesPlaceId`), run them on both trees, and have the chore's text widened per spec before the design is prepared.

**Also** (f0533 design review 002 F7): when a dependency retires specs or watch files (c0524 retires Luau specs with their watch files), a design that names today's list of watch files and specs to edit and run is wrong at its build's base. Name them by the rule that picks them (every watch file the watch test reads, every docs spec that reads the edited text) evaluated at the base, add a Phase 1 read of the dependency's landed tree, and make a check list the test it relies on (`go test -list`) so a removed test fails instead of passing empty.
