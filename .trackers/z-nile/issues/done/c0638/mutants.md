# c0638 mutants

Engine mutants are edits of a copy of the Go engine under `.cache` (today's, or `proofs/sim.sh`'s simulated worktree-free one), built and reached through `ZN_GO_BIN`; spec mutants are uncommitted edits, reverted with `git restore`. Every run was inside `pickman_signal_jail --require`, with `ZN_LUAU_SPECS=run`.

| rule | spec :: case | mutant | result |
|---|---|---|---|
| R1 | `z-nile/tests/acceptance/c0278/close-cli.spec.luau` :: close --carry refuses in the main checkout; a published close there refuses or publishes without a worktree; without --carry, without an origin, it refuses | sim engine, `closecmd` never refuses in the main checkout, `--carry` included | killed |
| R2 | `z-nile/tests/acceptance/c0278/close-cli.spec.luau` :: close --carry refuses in the main checkout; a published close there refuses or publishes without a worktree; without --carry, without an origin, it refuses | sim engine, the close commit's subject says `wont do` | killed |
| R3 | `z-nile/tests/acceptance/c0278/close-cli.spec.luau` :: close --carry refuses in the main checkout; a published close there refuses or publishes without a worktree; without --carry, without an origin, it refuses | sim engine, the close of c0660 from the main checkout adds a worktree | killed |
| R4 | `z-nile/tests/acceptance/c0369/approve-main.spec.luau` :: refuses when its own worktree's path is taken by something else, naming the path, or, making no worktree, leaves that path alone | sim engine, approve writes a file into a taken `.worktree/.approve-<id>` | killed |
| R5 | `z-nile/tests/acceptance/c0369/approve-main.spec.luau` :: keeps the record when the publish fails, names the retry, and the retry finds it from anywhere | sim engine without the `update-ref` that keeps the record | killed |
| R6 | `z-nile/tests/acceptance/c0369/approve-main.spec.luau` :: from the main checkout records and publishes a merged design in one command, and writes no checkout | today's engine, approve does not remove `.worktree/.approve-<id>` after publishing | killed |
| R7 | `z-nile/tests/acceptance/c0369/approve-main.spec.luau` :: drops a record left by a failed publish once main's design is replaced, and approves the new one | today's engine, `forMain` does not compare the kept record's hash with main's | killed |
| R8 | `.trackers/z-nile/issues/active/c0638/acceptance/narrowed.spec.luau` :: every narrowed doc pin starts the text it replaced and names no worktree, branch or pull request, and the old pin is gone | the README pin in `c0116/docs.spec.luau` names ``raft-<slug>`` again | killed |
| R9 | `z-nile/tests/acceptance/c0283/overrides.spec.luau` :: matches the exact normalised digest of both narrowed c0369 specs and kills deleted or comment-joined edits | the approve-main digest in c0283 changed in its first digits | killed |
