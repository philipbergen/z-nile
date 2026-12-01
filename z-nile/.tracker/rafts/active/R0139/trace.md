# Trace: R0139

Commit: c5fd068a9648d408802b31643c6f4726db04e405

## Claims

| claim | design | test | code |
|---|---|---|---|
| d0331:P1: `./zn finish` refuses layer 1 unless it contains the newest commit of origin/main (`layergit.mainTip()` at z-nile/engine/main.luau:3746, refusal at :3761), so every commit main gains during a 32 to 36 second restack makes finish refuse again. |  |  |  |
| d0331:P2: `./zn done` applies the same rule to layer 1 (main.luau:5066-5073, "is not stacked on the layer below"), so a stack that is behind origin/main is refused there too, even when it merges cleanly. |  |  |  |
| d0331:P3: On R0072 (2026-11-14) a restack pushed layer 1, GitHub rejected layer 2's push with only "(failed)", and the remote stack was left half moved with no message naming the layer that was not pushed. |  |  |  |
| d0331:S1: `./zn finish` accepts layer 1 when the merge base of the layer and origin/main is a commit of origin/main and the layer holds only its own commits above it, however many commits origin/main has gained since. |  |  |  |
| d0331:S2: `./zn finish` on layers 2 and up still refuses unless the layer contains the tip of the layer directly below. |  |  |  |
| d0331:S3: `./zn done` accepts a stack whose layer 1 sits on any commit of origin/main, and lands a stack that is behind origin/main and merges cleanly, with no restack. |  |  |  |
| d0331:S4: `./zn done` merges the top layer onto the origin/main tip it fetched and runs the gate on that merged tree, which is the only place the stack is checked against current main. |  |  |  |
| d0331:S5: `./zn done` refuses for main's sake only when that merge conflicts or the gate on the merged tree is red, and the refusal names `./zn restack <R>`. |  |  |  |
| d0331:S6: When the push to main is rejected because main gained commits during the gate, `./zn done` merges onto the new tip, runs the gate again and pushes again itself, without asking for a restack. |  |  |  |
| d0331:S7: `./zn work next` never offers a restack for a raft whose only difference from origin/main is commits main gained. |  |  |  |
| d0331:S8: A `./zn restack` whose push of one layer is rejected exits non-zero naming each layer that was not pushed, and the next `./zn restack` of that raft brings the remote stack back to one layer on top of the other. |  |  |  |
| d0331:AC1: `./zn finish` on layer 1 succeeds after `origin/main` gained a commit, leaves one finish commit whose parent is the commit the layer was cut from, does not pull `main`'s new commit into the layer, and its watch file names only the layer's own files. |  |  |  |
| d0331:AC2: after `main` moved, `./zn stack` shows the finished layer 1 as finished, `./zn work next` offers neither a restack nor a second finish, and `./zn start` opens layer 2 on layer 1's finish commit. |  |  |  |
| d0331:AC3: `./zn finish` on layer 2 still refuses with `is not based on the layer below: ./zn restack <R>` when layer 1 gained a commit, and `./zn restack` still moves layer 1 onto `main`'s newest commit and layer 2 onto layer 1. |  |  |  |
| d0331:AC4: with every layer finished and `main` moved again, `./zn work next` goes on to the code review, and `./zn stack` shows both layers finished. |  |  |  |
| d0331:AC5: `./zn trace` and `./zn done` accept a finished stack that is behind `origin/main`, and done lands it with no restack: the binding commit's first parent is `main`'s newest commit and its second parent is the top layer's tip. |  |  |  |
| d0331:AC6: when `main` gains a commit during done's gate, done merges onto the new tip, runs the gate a second time and lands by itself, with one binding commit, no mention of restack, and both gate runs in the landed ticket's cost rows. |  |  |  |
| d0331:AC7: when `main` gains a commit during every gate, done stops after nine attempts with `main gained commits during each of 9 attempts (rolled back): run ./zn done <R> again`, leaves the worktree clean on its layer, the raft active on `origin/main` and every pull request base put back, and the same command lands the raft once `main` holds still; a push rejected for any other reason is not tried again, whether `main` stood still or had moved on an earlier attempt. |  |  |  |
| d0331:AC8: a red gate on the merged tree and a merge conflict with `main` each refuse naming `./zn restack <R>` and leave the layer as it was. |  |  |  |
| d0331:AC9: a restack whose push of one layer is refused follows `d0434` (exits non-zero naming that layer and above as not pushed, leaves lower pushed layers pushed, `--abort` restores unpushed local layers, and the next `./zn restack` leaves origin's layers one on top of the other, each one finish commit). |  |  |  |
| d0331:AC10: zz-execute's Phase 5, zz-rules' Items and zz-review's final mode say that a moved `main` needs no restack and when a restack is needed. |  |  |  |
| d0331:AC11: the real tree audits and lessons-checks clean, and the fast specs of the stack, the trace, work and done stay green. |  |  |  |
| d0331:AC12: a push of the binding commit that reached origin and reported failure has landed: done says so, makes no second attempt, and leaves the pull requests on `main`. |  |  |  |
| d0331:AC13: when `main` moved and a pull request base cannot be put back, done stops at once, rolled back, and names the `gh pr edit <n> --base <base>` that puts it back. |  |  |  |
| d0331:AC14: the slow-tier specs of the stack, the trace and done (stack-land, stack-fix, trace-land, c0074/done-gate, c0008/done-order) stay green. |  |  |  |
| d0331:AC15: a raft readied `--on` another keeps f0399's rule for its layer 1: `./zn ready --on` accepts a base raft whose finished layer 1 `main` moved past; before the base raft lands, a restack that stopped at layer 1 after rebuilding `<R>/base` leaves `./zn finish` refusing naming `./zn restack <R>`; after the base raft lands with that layer 1 still on the older base commit, `./zn finish`, `./zn trace` and `./zn done` refuse it naming `./zn restack <R>` and leave it and `main` as they were, and `./zn trace` in another clone, with no local `<R>/base`, refuses the same way; `./zn restack <R>` then leaves one commit above `main`, the layer's own, with none of the base raft's files; once restacked, the layer is judged against its fork, and `done` lands it after `main` moved again with no second restack. |  |  |  |
| d0331:AC16: None. |  |  |  |
| d0331:AC17: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/engine/costrow.luau |  |
| z-nile/engine/layergit.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/stack.luau |  |
| z-nile/engine/workread.luau |  |
