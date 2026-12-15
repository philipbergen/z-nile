# Idea review 001

## Findings

- F1: The sole non-goal ("does not weaken macOS filesystem write denial or signal confinement") is a safety invariant already stated in the third Solution bullet, not a real scope fence ruling out plausible adjacent work (such as Linux sandboxing, pooling non-spec commands, or sharing workers across checkouts).
- F2: Requiring an "isolated copy-on-write scratch directory" adds an unmotivated mechanism that is not the smallest fix for the stated Problem, which cites per-spec jail entry and interpreter startup rather than fixture-copying overhead.
- F3: A persistent warm worker pool with idle timeouts and tool-pin invalidation is not shown to be the smallest solution because the Problem does not establish whether the overhead and kernel leak occur per spec within a single suite run (where one jailed runner per invocation would suffice) or across separate invocations.

## Verdict

revise
