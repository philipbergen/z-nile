# Review 004: c0251 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0251` (`refs/zn/stage/c0251`, design record `3b4421c30762`): round-3 delta check of `design-review-003.md`, `design-refute-003.md`, `c0251.md`, `check.sh`, `acceptance/{families,reviewpool,frontier,dispatch_pool,done_frontier,root_seed}_test.go`, `guesses.md`, `decisions.md`, `explainer.html`, `harvest.md`; exchange `001-question.md` & `002-answer.md`; `zn check c0251`, `zn check-design c0251`, `zn promote-check c0251`, `zn explain c0251` (run against staged `.trackers/`), and verified Go runtime helpers in `z-nile/go/internal/cmd/{guardutil/modelpreflight.go,dispatch/{cmd.go,step.go,fixture_test.go,run_test.go,exchange_test.go},done/{done.go,guards_test.go},lessons/relevance.go,query/{guesses.go,rounds.go}}`.

Round-2 answer check (`design-review-003.md` / `design-refute-003.md`):
- Accepted as fixed: `design-review-003` F1 (`acceptance/done_frontier_test.go` passes `r.Main` to `r.Git`, seeds `[review] frontier` on `origin/main` before `r.StartLayer()`, formats canonical 12-column `spend.d/host.tsv` via `spendutil.AppendTSV`, checks `doneOn` advances past `no-frontier-review`, and Design §6 places `checkFrontierFloor` right after `reviewProblemWithDeferred` before `CanMergeCleanly`), and the TSV / `Verdict: approve` / round-2 rotation / `landRun` parts of `design-review-003` F2.
- Not closed / broken in the Round-3 delta: `design-review-003` F2's fake CLI binary stubs in `acceptance/dispatch_pool_test.go` (re-raised with concrete preflight evidence in F1 below), plus a stale `explainer.html` contract hash and malformed max-round records introduced by the Round-3 edits to `c0251.md`, `guesses.md`, `harvest.md`, and `explainer.html` (F2 below).
- Acceptance adaptations against `origin/main`: none (design mode; `origin/main` holds the 12 retired `.spec.luau` files replaced wholesale by the 6 new Go `*_test.go` specs per owner 2026-12-31 Q1 Option A, with zero build-time `M` adaptations to an active raft).

### F1 [high] `acceptance/dispatch_pool_test.go` (Round-3 edit for `design-review-003` F2) still fails unconditionally at runtime because its fake `agy` and `grok` stubs fail `guardutil.PreflightCLI`
Where: `.trackers/z-nile/issues/c0251/acceptance/dispatch_pool_test.go:27-33,146,178-180,202,207-221`; `z-nile/go/internal/cmd/guardutil/modelpreflight.go:70-75,80,136-143,157-159,460-467`; `z-nile/go/internal/cmd/dispatch/step.go:859`; `z-nile/go/internal/cmd/dispatch/cmd.go:135`.
Evidence:
- **Empty-stdout `agy` and `grok` stubs fail live catalog preflight.** Following `design-review-003` F2's incomplete stub example, `dispatch_pool_test.go:146` and `:202` write `r.write(r.main+"/.cache/bin/agy", "#!/bin/sh\nexit 0\n")` and leave `newRig`'s `r.main+"/.cache/bin/grok"` (`fixture_test.go:170-171`) as `"#!/bin/sh\nexit 0\n"`.
- In `modelRun.start` (`step.go:859`), every candidate executes `guardutil.PreflightCLI`. Unlike `"claude"` (absent from `guardutil.CatalogCommands`), `"agy"` and `"grok"` are probed via `agy models` and `grok models` (`modelpreflight.go:70-75`). When a stub prints empty stdout `""`, `guardutil.ParseCatalog` (`modelpreflight.go:157-159`) returns `"returned no models"`, `EvaluateCLI` (`modelpreflight.go:460-467`) returns `Status: "fail"`, and `FormatRefusal` returns `"dispatch: live model preflight failed for agy: agy models could not be parsed (returned no models)"` (compare `dispatch/run_test.go:983` and `exchange_test.go:217`).
- Under Design §5 (*"`modelRun.start` iterates `pick.pool` in tier order, treating missing binary, hard-cap refusal, or preflight refusal as `\"skip\"` whenever more candidates remain"*):
  1. At `dispatch_pool_test.go:178` (`r.in(tree, nil, "zz-review", "c0100", "--cli", "claude", "--mode", "design")`), `start` skips `agy` (preflight fail) and `grok` (preflight fail) without calling `r.drive`, falls back to `claude` (Tier 3, no catalog probe), sets `pickedProgram = "claude"`, and **fails line 179 (`if pickedProgram != "agy"`) unconditionally**.
  2. At `dispatch_pool_test.go:207` and `:219` (`r2`), `agy` and `grok` are likewise skipped at preflight instead of running and hitting quota, so only `claude` reaches `r2.drive`.
