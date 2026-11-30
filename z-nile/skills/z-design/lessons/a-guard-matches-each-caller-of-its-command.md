---
title: A guard on a command judges each use of it as the skill that runs it does
when: design
tags: [guards, commands, callers]
check: For each command a new guard judges, have the skills that run it been read for every use (each phase, each item kind, each step that prints the command for the author to run), and does the guard judge each use by the same item, level and activity the skill told the session to ask about, with a case per use?
---
A command often records more than one thing: one phase flag can carry a reviewer's file, the author's answer and its fixes, and the same command takes an issue or a raft. A guard keyed on the command alone refuses a session that did exactly what its skill said, and names the wrong step to run instead.

**Why:** f0459's first guard mapped `commit --phase code-review` to the final review, though zz-execute has the author commit the dispatched reviewer's file and every fix of the answer under that phase (design-review-001 F2), and it judged a layer's commit at the raft's level and `status <R-id>` as a design, though zz-execute asks `./zn model code --for <issue>` and a raft's claim is z-raft's (F3). Every agy raft would have stopped at its first review commit.

**How to apply:** `grep` the skills (zz-execute, z-design, z-raft, z-work) and the dispatcher's printed lines for the command, list each use with the item, level and activity it records, and write one table in the Design: command and item kind, activity, the id `--for` takes, the dispatch step. Tell uses apart by what the command changes (the files a commit adds), not by a flag that several uses share, and pin each use with a case that runs the command.
