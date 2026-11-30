---
title: A Recommendation that removes a case says which case takes its other assertions
when: both
tags: [review, specs, overrides, removal]
check: For each case this Recommendation deletes, which of its assertions still describe a rule that stays, and which surviving case takes them?
---
A case written for a mode, a flag or a feature that is being removed usually also pins rules that stay: a failure path, a spend line, an outcome word. "Remove the X-only cases" lets the author delete those pins with it, and nothing goes red.

**Why:** R0159, 2026-11-28 (final-review-002 F4): review 001 F1 said "the stream-only cases go"; the removed stream case also asserted that a reviewer who writes nothing fails the step with outcome `failed`, the detail "the reviewer wrote no review", `--model` and no `--tokens` on the record line, and the attempt history. The final-mode case that stayed did not take them until round 2.

**How to apply:** when a Recommendation deletes a case, list the assertions that are not about the removed thing and name the case that takes them (or the new case that must), so the one answer moves them before it deletes.
