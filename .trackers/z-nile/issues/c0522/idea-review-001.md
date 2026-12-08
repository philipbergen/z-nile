# Idea review 001

## Findings

- F1: The command list contradicts its own "tracker state-mutating commands" label: `metrics` is read-only and `board` only writes `.cache/board.html` rather than tracker state, while `sync`, `land`, and `approve` (`--publish`, `--walk`, `--apply`) mutate git/remote state or run interactive flows beyond "resulting tracker state".
- F2: "passes parity checks" in the Problem and Solution is not independently falsifiable because neither defines what parity checks exist or what they cover (flags, error paths, git/remote side effects of `sync`/`land`, interactive `approve` modes, or generated HTML for `board`).
- F3: Bundling 20 commands across unrelated subsystems (item lifecycle, raft operations, approvals/rework, git sync/land, ID migrations, spend/metrics, and HTML board generation) is not a minimal scope; splitting by cohesive command family and removing non-mutating commands would make the change smaller and easier to verify.

## Verdict

revise
