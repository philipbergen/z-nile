# Review 001: R0293 (final mode)
Inputs: HEAD c489fd6fd (layer commit 79e6d3304 on R0293/1/c0558), `git diff origin/main...HEAD` against origin/main 129a3bb55; `.trackers/arcade/rafts/active/R0293/` (R0293.md, check.sh, harvest.md, trace.md); `.trackers/arcade/issues/active/c0558/` (c0558.md, check.sh, guesses.md, acceptance/narrowed.spec.luau, acceptance/watch.txt, approval.md, experiments/); `./zn capture c0558`; the owner's answer to the execution block (dispatch `answered-1.md`, Q1: option B); PR #1301.

Model: claude-opus-5-5 (`./zn model final-review --for R0293`: subagent=opus, effort=high). The builder's model is recorded only as a guess (claude-sonnet-5-5), so same-model is not reported.

### F1 [low] The owner's ruling that allows the sequestered pin edit is not on the pull request
Where: PR #1301 (body and comments); `.trackers/arcade/issues/active/c0558/c0558.md:117` (Verification log, second entry)
Evidence: The sequestration diff lists `M .trackers/arcade/issues/active/c0558/acceptance/narrowed.spec.luau` (new digest `f8ea8c4e…`). The owner allowed it: dispatch `answered-1.md`, Q1, "**B** — one-off edit of the sequestered pin (two type lines + new digest), then re-approve c0558 and dispatch retry", and `approval.md` has a second approval row (2026-12-15T07:00:07Z) whose `narrowed.spec.luau=75b9f363…` is the sha256 of the edited file, which I checked. But `answered-1.md` is under the ignored `.cache/`, and PR #1301 still reads "Draft: blocked, see the comment below". Its only comment is the BLOCKED question, with no answer. Someone who merges from the PR sees a sequestered spec changed, and the only record of permission in the repository is the agent's own Verification log line.
Critique: The edit is allowed and was re-approved, so the change itself is fine. But the PR does not show where the owner gave permission, and the place where the owner's words now live will be deleted. The tempting fix is to cite the Verification log line. That line is the builder's paraphrase, so it proves nothing on its own.
Consequences: Posting the answer on the PR adds no rule and touches no file in the diff. It only needs to happen before the merge, which the dispatcher already does with a summary comment.
Recommendation: Before the merge, update the PR body (or add a comment) to quote the owner's Q1 answer word for word and point to the second `approval.md` row as the re-approval that covers the new pin's hash. Replace the stale "Draft: blocked" text. No spec or document in the diff changes.
Erred: zz-execute
Upstream: none

## Code checks

- **Correctness**: I read both narrowed specs against `arcade/src/shared/Places.luau` (unchanged) and against f0550's shape (`experiments/f0550-places-shape.patch`: `NAMES = { "Portal", "Games" }`, Places requires `./Logic/Travel` and `./GameTable`).
  - On today's tree every case gives the same inputs and expectations as before: "0 means not published" still uses Pickman=4242, Snake="0", Invaders=1.5 and Asteroids missing.
  - On f0550's shape, cases that would index past `#NAMES` are guarded with `NAMES[k] ~= nil`.
  - The invalid-value and missing-attribute rules are still covered for every place by "every value goes through the place-id check, for every place alone".
  - In place.spec, "Travel always, plus GameTable only when present, nothing else" rejects any other require (it maps to the `other …` label) and rejects Places without Travel.
  - Runs, all observed this session:
    - `./zn check R0293`: 3/3 (RC0 arcade affected gate, c0558 acceptance, promote-check).
    - `./zn check c0558`: AC1–AC3 PASS.
    - `z-nile/check.sh --affected`: GATE PASSED. place.spec 6 passed and places.spec 9 passed.
  - I reran E2, which the author skipped after the type-only change. In a throwaway clone under `.cache/` with the f0550 shape patch applied, `lune run tests/run` passed 15/15 and `luau-lsp analyze` on the two files exited 0.
  - As a control, the prep commit's original text in the same clone fails analysis at lines 76 and 162, so the type-only fix really is what the f0550 shape needed too.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on the sequestered globs lists two entries:
  - `A acceptance/watch.txt`: written by `./zn finish`. It is permitted under zz-review/finish-watch-is-generated.
  - `M acceptance/narrowed.spec.luau`: only the `places.spec.luau` digest changes, to `f8ea8c4e…`. The owner allowed this one-off edit (option B), and the second `approval.md` row covers the new file hash.

  No check.sh changed and no other spec changed. Since the owner allowed the edit, I don't rule it high. F1 is about where that permission is recorded. No AC here judges the item's own sequestered files against a prep commit, so no `Prep reference` line is needed.
