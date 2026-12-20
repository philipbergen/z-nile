# Review 001: R0345 (final mode)
Inputs: commit `25f32414b43ce3da2a3f030e13b7933bf94db9fd` (`git diff origin/main...HEAD`), `.trackers/z-nile/rafts/active/R0345/R0345.md`, `.trackers/z-nile/rafts/active/R0345/check.sh`, `.trackers/z-nile/rafts/active/R0345/trace.md`, `.trackers/z-nile/issues/active/c0692/c0692.md`, `.trackers/z-nile/issues/active/c0692/check.sh`, `.trackers/z-nile/issues/active/c0692/acceptance/docs_test.go`, `AGENTS.md`, `z-nile/skills/zz-rules/SKILL.md`, `z-nile/tests/tooling/headless-autonomy.spec.luau`

### F1 [high] Unauthorized edit to `z-nile/tests/tooling/headless-autonomy.spec.luau` masks a design-time contradiction between AC1 and AC2
Where: `z-nile/tests/tooling/headless-autonomy.spec.luau:18`, `z-nile/skills/zz-rules/SKILL.md:266`, `.trackers/z-nile/issues/active/c0692/c0692.md:23,50-62,117,130`
Evidence: `git diff origin/main...HEAD` modifies `z-nile/tests/tooling/headless-autonomy.spec.luau:18` from `string.find(text, heading, 1, true)` to `string.find("\n" .. text, "\n" .. heading .. "\n", 1, true)`. This violates `c0692.md`'s `## Non-goals` ("any Go/Luau implementation code is out of scope"), `### Touched modules` (only `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md`), `## Regression guard` (`Overrides: none`), and `AC2` ("All 12 existing promoted, tooling, and meta doc specs covering `AGENTS.md` and `z-nile/skills/zz-rules/SKILL.md` pass unchanged with `ZN_LUAU_SPECS=run`"). The edit was forced because `z-design` E1 ran the 12 existing specs only on baseline `origin/main` and never against the prototype `zz-rules/SKILL.md`: sequestered `acceptance/docs_test.go:120-163` (AC1) requires both `monIdx < eagerIdx && eagerIdx < hdIdx` and that `## Eager parallel execution` contain the exact substring `"## Headless (under \`./zn dispatch\`)"`, which causes `origin/main:z-nile/tests/tooling/headless-autonomy.spec.luau`'s `string.find(text, heading, 1, true)` to match the inline citation at `SKILL.md:266` instead of the heading at `SKILL.md:268`, truncating the extracted section and failing both `zz-rules Headless section` tests.
Critique: AC1 (sequestered `acceptance/docs_test.go`) and AC2 (`headless-autonomy.spec.luau` passing unchanged) are mutually unsatisfiable on `origin/main`. Silently editing an out-of-scope existing spec during execution hides the design defect and violates `zz-execute` stop conditions ("A `check.sh` or acceptance spec is wrong or can't be satisfied"). The author will be tempted to either keep the edit to `headless-autonomy.spec.luau` and record it as a deviation, or edit sequestered `acceptance/docs_test.go`.
Consequences: Keeping the edit in R0345 violates `AC2` ("unchanged") and `Non-goals`; editing `acceptance/docs_test.go` in R0345 violates sequestration. Also note that in the edited line (`headless-autonomy.spec.luau:18-20`), `start` is the 1-based index of the leading `\n` in `"\n" .. text`, so `after = start + #heading` lands on the trailing `\n` of `heading` rather than the first character of the body (`+ #heading + 1`), leaving a leading newline in the returned body.
Recommendation: Do not edit sequestered `acceptance/docs_test.go` during execution; escalate per `zz-execute` stop conditions with the concrete options: (1) land a small prerequisite chore on `main` fixing `z-nile/tests/tooling/headless-autonomy.spec.luau`'s `sectionBody` to match `"\n" .. heading .. "\n"` (with `after = start + #heading + 1`, matching `z-nile/tests/acceptance/c0560/docs.spec.luau:21`), then revert `headless-autonomy.spec.luau` in R0345 and restack onto `main` so both AC1 and AC2 pass with all 12 specs unchanged on R0345's branch; or (2) stop R0345 (`./zn stop R0345`) and revise `c0692` in prep so its design and `acceptance/docs_test.go` either avoid the literal `## Headless (under \`./zn dispatch\`)` substring before the heading or declare the `headless-autonomy.spec.luau` dependency/change explicitly.
Lesson: z-design/skill-edits-meet-the-docs-pins
Erred: zz-execute
Upstream: z-design

### F2 [medium] Missing `Verification log` and uncommitted `trace.md` skeleton before final review
Where: `.trackers/z-nile/issues/active/c0692/c0692.md:149-150`, `.trackers/z-nile/rafts/active/R0345/trace.md`
Evidence: `c0692.md:149-150` still contains only the placeholder `<!-- Appended at the end of execution: date, commands run, results. -->` with no recorded command runs, results, or deviation notes. Additionally, `git log origin/main..HEAD` has only `25f32414b4` (`c0692: Eager parallel autonomy`), with no Phase 5 step 1 (`Verification log`) commit and no Phase 5 step 3 `trace.md` skeleton commit prior to final review (`./zn trace R0345 --check` exited 1 with `no .trackers/z-nile/rafts/active/R0345/trace.md` until filled during this review).
Critique: Without a `Verification log` citing observed command outputs and explaining any deviations, evidence verification (Code check 15) cannot confirm what the builder ran or why `headless-autonomy.spec.luau` was altered. The author will be tempted to append a one-line summary from memory.
Consequences: Any commit to `c0692.md` after `trace.md` makes `trace.md` stale under `./zn trace R0345 --check`, requiring `trace.md` to be refreshed/committed after the `Verification log` commit.
Recommendation: After resolving F1, append a concrete `## Verification log` entry to `c0692.md` with date, exact commands run (`./zn check c0692`, `z-nile/check.sh --affected`), and observed results, commit it before the next `trace.md` / final-review cycle, and verify `./zn trace R0345 --check` passes.
Erred: zz-execute
Upstream: none

