---
title: A Recommendation that asks for a case names the existing fixture that can take it
when: both
tags: [review, specs, gate-speed, fixtures]
check: Is the spec this Recommendation adds a case to on the gate's `slowest:` line, and which existing case already builds what the new assertions need?
---
A case of its own in an IO spec builds its own fixture (a repository, a ready, a layer), which costs seconds in every gate. When the spec is already the gate's slowest, "add a case" grows the gate for assertions an existing case's fixture could hold.

**Why:** R0159, 2026-11-28 (final-review-003 F1): rounds 1 and 2 each asked for cases in `light-path.spec`; each got its own fixture, and the gate's slowest spec went from 151 s to 170 s. Round 3 moved the last one into the grown-raft case that already built the same raft.

**How to apply:** before recommending a new case, read the spec's existing cases for one whose fixture reaches the state the assertions need, and recommend adding the assertions there (naming the case and the line), or say what a case of its own costs when the spec is on the `slowest:` line.
