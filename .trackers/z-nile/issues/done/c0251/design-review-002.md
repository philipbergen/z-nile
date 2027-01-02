# Review 002: c0251 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0251` (`refs/zn/stage/c0251`, design record `f60b45990afa`, main HEAD `52436566b202035bb8318afc8a2077345404fb73`): `c0251.md`, `check.sh`, `acceptance/{families,reviewpool,frontier,dispatch_pool,done_frontier,root_seed}_test.go`, `decisions.md`, `explainer.html`, `harvest.md`; exchange `001-question.md` & `002-answer.md`; `zn capture c0251`, `zn check-design c0251`, `zn promote-check c0251`, `zn explain c0251` (verified against staged copy: `contract 5406c9bc5078... ok`), `zn affected`, `zn lessons --for c0251 --mode design --when design --full`; `taste.md`, `.models.toml`, `z-nile/README.md`, `z-nile/skills/zz-review/SKILL.md`, `z-nile/go/internal/cmd/{guardutil,spendutil,dispatch,done,commit,spend,model,cli}`, `z-nile/go/internal/dispatch/{chain,filing}.go`, `.trackers/z-nile/issues/done/c0264/check.sh`, and promoted specs `c0117/docs.spec.luau`, `c0264/intent.spec.luau`, `c0492/docs-wording.spec.luau`, `c0494/lineup-invariants.spec.luau`, `c0572/dispatch-timeouts.spec.luau`, `d0603/docs-and-lesson.spec.luau`.

### F1 [high] `acceptance/root_seed_test.go` walks up 4 directories instead of 5, so AC6 is guaranteed red against the real repository
Where: `.trackers/z-nile/issues/c0251/acceptance/root_seed_test.go:13`; `.trackers/z-nile/issues/c0251/check.sh:33`; `c0251.md` `Unknowns & experiments` E1.
Evidence:
- `check.sh:33` runs `gotest_file cmd/guardutil "$A/root_seed_test.go" c0251_root_seed_test.go '^TestC0251AC6_' TestC0251AC6_ 1`, overlaying `root_seed_test.go` into `z-nile/go/internal/cmd/guardutil/` and running `go test ./internal/cmd/guardutil` (whose test working directory is `z-nile/go/internal/cmd/guardutil`, 5 path components below the repository root).
- `acceptance/root_seed_test.go:13` computes `root, err := filepath.Abs(filepath.Join("..", "..", "..", ".."))` (4 `..` components). Verified with Python `os.path.abspath`: from `/Users/philipbergen/code/pickman/z-nile/go/internal/cmd/guardutil`, 4 `..` resolves to `/Users/philipbergen/code/pickman/z-nile` (`os.path.exists(".../z-nile/.models.toml") == False`), whereas 5 `..` resolves to `/Users/philipbergen/code/pickman` (`os.path.exists(".../.models.toml") == True`).
- E1 only stub-tested `families_test.go`, `reviewpool_test.go`, and `frontier_test.go`, missing `root_seed_test.go` (as well as `dispatch_pool_test.go` and `done_frontier_test.go`).
Critique: AC6 will fail unconditionally on a completely correct implementation, forcing a build-time acceptance adaptation or escalation. The tempting fix is just adding one more `".."` literal.
Consequences: A hardcoded `..` depth breaks if the package depth changes, and `internal/modtest`'s `TestOutsideReadsAreWatched` requires `// affected: local (<why>)` directly above any `..` or `filepath.Abs` call (which line 12 already carries). Additionally, `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau:747-751` slices `.models.toml` between `[clis.agy]` and `[activities.*]`, so `[families]` and `[review]` in root `.models.toml` must sit outside that slice (after `[activities.*]`).
Recommendation:
- Change `acceptance/root_seed_test.go:13` to walk up 5 levels (`filepath.Join("..", "..", "..", "..", "..")`) — or climb parent directories until `.models.toml` is found (keeping `// affected: local (reads repository root .models.toml directly)` on the line immediately above) — and verify it in E1 from `z-nile/go/internal/cmd/guardutil`.
- State explicitly in Design §7 that `[families]` and `[review]` are appended after `[activities.*]` in root `.models.toml` so `c0494/lineup-invariants.spec.luau` stays green.
Lesson: z-design/checks-run-as-done-runs-them
Erred: zz-test
Upstream: z-design

