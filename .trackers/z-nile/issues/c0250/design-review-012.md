# Review 012: c0250 (design mode)
Inputs: stage `.cache/plumbing/c0250` (`c0250.md`, `check.sh`, `design-review-011.md`, `design-refute-011.md`, `explainer.html`, `mockup/index.html`, `acceptance/cli_block_resolve_test.go`, `acceptance/dispatch_cli_test.go`, `acceptance/docs_test.go`, `acceptance/work_board_quota_test.go`), `origin/main` (`z-nile/go/internal/cmd/board/render.go`, `z-nile/go/internal/cmd/ready/ready.go`, `z-nile/go/internal/cmd/start/start.go`, `z-nile/go/internal/cmd/deliveryutil/layergit_ext.go`)

Round 1 disposition:
- F1 (fixed): `z-nile/templates/board.html` added to Design §7, `### Touched modules`, Implementation step 7, `explainer.html`, and `acceptance/work_board_quota_test.go` (minor stale header text in `explainer.html` tracked as F3 below).
- F2 (fixed): `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau` added to `Overrides:` and Implementation step 9; static prefix rule added to Design §8.
- F3 (partially fixed): `cli_block_resolve_test.go`, `dispatch_cli_test.go`, `work_board_quota_test.go`, and `check.sh` were expanded with matching masked digests, but the new Round-2 fixture/tests in `cli_block_resolve_test.go` have two high defects (F1 and F2 below).
- F4 (fixed): `E6` stub-fixture sanity check run via `zn tmp new` + `zn run --time 180` and recorded in `## Unknowns & experiments`.
- F5 (fixed): clickable HTML mockup added at `mockup/index.html` using `philip-bergen.com` gold-e palette/fonts and zero purple, linked from Design §7.
- F6 (fixed): stale `nestedRaftOf` / `blocker` comment placement instruction removed from Design §5 and Implementation step 5.

### F1 [high] `c0250NewFixture` in `acceptance/cli_block_resolve_test.go` omits required template placeholders and fixture files, making AC7 and AC10 CLI tests unsatisfiable
Where: `acceptance/cli_block_resolve_test.go:75,103-105,572,590,646`; `z-nile/go/internal/cmd/board/render.go:261-265`; `z-nile/go/internal/cmd/ready/ready.go:1344`
Evidence:
1. `c0250NewFixture` writes `z-nile/templates/board.html` as `<html><script type="application/json" id="board-data">{{DATA}}</script></html>` (`cli_block_resolve_test.go:75`), omitting `{{MARKED}}`, `{{NOTICE}}`, and `{{STATS}}`. `zn board --out` calls `board.Render`, which fails at `z-nile/go/internal/cmd/board/render.go:265` with `"the board template needs the MARKED, then the NOTICE, then the STATS, then the DATA placeholder, once each"`. `TestC0250CLIBoardListStatusRaftPlanFold` (`cli_block_resolve_test.go:646`) therefore fails unconditionally against any valid implementation.
2. `c0250NewFixture` never writes `z-nile/templates/prompt.md`, which `zn ready` reads at `z-nile/go/internal/cmd/ready/ready.go:1344` (`stateutil.RenderTemplateFile(e.RepoRoot, stateutil.TemplatesDir+"/prompt.md", ...)`), and never writes `.trackers/z-nile/issues/active/c0080/check.sh` for `R0040`'s member `c0080`. `zn ready R0040` (`cli_block_resolve_test.go:590`) therefore fails unconditionally, and `zn ready R0010` (`cli_block_resolve_test.go:572`) fails for missing `prompt.md` rather than unapproved `c0050`.
Critique: Because `acceptance/cli_block_resolve_test.go` is sequestered once prep lands, an executor cannot repair these fixture omissions during build without escalating or filing a build-time adaptation. A tempting fix is to patch only `board.html` without seeding `z-nile/templates/prompt.md` and `c0080/check.sh` or without exercising `zn board --out` and `zn ready` against the fixture in `E6`.
Consequences: Updating `c0250NewFixture` changes `acceptance/cli_block_resolve_test.go`, requiring a recomputed `T_CLI` digest in `check.sh` and re-running a bounded `E6` check (`zn tmp new` + `zn run --time ...`) to confirm `zn board --out` and `zn ready` execute cleanly in the fixture.
Recommendation: Update `c0250NewFixture` in `acceptance/cli_block_resolve_test.go` to write `z-nile/templates/board.html` with `{{MARKED}}`, `{{NOTICE}}`, `{{STATS}}`, and `<script type="application/json" id="board-data">{{DATA}}</script>` in order, seed `z-nile/templates/prompt.md` (with the placeholders `ready.go:1344` renders) and `.trackers/z-nile/issues/active/c0080/check.sh`, recompute `T_CLI` in `check.sh`, and verify in `E6` that `zn board --out` and `zn ready` succeed on non-blocked fixture items.
Erred: zz-test
Upstream: z-design

