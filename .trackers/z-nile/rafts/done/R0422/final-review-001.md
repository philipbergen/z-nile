# Review 001: R0422 (final mode)
Inputs: `af1fa7d6a4` (top of `R0422/1/c0746`; code commit `4472084d53`), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0422/R0422.md`, `.trackers/z-nile/issues/active/c0746/c0746.md`, `.trackers/z-nile/issues/active/c0746/check.sh`, `z-nile/tests/acceptance/f0630/godview.test.mjs`, `taste.md`

### F1 [medium] `isLive` subsumes `isMock`, making the `data-owner="f0482"` check dead for `god.outbox-approve`
Where: `z-nile/tests/acceptance/f0630/godview.test.mjs:495-502`
Evidence: When `[data-slot="god.outbox-approve"]` contains `<div data-mock-of="god.outbox-approve" data-owner="wrong">Mock</div>`, `isMock` evaluates to `false`, but `isLive` (`slot && slot.innerHTML.trim().length > 0`) evaluates to `true` because the mock element itself is non-empty HTML inside `slot`. `assert.ok(isMock || isLive, ...)` therefore passes even when a mock has a wrong or missing `data-owner`.
Critique: This makes the `isMock` branch dead code and weakens the mock-ownership assertion for `god.outbox-approve`. The author will be tempted to delete `isMock` entirely, which would silently drop the `data-owner="f0482"` check while the slot is still mocked.
Consequences: Guarding `isLive` with `!m` (`const isLive = !m && slot && slot.innerHTML.trim().length > 0;`) ensures that whenever a `[data-mock-of="god.outbox-approve"]` element is present it must carry `data-owner="f0482"`, while a live implementation (which has no `[data-mock-of="god.outbox-approve"]` element) passes as long as the slot is non-empty. No new state, rules, or user decisions are introduced.
Recommendation: Change `const isLive = slot && slot.innerHTML.trim().length > 0;` to `const isLive = !m && slot && slot.innerHTML.trim().length > 0;` in `z-nile/tests/acceptance/f0630/godview.test.mjs:499`.
Erred: zz-execute
Upstream: z-design

### F2 [high] `./zn trace R0422 --check` fails because `c0746`'s first commit (`b07b1b12dc`) is an empty template
Where: `.trackers/z-nile/issues/active/c0746/c0746.md` (git history `b07b1b12dc` vs `46f04d413a`)
Evidence: `./zn trace R0422 --check --file /Users/philipbergen/code/pickman/.cache/dispatch/R0422/trace.md` exits 1 with `row c0746, claim: ticket c0746 is missing captured ## Problem`, `row c0746:P1, claim: unknown claim c0746:P1`, and `row c0746:S1, claim: unknown claim c0746:S1`. `./zn capture c0746` returns commit `b07b1b12dc` (`tracker: new c0746 narrow-f0630-outbox-approve-slot`), which contains only placeholder comments under `## Problem` and `## Solution`; the actual capture was committed separately in `46f04d413a` (`c0746: capture narrow f0630 outbox approve slot`).
Critique: `zz-review` Final mode step 2 requires `./zn trace <R-id> --check` to pass and treats any gap as a high finding. Because `b07b1b12dc` is already on `origin/main`, the branch cannot rewrite it.
Consequences: Leaving this unaddressed blocks any automated trace check at landing; fixing it in `z-nile` (`./zn capture` skipping empty template commits) is outside `c0746`'s scope.
Recommendation: escalate to the user: confirm whether to accept `R0422` with scope manually verified against `46f04d413a` (whose Problem, Non-goals, and Solution match `c0746.md` verbatim) or fix `./zn capture` in a separate chore so `./zn trace R0422 --check` passes.
Erred: z-idea
Upstream: none

## Code checks summary
- **Correctness**: `./zn check c0746` and `z-nile/check.sh --affected` both passed; `ZN_APP_DIR="$PWD/z-nile/app" ./zn run --time 60 -- node --test z-nile/tests/acceptance/f0630/godview.test.mjs` passed AC1-AC9. One logic bug in the new branch (`F1`).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` over sequestered paths returned empty (clean).
- **Weak tests**: `F1` (`isLive` subsumes `isMock`).
- **Design adherence**: Matches `c0746.md` Short note and `46f04d413a` capture; `god.outbox-rulings`, `god.outbox-staged`, and `god.outbox-passkey` are unchanged.
- **Architecture rules**: Test-only change in `z-nile/tests/acceptance/f0630/godview.test.mjs`; no production code touched.
- **Performance**: Negligible (single DOM query in a test loop).
- **Repository safety**: Clean; no guard touched, no real-repo writes.
- **Lessons**: Checked `./zn lessons override acceptance trace`; none repeated.
- **Ruling line / Bounded commands**: Clean; no `shipped:` lines or unbounded commands added.
- **Overrides**: `Overrides: tests/acceptance/f0630/godview.test.mjs (c0746)` present in `c0746.md`, matching the sole changed promoted spec.
- **Mutants**: `risk: easy` (exempt from `mutants.md`).
- **Avoid list / Taste**: Clean; aligns with `taste.md` ("its mocks are replaced piece by piece").
- **Unreviewed design (`c0746`, `risk: easy`)**: Short note is appropriately scoped for `easy`; no `Level:` raise needed.

## Judged criteria (final mode)
none

Verdict: changes
