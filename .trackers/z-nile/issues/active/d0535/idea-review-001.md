# Idea review 001

## Findings

- F1: The Solution's first sentence is partly untestable and is not a fence. "Selects only the specs that the raft's own diff selects" is true by definition, and it never says what changes: the Problem says the affected checks selected none yet the gate ran everything, so the fix has to name why the selector falls back to the whole suite. It also covers only "documentation-only" rafts, so the same fallback can still hit other rafts whose diff selects nothing.

## Verdict

revise
