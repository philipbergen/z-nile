# Idea review 001

## Findings

- F1: Solution 1 is not falsifiable as written: "deterministic coupling criteria (such as ...)" is an open-ended list and does not specify when or where automatic batching runs, so a reader cannot verify whether an implementation satisfies it.
- F2: The solution is not the smallest that solves the problem: automatically batching across four broad heuristics—including "belonging to the same subsystem"—is overbroad and risks sweeping loosely related tickets into large rafts when a narrower, concrete rule would suffice.
- F3: Non-goal 2 is not a real fence: "does not override explicit user grouping decisions" repeats Solution 3, and "does not ... force unrelated prepared tickets into the same raft" is a tautology rather than a boundary excluding plausible adjacent work.
- F4: Escalate the issue's `approval:` mode: automatic multi-ticket batching changes core pipeline workflow policy (replacing explicit-only rafting) and should require human approval.

## Verdict

revise
