---
name: z-code
description: '`/z-code <R>` is z-work with that bundle (raft) named, the code stage. Under `./zn dispatch` it is the headless code step. Use for "/z-code R0010". There is no separate run protocol.'
---

# Code a raft (a bundle of tickets)

`/z-code <R>` is z-work with that raft named. Read `z-nile/skills/z-work/SKILL.md` and follow it, passing `<R>` to every `./zn work next <R>`. There is no separate run protocol. A named raft is delivered, not stepped: the session delivers the rafts it depends on first and keeps going until the raft has landed or only the person can move it.

The commands z-work uses when its line names them: `./zn prompt <R> --path` (if it fails, the raft isn't readied — run `/z-ready <R>`), then `cd "$(./zn worktree <R>)"`, where `<R>` is the raft the line names (a `For <R>:` line names a dependency raft, not the one you were given). **Hand off.** Follow the prompt as your instructions, from its first line: it names `z-nile/skills/zz-execute/SKILL.md` when the line says to build.

**Lost work and keeping the claim.** Your claim keeps itself alive: it is beaten from its first beat, every `./zn` command in the raft's worktree beats it, and a background `./zn run --time 3600 -- ./zn beat <R-id> --watch` runs for you (it stops when the session ends, when the worktree goes away and when the claim is taken over). Run `./zn beat <R-id>` only to see why a beat is refused, and `./zn beat <R-id> --adopt` once in a worktree that did not make the claim (`ready` made it in the main checkout). Without a raft named, z-work step 1 looks at `./zn lost` before a raft that is not yet started: lost work comes first, and it says how a lost raft is taken over. With a raft named (`/z-code <R-id>`), carry that raft and stop. If `./zn lost` lists a raft, a lost raft is taken over by `./zn stop <R-id>`, then `./zn ready <R-id>`, then `cd "$(./zn worktree --takeover <R-id>)"` (a numbered copy; the old worktree is renamed aside and keeps its work); continue from the raft branch and its pull request where they exist (z-stop step 4). After you stopped a raft yourself and readied it again, the plain `cd "$(./zn worktree <R-id>)"` does the same on its own: the worktree remembers the claim `stop` ended, so the lookup discards it and prints the numbered copy, where `./zn beat <R-id> --adopt` works. A session that stopped its own raft and ran `./zn ready <R-id>` again is not discarded: it continues in the copy the lookup printed. Any other session whose worktree is gone, or whose `./zn` commands all refuse with `this worktree was discarded`, or whose path a lookup names as discarded: you were discarded. A named session (`./zn work <R>`) says so and stops; an unnamed one drops the raft id and runs `./zn work next` with no raft. Neither looks the worktree of that raft up again.

## Progress display
Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. Stages: claim and start, build each layer, final review, done and merge (z-work's actions).

## Headless (under `./zn dispatch`)
Read the `## Headless (under `./zn dispatch`)` section of `z-nile/skills/zz-rules/SKILL.md` and follow it before you do anything else in this step.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