- **Order-of-checks note for line 27 (`RepoRoot: t.TempDir()`).** `dispatch_pool_test.go:27-33` calls `dispatch.Run` with `RepoRoot: t.TempDir()` (a non-git directory) to test `--frontier` rejection on `--mode design`. In `dispatch/cmd.go:135`, `cli.MainRoot(ctx, env.RepoRoot, env.Environ)` runs before `d.command(...)`, so Design §5 Rule 12 must state that `--frontier` flag validation runs in `cmd.go:run` before `cli.MainRoot` (otherwise `cli.MainRoot` fails first with `"not a git repository"` without mentioning `"--frontier"`).
Critique: Because `acceptance/dispatch_pool_test.go` becomes sequestered at `ready`, leaving non-catalog `agy`/`grok` stubs guarantees AC4 will fail at build time on any conforming implementation.
Consequences: Having the fake `agy` and `grok` scripts answer `models` in the exact formats `ParseCatalog` expects (`agyTabRe = ^(\S+)\t`, `grokListRe = ^\s+[-*] (\S+)`) lets `PreflightCLI` pass for all three CLIs in both `r` and `r2`, and specifying pre-`MainRoot` validation for `--frontier` in Design §5 keeps line 27 deterministic.
Recommendation:
- In `acceptance/dispatch_pool_test.go` (for **both** `r` at line 146 and `r2` at line 202), install catalog-aware stubs for `agy` and `grok`:
  - `r.write(r.main+"/.cache/bin/agy", "#!/bin/sh\nif [ \"$1\" = models ]; then printf 'gemini-4-neon-high\\tNH\\n'; exit 0; fi\nexit 0\n")`
  - `r.write(r.main+"/.cache/bin/grok", "#!/bin/sh\nif [ \"$1\" = models ]; then printf '  - grok-4.7\\n'; exit 0; fi\nexit 0\n")`
  (and the same two `r2.write(...)` calls on `r2.main`).
- In `c0251.md` Design §5 (`internal/cmd/dispatch/cmd.go`): state that Rule 12 rejects `--frontier` outside `zz-review --mode final` in `run()` right after `cli.ParseFlags` (before `cli.MainRoot`).
Lesson: z-design/checks-run-as-done-runs-them
Erred: zz-review
Upstream: z-design

### F2 [high] Round-3 edits left `explainer.html`'s `zn-contract` hash stale (`zn explain c0251` fails) and recorded malformed `max (2)` max-round entries on a `risk: risky` (`max = 3`) ticket
Where: `.trackers/z-nile/issues/c0251/explainer.html:5,255,398`; `.trackers/z-nile/issues/c0251/c0251.md:10,384-386`; `.trackers/z-nile/issues/c0251/guesses.md:4`; `.trackers/z-nile/issues/c0251/harvest.md:29`; `z-nile/go/internal/cmd/lessons/relevance.go:23-24,212-246,546`.
Evidence:
- **`zn explain c0251` fails on the staged files.** Running `zn explain c0251` against a scratch checkout holding the staged `.trackers/` files exits `1`:
  `contract fee3d6dc8e491d4280a312b827e0768d6c28258ecaab86296b5efc538a52e4a0`
  `- .trackers/z-nile/issues/c0251/explainer.html: explains contract 3e4032a10c98, not fee3d6dc8e49`
  because `c0251.md` was edited after `3e4032a10c98...` was stamped into `explainer.html:5,255,398`. This blocks `zn status c0251 prepared` and `zn approve --dry-run c0251` (`zz-review/SKILL.md` Design mode item 13).
