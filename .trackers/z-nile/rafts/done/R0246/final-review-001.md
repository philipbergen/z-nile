# Review 001: R0246 (final mode)
Inputs: commit `218d30069` (code commit `0d39e7363`), `origin/main` at `aa3094213`, `.trackers/z-nile/rafts/active/R0246/R0246.md`, `.trackers/z-nile/rafts/active/R0246/trace.md`, `.trackers/z-nile/rafts/active/R0246/check.sh`, `.trackers/z-nile/issues/active/c0525/c0525.md`, `.trackers/z-nile/issues/active/c0525/check.sh`, `.trackers/z-nile/issues/active/c0525/guesses.md`, `git diff origin/main...HEAD`, `z-nile/tests/acceptance/f0399/land.spec.luau`, `z-nile/tests/acceptance/f0465/rework-code.spec.luau`.

## Findings
none

## Checks (Code mode & Final mode)
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0246/trace.md` (claims `c0525:P1`, `c0525:S1`, `c0525:AC1`, `c0525:AC2`; `code: none` as only test specs changed) and verified with `./zn trace R0246 --check` (`ok: R0246`).
- **Correctness**:
  - `./zn check c0525` passed (`2/2 criteria passed`).
  - `z-nile/check.sh --affected` passed (`GATE PASSED (affected)`, 25 passed, 0 failed across `c0049/spec-isolation.spec.luau`, `f0399/land.spec.luau`, `f0465/rework-code.spec.luau`; 0 stylua/selene/luau-lsp issues).
  - In `z-nile/tests/acceptance/f0399/land.spec.luau`, recording `c0010`'s late build guess before approving `c0025` prevents `approve c0025` from satisfying all approvals (keeping `It lands with R0010: pushed to {top}, nothing to publish.` and `done R0010` refusal with `c0010 (changed: guesses)` intact under both pre- and post-f0512 behavior); the final `approve c0010` accepts either direct landing (`R0010.md` already in `done/` on `origin`) or running `done R0010`, and still asserts all `done/` artifacts (`approval.md`, `guesses.md` with G1/G2, `R0010.md`); `waitLine` accepts `R0010: wait - ` (still checking `c0010` and `c0020`) or `R0010: stage - `.
  - In `z-nile/tests/acceptance/f0465/rework-code.spec.luau`, `work next R0010 --one` accepts `wait` (still checking `reworked since approval (W1)`) or `stage`; re-approving `c0020` accepts either direct landing (`R0010.md` in `done/` on `origin`, checking `c0020/approval.md` in `done/`) or the pre-f0512 `--check` + `work next` -> `done` assertions. The `R0020` case at lines 368-369 lacks `final-review` and `trace.md`, so `approve c0030` will not trigger `done-on-approve` and needs no narrowing.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**' '.trackers/**/check.sh' '.trackers/**/acceptance/**'` produced no output; no sequestered files were edited.
- **Weak tests**: All non-f0512 negative and positive assertions remain intact (guess immutability, `--publish` non-publishing, `c0010 (changed: guesses)` refusal, rework patch-id tracking, `reworked since approval (W1)` refusals, and `done/` artifacts). No wall-clock or randomness dependencies introduced.
- **Design adherence**: Matches `c0525.md` (`### Short note` and `## Implementation steps`) and Non-goals (no engine or helper code modified).
- **Architecture rules**: Only two acceptance specs under `z-nile/tests/acceptance/` are modified; no module boundaries or engine dependencies touched.
- **Performance**: No new fixtures or extra subprocess calls added.
- **Repository safety**: Checked against `zz-test` "Caught only by review": no writes outside `.cache`, no raw git/shell/network/credential/external CLI calls added, no `PICKMAN_TEST_*` or `PICKMAN_FENCE_*` variables touched, no guard files modified.
- **Everything in the first round**: Whole diff and both full spec files audited.
- **Lessons**: Checked `./zn lessons`; no existing lesson violated; no new lessons added.
- **Ruling line (f0453)**: No `shipped:` or `Ruled (user, ...)` lines in the diff.
- **Bounded commands**: No unbounded probes, loops, or background commands in the diff or verification log.
- **Regressions and Overrides**: `c0525.md` `Overrides:` names both modified promoted acceptance specs (`tests/acceptance/f0399/land.spec.luau` (c0525), `tests/acceptance/f0465/rework-code.spec.luau` (c0525)); `lune run z-nile/affected` and `grep -rlF` confirm no other promoted acceptance specs are broken.
- **Mutants**: Exempt (`risk: easy`, test-only diff).
- **Unreviewed design check (`c0525`, `risk: easy` short note)**: Short note has all five required fields (`Problem`, `Change`, `Files`, `Test`, `Risk`); `guesses.md` (`G1`) justifies `risk: easy`; scope matches `./zn capture c0525` verbatim; `risk: easy` is appropriate (no `Level:` raise needed).

## Judged criteria (final mode)
- none

Verdict: approve