- **Weak tests**: I ran 9 spot mutants of Places in a `.cache` clone (bounded by `./zn run`) against the two narrowed specs. 8 were killed: NAMES unfrozen, answer unfrozen, unknown name not raising, `tonumber` in place of the place-id check, double read, last name skipped, wrong attribute suffix, one shared answer table.
  - One survived: Asteroids dropped from NAMES. This is the narrowing the capture asks for. The Solution keeps only checks "that do not depend on the game names", and f0550's sequestered `places.spec.luau` pins `{ "Portal", "Games" }`.
  - Until f0550 lands, the five-name list is guarded in arcade only indirectly, through portal f0205 `games.spec` ("each game's place is a place of the arcade's Places"). This is accepted scope, not a finding.
  - Expectations are written as literals or `tonumber`, never through `Travel.destination`. Nothing depends on the clock or on randomness.
- **Design adherence**: G2, G3 and G5 are implemented as written. The two-line type change is a recorded, owner-approved deviation (Verification log, second entry) and changes no assertion. G4 leaves f0199's check.sh prose ("Places requires only Travel") as it is, as approved.
- **Architecture rules**: the diff touches only specs, tracker files and one lesson. No `arcade/src` change, as the Non-goals require. Specs require only `@shared`, `@logic` and `@tests/lib`.
- **Performance**: n/a. Specs over at most five names.
- **Judged criteria**: none (Judged: none, Observed: none).
- **Repository safety**: the specs only read files (`fs.readFile` of two spec paths and f0199's check.sh) and hash text. No process, git command or write. No guard file is touched.
- **Everything in the first round**: the whole diff is judged, including the lesson note and the tracker bookkeeping.
- **Lessons**: harvest.md has one entry (erred z-design), filed as a note on `z-design/prep-specs-pass-format-and-lint` (`when: design`). The note says format and lint are not the only static stages, and that a prep pinning a promoted spec by digest must run `z-nile/check.sh --static` with the files installed. Another raft could fail the same way, so it is a real lesson and not a restated finding.
- **Ruling line**: the diff adds no `shipped:` or `Ruled (user, …)` line. The owner's permission is quoted only in the Verification log; see F1.
- **Bounded commands**: nothing in the diff starts a process. The author's E1/E2/E3 ran through `./zn run --time`. My own probes (the E2 rerun, the type check and the mutants) ran through `./zn run`, and the fixture is removed.
- **Overrides**: c0558's Regression guard names both changed promoted specs (`Overrides: tests/acceptance/f0199/places.spec.luau, tests/acceptance/f0199/place.spec.luau`). f0550's Overrides line names c0558 for the same two files. No other promoted spec changed.
- **Mutants**: the Test plan carries `Mutants: mutants.md`, but the layer changed only `*.spec.luau`, `.md` and `.trackers/` files. Under Code check 13 and zz-execute step 4, no `mutants.md` is owed. My spot mutants above stand in.
- **Comprehension goldfish**: the second Verification log entry supersedes the first ("only the place.spec half is committed"). Both files are now in the diff and pinned, and every capture outcome is still covered.
- **Evidence verification**: the claimed digest, 15/15, AC1–AC3 green and static PASS all match what I observed.
  - `results.txt` lists the f0199 specs but not the ticket's own `narrowed.spec.luau`, so trace rows cite `check.sh:12` (AC1) for it rather than its cases.
- **Code simplification**: `table.sort(targets)` in place.spec's last case has no effect on its checks. The file is pinned by digest under a sequestered spec, and the line is harmless, so this is not a finding.

## Design (c0558: normal, no design review)
I judged c0558 with design mode's checks, since it has no `design-review-NNN.md`.
- **Scope**: the document matches `./zn capture c0558`: the Problem, Non-goals and Solution are word for word, and every Solution outcome has a case in AC2.
- **Unknowns**: E1–E3 ran. The miss was E3: it checked stylua but not the type stage. The harvest already records it, and the fix and my E2 rerun close it.
- **AC1's whole-file pin**: a wrong rewrite cannot pass it.
- **Regressions**: f0199's check.sh still runs both files, and the Overrides line is complete.

The design is as small as it says. Its level holds: a design review would only have repeated the type-stage lesson already filed. No Level line.

## Trace
`trace.md` is filled. `./zn trace R0293 --check` prints `ok: R0293`, and there is no stale line. The stack changed no source file, so every code cell is `none` and `## Source files` is empty.

## Judged criteria (final mode)
- none: c0558 has no Judged or Observed criterion.

Verdict: approve