### F2 [high] `TestC0250CLIReadyAndResumeAfterResolve` still omits AC7's post-re-approval `ready` pass and layer-2 resume on a raft with a landed member
Where: `acceptance/cli_block_resolve_test.go:543-598`; `c0250.md` AC7
Evidence: AC7 states: `` `resolve approve` re-records the member's `grouped:` so that `ready` passes after the user's approve; a raft with a landed member resumes at layer 2 and leaves the done member byte for byte unchanged``. In `TestC0250CLIReadyAndResumeAfterResolve`, `R0010` (`done/c0040` + `active/c0050`) is checked only for `ready R0010` failing before re-approval (line 572, without asserting the stderr mentions approval); the test never runs `zn approve c0050` followed by `zn ready R0010` (expecting exit 0) or `zn start R0010` resuming on `R0010/2/c0050`. Lines 579–597 instead test `retry` + `ready` + `start` only on `R0040` (layer 1, no landed member).
Critique: An implementation that writes an invalid hash into `grouped:`/`Grouped:` (causing `ready` to fail even after `zn approve`) or fails to resume a partially landed raft at layer 2 still passes AC7. A tempting fix is to check only that the old placeholder hash disappeared without running `zn approve` + `zn ready` + `zn start` on `R0010`.
Consequences: Exercising `zn approve c0050` + `zn ready R0010` + `zn start R0010` depends on the fixture seed from F1 (`z-nile/templates/prompt.md` and member `check.sh` files) and requires recomputing `T_CLI` in `check.sh`.
Recommendation: In `TestC0250CLIReadyAndResumeAfterResolve`, assert the pre-approval `zn ready R0010` refusal mentions approval, then run `zn approve c0050` in `fx.main`, assert `zn ready R0010` exits 0, and assert `zn start R0010` in `wt` resumes on `R0010/2/c0050` while `done/c0040` stays byte-for-byte unchanged (keeping the `R0040` `resolve retry` + `ready`/`start` check as well). Recompute `T_CLI` in `check.sh`.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F3 [low] `explainer.html` body retains stale Round-1 contract hash (`dab9df9eaca4`) and touched-module count (`38 paths`)
Where: `explainer.html:368,426`
Evidence: Round 2 updated `explainer.html` line 5 (`<meta name="zn-contract">`) and line 587 (footer) to `92056a438034` and `39 touched modules` after adding `z-nile/templates/board.html` (line 476), but left `<span class="pill">contract dab9df9eaca4</span>` on line 368 and `<span class="sec-note">38 paths from ### Touched modules</span>` on line 426.
Critique: The header pill and section note contradict the updated meta tag and footer on the same page.
Consequences: none
Recommendation: Update `explainer.html:368` to the current contract hash prefix and `explainer.html:426` to `39 paths from ### Touched modules` (refreshing `<meta name="zn-contract">` and footer if `c0250.md` changes).
Erred: z-design
Upstream: none

Acceptance audit: c0250 fail — acceptance/cli_block_resolve_test.go omits board.html placeholders ({{MARKED}}/{{NOTICE}}/{{STATS}}), templates/prompt.md, and c0080/check.sh in c0250NewFixture (F1) and omits AC7 post-re-approval ready/layer-2 resume checks (F2).
Acceptance audit: c0250 pass — acceptance/dispatch_cli_test.go adds AC8 blocking, questions-refused-1.md, and c0256 exchange carry checks and compiles cleanly against origin/main.
Acceptance audit: c0250 pass — acceptance/docs_test.go aligns doc assertions with c0485 shared PATH zn convention without weakening AC12.
Acceptance audit: c0250 pass — acceptance/work_board_quota_test.go adds structural board.html assertions for the leftmost Blocked column and card reason/question.

Verdict: changes
Design record: 65d2caefc666
