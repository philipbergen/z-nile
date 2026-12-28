# Idea review 001

## Findings

- F1: Scope contradiction between Solution and Non-goals: the Problem and Solution require changing commands emitted "by agents", but Non-goals excludes skills, hooks, and templates without naming any other mechanism that controls or verifies what agents print.
- F2: Solution is larger than needed: branching every CLI approval command, hint, error message, and usage string on a runtime check of whether `zn` is on PATH is more complex than simply emitting bare `zn` in normal CLI output and reserving `./zn` for bootstrap/install commands.

## Verdict

revise
