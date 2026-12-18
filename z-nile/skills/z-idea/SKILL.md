---
name: z-idea
description: The idea stage - capture a new feature/defect/chore issue in the tracker backlog. Use when the user describes work to be done, a bug, or a chore ("add an issue", "we should", "bug:").
---

# Make an issue

0. **Open a capture worktree first**, before anything is created: `cd "$(./zn worktree capture-<slug>)"` (zz-rules skill, Worktrees). Everything below runs there, never in the main checkout. Then run `./zn sync`, so you see every item other terminals have created.
1. **Classify the work**:
   - **feature** (`f`): new player-facing or developer-facing capability.
   - **defect** (`d`): **product** behavior that's wrong compared with an issue that's already done or with an obvious expectation: a game's, the portal's, the arcade library's, or z-nile's own (its commands, the gate, the guards, the runner, the selector's code; a hole in the watch map is a chore). This is rework, and it's counted against the 20% target, so classify honestly.
   - **chore** (`c`): refactors, infrastructure or upkeep, with no change in behavior. **A spec that is wrong while the code is right is always a chore, even when it's a bug**, for example:
     - a flaky or wrong spec, including a promoted acceptance spec;
     - a test-selector graph miss (a hole in the watch map);
     - a game's own spec or test helper that is broken.
     These never count as rework.
   - **Every root holds all three types** (c0266): z-nile's root (`.trackers/z-nile`) holds its chores, features and defects as a game's root holds the game's. A z-nile command, gate script, guard, hook or workflow that does the wrong thing is a z-nile defect (`--project z-nile`).
2. **Create the shell**: `./zn new issue <f|d|c> <kebab-slug> --project <name> --desc "<one line>"`. The project is `--project`'s when given, else the one whose folder you run `./zn` in (`z-nile/` and below is z-nile's, `pickman/` and below pickman's, c0120); at the checkout's root, or in a folder no project holds, `./zn` refuses and asks for `--project`. Tooling work (the tracker, the gate, the guards, the skills, CI) is `--project z-nile`; the work of a game, the portal or the arcade library is its project's (`--project pickman`, `--project snake`, `--project portal`, `--project arcade`, …: a name in `z-nile/projects.toml`), or a capture run in that project's folder (`pickman/`, `snake/`, …) (zz-rules skill, Projects). This only allocates the id and the stub (`idea: unchallenged`). It does not write the Problem or the Solution. The stub is pushed to `origin/main` at once, so other terminals see the id. The slug is 2–5 words describing the outcome. For a defect add `--fixes <id>[,<id>...]`: the ticket(s) or raft(s) it fixes (f0453; `./zn metrics` counts a defect as rework only when what it fixes was already done when the defect was captured, so a defect with no `fixes:` is listed there and counted until it is recorded; a problem found inside work still open names that work, and does not count).
3. **Fill in the frontmatter**: `title`, `risk:` (c0435: PROPOSE it now, `easy`, `normal` or `risky` as z-design's Risk paragraph defines them, because the model that designs the ticket is chosen from it and a missing `risk:` reads as normal; record the proposal as a guess with a one-line reason, `./zn guess <id> --step design --open "risk of <id>" --chose "<level>" --why "<one line>"`, so the owner can overrule it by editing the line — unless `origin/main:z-nile/settings.toml` sets `[gate] pre_code_approval = "off"`, which drops mandatory pre-code approval and that required G1 risk guess; the design review and the final review may raise `risk:`, never lower it), and `depends_on` (IDs) if you already know them, and, for a defect, `fixes:` (IDs; `--fixes` writes it at creation, a capture may edit it), and `tributary:` (a name in the project's `<root>/tributaries.toml`) when you know which body of work the ticket belongs to; without it the board shows the ticket as `unsorted`.
4. **Write the idea**: `./zn idea <id> --text "<the rough idea>"`. That command is the only writer of Problem, Solution, Non-goals, `idea-review-001.md` and `idea-refute-001.md`. The `idea` role drafts the outcomes (each bullet one sentence a later claim can find true or false). The `idea-challenge` role challenges up to `[rounds]` `idea` times (the review file of each round is that challenge), and stops at the first approval with no findings. Otherwise the author answers each finding in the round's refute (`revised`, or `disputed: <reason>`), and a finding disputed or not answered, in any round, is left under `## Open to the human` as `- idea-review-NNN F2: ...`. Do not type those sections yourself. `./zn capture <id>` stays the read-only view of the captured document. Every outcome the idea names is the issue's scope: once it lands, prep may add detail but never narrows, defers or drops an outcome without the user (z-design, **Scope is what was captured**). Everything else is left for `z-design`. Keep `design: draft`. The human rules what is open, then commits the review, the refute and the document and pushes them before design starts.
5. **Duplicates**: look for overlaps with `./zn list backlog`. If there's an overlap, say so and ask whether to merge.
6. **Land it.** Commit in the capture worktree (`git add -A && git commit -m "tracker: new <id> <title>"`), run `./zn land` (its `capture` spend row is written by the commands (c0466)), then remove the worktree with the command it prints. No PR: land runs the gate locally and pushes to `main`. Under the dispatcher, land without asking (the user started it); the dispatcher pushes the capture for you. Report the ID and path.

**From the main checkout (f0618).** `./zn new issue` and `./zn idea <id>` run in the main checkout too: the idea opens the issue's capture stage, `.cache/plumbing/<id>/` (or `./zn stage <id> --kind capture`), you edit the document there, and `./zn land --capture <id>` lands it on `origin/main` with no worktree and no pull request (zz-rules skill, Worktrees).

## Progress display
Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. Stages: capture, draft the idea, challenge rounds, land.

## Headless (under `./zn dispatch`)
Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
