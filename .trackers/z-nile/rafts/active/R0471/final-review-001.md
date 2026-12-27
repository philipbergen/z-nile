# Review 001: R0471 (final mode)
Inputs: commit 1899d4439e (top layer b7b0df972c), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0471/R0471.md`, `.trackers/z-nile/issues/active/f0423/{f0423.md,check.sh,acceptance/f0423_test.go,decisions.md}`, `./zn capture f0423`, `taste.md`, `z-nile/README.md`, `./zn check f0423`, `z-nile/check.sh --affected`

### F1 [medium] `approve/gather.go` reloads the entire repo lesson tree once per waiting ticket
Where: `z-nile/go/internal/cmd/approve/gather.go:979`
Evidence: Inside `gatherer.add(t, s)` (called once for every waiting ticket), line 979 calls `lessons.MatchingRuled(g.env.RepoRoot, strings.Join(openQuery, " "), 3)`. `lessons.MatchingRuled` (`z-nile/go/internal/cmd/lessons/lessons.go:1431-1448`) calls `lessons.Load(root)`, which walks every skill folder, every lesson file, and every tracker item directory (`issues`, `rafts` across backlog, `active`, `done`, and `retired`) in every registered project root to read all `harvest.md` files. In a project or tributary walkthrough with N waiting tickets that have guesses, the entire repository is walked N times.
Critique: This directly violates `f0423.md`'s own Scalability contract ("`guess` and `approve/gather.go` load lessons once per command (`lessons.Load`), O(L) linear over lesson count") and turns project-wide `./zn approve --queue` into O(N * repo_items) filesystem I/O. A hasty fix might cache only `tree.Lessons` without `lessons.Sources(tree.Items)`, which would break tie-breaking by descending source count.
Consequences: Caching `(all []lessons.Lesson, sources map[string][]string)` lazily on `gatherer` (loaded on the first ticket with `len(openQuery) > 0`) means zero disk work when no waiting ticket has guesses, and exactly one `lessons.Load` + `lessons.Sources` per `approve` command regardless of how many tickets wait. No behavior or output format changes.
Recommendation: Add lazy cached fields (`ruledLoaded bool`, `ruledAll []lessons.Lesson`, `ruledSources map[string][]string`) on `gatherer` (or a small `lessons.RuledIndex` loader helper in `internal/cmd/lessons`) so `lessons.Load` runs at most once per `gatherScoped` call, and call `lessons.MatchRuled(g.ruledAll, g.ruledSources, strings.Join(openQuery, " "), 3)` inside `add`. Add a unit test verifying `MatchRuled` tie-breaking and the 3-lesson cap.
Erred: zz-execute
Upstream: none

### F2 [medium] `rework --lessons` leaves orphaned lesson files on mid-batch error and does not reject `..` path segments in `--into`
Where: `z-nile/go/internal/cmd/rework/lessons.go:200-257`
Evidence: (1) In `runLessons`, the `for _, entry := range missing` loop writes each lesson file to disk immediately (line 245) or edits `--into` (line 232), while `harvest.md` is only written once after the loop (line 255). If `W1` creates a new lesson file `<slug>.md` and `W2` fails (for example, on a missing `--into` target at line 224), `runLessons` returns an error with `<slug>.md` already on disk and `harvest.md` unchanged; re-running `rework --lessons` after fixing `W2` sees `W1` still unharvested, allocates `<slug>-2.md` via `LessonSlug`, and leaves `<slug>.md` orphaned to fail `./zn lessons --check` (`no source`). (2) Lines 211-214 split `entry.Into` on `/` and reject only empty `sk`/`slug` or an extra `/` in `slug`, without rejecting `.` or `..` segments (`sk == ".."` or `slug == ".."`), allowing `findSkillLesson` to construct a path outside `lessons/`.
Critique: A partial fix that only rejects `..` still leaves the mid-batch orphan bug; a partial fix that writes `harvest.md` inside the loop still leaves partial edits when a later entry is invalid.
Consequences: Splitting `runLessons` into a validation/planning pass (validating every `entry.Into` target with strict segment checks — rejecting `.`, `..`, and non-kebab skill/slug names — and resolving/reading every target before mutating any file) followed by the write pass ensures an invalid entry fails cleanly with zero files written. If a later filesystem write fails unexpectedly, writing `harvest.md` incrementally or keeping the validate-first pass avoids orphaned lessons on every user-triggered error.
Recommendation: Validate all `missing` entries (including strict `--into` `<skill>/<slug>` checks rejecting `.`/`..` and confirming every `--into` target file exists and is readable) before writing any lesson file or updating `harvest.md`. Add unit tests in `z-nile/go/internal/cmd/rework/rework_test.go` covering: (a) a two-entry `rework.md` where `W2` has a missing `--into` leaves zero files written for `W1`, and (b) `--into ../evil` and `--into z-design/..` are refused.
Erred: zz-execute
Upstream: z-design

### F3 [medium] Missing editable Go unit tests for core AC edge cases left uncovered by sequestered acceptance tests
Where: `z-nile/go/internal/cmd/approve/approve_test.go`, `z-nile/go/internal/cmd/rework/rework_test.go`, `z-nile/go/internal/cmd/lessons/lessons_test.go`, `z-nile/go/internal/cmd/work/`
Evidence: The diff adds zero new Go unit tests for the new production logic (even omitting `z-nile/go/internal/cmd/lessons/lessons_test.go` listed in `f0423.md`'s Touched modules). Meanwhile, the sequestered `acceptance/f0423_test.go` (written without a design review) omits several explicit clauses from AC1, AC2, AC4, and AC5:
- AC1: `TestF0423AC1_TributaryScope` never tests `unsorted`, an empty valid tributary, upstream dependency closure, or raft-level `tributary:`.
- AC2: `TestF0423AC2_ReworkLessons` never tests the positive `--into` update path, never tests `design`/`raft` guess-step mapping, and on the idempotent re-run (lines 277-281) checks only `code == 0` without re-checking that no second lesson file or duplicate `harvest.md` line was written.
- AC4: `TestF0423AC4_RuledLessonHints` seeds only 1 ruled lesson and never exercises the 3-lesson cap (`limit = 3`) or overlap ranking.
- AC5: `TestF0423AC5_PreFinalReviewGuessWait` never tests a built raft whose guesses *are* approved (confirming it proceeds to `final-review` instead of waiting forever).
Critique: Relying solely on the minimal acceptance cases leaves major branches (`--into` write path, `unsorted`, upstream closure, 3-lesson cap, approved-guess passthrough) unverified by any test. Do not edit sequestered `acceptance/f0423_test.go` (sequestration rule); add the missing edge-case coverage in editable `*_test.go` files.
Consequences: Adding focused, parallel Go unit tests in the editable package `*_test.go` files (following `internal/modtest` parallel rules) pins every uncovered branch without touching sequestered acceptance files or adding significant test runtime.
Recommendation: Add parallel unit tests in editable Go test files (leaving sequestered `acceptance/f0423_test.go` untouched):
1. `z-nile/go/internal/cmd/approve/approve_test.go`: `pickScoped` for `unsorted`, empty valid tributary, raft-level `tributary:`, and upstream dependency closure.
2. `z-nile/go/internal/cmd/rework/rework_test.go`: `ReworkLessonSkill` (all steps/stages), `LessonSlug` collision `-2`, positive `--into` append + harvest note, and idempotent re-run asserting exact lesson file count and single `harvest.md` line.
3. `z-nile/go/internal/cmd/lessons/lessons_test.go`: `MatchRuled` ranking by word overlap, source-count tie-break, stop-word filtering, and 3-lesson cap; `Check` accepting 1-source `ruled` and rejecting 1-source non-`ruled`.
4. `z-nile/go/internal/cmd/work/`: `forBuiltRaft` / `GuessUnapproved` proceeding to `final-review` when guesses are approved, waiting when unapproved, and not pausing for zero-guess `post-code`.
Erred: zz-execute
Upstream: z-design

### F4 [low] Duplicated member approval and rework evaluation block in `workread.go`
Where: `z-nile/go/internal/cmd/work/workread.go:1136-1204`
Evidence: Lines 1136-1204 repeat ~60 lines of approval file parsing, contract hashing, `ChangedParts` classification (`holds`/`guesses`/`stale`/`bad`), `LayerReworkState`/`EvalReworkState`, and `EvalApprovalWaiting` construction that already exist verbatim in the post-final-review loop at lines 1228-1290.
Critique: Two copies of the same approval-state evaluation will drift on the next change to `EvalApprovalWaiting` or `provenance.md` checks.
Consequences: Extracting a small private helper method on `*reader` returning `(appState, changed, guessCount, rwOpen, rwSince, postCodeApproved)` removes the duplication with zero behavior change.
Recommendation: Extract a shared private helper on `*reader` in `z-nile/go/internal/cmd/work/workread.go` used by both the pre-final-review `GuessUnapproved` loop and the post-final-review `Unapproved` loop.
Erred: none
Upstream: none

### F5 [low] `z-approve/SKILL.md` step 1 omits `<tributary>` from the listed `--queue` scopes
Where: `z-nile/skills/z-approve/SKILL.md:12`
Evidence: Step 1 reads `run ./zn approve <scope> --queue (a raft id, --walk <ticket>, or nothing for the folder's project)`, omitting the `<tributary>` scope added by `f0423` (which is documented in `zz-rules/SKILL.md` and `approve/walk.go`).
Critique: Minor documentation omission; does not contradict `f0465` or `f0714`.
Consequences: None.
Recommendation: Add `a tributary name` to the parenthetical scope list in `z-nile/skills/z-approve/SKILL.md:12`.
Erred: zz-execute
Upstream: none

## Checks summary
- **Correctness**: `./zn check f0423` (6/6 ACs PASS) and `z-nile/check.sh --affected` (GATE PASSED) both ran green; two edge-case defects found (F1, F2).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists only `A .trackers/z-nile/issues/active/f0423/acceptance/watch.txt`, which is the `./zn finish`-generated watch file (`zz-review/finish-watch-is-generated`); no `check.sh` or acceptance spec was modified.
- **Weak tests**: F3 (missing editable unit tests for uncovered AC edge cases).
- **Design adherence & unreviewed `normal` design**: `f0423` (`risk: normal`, no `design-review-NNN.md`) matches `./zn capture f0423` with explicit user decisions (`2026-11-21`, `2026-12-21 answered-1.md / answered-2.md`), valid `Overrides: c0736`, and sound architecture; one Scalability deviation in `approve/gather.go` (F1). No `Level:` raise warranted.
- **Architecture rules**: Go stdlib-only, `gofmt`/`go vet` clean, single readers reused (`query.ListTributaries`, `query.ParseGuesses`, `stateutil.ParseRework`, `lessons.Load`/`Check`, `trackerfmt.EvalApprovalWaiting`).
- **Performance**: F1 (`lessons.Load` per waiting ticket).
- **Repository safety**: Clean; no guard weakened, no signal/kill calls, acceptance tests isolated in `t.TempDir()` with `@example.invalid` under `pickman_signal_jail`.
- **Bounded commands**: Clean; no unbounded processes or loops introduced.
- **Overrides & Regressions**: Zero promoted specs under `tests/acceptance/` modified; `c0736` landed and is in `depends_on:`.
- **Mutants**: Exempt (`origin/main:z-nile/settings.toml` sets `[gate] mutants = "suspended"`).
- **Avoid list & Taste**: Checked `z-nile/README.md` (`## Avoid / Tried & rejected`) and `taste.md`; compliant.
- **Code simplification**: F4.
- **Evidence verification**: `Verification log` and `results.txt` match observed `./zn check f0423` and `z-nile/check.sh --affected` passes.

## Judged criteria (final mode)
- JC1: pass. Inspected `z-design`, `zz-review`, `z-approve`, `z-work`, `zz-execute`, `zz-rules`, and `z-nile/go/internal/cmd/work/z-work.md`. Every required instruction (clickable HTML mockups with `philip-bergen.com` palette and zero purple, searching `./zn lessons --tag ruled <words>` before guessing, recording unproven assumptions as `--open "assumed: ..."`, and `rework --lessons` implemented) is explicit and unambiguous, with zero stale contradictions to `f0465` or `f0714` (and `z-idea` used rather than `z-ticket`). Minor omission of `<tributary>` in `z-approve/SKILL.md:12` is noted separately as F5.

Verdict: changes
