---
name: z-code
description: '`/z-code <R>` is z-work with that bundle (raft) named, the code stage. Under `./zn dispatch` it is the headless code step. Use for "/z-code R0010". There is no separate run protocol.'
---

# Code a raft (a bundle of tickets)

`/z-code <R>` is z-work with that raft named. Read `z-nile/skills/z-work/SKILL.md` and follow it, passing `<R>` to every `./zn work next <R>`. There is no separate run protocol. A named raft is delivered, not stepped: the session delivers the rafts it depends on first and keeps going until the raft has landed or only the person can move it.

The commands z-work uses when its line names them: `./zn prompt <R> --path` (if it fails, the raft isn't readied — run `/z-ready <R>`), then `cd "$(./zn worktree <R>)"`, where `<R>` is the raft the line names (a `For <R>:` line names a dependency raft, not the one you were given). **Hand off.** Follow the prompt as your instructions, from its first line: it names `z-nile/skills/zz-execute/SKILL.md` when the line says to build.

**Lost work and keeping the claim.** Without a raft named, z-work looks at `./zn lost` before a raft that is not yet started: lost work comes first. With a raft named (`/z-code <R-id>`), carry that raft and stop. A lost raft is taken over by `./zn stop <R-id>`, then `./zn ready <R-id>`; continue from the raft branch and its pull request where they exist (z-stop step 4) in a worktree that holds no claim of the old lead's. A worktree beats only a claim it holds, and `ready` made this one in the main checkout: run `./zn beat <R-id> --adopt` once in the raft's worktree to take it on. Keep your claim alive while you work: start `./zn run --time 3600 -- ./zn beat <id> --watch` in the background (it beats every 5 minutes and stops by itself; start it again when it reports its bound), or run `./zn beat <id>` yourself at least every 15 minutes.

## Progress display
Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. Stages: claim and start, build each layer, final review, done and merge (z-work's actions).

## Headless (under `./zn dispatch`)
Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