### F2 [high] `PriorReviewers` and `done`'s frontier check read raw `design-review`/`code-review` spend rows, which include author refutes, quota-failed attempts, and prior partial landings
Where: `c0251.md` Design §3 (`spendutil.PriorReviewers`), §6 (`done/done.go`), Producer / Consumer / Lifecycle Matrix; `z-nile/go/internal/cmd/commit/commit.go:60`, `z-nile/go/internal/cmd/commit/layer_review_test.go:79`, `z-nile/go/internal/cmd/spend/spend.go:420`, `z-nile/go/internal/cmd/dispatch/spend.go:193-267`, `z-nile/go/internal/cmd/spendutil/bus.go:106`.
Evidence:
- **Author refutes use the review phase.** Both `zn commit -m "R0010: final-refute-001" --phase code-review --model <author>` (`commit/layer_review_test.go:79`, `spend/spend.go:420` `addsReview := phase == "code-review" && !strings.Contains(note, "refute")`, `spend/substitution_test.go:109`) and `design-refute-NNN` (`design-review`) record author refute rows in the review spend phase.
  - In `done.go` (`checkFrontierFloor`): an author on a frontier model (e.g. `claude-opus-5-5`) answering a weak-only review (`claude-haiku-5-5-low`) records a `code-review` spend row with `claude-opus-5-5`, which falsely satisfies `[review] frontier` even though no frontier model ever reviewed the code.
  - In `PriorReviewers`: immediately before round 2 runs, the newest `design-review`/`code-review` row is the author's refute row, not round 1's reviewer — so round 2 rotates away from the author (already Tier 3) instead of round 1's reviewer family.
