---
id: {{ID}}
type: {{TYPE}}
title: {{TITLE}}
slug: {{SLUG}}
raft: {{RAFT}}
depends_on: []
reworks: 
tributary:
cohort:
emergent: {{EMERGENT}}
design: draft
created: {{DATE}}
---

# {{ID}}: {{TITLE}}

## Problem
<!-- What is wrong or missing, who notices (player / developer), and why it matters now. -->

## Non-goals
<!-- Explicit scope fences. Anything tempting that belongs to another issue. -->

## Solution
<!-- The approach in one paragraph. -->

## Steelman
<!-- Premise: (z-idea, before a capture whose risk is not easy merges) the premise of the ask that may be missing or wrong, with its
     evidence (a quoted line, or a file in backticks), or "none found" and what was checked.
     Simpler: (z-design, before the acceptance checks of a normal or risky design) the simpler architecture you would choose if the
     project were your own, and why this design is or is not it.
     Each label starts its own line. Derived text: it needs no anchor in the ask, and nothing blocks on what it suggests.
     Optional "## Avoid / Tried & rejected" section, added after this one with the first approach the owner rejects for this issue,
     one entry per rejection: - YYYY-MM-DD, <where the owner said it>: <the approach>. <why, or what to do instead>
     (z-nile/README.md, Steelman and Avoid). -->

## Design
<!-- Modules and paths, public types and signatures, data flow, pure Logic vs adapter split,
     client/server authority. Must agree with the raft's whole-raft design and the project's architecture.md (in its home, as pickman/architecture.md). -->

### Scalability
### Maintainability
### Usability

### Touched modules
<!-- One backticked repo path per bullet (file or directory prefix), INCLUDING this issue's spec
     paths (e.g. `tests/unit/Maze`). Used for spend attribution
     and for `lune run z-nile/affected -- <paths>` to list the affected specs below. -->

### Affected specs
<!-- Output of `lune run z-nile/affected -- <touched paths>` plus the new specs. -->

## Unknowns & experiments
<!-- Per unknown: open each entry `- E<n> (<state>): ...` with exactly one state word (`run`, `not run`,
     `read`, `reasoned`, `Phase 1`), how it is tested (experiments/E1-*.luau or a command), result if already run
     during prep (a `run` entry records its bounded or exempt command in backticks), and the fallback design if it fails. -->

## Regression guard
<!-- Existing behavior/specs that must stay green, and new regression specs added here. -->
Overrides: <promoted specs (tests/acceptance/) this issue deliberately changes, each with its chore, or none>

## Test plan
<!-- Spec file :: case -> AC number. A spec given as a bare file name, or as `acceptance/<name>`, is this ticket's own;
     write each case name exactly as the spec's `it("...")` name (several cases separated by `;`). Write these first; they must fail before implementation. -->
Mutants: mutants.md

## Acceptance criteria

### Checked
<!-- ACn: statement. Each maps 1:1 to a `check "ACn: ..."` line in check.sh. Deterministic. -->

### Judged
<!-- Only if genuinely subjective. JCn: statement + rubric (what pass/fail looks like).
     Ruled on by the adversarial code reviewer. -->

### Observed
<!-- Minimal Studio playtest steps for the human (OCn). -->

## Implementation steps
<!-- Ordered, small, each verifiable. -->

## Verification log
<!-- Appended at the end of execution: date, commands run, results. -->
