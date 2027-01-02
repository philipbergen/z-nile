---
title: Remove a capture worktree only after publish says it landed
when: build
tags: [land, worktrees, capture]
check: Did `zn publish` (or `zn land`) print `merged <sha> on main` or `already landed on main` (read whole, with its exit code unmasked by a pipe), before the worktree and branch were removed?
---
`zn publish` (alias `zn land`) can fail after its gate (it gives up when it loses the race to `main` ten times), and the capture's sections then exist only on its branch.

**Why:** f0126's prep (2026-10-25) captured c0150 with `./zn land 2>&1 | tail -3` in the background: the pipe's exit code was `tail`'s, so a "lost the race to main" failure looked like success, and the worktree and branch were removed. The commit survived only as a dangling object and had to be cherry-picked into a new capture worktree and landed again. f0158's prep (2026-10-26) captured c0159 with `./zn land 2>&1 | tail -1; …; git worktree remove … && git branch -D …` in one command: the land lost the race and the chained cleanup still removed the worktree and the unlanded branch, so the filled text was lost and had to be rewritten.

**How to apply:** run `zn publish` without a pipe (or with `set -o pipefail`), look for its `merged <sha> on main` or `already landed on main` line, and only then run the removal command it prints. On a lost race, run `zn publish` again in the same worktree.