- **Quota-failed and aborted attempts write review-phase rows with the winning review note.** `dispatch/spend.go:203-222` (`recordWithNotes`) and `255-266` (`recordFinalReview`) record a `design-review`/`code-review` spend row for **every token-spending attempt**, stamping the same winning `note` (`final-review-001` / `design-review-001`) onto earlier attempts that ended `quota` or failed. A frontier model that spent 12 tokens and hit quota before a weak fallback produced `final-review-001.md` writes a `code-review` row for that frontier model, defeating `checkFrontierFloor` and polluting `PriorReviewers`.
- **Partial landings (`done --through`) and raft vs member rows.** On a `layers: reviewed` raft (`done.go:275`), landing 2 requires `final-review-<minRound+>.md` (`minRound >= 2`). Scanning all `code-review` rows across `bindIssues` lets landing 1's frontier review (`final-review-001`) satisfy landing 2's unreviewed-by-frontier code. Also, `spendutil.RowsForItem` (`spendutil/bus.go:106`) skips `refs/zn/state/spend` when `strings.HasPrefix(itemID, "R")`, and rafts have no `spend.d` of their own (`dispatch/spend.go:108`: rows are written to member issues, with `R<id> design-review-NNN` for raft coherence reviews per `dispatch/step.go:1402`). Scanning member issues' `design-review` rows without matching the `R<id> design-review-NNN` prefix mixes individual members' earlier issue design reviews into `raft-review` priors.
Critique: Both core invariants (multi-round rotation and the landing frontier quality floor) fail silently on real repository spend rows. The tempting fix — filtering out rows whose `Subject` contains `"refute"` — still allows quota-failed frontier attempts, `"dispatch zz-review"` failures, cross-member `design-review` rows on `raft-review`, and prior partial-landing reviews to slip through.
Consequences: `dispatch/spend.go` becomes a touched module (needed so non-winning attempts stop sharing the winning filed review stem in their spend `Subject`), and `PriorReviewers` / `done`'s collector need an explicit round-number parser over `Row.Subject` so "most recent review round" and "`>= minRound`" are deterministic and unambiguous.
Recommendation:
- Add `z-nile/go/internal/cmd/dispatch/spend.go` to Touched modules: in `recordWithNotes` and `recordFinalReview`, stamp the filed review stem (`design-review-NNN`, `R<id> design-review-NNN`, `final-review-NNN`, `review-NNN`) **only** on the winning `OutcomeOK` attempt; give non-`ok` attempts a non-review-stem subject (e.g. `dispatch zz-review (<outcome>)`) so no aborted attempt can ever be read as a completed review.
- Specify exact filtering rules in Design §3 (`PriorReviewers`) and §6 (`done.go`):
  - Parse completed review round numbers from `Row.Subject`, excluding any `refute` or non-review-stem subject:
    - `design-review`: `design-review-NNN` (not prefixed with `R<digits> `)
    - `raft-review`: `<raftID> design-review-NNN` (read across the raft's member issues)
    - `final-review`: `final-review-NNN` (read across the raft's member issues / `bindIssues`)
    - `code-review`: `review-NNN` (for single-issue layer reviews)
  - `PriorReviewers` returns deduplicated model ID(s) from the **highest parsed round number `NNN`** matching that activity (reading member issues for rafts, plus stage/local rows and `refs/zn/state/spend`).
  - `done.go` collects `final-review-NNN` models with `NNN >= minRound` across `bindIssues` (and passes them to `checkFrontierFloor`).
- Add acceptance cases proving: (a) an author's frontier `final-refute-001` row does not satisfy `checkFrontierFloor` and is ignored by `PriorReviewers`; (b) a quota-failed frontier attempt before a weak passing review does not satisfy `checkFrontierFloor`; (c) for `minRound = 2`, a frontier `final-review-001` does not satisfy a weak `final-review-002`.
Lesson: zz-arch/records-cover-what-was-reviewed
Erred: z-design
Upstream: none

### F3 [high] AC4 and AC5 do not test the real dispatch/done behavior — a stub that omits pool rotation, proactive dispatch, `--dry-run`, `landRun`, and `done` wiring passes `check.sh`
Where: `acceptance/dispatch_pool_test.go:1-46` (AC4); `acceptance/done_frontier_test.go:1-35` (AC5); `acceptance/reviewpool_test.go:1-66` (AC2); `c0251.md` Acceptance criteria & Test plan.
Evidence:
- **AC4 (`acceptance/dispatch_pool_test.go`)** checks only three isolated invariants: `ExitQuota == 7` (line 17), `--frontier` refused on `--mode design` (lines 22-30), and `PlanFiling(FilingInput{Frontier: true})` returning `Number: 2` (lines 33-44). It never calls `PriorReviewers`, never runs `dispatch.Run` on a review step (not even `--dry-run`), never verifies proactive Tier-1 cross-family selection before a quota error or prior-round rotation, never tests `--frontier` filtering to frontier models or returning `ExitQuota = 7` on frontier quota exhaustion, and never tests `landRun` invoking `--frontier` on `no-frontier-review`.
- **AC5 (`acceptance/done_frontier_test.go`)** only calls the unexported pure function `checkFrontierFloor("R0010", ...)` with hardcoded slices. It never invokes `done.Run` / `runDone` on a fixture repository, so an implementation that defines `checkFrontierFloor` and never wires it into `runDone` — or reads `.models.toml` from the editable working tree instead of `origin/main` — passes AC5 cleanly.
- **AC2 (`acceptance/reviewpool_test.go`)** never asserts `picks[4].Spec.SameAsAuthor == true` or `picks[4].Spec.Writer == "claude-opus-5-5"` on the non-exact Tier-3 pick, never tests `PickReviewerWithPriors`, and never tests empty-`families` fallback.
Critique: Every major end-to-end deliverable of `c0251` (§3 `PriorReviewers`, §5 proactive dispatch + `--dry-run` + `--frontier` quota exit + `landRun`, §6 `done` wiring from `origin/main`) can be omitted or miswired while `zn check c0251` passes 6/6.
Consequences: Tightening AC4 and AC5 to run through `dispatch.Run` (with injected `Deps.Drive`) and `done.Run` on `t.TempDir()` fixtures keeps one test function per checked AC while actually exercising the real entry points and call-site arguments; E1's stub-fixture check must then cover all 6 acceptance files (or verify compile + reachability for each).
Recommendation:
- Expand `acceptance/dispatch_pool_test.go` (`TestC0251AC4_DispatchPool`) to exercise `dispatch.Run` on a `t.TempDir()` fixture with injected `Deps.Drive`:
  1. Proactive Tier-1 cross-family selection when primary CLI is the author's family;
  2. Round-2 rotation away from round-1's reviewer family (driven by real `PriorReviewers` spend rows, with a refute row ignored);
  3. `--dry-run` printing `pool:`, `try:`, and `pick:`;
  4. `--frontier` rejected outside `zz-review --mode final`, filtering out non-frontier CLIs, allowing `PlanFiling` round `latest + 1`, and returning `ExitQuota` (`7`) when all frontier candidates fail with `quota`;
  5. `landRun` triggering `--frontier` when `zn done` refuses with `no-frontier-review`.
- Expand `acceptance/done_frontier_test.go` (`TestC0251AC5_DoneFrontier`) to run `done.Run` on a `t.TempDir()` fixture where `origin/main:.models.toml` sets `[review] frontier`:
  1. Weak-only `final-review-001` spend row (even with an author frontier `final-refute-001` row, and even if the working tree deletes `[review] frontier`) fails with `no-frontier-review` naming the raft;
  2. Frontier `final-review-001` spend row passes the frontier guard;
  3. Fixture with no `[review] frontier` on `origin/main` passes unchanged.
- In `acceptance/reviewpool_test.go` (`TestC0251AC2_ReviewPool`), assert `picks[4].Spec.SameAsAuthor == true`, `picks[4].Spec.Writer == "claude-opus-5-5"`, `picks[5].Spec.SameAsAuthor == true`, and add cases for `PickReviewerWithPriors` and `len(families) == 0`.
- Update `c0251.md` AC4/AC5 statements to match the strengthened end-to-end assertions.
Lesson: zz-test/kill-mutants-where-the-value-is-built
Erred: zz-test
Upstream: z-design

### F4 [high] `FamilyOf` specification (`via IdentityOf`) contradicts `acceptance/families_test.go` and breaks trailing-hyphen prefixes, and cross-layer duplicate prefixes are non-deterministic
Where: `c0251.md` Design §1 (`FamilyOf`, `FamiliesOf`, `parseFamiliesTable`); `acceptance/families_test.go:24-35`; `z-nile/go/internal/cmd/guardutil/models.go:276-292`.
Evidence:
- Design §1 states: *"`FamilyOf(id string, families map[string][]string) string`: normalizes `id` by stripping trailing bracket context markers (via `IdentityOf` / lowercase) and returns the family whose prefix is the longest case-insensitive prefix match of the normalized id"*.
- `guardutil.IdentityOf("gemini-4-neon-high")` (`models.go:276-292`) strips `-high`, producing `Identity{Family: "gemini-4-neon", Effort: "high"}` (no trailing hyphen).
- `acceptance/families_test.go:24-35` sets `gemini-neon = ["gemini-4-neon-"]` (trailing hyphen) alongside `gemini = ["gemini-"]` and asserts `FamilyOf("gemini-4-neon-high", fams) == "gemini-neon"`.
- If an executor calls `IdentityOf(id).Family`, `"gemini-4-neon"` does not have prefix `"gemini-4-neon-"`, so `FamilyOf("gemini-4-neon-high", fams)` falls through to `"gemini-"` and returns `"gemini"`, failing AC1.
- Additionally, `parseFamiliesTable` does not state case-insensitive duplicate checking (`"Claude-"` vs `"claude-"`), and `FamiliesOf` merges only by family key — if root defines `a = ["foo-"]` and a closer layer defines `b = ["foo-"]`, both survive in `map[string][]string`, making longest-prefix lookup in `FamilyOf` non-deterministic across Go map iteration order.
Critique: The design text directly steers an executor into failing AC1, and leaves cross-layer/case-variant prefix collisions ambiguous and non-deterministic.
Consequences: Stripping only a trailing `[...]` bracket marker (not effort suffixes) keeps both `"gemini-4-neon"` and `"gemini-4-neon-"` working on `"gemini-4-neon-high"`, and evicting overridden prefixes during `FamiliesOf` merge lets a closer `.models.toml` re-home a prefix cleanly with deterministic tie-breaking as a backup.
Recommendation:
- Rewrite Design §1 `FamilyOf`: strip at most one trailing bracket context marker (`trailingBracketRe`) and lowercase `id` — explicitly **not** `IdentityOf` (keep effort suffixes intact so trailing-hyphen prefixes match). Break any equal-length tie deterministically by sorted family name.
- Specify in `parseFamiliesTable` that duplicate-prefix detection compares lowercased prefixes (refusing `"Claude-"` and `"claude-"` under two families in the same file).
- Specify in `FamiliesOf` that when a closer layer sets a family key, any lowercased prefix it introduces is removed from other families inherited from earlier layers (re-homing cleanly without ambiguity).
- Add cases in `families_test.go` (or unit tests) for case-insensitive duplicate refusal and cross-layer prefix re-homing.
Lesson: zz-arch/parsers-refuse-ambiguity
Erred: z-design
Upstream: none

### F5 [high] `landRun` invoking `zz-review --mode final --frontier` is underspecified and leaves the worktree dirty, breaks `--match-head`, and ignores `Verdict: changes` and `OnMain`
Where: `c0251.md` Design §5 (`internal/dispatch/filing.go`, `internal/cmd/dispatch/land.go`); `z-nile/go/internal/cmd/dispatch/land.go:120-174`; `z-nile/go/internal/cmd/dispatch/step.go:428`; `z-nile/go/internal/dispatch/filing.go:130-147`.
Evidence:
- Design §5 states only: *"`internal/cmd/dispatch/land.go`: if `zn done` refuses with `no-frontier-review`, `landRun` invokes `zz-review <R-id> --mode final --frontier` (returning `ExitQuota` if frontier models are out of quota)."*
- Tracing `landRun` (`land.go:120-174`) reveals four concrete gaps:
  1. **Wrong checkout.** In `landRun`, `d.root` is the main checkout (`d.main`) while `wt` is the raft worktree at `action.Head`. `modelRun.place()` (`step.go:428`) refuses `zz-review --mode final` in the main checkout (`"zz-review runs in its author's worktree, not the main checkout"`). Running `zz-review` without targeting `wt` fails immediately.
  2. **Uncommitted review + stale `--match-head`.** `zz-review --mode final --frontier` only writes `final-review-NNN.md` and `trace*.md` into `wt` and buffers the spend row; it never commits or pushes them. Without a commit, `zn done` refuses (`"commit everything first (zn commit); done needs a clean tree"`); with a commit, `HEAD` advances past `action.Head`, so `zn done --match-head <action.Head>` refuses (`"is <newHead>, not <action.Head>"`) and the PR head moves.
  3. **Non-approve outcomes.** If the extra frontier review returns `Verdict: changes` (findings open), `questions.md`, or failure, the raft cannot land and must hand back to the author/chain (`z-run` / `ExitUser` / `ExitFailure`). Nothing in §5 specifies what happens after `zz-review --frontier` finishes.
  4. **`PlanFiling` with `OnMain` and non-settled steps.** In `internal/dispatch/filing.go:130-147`, the `if in.Mode == "final" && len(in.OnMain) > 0` branch runs before `if in.Mode != "raft" && in.Step != nil` and returns `stepFiling`'s refusal directly. Rule 11 must handle `Frontier: true` across both branches (using `max(last, max(OnMain)) + 1`) and bypass **only** `Step.Kind == "settled"` (never `"answer"` or `"malformed"`).
  5. **Detection in `d.done`.** `d.done` (`land.go:173`) returns only the single last trimmed line (`lines[len(lines)-1]`); checking only `last` is brittle if any trailing hint line follows `no-frontier-review`.
Critique: An executor cannot implement `landRun` from §5 without inventing a worktree/commit/push/verdict/re-judge state machine (violating Executability).
Consequences: Committing the filed frontier review + trace in `wt` and pushing the top layer branch moves the PR head cleanly; returning `ExitGate` after pushing on `Verdict: approve` lets the next chain tick / CI re-judge the new head without bypassing `--match-head` or CI, while returning to `z-run` (or stopping clearly) on `Verdict: changes` prevents landing unaddressed findings.
Recommendation:
- Specify the exact `landRun` flow in Design §5:
  1. Have `d.done` return full combined output (or check full output for `no-frontier-review`).
  2. When `no-frontier-review` is detected, run `zz-review <R-id> --mode final --frontier` targeting `wt` (as its worktree/checkout).
  3. If it returns `ExitQuota` (`7`), persist `quota` outcome and return `dispatch.ExitQuota` (propagated by `chain.go`).
  4. If it fails or stops on `questions.md`, propagate that exit code/outcome.
  5. If it succeeds and files `final-review-NNN.md` (+ `trace*.md`), commit them in `wt` with `zn commit -m "<R-id>: final-review-NNN" --phase code-review --model <winningModel>` and push the layer branch: on `Verdict: approve`, return `ExitGate` with a clear message so the PR/gate re-judges the new head cleanly (never bypassing `--match-head`); on `Verdict: changes`, stop/hand back for `z-code` to answer the findings.
- Specify Rule 11 in `PlanFiling` for both `len(in.OnMain) > 0` and `len(in.OnMain) == 0`, allowing `Frontier: true` to bypass only `Step.Kind == "settled"` (still refusing `"answer"` and `"malformed"`).
Lesson: z-design/results-land-on-every-path
Erred: z-design
Upstream: none

### F6 [high] Proactive pool dispatch in `dispatch/step.go` (`resolve` + `start`) has unresolved runtime defects on uninstalled Tier-1 CLIs, undeliverable primary CLIs, `Spec.Writer`, empty `[families]`, and `--frontier` flag parsing
Where: `c0251.md` Design §2, §5; `z-nile/go/internal/cmd/dispatch/cmd.go:117`; `z-nile/go/internal/cmd/dispatch/step.go:146-188,833-878,1080-1126,1407`; `z-nile/go/internal/cmd/cli/flags.go:47-69`; `z-nile/go/internal/cmd/guardutil/models.go:1264,2182,2634`.
Evidence:
- **Uninstalled Tier-1 CLI crashes instead of skipping.** Design §5 says `modelRun.start` tries `pick.pool` in tier order, skipping uninstalled or quota-exhausted CLIs. In `step.go:833-878`, `runOne(spec, false)` returns `"stop"` and sets `r.outcome = outcomeFailed` whenever `bin == ""`, `hardCapForSpec` refuses, or `PreflightCLI` fails; only `isFallback == true` returns `"skip"`. Root `.models.toml` defines 5 CLIs (`claude`, `grok`, `agent`, `kimi`, `agy`); if Tier 1 is an uninstalled CLI (e.g. `kimi`) and runs with `isFallback = false`, the review aborts instead of skipping to the next pool candidate. Conversely, if every candidate returns `"skip"`, `r.outcome` must be set to `outcomeFailed` with the last reason rather than remaining unhandled.
- **Primary CLI undeliverable or non-frontier.** In `step.go:180-183`, `d.resolve` returns early with `p.spec == nil` when the primary CLI (`--cli` / `ZN_CLI`) cannot deliver the activity (or has no frontier model under `--frontier`, e.g. `--cli grok` on `final-review/normal`). Design §5 never specifies whether `resolve` still collects delivering fallback CLIs when `settings.Fallthrough` is true (or under `--frontier`), or how an empty post-`--frontier` pool refuses (undeliverable refusal vs `ExitQuota`).
- **`Spec.Writer` missing on non-exact Tier-3 family matches, and `OrderReviewPool` with `len(families) == 0`.**
  - `step.go:1407` (`notesFor`) and `cmd.go:755` (`planStep`) check `spec.SameAsAuthor && spec.Writer != ""`. Design §2 Rule 5 sets `Spec.SameAsAuthor = true` for a non-exact same-family candidate (`claude-opus-5-6` reviewing `claude-opus-5-5`) without setting `Spec.Writer` to the matched author, causing `notesFor` to silently omit `(same-model: ...)` from the spend row.
  - Design §2 Rule 4 places any candidate with `FamilyOf == ""` in Tier 2 when `authors` is non-empty. In fixtures without `[families]` (`len(families) == 0`, including `pickreviewer_test.go`), `FamilyOf` returns `""` for every model — collapsing fresh different-model candidates and prior-round reviewers into the same Tier 2 unless `OrderReviewPool` falls back to `IdentityOf(m).Family` when `len(families) == 0` (matching §1 `SameFamily`'s fallback to `SameModel`).
- **`--frontier` flag parsing bug.** `dispatch/cmd.go:117` calls `cli.ParseFlags(args, map[string]bool{"--forget-exchange": false})`. Per `cli/flags.go:55-63`, any flag absent from `defaultBoolFlags` and that map consumes the next argument as its value — so `zn dispatch zz-review R0010 --mode final --frontier --dry-run` would swallow `--dry-run` unless `"--frontier": false` is added to that map!
- **Existing `dispatch` tests under default `Fallthrough: true`.** `SettingsOf` defaults `Fallthrough: true` (`models.go:1264`), so proactive pool ordering triggers by default on every review step in existing tests (`run_test.go`, `rotation_test.go`, `consent_test.go`) whenever a fixture defines multiple CLIs. Design §5 and E3 never check whether existing `internal/cmd/dispatch` tests expect primary-CLI-first behavior when no `[families]` is configured or when another CLI is installed.
Critique: Five concrete defects in the core `dispatch/step.go` + `guardutil/reviewpool.go` contract will either crash on uninstalled CLIs, drop `same-model` notes, swallow `--dry-run`, or regress existing tests.
Consequences: Specifying all five cleanly makes candidate construction, skipping, `Spec.Writer`, empty-`[families]` fallback, and CLI flag parsing deterministic and backward-compatible.
Recommendation:
- In Design §2 (`OrderReviewPool`): (a) whenever a candidate enters Tier 3 (`Spec.SameAsAuthor = true`), set `Spec.Writer` to the first matching author model; (b) when `len(families) == 0`, derive effective families from `IdentityOf(m).Family` so `PickReviewer` and existing fixtures preserve Tier 1/2/3 separation and prior-round rotation.
- In Design §5 (`dispatch/cmd.go`): add `"--frontier": false` to `cli.ParseFlags`'s map and document `--frontier` in `usage`.
- In Design §5 (`dispatch/step.go`):
  - Build candidates from primary CLI (if deliverable, with consent) plus `FallbackSpecsAt` siblings (deduplicated by `(CLI, Model, Effort)`), filter by `IsFrontier` when `frontier == true`, then order via `OrderReviewPool`.
  - When `pick.pool` is non-empty, set `p.spec = &pick.pool[0].Spec`, `p.cli = p.spec.CLI`, and `p.same` from `p.spec.SameAsAuthor` (when `len(authors) > 0`). If `frontier == true` and `pick.pool` is empty, set `p.refusal` clearly (no configured CLI delivers a frontier model for `final-review/<level>`), returning `ExitFailure` (not `ExitQuota`).
  - In `start`, iterate `pick.pool` in order; treat missing binary, hard-cap refusal, or preflight refusal as `"skip"` whenever more candidates remain, setting `r.outcome = outcomeFailed` with the last reason if all candidates are skipped; if `opts.frontier` and all runnable candidates end with `"quota"` (with no push or `questions.md`), return `outcome = "quota"` and map `opts.frontier && outcome == "quota"` to `dispatch.ExitQuota` (`7`) in `oneStep`.
- Extend E3 to verify existing `internal/cmd/dispatch` tests stay green under proactive review pool ordering.
Lesson: z-design/every-state-a-placed-command-meets
Erred: z-design
Upstream: none

### F7 [medium] Design §7's planned README wording violates `c0264`'s `no_tiers` guard and leaves a retired "board flags fallback reviews" sentence in `z-nile/README.md`
Where: `c0251.md` Design §7 (`z-nile/README.md`); `z-nile/README.md:142-145`; `.trackers/z-nile/issues/done/c0264/check.sh:16-18,79-80`.
Evidence:
- Design §7 instructs updating `z-nile/README.md` under `### Reviews by different models` *"describing `[families]`, 3-tier rotation, same-family fallback (`same-model=yes`), and `[review] frontier`"*.
- `.trackers/z-nile/issues/done/c0264/check.sh:16-18` (`no_tiers`) scans `## Intent` through `## The five parts` (which contains `### Reviews by different models` at line 142) and fails on any match of `(?i)(^|[^a-z])tiers?([^a-z]|$)`. Writing `"3-tier rotation"` breaks `zn check c0264`.
- `c0264/check.sh:79-80` also pins two label places under `### Reviews by different models` (`c0251` then `-`).
- Meanwhile, `z-nile/README.md:145` still reads *"The board flags fallback reviews so you can ask for a cross-model re-review when tokens return"*, which contradicts the 2026-11-16 Scope decision (`"g7 no re-review it is fine"` and `"g9 no flagging"`). Design §7 does not remove or reword that stale sentence.
Critique: Following §7 literally turns `c0264`'s done check red and leaves contradicted documentation in `z-nile/README.md`.
Consequences: Avoiding the word `tier`/`tiers` in `z-nile/README.md`, keeping both label places (`*exists* (c0251)` and bare `*exists*`), and removing the retired board-flagging clause keeps both `c0264` and the owner's 2026-11-16 ruling satisfied.
Recommendation: Update Design §7 to prohibit the word `tier`/`tiers` in `z-nile/README.md` (use e.g. `"priority order: different from author and prior round, then different from author, then same-family fallback"`), preserve the two label places (`*exists* (c0251)` and `*exists*`), and replace the stale board-flagging/re-review sentence at `z-nile/README.md:145` with the actual spend-row `same-model` recording and `[review] frontier` floor.
Lesson: z-design/skill-edits-meet-the-docs-pins
Erred: z-design
Upstream: none

### F8 [medium] Judgement calls in `decisions.md` (`D1`: `ExitQuota = 7` vs owner Q2's `exit 6`, and `D2`: splitting Gemini families) are not recorded in `guesses.md`
Where: `.trackers/z-nile/issues/c0251/decisions.md:1-17`; `.cache/dispatch/c0251/exchange/001-question.md:57` & `002-answer.md:3`.
Evidence:
- In `exchange/001-question.md:57` (Q2 Option A, approved in `002-answer.md:3`), the practical effect presented to the owner explicitly stated `zn dispatch zz-review --frontier (exit 6 wait)`.
- During design, E2 found that `ExitPaused = 6` already exists in `z-nile/go/internal/dispatch/chain.go:25` (`OutcomePausedMain`), so the author chose `ExitQuota = 7` (`D1` in `decisions.md`) and chose to split `gemini-helium`, `gemini-4-neon`, and `gemini-4-carbon` into three separate `[families]` entries (`D2` in `decisions.md`).
- The staged issue folder contains no `guesses.md`, and both `D1` and `D2` carry `Ref: none`. Per `zz-review/SKILL.md` Design mode (*"a judgement call in the diff that has no guess"* is a finding) and `z-design/SKILL.md` (`decisions.md` supplements `guesses.md` via `--ref G<n>`), judgement calls that change an owner-approved detail (`exit 6` -> `7`) or add unasked configuration structure (`gemini-*` split) must be recorded in `guesses.md` so `zn approve c0251` surfaces them to the owner.
Critique: Without `guesses.md`, `zn approve c0251` reports 0 guesses and the owner never explicitly reviews the `exit 6 -> 7` change or the Gemini family split.
Consequences: Adding `G1` and `G2` to `guesses.md` changes the issue's contract hash, so `explainer.html`'s `zn-contract` meta tag must be refreshed to match.
Recommendation: Record `D1` (`ExitQuota = 7` avoiding `ExitPaused = 6`) and `D2` (splitting `gemini-helium`, `gemini-4-neon`, and `gemini-4-carbon` in root `[families]`) in `guesses.md` via `zn guess c0251 --step design ...`, link `Ref: G1` and `Ref: G2` in `decisions.md`, and update `explainer.html`'s `zn-contract` hash.
Lesson: z-design/prep-choices-marked-and-checked
Erred: z-design
Upstream: none

### F9 [medium] `[review] frontier` parser validation and `Parse`/`ParseRounds` unknown-table error text leave ambiguous forms unguarded
Where: `c0251.md` Design §1, §4; `acceptance/frontier_test.go:63-73`; `z-nile/go/internal/cmd/guardutil/models.go:492-494,1189-1191`.
Evidence:
- Design §4 Rule 7 states `[review]` accepts `<id>` or `<id>@<effort>` where `<effort>` is in `efforts`, and `acceptance/frontier_test.go:63-73` tests only `"grok-4.7@bogus"`, `""`, non-list, and unknown key. Neither specifies rejecting ambiguous/malformed specs: `"@xhigh"` (empty model ID), `"grok-4.7@high@xhigh"` (multiple `@`), `"bad model@high"` (fails `IsModelID`), or `"grok-4.7-high@xhigh"` (effort specified both as a model suffix and via `@effort`).
- `guardutil/models.go:493` and `:1190` format unknown-table errors as `(the file has catalog, clis, activities, roles, fallback, dispatch, rounds and talk; skill tables are gone)`. Design §1 adds `families` and `review` to `allowedModelsTables` without updating that error message.
Critique: Allowing `"@xhigh"` or `"grok-4.7-high@xhigh"` violates `zz-arch` Rule 6 ("Parsers refuse ambiguity"), and leaving the unknown-table message stale violates `zz-arch` Rule 8.
Consequences: Splitting strictly on a single `@`, validating `IsModelID(bareID)` and `IdentityOf(bareID).Effort == ""` whenever `@<effort>` is present, and updating the error list in `models.go:493,1190` keeps `.models.toml` parsing fail-closed and self-documenting.
Recommendation: Tighten Design §4 Rule 7 to require `IsModelID(bareID)`, at most one `@`, no trailing effort suffix on `bareID` when `@<effort>` is set, and `effort` in `efforts`; note updating the table list in `models.go:493,1190` to include `families` and `review`; add negative cases for `"@xhigh"`, `"grok-4.7@high@xhigh"`, and `"grok-4.7-high@xhigh"` to `frontier_test.go` (or `guardutil` unit tests).
Lesson: zz-arch/parsers-refuse-ambiguity
Erred: z-design
Upstream: none

### F10 [low] `Affected specs` and `Producer / Consumer / Lifecycle Matrix` omit `.models.toml` specs (`c0494`, `c0572`, `f0661`) and `eval`/`idea`/`model` callers
Where: `c0251.md` `### Affected specs`, `### Producer / Consumer / Lifecycle Matrix`, `### Chore checklist answers -> Other preps`.
Evidence:
- Running `zn affected` over the 14 Touched modules selects `z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau`, `z-nile/tests/acceptance/c0572/dispatch-timeouts.spec.luau`, and `z-nile/tests/acceptance/f0661/*` (which parse `.models.toml` via `guardutil.Parse`), none of which are listed in `### Affected specs`.
- `grep -rn "PickReviewer\|FallbackSpecsAt\|SpendWriters" z-nile/go/` finds additional consumers not named in the Producer / Consumer matrix: `z-nile/go/internal/eval/grade.go:56` (`PickReviewer`), `z-nile/go/internal/cmd/idea/cmd.go:421` (`FallbackSpecsAt`), and `z-nile/go/internal/cmd/model/model.go:210` (`SpendWriters`).
- `Chore checklist -> Other preps` describes `c0175` as only expecting `[families]` prefix matching, whereas `.trackers/z-nile/issues/c0175/c0175.md:204,225` is still on its legacy Luau design (`z-nile/engine/family.luau`, `c0251/docs.spec.luau`) and will need its own Go redesign when prepped.
Critique: Keeping affected specs and consumer callers complete prevents surprises during execution and makes clear which callers inherit `[families]` (`eval` via `PickReviewer`) vs remain unchanged (`idea`, `model`).
Consequences: None beyond keeping the lists accurate (and testing `./internal/eval` if `PickReviewer` changes).
Recommendation: Add `c0494/lineup-invariants.spec.luau`, `c0572/dispatch-timeouts.spec.luau`, and `f0661/*` to `### Affected specs`, list `internal/eval/grade.go`, `internal/cmd/idea/cmd.go`, and `internal/cmd/model/model.go` in the Producer/Consumer matrix with their intended behavior, and note `c0175`'s pending Go redesign accurately.
Erred: z-design
Upstream: none

Verdict: changes
Design record: f60b45990afa