### F3 [medium] Sequestered `acceptance/docs_test.go` does not assert negation for prohibited actions in `AGENTS.md`
Where: `.trackers/z-nile/issues/active/c0692/acceptance/docs_test.go:88-114,188-190`
Evidence: `TestC0692AC1_AgentsMdParagraph` asserts `"Optimistic branching off unapproved upstream work"`, `"f0512"`, `"c0252"`, `"f0602"`, `"self-approval"`, `"--check"`, `"ZN_DISPATCH=1"`, and `"changes to \`./zn\` tooling"`, but never asserts `"remain forbidden"` or any other negation word. `TestC0692AC1_ExistingParagraphAndSectionAnchors:188-190` carries the comment `// Ensure no unapproved branching instruction slipped in without explicit negation.` immediately above `strings.Count(agents, "**Eager parallel execution:**") != 1`, which checks heading uniqueness rather than negation.
Critique: A stub or inverted `AGENTS.md` paragraph stating that optimistic branching, self-approval, and `./zn` tooling changes are *allowed* would still pass `TestC0692AC1_AgentsMdParagraph`. The author will be tempted to edit `acceptance/docs_test.go` on this branch.
Consequences: Editing sequestered `acceptance/docs_test.go` on an execution branch violates sequestration. Fixing it requires either a follow-up chore (after promotion to `z-nile/tests/acceptance/c0692/docs_test.go`) or revising it in prep if R0345 is stopped for F1.
Recommendation: Do not edit sequestered `acceptance/docs_test.go` on this execution branch. Either defer to a follow-up chore on the promoted `z-nile/tests/acceptance/c0692/docs_test.go` (asserting `"remain forbidden"` in `TestC0692AC1_AgentsMdParagraph` and a negative check for inverted wording), or include the assertion fix in prep if R0345 is stopped to resolve F1.
Erred: zz-test
Upstream: z-design

## Code and design checks
- **Correctness**: `AGENTS.md:13` and `z-nile/skills/zz-rules/SKILL.md:257-266` match `c0692.md` `### Exact Additions` verbatim; `./zn check c0692` hit proof-cache (`0cacf5ee5265`) and `go test -count=1 -v -run '^TestC0692AC1_'` passed 3/3 (0.016s); however `z-nile/tests/tooling/headless-autonomy.spec.luau:18` was modified out of scope (F1).
- **Sequestration**: Pass (`git diff --find-renames=100% --name-status origin/main...HEAD -- ...` returned empty).
- **Weak tests**: Fail (F3: `TestC0692AC1_AgentsMdParagraph` omits negation assertions for prohibited actions in `AGENTS.md`).
- **Design adherence**: Fail (F1: unauthorized edit to `z-nile/tests/tooling/headless-autonomy.spec.luau` violates `Non-goals`, `Touched modules`, `Overrides: none`, and `AC2`).
- **Architecture rules**: Pass for documentation edits; no production Go/Luau modules or `architecture.md` edges changed (unauthorized test edit tracked in F1).
- **Performance**: Pass (~16 lines / ~1 KB markdown added; zero runtime overhead).
- **Repository safety**: Pass (`acceptance/docs_test.go` is read-only; `check.sh` uses `pickman_signal_jail` and cleans up its `mktemp` log; no real-repo writes).
- **Lessons**: F1 repeats `z-design/skill-edits-meet-the-docs-pins` (cited). `[gate] lessons_harvest = "suspended"` in `origin/main:z-nile/settings.toml`.
- **Ruling line**: Pass (none added in diff).
- **Bounded commands**: Pass (no unbounded commands added; E1 used `./zn run --time 120`).
- **Regressions and Overrides**: Fail (F1: `Overrides: none` and `AC2` require all 12 specs to pass unchanged, but `headless-autonomy.spec.luau` was edited).
- **Mutants**: Exempt (`[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`; `c0692.md` defines R1–R5 and `Mutants: mutants.md`).
- **Comprehension goldfish**: Fail (F1: build edit contradicts `Non-goals` and `AC2` "unchanged").
- **Evidence verification**: Fail (F2: `Verification log` is empty and no `trace.md` skeleton was committed before review).
- **Code simplification**: Pass (markdown additions are concise and match the design verbatim).
- **Unreviewed design (`c0692`, `risk: normal`, no `design-review-NNN.md`)**: Scope reconciliation against `./zn capture c0692` and `51e00e8e24` (`idea: challenged`, human-approved in `approval.md`) is sound; E1's omission of running the 12 existing specs against the prototype caused F1, and `docs_test.go` has F3.
- **Trace**: Filled `.trackers/z-nile/rafts/active/R0345/trace.md` and verified `./zn trace R0345 --check` -> `ok: R0345`.

## Judged criteria (final mode)
none

Verdict: changes
