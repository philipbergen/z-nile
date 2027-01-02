# Review 011: c0250 (design mode)
Inputs: stage `.cache/plumbing/c0250` (`c0250.md`, `check.sh`, `decisions.md`, `guesses.md`, `harvest.md`, `explainer.html`, `acceptance/*.go`), `origin/main` (`z-nile/templates/board.html`, `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau`, `z-nile/tests/acceptance/c0594/port_golden_test.go`, `z-nile/tests/acceptance/c0633/mask_test.go`, `z-nile/tests/acceptance/f0627/prompt_handoff_test.go`, `z-nile/tests/acceptance/c0485/path_zn_test.go`, `z-nile/go/internal/...`, `taste.md`, `z-nile/README.md`)

### F1 [high] `z-nile/templates/board.html` hardcodes the 6 stage columns and is omitted from the Design, Touched modules, and acceptance tests
Where: `c0250.md` Design §7, `### Touched modules`, `## Implementation steps`; `z-nile/templates/board.html:118,158-159`; `acceptance/work_board_quota_test.go`
Evidence: `c0250.md` Problem records `Decided with the user (2026-11-13), prep Q2: "Blocked column first" (the board gains a leftmost Blocked column holding every blocked issue and raft with its reason and question; the six stage columns are unchanged)`. Design §7 updates only Go files (`boardview.go`, `model.go`, `read.go`, `collect.go`) and omits `z-nile/templates/board.html`. On `origin/main`, `z-nile/templates/board.html` hardcodes `#columns { display: grid; grid-template-columns: repeat(6, minmax(9em, 1fr)); gap: 8px; }` (line 118), `var COLUMNS = ["ticket", "design", "raft", "ready", "run", "done"];` (line 158), and `var COLUMN_LABEL = { ticket: "Idea", design: "Design", raft: "Bundle", ready: "Ready", run: "Code", done: "Landed" };` (line 159), and renders neither `blocked` nor `blockedQuestion`. Implementing the design as written produces a board HTML page that still shows only 6 columns and never renders the leftmost `Blocked` column or a blocked card's reason and question.
Critique: Delivering `blocked` only in Go `boardColumns` without updating `z-nile/templates/board.html` drops the user-visible half of prep Q2. A tempting quick fix is to prepend `"blocked"` to `COLUMNS` in `board.html` without updating the CSS grid (`repeat(7, ...)`), `COLUMN_LABEL`, card markup (displaying reason and `blockedQuestion`), or an acceptance check on the rendered HTML.
Consequences: Adding `z-nile/templates/board.html` to the change set means it is subject to `c0485`'s `TestC0485AC2_BareZnInvocationsAndMirror` (which scans `z-nile/templates/**` and refuses `./zn`), `taste.md` (`f0425` philip-bergen.com palette and zero purple), and `explainer.html` (which must list every touched module and match the updated contract hash).
Recommendation: Add `z-nile/templates/board.html` to Design §7, `### Touched modules`, `## Implementation steps`, and `explainer.html`; specify the 7-column grid, `blocked` column label (`Blocked`), and card markup rendering the blocked reason and `blockedQuestion` (using `philip-bergen.com`'s palette, zero purple, and bare `zn` if any command text appears); and add a check in `acceptance/work_board_quota_test.go` verifying that `z-nile/templates/board.html` lists `blocked` first in `COLUMNS` and renders blocked reason and question.
Lesson: z-design/trace-each-outcome-through-its-consumers
Erred: z-design
Upstream: none

### F2 [high] Unlisted override: editing `z-nile/templates/prompt.md` turns `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau` red
Where: `c0250.md` `## Regression guard` (`Overrides:`); `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau:297-298,356`
Evidence: Design §8 and AC12 (`acceptance/docs_test.go:63`) require editing `z-nile/templates/prompt.md` to add ``Under `zn dispatch` do not run `zn done` `` and `zn block`. However, `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau` embeds the entire rendered prompt as `LUAU_PROMPT` (line 298) and asserts byte-for-byte equality at line 356 (`t.expect(fs.readFile(\`{repoG}/.trackers/z-nile/rafts/active/R0001/prompt.md\`)).toBe(LUAU_PROMPT)`). `c0250.md`'s `Overrides:` lists only `c0594`, `c0633`, and `f0627/prompt_handoff_test.go`, omitting `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau`.
Critique: An unnamed promoted spec that the design turns red fails `z-nile/check.sh --affected` during execution and blocks `zn done` because the executor cannot override an unlisted promoted spec.
Consequences: Naming `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau` in `Overrides:` lets the executor update `LUAU_PROMPT` with an override comment for the new static dispatch rule. Because `c0476/prompt-template.spec.luau` also checks that all static rules precede the first `{{placeholder}}`, Design §8 should state that the new rule sits in the static prefix before the first `{{`. Updating `Overrides:` changes `c0250`'s contract hash, so `explainer.html` must be refreshed to match.
Recommendation: Add `z-nile/tests/acceptance/c0523/ready-stop-start.spec.luau` to `Overrides:` in `c0250.md` (and Implementation step 9), explaining that `LUAU_PROMPT` is updated for the new static rule added to `z-nile/templates/prompt.md`, and note in Design §8 that the new rule stays before the first `{{` placeholder to keep `c0476/prompt-template.spec.luau` green.
Lesson: z-design/run-the-other-rafts-specs
Erred: z-design
Upstream: none

### F3 [high] Sequestered acceptance tests leave major Checked AC clauses untested, allowing incomplete or broken implementations to pass `check.sh` (AC3–AC8, AC10)
Where: `check.sh:91-125`; `acceptance/cli_block_resolve_test.go:180-316`; `acceptance/escalation_test.go:228-323`; `acceptance/work_board_quota_test.go:48-75`; `acceptance/dispatch_cli_test.go:10-32`
Evidence: Seven Checked acceptance criteria map to tests that omit core required behaviors:
- **AC6** runs only `internal/escalation :: TestC0250EscalationResolutionAndRulings` (pure unit helpers). It never invokes CLI `./zn resolve` for `amend-design`, `split` (new backlog issue + `Scope decision` line), `abort` (leaves `prepared` + prints parked branches/PRs), draft-raft `approve`/`amend-design`/`split`, or an emptied raft moving to `done/` or `retired/`, and never invokes `./zn rulings` at all. A completely missing `RunRulings` command passes `check.sh`.
- **AC7** runs `TestC0250CLIBlockActiveRaftAndResolveGuards` (`cli_block_resolve_test.go:240-316`), which stops right after `resolve R0010 approve` and never runs `zn ready` (neither refusing before user re-approve nor passing after `zn approve`), never checks that `grouped:` and `design-review-001.md`'s `Grouped:` were re-recorded, never tests `resolve retry` + `ready`/`start` resuming on the parked branch, and never checks that `done/c0040` is byte-for-byte unchanged.
- **AC10** runs `TestC0250BoardColumnAndQuotaCapHours` (`work_board_quota_test.go:48-75`), which calls only `board.ColumnOf("blocked", false)` and `board.Columns()`. It never tests blocked cards carrying reason and question (`board` read/collect), `./zn list` or `./zn status` printing blocked items first, `raft-plan` skipping blocked-raft issues, or `fold` refusing blocked-raft issues.
- **AC4** (`cli_block_resolve_test.go:240-275`) writes `prompt.md` but never asserts `prompt.md` or `.cache/tracker-claim-R0010` was removed, never tests a second block archiving the resolved note to `escalation-001.md`, and never tests a 2-active-member raft refusing missing `--layer`.
- **AC5** (`cli_block_resolve_test.go:278-316`) never tests terminal resolve without `--said`, resolving a non-blocked item, or `review-exhausted` `--rule` validation (missing or extra `--rule`).
- **AC3** (`cli_block_resolve_test.go:189-238`) never tests refusing a bad note or an already-resolved note, nor re-filing a missing/unreadable note on an already-blocked item without a move.
- **AC8** (`dispatch_cli_test.go:10-32`) only seeds an already-blocked item; it never tests a dispatched step blocking (including setting aside `questions.md` as `questions-refused-1.md`) or carrying a resolved `escalation.md` into `c0256`'s exchange.
Critique: Because `check.sh` passes even when `RunRulings`, `resolve split`/`amend-design`/`abort`/`retry`, `grouped:` re-recording, `list`/`status`/`raft-plan`/`fold` blocked handling, and `escalation-001.md` archiving are unimplemented or broken, the sequestered checks fail to enforce the ticket's contract. A tempting fix is to add only thin unit checks instead of real CLI/integration assertions against the fixture binary.
Consequences: Expanding the sequestered Go tests updates `T_CLI`, `T_WBQ`, and `T_DCLI` digests in `check.sh` and requires keeping one focused black-box test function per checked `ACn` (with exhaustive edge-case matrices in editable `*_test.go` files) and verifying the updated tests with a stub-fixture sanity check (see F4).
Recommendation: Strengthen the sequestered acceptance tests so every clause of AC3–AC8 and AC10 fails if unimplemented:
- AC3 (`TestC0250CLIBlockPreparingIssue`): assert refusal on a bad note and on a resolved note, and verify re-filing a missing/unreadable note on an already-blocked item without a status move.
- AC4 (`TestC0250CLIBlockActiveRaftAndResolveGuards` or a dedicated AC4 test): assert `prompt.md` and `.cache/tracker-claim-R0010` removal, second-block archiving to `escalation-001.md`, and 2-active-member missing-`--layer` refusal.
- AC5 (dedicated AC5 test): assert terminal resolve without `--said`, non-blocked refusal, and `review-exhausted` missing/extra `--rule` refusal.
- AC6 (`TestC0250CLIResolveDecisionsAndRulings`, wired into `check.sh` AC6 alongside the pure test): run `./zn resolve` for `amend-design`, `split` (new backlog issue + `Scope decision`), `abort` (leaves `prepared` + prints parked branches/PRs), draft raft (`approve`/`amend-design`/`split`), emptied raft (`done/` and `retired/`), and `./zn rulings` writing `Ruled (user, …)` lines.
- AC7 (`TestC0250CLIReadyAndResumeAfterResolve`, wired into `check.sh` AC7): verify `ready` refuses before re-approve, `grouped:`/`Grouped:` re-recording lets `ready` pass after `zn approve`, `resolve retry` + `ready`/`start` resumes on the parked branch, and `done/c0040` stays byte-for-byte unchanged.
- AC8 (`TestC0250DispatchCLIBehavior`): add a dispatched step that blocks (and sets aside `questions.md` as `questions-refused-1.md`) and a resolved-escalation carry into `c0256`'s exchange.
- AC10 (in `work_board_quota_test.go` / CLI test): assert blocked card reason/question in board read/collect, `./zn list` and `./zn status` blocked-first ordering, `raft-plan` skipping blocked-raft issues, and `fold` refusing blocked-raft issues.
Recompute `check.sh` digests after updating the tests.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F4 [high] Missing stub-fixture sanity check in `Unknowns & experiments` (`c0665`)
Where: `c0250.md` `## Unknowns & experiments`
Evidence: `c0250` is a `normal`-risk ticket with 9 newly authored Go acceptance test files under `acceptance/`, yet `## Unknowns & experiments` lists only five read-only inspections (`E1`–`E5`, all `(read)`) and records no stub-fixture sanity check. Under `zz-review` Design mode item 17 (`c0665`), `normal` and `risky` tickets must record a stub-fixture sanity check confirming that sequestered `acceptance/` assertions compile and are reachable and satisfiable at runtime against a minimal synthetic stub or fixture. (The prior prep step only caught a branch-name collision bug in `cli_block_resolve_test.go` after rework because the Go tests had not been run.)
Critique: Without running a stub-fixture sanity check before sequestration, fixture setup errors (such as missing git config, `approval.md`, or `statebus` initialization in `cli_block_resolve_test.go`) or compile mismatches against `z-nile/go/` remain hidden until build time when `acceptance/` and `check.sh` are locked.
Consequences: Running a bounded stub-fixture sanity check (`zn run --time <sec> -- ...`) in a throwaway `.cache/.tmp/` scratch tree (`zn tmp new`) will verify all 9 Go acceptance files compile cleanly against `origin/main`'s `z-nile/go/` signatures and their assertions are reachable and satisfiable before landing prep.
Recommendation: Run a bounded stub-fixture sanity check for the updated acceptance test files in a `.cache/.tmp/` scratch tree (`zn tmp new` + `zn run --time ...`) confirming they compile against `origin/main`'s `z-nile/go/` and their assertions are reachable/satisfiable at runtime, and record the command and observed outcome as `E6` in `## Unknowns & experiments`.
Erred: z-design
Upstream: none

### F5 [medium] `taste.md` (`f0423`) requires a clickable HTML mockup for the visible board change, or a recorded guess quoting it
Where: `c0250.md` Design §7, `guesses.md`; `taste.md:10`
Evidence: `taste.md` line 10 states: `- Show a change to what a person sees as a clickable HTML mockup before it is built (2026-11-21, f0423)`. `c0250` adds a new leftmost `Blocked` column holding blocked issues and rafts with their reason and question to the board (`z-nile/templates/board.html`, prep Q2, Design §7, AC10), which is a visible UI change, yet `<issue-dir>/mockup/index.html` is absent and neither `guesses.md` nor `c0250.md` records a guess or owner ruling quoting that line of `taste.md`.
Critique: Omitting the mockup without a recorded guess or owner ruling bypasses `taste.md` and leaves the visual presentation of the `Blocked` column unspecified.
Consequences: Adding `<issue-dir>/mockup/index.html` (using `philip-bergen.com`'s palette/fonts and zero purple) previews the 7-column board before build; alternatively, recording a design guess quoting `taste.md` line 10 surfaces the choice for owner approval.
Recommendation: Either add `<issue-dir>/mockup/index.html` showing the 7-column board with the leftmost `Blocked` column and blocked cards (following `philip-bergen.com`'s palette/fonts and zero purple) or record a design guess (`zn guess c0250 --step design`) quoting `taste.md` (`Show a change to what a person sees as a clickable HTML mockup before it is built (2026-11-21, f0423)`) explaining why the existing board layout suffices.
Erred: z-design
Upstream: none

### F6 [low] Stale Luau-era `nestedRaftOf` / `blocker` comment instruction remains in Design §5 and Implementation step 5
Where: `c0250.md` Design §5, `## Implementation steps` step 5
Evidence: Design §5 states `nestedRaftOf helper sits cleanly apart from blocker's comment (fixing design review 010 F1)` and Implementation step 5 repeats `place nestedRaftOf apart from blocker's comment`. Neither `blocker` nor `nestedRaftOf` exists in `z-nile/go/internal/cmd/dispatch/` on `origin/main` (that comment existed only in the retired 2026-11-19 Luau prototype).
Critique: Directing an executor with no shared context to place a helper relative to a nonexistent comment in Go source adds unnecessary confusion.
Consequences: none
Recommendation: Remove the stale `blocker`'s comment placement instruction from Design §5 and Implementation step 5 (retaining only the historical note in `## Open to the human` if desired).
Erred: z-design
Upstream: none

Verdict: changes
Design record: ee92baae4c2d
