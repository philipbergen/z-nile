# Trace: R0290

Commit: 7e9fb4fe92f55f6d7097574c9b723d6e75ec1fa5

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0485:P1: Every place that tells a session which command to type names the worktree-relative `./zn`, so each repo and worktree runs its own checkout's copy of the binary instead of the latest one merged to main. Those places are the z-nile and project skills (`z-nile/skills`, `pickman/skills`, `arcade/skills`, `portal/skills`, `snake/skills`, `invaders/skills`, `asteroids/skills`), `AGENTS.md`, the prompt templates, the `.claude`/`.agents` hooks and the next-command lines the engine prints. |  |  |  |
| c0485:S1: Once f0480, f0475 and c0476 have all landed on main, every z-nile and project skill, `AGENTS.md`, every prompt template and every `.claude`/`.agents` hook says bare `zn` from PATH where it now says `./zn`. |  |  |  |
| c0485:S2: Every command line the engine prints for a session to run says bare `zn`, through the `CTX.zn` name where one exists. This includes the refusals and next-command hints in `z-nile/engine/boundcmd.luau`. |  |  |  |
| c0485:S3: `.claude/settings.json` pre-approves `Bash(zn <sub>:*)` for every subcommand it now pre-approves as `Bash(./zn <sub>:*)`, so the swept skills' bare `zn list` and its siblings keep their pre-approval. |  |  |  |
| c0485:S4: z-nile's skills and `AGENTS.md` state that typing `./zn` inside a z-nile feature worktree runs that worktree's unmerged edits, and that this is how those edits get tested. |  |  |  |
| c0485:AC1: `tests/tooling/path-zn.spec.luau` |  |  |  |
| c0485:AC2: None. |  |  |  |
| c0485:AC3: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| .claude/settings.json |  |
| z-nile/engine/boundcmd.luau |  |
