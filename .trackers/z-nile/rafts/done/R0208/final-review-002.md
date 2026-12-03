# Review 002: R0208 (final mode)
Inputs: 3b3baeca3 (top layer finish commit a4055ff1bf101544ecfea5342879ca08dca9b49c, origin/main 42fc12084); z-nile/.tracker/rafts/active/R0208/R0208.md; z-nile/.tracker/rafts/active/R0208/check.sh; z-nile/.tracker/rafts/active/R0208/trace.md; z-nile/.tracker/rafts/active/R0208/final-review-001.md; z-nile/.tracker/rafts/active/R0208/final-refute-001.md; z-nile/.tracker/rafts/active/R0208/harvest.md; z-nile/.tracker/issues/active/f0475/f0475.md; z-nile/.tracker/issues/active/f0475/check.sh; z-nile/.tracker/issues/active/f0475/guesses.md; z-nile/.tracker/issues/active/f0475/harvest.md; z-nile/.tracker/issues/active/f0475/design-review-003.md; z-nile/.tracker/issues/active/f0475/acceptance/{agents-skills,agy-hooks,verifier-agent,doctor-eval,doctor-cli,setup-doctor,agents-gate}.spec.luau; z-nile/tests/tooling/skills-yaml-frontmatter.spec.luau; ./zn capture f0475 (28f03c0a62eff23e6146fca22476b8a139831e2b); git diff origin/main...HEAD

