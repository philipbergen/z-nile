# Idea review 001

## Findings

- F1: The Solution says f0208's "seven exact per-game destination ids" change and also that "its ARENA cases are unchanged", and both cannot hold. Besides the read-once `toBe(555)`, `portal/tests/acceptance/f0208/server.spec.luau` has exactly seven exact destination assertions (lines 517, 533, 567, 913, 1021, 1112, 1358). Line 913 (`toBe(102)`) is inside an ARENA case that uses `PortalArenas`.
- F2: Removing the "PLAY sends no `ReservedServerId`" assertion outright (line 519) is more than the problem needs. Today every entry names its own place, so this drops a check that is still valid on main. It could be conditional on the entry naming a place, like the destination ids.

## Verdict

revise
