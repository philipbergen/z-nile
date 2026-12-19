---
title: An unfinished layer that merged main is rebased onto origin/main before finish
when: build
tags: [restack, layers, sync, finish]
check: Did `./zn sync` merge origin/main into this layer before its first finish? Then rebase the layer's own commits onto origin/main and publish them with a lease before `./zn finish`, since restack replays main's merged commits and stops? And is the unfinished layer's tip commit named `<issue>: ...`, which restack takes for the finish commit?
---
`./zn sync` in a raft worktree merges `origin/main` into the layer. On a layer that is not finished yet, `./zn finish` then refuses (`not based on the layer below: ./zn restack <R-id>`), and `./zn restack` resets to the published layer and replays every commit after the layer's recorded base, the commits the merge brought from main included, so it stops on a conflict in one of them and aborts.

**Why:** R0130, 2026-11-18: main moved (d0413 fixed a red loop scan the build's `slow.tsv` change had selected), `./zn sync` merged it into `R0130/1/c0369`, `./zn finish c0369` refused, and `./zn restack R0130` stopped twice on `tracker: new d0415`, a main commit, and aborted cleanly.

**How to apply:** `git fetch origin main && git rebase origin/main` on the layer (a plain rebase replays only the commits not on main and drops the merge), check `git log origin/main..HEAD` holds only the layer's own commits, publish with `git push --force-with-lease=refs/heads/<layer>:<the published tip> origin HEAD:refs/heads/<layer>`, then `./zn finish`. Better still, while a layer is unfinished and needs main's change, rebase instead of `./zn sync`. Restack's base rule is the engine's to fix.

**Also (R0159, 2026-11-28):** with no merge at all, a restack of an unfinished layer whose tip commit's subject starts with `<issue>: ` (the form zz-execute Phase 2 step 3 gives every `./zn commit`) takes that tip for the layer's finish commit and replays only it onto main (`git rebase --onto main <tip>^`), which would drop every other commit of the layer. The rebase it left was aborted with `./zn restack <R-id> --abort`, and a tip commit with another subject (`<R-id>: ...`) let restack find the `tracker: start` base. Before restacking an unfinished layer, check the range the run prints (`Rebase <a>..<b>` in the rebase's todo) or give the tip a `<R-id>: ` subject.

**Also (R0338, 2026-12-18):** the layer below landed (R0338 was readied `--on R0336`, and R0336's bind reached main), so `./zn finish` refused with `not based on the layer below: ./zn restack R0338`. The unfinished layer's tip was `f0619: verification log`, and restack's rebase onto main held that one commit (`Last command done (1 command done)` in `git status`); `./zn restack R0338 --abort` put everything back, and a tip commit named `R0338: ...` let it find the `tracker: start` base. On a raft built `--on` another, expect this when the raft below lands: check `git status` during the rebase before resolving anything it stops on.

**Also (R0341, 2026-12-19):** main moved under an unfinished layer of 23 `f0643: ...` commits (the owner's own check.sh change among them), and `./zn restack R0341` held one commit (`1 command done`) and stopped on a conflict that came only from the missing 22; `--abort` put everything back. One commit named `R0341: ...` on the tip, and the next restack replayed all 24.
