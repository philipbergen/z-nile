---
id: {{ID}}
type: {{TYPE}}
title: {{TITLE}}
slug: {{SLUG}}
single: {{SINGLE}}
issues: [{{ISSUES}}]
tributary:
design: draft
created: {{DATE}}
---

# {{ID}}: {{TITLE}}

## Theme
<!-- Why these issues belong together (functional adjacency). Single type: {{TYPE}}. -->

## Whole-raft design
<!-- Module map, the interfaces between member issues, data flow. Diagram if it helps.
     Every issue design must agree with this. Include any changes to the project's architecture.md (in its home, as pickman/architecture.md). -->

## Order & dependencies
<!-- Execution order of member issues and why. The order here is the stack's order.
     Member ids only, each once: ./zn start reads every f/d/cNNNN here as a layer. Raft ids (R<NNNN>) may appear. -->

## Cross-raft waits
<!-- Orders against other rafts or their issues (R<NNNN> or <issue-id>), written in both rafts' documents.
     Write None. when there are none. -->

## Experiments phase
<!-- All unknowns across the raft, run FIRST. For each: question, command, result (if run in prep),
     fallback. If an experiment fails without a fallback: stop and escalate. -->

## Exit criteria
<!-- Exact, machine-checkable goal state. Implemented by this raft's check.sh (RCn labels).
     "Done" == `./zn done {{ID}}` succeeds. -->

## Risks & rollback

## Addressed during execution
<!-- Emergent issues created and fixed in this PR (id, why it could not be postponed). -->