## Round 1 resolution
- **F1 [high] — closed (`a4055ff1b`)**:
  - `z-nile/skills/z-code/SKILL.md:3` single-quotes `description:` (`description: '`/z-code <R>` ...'`). Re-ran Round 1's `agy plugin validate --strict` probe across all 7 folders in `.agents/skills.json` under `./zn run --time 15` (`skills 16` in `z-nile/skills` and `skills 2` in each of `pickman`, `arcade`, `portal`, `snake`, `invaders`, `asteroids` = 28/28 skills loaded, 0 YAML frontmatter errors) and `agy plugin validate` (`skills 16 · agents 1 · rules 0 · hooks 3`, `✔ Validation passed`, `rc=0`); in this live `agy` review session, `z-code` and all 27 other repository skills are loaded in `<skills>`.
  - `z-nile/engine/skills.luau:47-216` adds pure `parseYamlScalar` and `parseFrontmatter` (bounded `for` and `string.gmatch` iteration only, zero `while`/`repeat` loops) called from `skills.plan` (`skills.luau:204-216`). It requires a closed `---` frontmatter block, rejects duplicate keys, stray indents, unclosed/unescaped single or double quotes, and plain scalars starting with YAML reserved/indicator characters (`` ` ``, `@`, `[`, `{`, `*`, `&`, `!`, `|`, `>`, `%`, `#`, `,`, `]`, `}`, or `-`/`?`/`:` at end/whitespace), unquotes quoted `name:`/`extends:`, and keeps `description:` optional so synthetic `SKILL.md` stubs in `c0184`/`c0185` stay green. Failures propagate via `skills.checkRoot` (`skills.luau:690-716`) to both `./zn skills [--check]` and `./zn doctor [--parity]`.
  - `z-nile/tests/tooling/skills-yaml-frontmatter.spec.luau` (with generated `skills-yaml-frontmatter.watch.txt`) covers negative indicator/quote/fence/duplicate-key cases, `doctor.evaluateParity` propagation, minimal stubs, single/double-quoted and `>-` block scalars, quoted `extends:`, and all 28 real repository `SKILL.md` files.
  - `z-nile/.tracker/rafts/active/R0208/harvest.md` harvests `final-review-001 F1 (erred z-design, upstream zz-review)` into `z-nile/skills/z-design/lessons/validate-existing-artifacts-for-new-loader.md` (`when: design`), which states a general rule applicable to any future manifest/loader ticket.

## Traceability (`trace.md`)
- Verified `z-nile/.tracker/rafts/active/R0208/trace.md` at top-layer finish commit `a4055ff1bf101544ecfea5342879ca08dca9b49c` across `f0475:P1`–`f0475:P2`, `f0475:S1`–`f0475:S4`, `f0475:AC1`–`f0475:AC9`, all 17 changed source files (`watch.sourceOf`), and the prose accounting of changed docs/skills/lessons and tooling specs (`skills-yaml-frontmatter.spec.luau:121`, `tracker-guarded.spec.luau:25`, and updated `z-nile/engine/skills.luau` line ranges).
- `./zn trace R0208 --check` passes (`ok: R0208`).
- `f0475:AC8: none` and `f0475:AC9: none` (derived from empty `### Judged` and `### Observed` sections in `f0475.md:425-429`) are explicitly marked vacuous in every cell (`zz-review/trace-cells-say-when-vacuous`, `zz-review/trace-cells-cite-their-own-proof`).
- Green spec cases in `f0475/results.txt` whose `it(...)` call wraps across lines and/or contains commas so `trace.luau`'s single-line/comma-split matcher cannot cite them directly by case line (`zz-review/trace-cells-cite-their-own-proof`):
  - `z-nile/.tracker/issues/active/f0475/acceptance/agents-skills.spec.luau:157-158` (`"symlinked, directory, or committed-symlink .agents paths are refused without writing outside"`, `results.txt:7`, via `check.sh:10`);
  - `z-nile/.tracker/issues/active/f0475/acceptance/agy-hooks.spec.luau:146-147` (`"guard-bash denies unbounded, daemon, and WaitMsBeforeAsync<=500 agy run_command via stdout JSON"`, `results.txt:11`), `:218-219` (`"guard-bash passes bounded, WaitMsBeforeAsync>500, and fail-open agy calls with empty stdout (never allow)"`, `results.txt:12`), `:290-291` (`"post-edit.sh delivers agy lint errors via PostToolUse + PreInvocation injectSteps and handles unsafe inputs"`, `results.txt:14`), and `:510-511` (`"session-end.sh and reap isolate agy conversations, nested sessions, execd commands, and MCP servers"`, `results.txt:15`, all via `check.sh:11`);
  - `z-nile/.tracker/issues/active/f0475/acceptance/doctor-eval.spec.luau:165-166` (`"evaluate reports ok, optional go warnings, config errors, and targeted failures for every check"`, `results.txt:20`, via `check.sh:13`);
  - `z-nile/.tracker/issues/active/f0475/acceptance/doctor-cli.spec.luau:138-139` (`"zn doctor is READ_ONLY, offline, read-only, matches skills --check, and finishes under one second"`, `results.txt:17`, via `check.sh:14`);
  - `z-nile/.tracker/issues/active/f0475/acceptance/agents-gate.spec.luau:77-78` (`".agents/ changes select tooling static stages, trigger light.PROTECTED, and fail z-nile/check.sh on violations"`, `results.txt:2`, via `check.sh:16`);
  - `z-nile/tests/tooling/skills-yaml-frontmatter.spec.luau:28-29` (`"refuses unquoted YAML indicator starts, broken quotes, duplicate keys, and unclosed frontmatter"`, `results.txt:1839`) and `:74` (`"accepts minimal stubs, single/double-quoted scalars, and block scalars"`, `results.txt:1838`, alongside cited `:121`).

## Design & Level check
- `f0475` is `risk: risky` and passed three rounds of adversarial design review (`z-nile/.tracker/issues/active/f0475/design-review-003.md`, `Verdict: approve`); no unreviewed member design or `Level:` raise applies.

## Code checks (`git diff origin/main...HEAD`)
1. **Correctness**:
   - Ran `./zn check f0475` (`7/7 criteria passed`), `./zn promote-check R0208` (`promote-check OK`, `2 passed, 0 failed`), `z-nile/check.sh --affected` (`1849 passed, 0 failed, 256 spec files`, `stylua --check` clean, `selene` `0 errors, 0 warnings`), `./zn skills --check` (`28 skills, one link each, .agents/skills.json ok`), `./zn doctor` (`8 checks, 0 warnings`), `./zn doctor --parity` (`3 checks, 0 warnings`), and `./zn audit` (`0 errors`).
   - Verified `skills.luau` YAML frontmatter + `.agents/skills.json` parity, `boundcmd.luau`/`guard-bash.luau`, `post-edit.sh`, `session-end.sh`, `reap.luau` conversation-scoped SIP-aware subtree attribution, `verifier.md`, `doctor.luau`, `setup.sh`, `watch.luau`, `select.luau`, `light.luau`, and `z-nile/check.sh`. No defects remain.
2. **Sequestration**:
   - `git diff --find-renames=100% --name-status origin/main...HEAD -- 'tracker/**/check.sh' 'tracker/**/acceptance/**' '*/.tracker/**/check.sh' '*/.tracker/**/acceptance/**'` lists only `A z-nile/.tracker/issues/active/f0475/acceptance/watch.txt`, the watch file generated by `./zn finish` (`zz-review/finish-watch-is-generated`) matching the stack's 17 source files. Zero edits to `R0208/check.sh`, `f0475/check.sh`, or any sequestered `.spec.luau`.
3. **Weak tests**:
   - All 7 sequestered acceptance specs and `z-nile/tests/tooling/skills-yaml-frontmatter.spec.luau` assert public behavior with positive and negative cases, trap stubs proving zero AI CLI or `gh` invocations, symlink-escape refusals, and deterministic fixtures.
4. **Design adherence**:
   - Matches `f0475.md` §1–§5, `R0208.md`, and `./zn capture f0475` (`28f03c0a62eff23e6146fca22476b8a139831e2b`) with zero dropped or narrowed outcomes; the strict-Luau `doctor.Input.bins` type adjustment and Round 1 F1 YAML frontmatter validation are recorded in `f0475.md:442-443`.
5. **Architecture rules**:
   - `--!strict` is line 1 of every touched Luau file; pure logic (`skills`, `boundcmd`, `reap`, `doctor`, `models`, `light`, `select`, `watch`) is cleanly separated from edge readers (`doctor.collect`/`collectParity`, `skills.checkRoot`/`applyAgents`, `main.luau`); one reader per format holds (`skills.checkRoot`, `models.levelsOf`); zero `while` or `repeat` loops were added (`c0193/tree.spec.luau` green); `main.luau` adds zero top-level locals.
6. **Performance**:
   - `doctor.collect` uses one batched `sh -c` probe, `skills.readlinkMany` uses one `perl` call, `doctor` skips `workerlive.beat()`, and `reap.conversations` reuses `reapRun`'s single `ps -axww -E` snapshot (`skills --check` `0.5s`, `doctor --parity` `0.4s` in the gate).
7. **Judged criteria**:
   - None (`f0475.md` has `### Judged: none`).
8. **Repository safety**:
   - Verified against `repo-fence.spec.luau`, `cachepaths.luau`, and every item of `zz-test`'s "Caught only by review" list: all spec fixtures run under `.cache` (`f0475-skills`, `f0475-hooks`, `f0475-doctor`, `f0475-setup-doc`, `f0475-setup-bins`, `f0475-gate`) committing as `@example.invalid`; `skills-yaml-frontmatter.spec.luau` is purely read-only; zero writes to the real checkout, zero `PICKMAN_TEST_*`/`PICKMAN_FENCE_*` overrides, and zero unguarded model CLI invocations.
9. **Everything in the first round**:
   - Round 1 audited the entire stack and raised F1; Round 2 verified the F1 fix and full 37-file diff with zero remaining or newly introduced defects.
10. **Lessons**:
    - `./zn lessons --check` (`657 lessons, 4690 harvest entries, ok`), `./zn lessons --uncovered R0208 f0475` (`harvest: every finding is covered`), and `./zn lessons --unattributed R0208 f0475` (`harvest: every entry names its step`) all pass.
11a. **A ruling line in the diff**:
    - No `shipped:` or `Ruled (user, ...)` line was added in `git diff origin/main...HEAD`.
11. **Bounded commands**:
    - All prep experiments and review verification probes ran under `./zn run --time <seconds> -- ...`; no script, hook, spec, or `check.sh` in the diff starts an unbounded or detached process.
12. **Regressions and the Overrides check**:
    - Zero promoted specs under `z-nile/tests/acceptance/` were modified, matching `Overrides: none` in `f0475.md:381`, and all 256 affected specs passed in `z-nile/check.sh --affected`.

## Judged criteria (final mode)
none

Verdict: approve
