# Trace: R0315

Commit: cb6884983893cba45989c2bee73856a44ba24d95

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0638:P1: Narrow promoted specs (c0278/close-cli, c0369/approve-main, c0369/docs, c0116/docs) so close, approve, and rafting docs/CLI assertions accept either legacy worktrees or f0618 worktree-free Git plumbing | .trackers/z-nile/issues/active/c0638/c0638.md:38 (each narrowed case accepts the legacy outcome or the f0618 shape; sections 1-4 at :40, :48, :59) | .trackers/z-nile/issues/active/c0638/check.sh:15 (AC2 runs the narrowed specs on today's tooling, among them close-cli's case "close --carry refuses in the main checkout; a published close there refuses or publishes without a worktree; without --carry, without an origin, it refuses" and approve-main's case "refuses when its own worktree's path is taken by something else, naming the path, or, making no worktree, leaves that path alone"); .trackers/z-nile/issues/active/c0638/check.sh:24 (AC3: the worktree-free branches run against the simulated engine) | none |
| c0638:AC1: the five edited promoted specs are exactly the merge-base plus this change's hunks, each kills a comment-joined line and a deleted assertion, every narrowed doc pin starts the text it replaced and names no worktree, branch or pull request, and nothing else changes (no other promoted spec, no engine, Go, skill or document source; approve-main's digest in c0283 is computed). | .trackers/z-nile/issues/active/c0638/c0638.md:171 | .trackers/z-nile/issues/active/c0638/check.sh:12 (AC1: runs acceptance/narrowed.spec.luau, whose HUNKS and whole-file pins are at its lines 38-422 and cases at 578-724) | none |
| c0638:AC2: the five narrowed specs and c0049/spec-isolation.spec.luau pass on today's tooling (run with `ZN_LUAU_SPECS=run`). | .trackers/z-nile/issues/active/c0638/c0638.md:172 | .trackers/z-nile/issues/active/c0638/check.sh:15 (AC2: the six specs with ZN_LUAU_SPECS=run) | none |
| c0638:AC3: (the proof is pinned by hash, so a changed proof fails here) the narrowed close-cli and approve-main specs pass on today's Go engine and on a simulated worktree-free engine of f0618's shape, the simulated close from the main checkout succeeds, and approve-main fails on an engine that loses the kept record. A one-time proof, run only while the item is sequestered. | .trackers/z-nile/issues/active/c0638/c0638.md:173 | .trackers/z-nile/issues/active/c0638/check.sh:24 (AC3: hash-pinned proofs/sim.sh) | none |
| c0638:AC4: none | .trackers/z-nile/issues/active/c0638/c0638.md:176 (the "none" under Judged; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/c0638/check.sh:24 (the last check command; no line tests a "none", and this cell is vacuous: it proves nothing) | none |
| c0638:AC5: none | .trackers/z-nile/issues/active/c0638/c0638.md:179 (the "none" under Observed; not a criterion, the tool derives a claim from it) | .trackers/z-nile/issues/active/c0638/check.sh:24 (the last check command; no line tests a "none", and this cell is vacuous: it proves nothing) | none |

## Source files

| file | claims |
|---|---|