- **Wrong round maximum (`2` vs `3`) and non-matching `NeedsPromptNote` syntax.** `c0251.md:10` sets `risk: risky`, whose design-review cap is `3` rounds per reopen epoch (`limits.Design["risky"] == 3`, rounds `002`, `003`, `004`), not `2`. In Round 3 the author prematurely added:
  1. `c0251.md:385`: `- design rounds reached max (2) at design-review-003.md: the design prompt was unclear: "..." — round-2 fixture helpers ... (**Guess (prep) G3**).` — uses `max (2)` instead of `max (3)` / `design-review-004.md`, and appends text after the closing quote, failing `promptBulletRe` (`^- (design|final) rounds reached max \((\d+)\) at (\S+): the (capture|design|ready) prompt was unclear: "[^"]+"\.$` in `lessons/relevance.go:23`).
  2. `harvest.md:29`: `- note max design rounds (2), design prompt unclear (erred z-design): one-off: ...` — uses `(2)` instead of `(3)`, and uses `one-off:` (`len(pn.Entry.Lessons) == 0`), which `NeedsPromptNote` (`lessons/relevance.go:230-232`) skips when checking max-round notes.
  3. `guesses.md:4` (`G3`): claims design review settled at `design-review-003.md` (`round 2 of 2`) without an extra review round and that `dispatch_pool_test.go` was ready.
Critique: Even when `lessons_harvest` is later unsuspended, the malformed `## Prompt failure` and `harvest.md` lines fail `NeedsPromptNote` (`dMax = 3`), `G3` misstates the review record shown to the owner at `zn approve c0251`, and the stale `zn-contract` hash immediately blocks `prepared` and `approve --dry-run`.
Consequences: Once `design-review-004.md` is answered in `design-refute-004.md`, `c0251` genuinely settles at the `risk: risky` maximum (`3` rounds in the reopen epoch, at `design-review-004.md`). Updating `## Prompt failure`, `harvest.md`, and `G3` to reflect round `3` of `3` at `design-review-004.md` — and recomputing `explainer.html`'s `zn-contract` hash **last**, after every edit to `c0251.md`, `check.sh`, and `guesses.md` is final — closes both checks cleanly in one pass.
Recommendation:
- Update `c0251.md` `## Prompt failure` to match `promptBulletRe` for `dMax = 3` (putting any `(**Guess (prep) G3**)` reference outside the bullet or in Design/Unknowns so the bullet itself ends with `"..."` + `.`):
  `- design rounds reached max (3) at design-review-004.md: the design prompt was unclear: "verify fake CLI catalog preflight stubs and package fixture helpers in end-to-end acceptance specs".`
- Update `harvest.md` to cite `3` rounds and a known lesson ID (plus harvest `design-review-004` F1 and F2):
  `- note max design rounds (3), design prompt unclear (erred z-design): z-design/checks-run-as-done-runs-them`
- Update `guesses.md` `G3` to accurately describe settling at the `risk: risky` maximum (`design-review-004.md`, round 3 of 3 in the reopen epoch) after fixing `dispatch_pool_test.go`'s `agy`/`grok` catalog stubs and `explainer.html`.
- **As the very last step** after all edits to `c0251.md`, `check.sh`, and `guesses.md`, recompute the staged contract hash, update `explainer.html` (`<meta name="zn-contract" ...>`, header pill, and footer), and verify `zn explain c0251` prints `ok`.
Lesson: z-design/prep-choices-marked-and-checked
Erred: z-design
Upstream: none

Verdict: changes
Design record: 3b4421c30762
