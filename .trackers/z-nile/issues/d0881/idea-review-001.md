# Idea review 001

## Findings

- F1: Problem and Solution refer to "the worktree status command", which does not exist as a `zn` command (`z-nile/go/internal/cmd/worktree` implements `zn worktree <R-id|name>` and `zn worktree-prune`, and `worktree-prune` already passes `--no-optional-locks`), so a reader cannot tell which command is in scope or verify those sentences as true or false.

## Verdict

revise
