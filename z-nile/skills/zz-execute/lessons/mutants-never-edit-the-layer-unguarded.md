---
title: A mutant run never leaves its edit in the layer's worktree
when: build
tags: [mutation, worktree, bounded]
check: If this mutant run is stopped halfway (its `./zn run` limit, a kill), what does the next `git add -A` of this worktree add?
---
A mutant is a one-line edit of the code under test. Run in the raft's own worktree with a backup copied back after the spec, a stop between the edit and the copy leaves the mutant in the tree, and `./zn commit` (which runs `git add -A`) commits it.

**Why:** R0159, 2026-11-28 (final-review-003, candidate lesson): the round-2 mutants were run by a script that edited the engine file in the worktree and copied a backup over it after the spec run, with no trap; the review noted that a stop at the `./zn run` limit would have left the mutant in the tree.

**How to apply:** run mutants on a copy under `.cache` with its own repository when the spec can run there; when it cannot (its fixtures copy from the checkout's top), restore the file in a shell `trap … EXIT`, and run `git status --short` before the next commit to see that only the intended files changed.
