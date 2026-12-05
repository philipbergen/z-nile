# Review 001: R0240 (final mode)
Inputs: HEAD `9bab80c42` (top layer `192aa7a89`, `origin/main` `d8734a06e`); `git diff origin/main...HEAD`; `.trackers/z-nile/rafts/active/R0240/R0240.md`, `trace.md`, `check.sh`; `.trackers/z-nile/issues/active/d0509/d0509.md`, `check.sh`, `guesses.md`; `./zn capture d0509`; `z-nile/engine/main.luau`, `z-nile/engine/costrow.luau`, `z-nile/tests/tooling/land-retry-spend.spec.luau`, `z-nile/tests/tooling/land-retry-spend.watch.txt`, `z-nile/tests/acceptance/c0072/land.spec.luau`.

## Code checks
- **Correctness**: Pass. In `cmd.land` (`z-nile/engine/main.luau`), `planSpend()` encapsulates `costrow.plan` + `costrow.writeFiles`, and `restoreSpend()` calls `costrow.restore(planned)` and `git reset --quiet`. On a lost-race retry (`now ~= parent`), `restoreSpend()` restores and unstages `foldedPaths` before `take(now)` (`git merge --no-edit`), and `planSpend()` re-plans and re-writes `foldedPaths` after `take(now)` succeeds. Non-retry failure (`now == parent`) and 3-attempt exhaustion still call `restoreSpend()`. Verified locally: `./zn check d0509` passed (1/1 criteria passed), and `z-nile/check.sh --affected` passed (`2225 passed, 0 failed, 339 spec files`, `GATE PASSED (affected)`), including `tests/acceptance/c0072/land.spec.luau` and `tests/tooling/land-retry-spend.spec.luau`.
- **Sequestration**: Pass. `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` is empty.
- **Weak tests**: Pass. `z-nile/tests/tooling/land-retry-spend.spec.luau` exercises the real `scripts/tracker.sh land` path with `PICKMAN_LAND_GATE` simulating a concurrent push to `origin/main`, asserts the race occurred (`marker`), asserts the retried `land` succeeded, asserts the raced commit's file is on `origin/main`, and asserts exactly 1 automatic `capture` row landed in `spend.d`. It is deterministic, asserts on public outputs, and fails if either `restoreSpend()` before `take(now)` or `planSpend()` after `take(now)` is omitted.
- **Design adherence**: Pass. Matches `d0509.md` (`### Short note` and `## Solution`) and respects `## Non-goals` (no changes to `costrow.*` or non-retry/3-attempt paths).
- **Architecture rules**: Pass. `--!strict` is line 1 of both Luau files; git/file orchestration stays in `z-nile/engine/main.luau`; spec requires use aliases (`@znile`, `@tests`, `@lune`); no new scanning loops.
- **Performance**: Pass. `planSpend()` / `restoreSpend()` run only inside `cmd.land`'s bounded 3-attempt retry loop.
- **Judged criteria**: None (`d0509` has no Judged criteria).
- **Repository safety**: Pass. `land-retry-spend.spec.luau` creates its own fixture under `.cache/d0509-land-retry-spend` via `fakecli.new`, uses `fixture.git`/`fixture.exec`/`fixture.physical`, and its racing gate script operates only inside `h.f.other` guarded by `cd "{h.f.other}" || exit 1`. No fence or guard files were modified; `spec-isolation.spec.luau` and `retrofit.spec.luau` passed in the affected gate.
- **Everything in the first round**: Whole diff inspected.
- **Lessons**: Pass. Checked relevant lessons (`land`, `spend`, `retry`, `zz-review`); no existing lesson defect repeated. No new lesson files added.
- **Ruling line in the diff**: Pass. None added.
- **Bounded commands**: Pass. No unbounded commands in the diff or `check.sh`.
- **Regressions and the Overrides check**: Pass. `d0509.md` declares `Overrides: none`, no promoted acceptance spec was modified, and all affected specs (including `tests/acceptance/c0072/land.spec.luau` and `tests/acceptance/c0466/autospend.spec.luau`) passed in `z-nile/check.sh --affected`.
- **Mutants**: Exempt (`d0509` is `risk: easy` with a short note).

## Unreviewed design check (`d0509`, `risk: easy`)
- Scope matches `./zn capture d0509` verbatim (title, Problem, Non-goals, Solution).
- `guesses.md` has `G1` justifying `risk: easy`; the change is a small, localized fix in `cmd.land` with no guard, gate, or data-move impact. `risk: easy` is appropriate (no `Level:` raise needed).
- `trace.md` filled and verified with `./zn trace R0240 --check` (`ok: R0240`). `d0509:AC2` and `d0509:AC3` (derived from `None.` under `### Judged` and `### Observed`) are marked vacuous in `trace.md`.

## Findings
None.

## Judged criteria (final mode)
None.

Verdict: approve
