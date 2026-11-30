# Design Review 001 — c0200

Verdict: changes

## Findings

### F1 [high] — 15 narrowed promoted specs are run unpinned and their new digest pins in `c0128` and `c0380` are left to execution time

`c0200.md:90-103` and `Implementation` steps 5–6 (`c0200.md:166-175`) narrow 15 promoted acceptance specs (`f0061/travel.spec.luau` through `c0380/narrowed.spec.luau`) and instruct the executor in step 6 to "update `tests/acceptance/c0128/golden.spec.luau` (`D26`, `NEW_D26`) and `tests/acceptance/c0380/narrowed.spec.luau` (`PINS` for `f0026/adapters.spec.luau`, `f0061/lobby-adapters.spec.luau`, `f0061/lobby-run.spec.luau`, `f0063/adapters.spec.luau`, `f0063/endtoend.spec.luau`, `d0124/adapters.spec.luau`) digests after formatting with `stylua`."

Neither `pickman/.tracker/issues/c0200/acceptance/` nor `pickman/.tracker/issues/c0200/check.sh` pins the reviewed text or whole-file digest of any of those 15 narrowed promoted specs (`AC4` in `check.sh:13` merely runs `tests/acceptance/f0061/travel.spec.luau` and `tests/acceptance/f0063/endtoend.spec.luau` from the working tree), nor do the `Implementation` steps verify the 15 files' base digests before editing and stop if any moved. In addition, every row of `### Rules and mutants` (`c0200.md:146-154`) is marked `reasoned` with no prototype or mutation run (`z-design` step 4).

Per lessons `zz-test/narrowing-pins-the-whole-file` and `z-design/an-ac-that-runs-the-edited-spec-pins-its-text`:
1. Every promoted spec that this chore narrows must have its whole narrowed text or whole-file digest pinned from a prototype in `c0200/acceptance/`, so that any edit outside the reviewed hunks—a deleted assertion included—turns `check.sh` red.
2. When an override edits a promoted spec that another promoted spec pins by digest (`c0128/golden.spec.luau` and `c0380/narrowed.spec.luau`), the updated digest constant must be the digest of the reviewed prototype text, never computed ad hoc during execution.
3. `Implementation` must check the base digests of all 15 narrowed promoted specs before editing and stop if any moved.

Erred: zz-test
Upstream: none

### F2 [high] — `Existing work` misses active `f0197` (`R0137`) and in-flight `c0198`, which collide on `Flows.luau` and 5 shared promoted specs

`### Existing work` (`c0200.md:105-107`) checks only `f0145`, `f0185`, `f0187`, `f0199`, and `c0201`, omitting both active `f0197` (in `.worktree/R0137`) and in-flight `c0198` (in `.worktree/prep-switch-to-arcade-hiscores/pickman/.tracker/issues/c0198/c0198.md`).

Both `f0197` and `c0198` edit `pickman/src/server/Flows.luau` and override `tests/acceptance/f0026/adapters.spec.luau`, `tests/acceptance/d0124/adapters.spec.luau`, `tests/acceptance/c0128/golden.spec.luau` (`D26`, `NEW_D26`), and `tests/acceptance/c0380/narrowed.spec.luau` (`PINS` for `f0026/adapters.spec.luau` and `d0124/adapters.spec.luau`), and `c0198` also overrides `tests/acceptance/f0126/views.spec.luau`. Without a `depends_on` ordering among `f0197`, `c0198`, and `c0200`, whichever lands after another will invalidate the whole-file digest pins in `c0128/golden.spec.luau`, `c0380/narrowed.spec.luau`, and the issues' own sequestered narrowing specs.

Per lessons `z-design/design-the-execution-window` and `z-design/quote-other-preps-before-promising`, inspect and quote `f0197` (`R0137`) and `c0198` (`prep-switch-to-arcade-hiscores`), establish a deterministic landing order via `depends_on`, and compute the prototype and pinned digests on that ordered base.

Erred: z-design
Upstream: none

### F3 [medium] — Overriding 15 promoted acceptance specs is not recorded in `guesses.md`

`### Overrides` (`c0200.md:88-103`) narrows 15 promoted acceptance specs across `f0061`, `f0063`, `f0026`, `d0124`, `c0128`, `f0126`, `f0158`, and `c0380`, and `### Decided with the user (guesses)` (`c0200.md:39`) is `None.` with no `pickman/.tracker/issues/c0200/guesses.md` file. Under `z-design` step 1.3 ("Write every judgement call — an ambiguity, a trade-off, an edge case the capture left open, an override of a promoted spec — to `<root>/.tracker/issues/<id>/guesses.md` before building on it"), overriding promoted acceptance specs must be recorded as a guess in `guesses.md` and summarized under `### Decided with the user (guesses)`.

Erred: z-design
Upstream: none
