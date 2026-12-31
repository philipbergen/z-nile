# Idea review 001

## Findings

- F1: not a ticket: a first incident is a lesson (zz-rules, Findings) — ## Problem neither quotes a user ask nor cites two incidents.
- F2: Solution may not be the smallest fix for the stated symptom: ## Problem bakes fast-forwarding the main checkout into the problem even though the stated impact is stale UI tabs, whereas the hot tracker index already reads remote main directly; fetching remote main without mutating the main checkout working tree would refresh tracker state without weakening the read-only main checkout invariant or adding paused-checkout status handling, unless advancing the local main working tree is itself an explicit requirement that ## Problem should justify.
- F3: Solution bullet 4 is not checkable as a behavioral outcome: stating that project rules document "how repository locks are handled alongside concurrent zn commands" does not specify what lock-contention behavior must hold (such as skipping the tick versus serializing), so a reader cannot verify whether an implementation meets it.
- F4: Escalate `approval:` to at least `pre-code` because granting a background daemon an exception to the read-only main checkout rule and coordinating git lock contention with concurrent `zn` commands modifies a core repository safety invariant that warrants owner approval before coding.

## Verdict

revise
