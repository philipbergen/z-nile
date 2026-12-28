# Trace: R0501

Commit: 4cfb58a4ef49e62a983a1dcb06a333a513a84f7c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0485:P1: Every place that tells a session which command to type names the worktree-relative `./zn`, so each repo and worktree runs its own checkout's copy of the binary instead of the latest one merged to main. Those places are the z-nile and project skills (`z-nile/skills`, `pickman/skills`, `arcade/skills`, `portal/skills`, `snake/skills`, `invaders/skills`, `asteroids/skills`), `AGENTS.md`, the prompt templates, the `.claude`/`.agents` hooks and the next-command lines the engine prints. | .trackers/z-nile/issues/active/c0485/c0485.md:21 (Step 3 scope at .trackers/z-nile/issues/active/c0485/c0485.md:22, concrete changes at .trackers/z-nile/issues/active/c0485/c0485.md:43) | .trackers/z-nile/issues/active/c0485/check.sh:28, .trackers/z-nile/issues/active/c0485/check.sh:29, .trackers/z-nile/issues/active/c0485/check.sh:30, .trackers/z-nile/issues/active/c0485/check.sh:31 | .claude/settings.json:22, z-nile/go/internal/handoff/handoff.go:32, z-nile/templates/board.html:476, z-nile/templates/explainer.html:12, z-nile/templates/issue/check.sh:6 |
| c0485:S1: Once f0480, f0475 and c0476 have all landed on main, every z-nile and project skill, `AGENTS.md`, every prompt template and every `.claude`/`.agents` hook says bare `zn` from PATH where it now says `./zn`. | .trackers/z-nile/issues/active/c0485/c0485.md:44 (hooks fallback boundary at .trackers/z-nile/issues/active/c0485/c0485.md:55 per Scope decision at .trackers/z-nile/issues/active/c0485/c0485.md:22) | .trackers/z-nile/issues/active/c0485/check.sh:29, .trackers/z-nile/issues/active/c0485/check.sh:31 | z-nile/templates/board.html:476, z-nile/templates/explainer.html:12, z-nile/templates/issue/check.sh:6 |
| c0485:S2: Every command line the engine prints for a session to run says bare `zn`, through the `CTX.zn` name where one exists. This includes the refusals and next-command hints in `z-nile/engine/boundcmd.luau`. | .trackers/z-nile/issues/active/c0485/c0485.md:51 (other Go output split to done c0734 per Scope decision at .trackers/z-nile/issues/active/c0485/c0485.md:22) | .trackers/z-nile/issues/active/c0485/check.sh:29 | z-nile/go/internal/handoff/handoff.go:32, z-nile/go/internal/handoff/handoff.go:35 |
| c0485:S3: `.claude/settings.json` pre-approves `Bash(zn <sub>:*)` for every subcommand it now pre-approves as `Bash(./zn <sub>:*)`, so the swept skills' bare `zn list` and its siblings keep their pre-approval. | .trackers/z-nile/issues/active/c0485/c0485.md:43 | .trackers/z-nile/issues/active/c0485/check.sh:28 | .claude/settings.json:22, .claude/settings.json:37 |
| c0485:S4: z-nile's skills and `AGENTS.md` state that typing `./zn` inside a z-nile feature worktree runs that worktree's unmerged edits, and that this is how those edits get tested. | .trackers/z-nile/issues/active/c0485/c0485.md:53 | .trackers/z-nile/issues/active/c0485/check.sh:30 | z-nile/tests/acceptance/c0692/docs_test.go:168 (AGENTS.md and core z-nile skills are markdown docs outside ChangedSources; verified directly by AC3) |
| c0485:AC1: `.claude/settings.json` retains all 8 core `Bash(./zn <sub>:*)` entries, pairs a bare `Bash(zn <sub>:*)` twin with every `Bash(./zn <sub>:*)` entry, and keeps root `./zn` executable. | .trackers/z-nile/issues/active/c0485/c0485.md:43 | .trackers/z-nile/issues/active/c0485/check.sh:28 | .claude/settings.json:22, .claude/settings.json:37 |
| c0485:AC2: `AGENTS.md`, live skills (`z-nile/skills/*/SKILL.md`, `z-nile/skills/z-design/checklists/*.md`, and `<home>/skills/*/SKILL.md` for every non-`z-nile` project in `z-nile/projects.toml`), and every file under `z-nile/templates/` invoke bare `zn` instead of `./zn` (masking only the exact prose phrases about the root `./zn` shim, legacy `Bash(./zn ...)` allow entries, unmerged feature-worktree testing, and fallback comments), and `z-nile/go/internal/cmd/work/z-work.md` matches `z-nile/skills/z-work/SKILL.md`. | .trackers/z-nile/issues/active/c0485/c0485.md:44, .trackers/z-nile/issues/active/c0485/c0485.md:52 | .trackers/z-nile/issues/active/c0485/check.sh:29 | z-nile/templates/board.html:476, z-nile/templates/explainer.html:12, z-nile/templates/issue/check.sh:6, z-nile/go/internal/handoff/handoff.go:32 |
| c0485:AC3: `AGENTS.md` and `z-nile/skills/{zz-rules,zz-execute,zz-test}/SKILL.md` state that typing `./zn` inside a z-nile feature worktree runs that worktree's unmerged edits and that this is how those edits get tested. | .trackers/z-nile/issues/active/c0485/c0485.md:53 | .trackers/z-nile/issues/active/c0485/check.sh:30 | z-nile/tests/acceptance/c0152/docs_test.go:37 (AGENTS.md and skills are markdown docs outside ChangedSources; verified directly by AC3) |
| c0485:AC4: `scripts/hooks/*.sh` retain their internal `zn="$top/zn"` / `zn="$proj/zn"` fallback paths, and historical `z-nile/skills/*/lessons/*.md` and `z-nile/skills/graduated.tsv` remain intact. | .trackers/z-nile/issues/active/c0485/c0485.md:55 | .trackers/z-nile/issues/active/c0485/check.sh:31 | .claude/settings.json:22 (preservation invariant: scripts/hooks/*.sh, lessons/, and graduated.tsv left unmodified; verified by AC4) |
| c0485:AC5: None. | .trackers/z-nile/issues/active/c0485/c0485.md:167 (no Judged criteria defined) | .trackers/z-nile/issues/active/c0485/check.sh:28 (placeholder row from `### Judged: None.`) | .claude/settings.json:22 (no Judged criteria defined) |
| c0485:AC6: OC1: Before merging `c0485`, the owner runs `./zn install` on every worker host so bare `zn` resolves on `PATH` and `zn doctor` (from `c0733`) passes. | .trackers/z-nile/issues/active/c0485/c0485.md:170 (Observed prerequisite OC1 per Scope decision at .trackers/z-nile/issues/active/c0485/c0485.md:22) | .trackers/z-nile/issues/active/c0485/check.sh:28 (Observed criterion: human runs `./zn install` and `zn doctor` before merge) | .claude/settings.json:22 (no repo code change; host-side `./zn install` prerequisite held before `zn done`) |

## Source files

| file | claims |
|---|---|
| .claude/settings.json | c0485:P1, c0485:S3, c0485:AC1 |
| z-nile/go/internal/cmd/checkdesign/overpin_docs_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/go/internal/handoff/handoff.go | c0485:P1, c0485:S2, c0485:AC2 |
| z-nile/templates/board.html | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/templates/explainer.html | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/templates/issue/check.sh | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/c0152/docs_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/c0665/overpin_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/c0692/docs_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/c0732/raft_plan_docs_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/f0529/ac6_wiring_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/f0531/docs_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/f0533/docs_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/f0598/wait_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/f0627/docs_test.go | c0485:P1, c0485:S1, c0485:S2, c0485:AC2 |
| z-nile/tests/acceptance/f0627/handoff_test.go | c0485:P1, c0485:S2, c0485:AC2 |
| z-nile/tests/acceptance/f0628/ac6_wiring_test.go | c0485:P1, c0485:S1, c0485:AC2 |
| z-nile/tests/acceptance/f0629/ac5_wiring_test.go | c0485:P1, c0485:S1, c0485:AC2 |
