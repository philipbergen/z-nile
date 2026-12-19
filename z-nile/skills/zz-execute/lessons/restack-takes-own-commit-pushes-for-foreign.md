---
title: Restack takes a layer's own ./zn commit pushes for someone else's work
when: build
tags: [restack, layers, push, review]
check: Did the layer gain commits through `./zn commit` after its last finish or restack (the review's file, the refute, the trace)? Then before `./zn restack`, does `git reflog refs/remotes/origin/<layer>` show origin's tip came by push from this repository, while `refs/zn/pushed/<layer>` still names an older commit?
---
`./zn commit` publishes a layer that has an upstream with `deliveryutil.GitPush`, a plain `git push --quiet` that does not record the pushed tip in `refs/zn/pushed/<layer>`; only `./zn finish`, `./zn restack`, `salvage` and the first push of a layer (`PushAndOpenPR`) do. `./zn restack` trusts origin's tip only when it equals that record, so after a fix below it rebases the top layer and then stops: "origin's branch (...) holds a commit that your local branch (...) was never based on, so it is someone else's work".

**Why:** R0338, 2026-12-18: final-review-001 was answered on layer 1 (`R0338/1/f0619`), re-finished, and `./zn restack R0338` rebased layer 2 (`R0338/2/d0668`), whose `addressed during execution`, `trace skeleton` and `final-review-001` commits `./zn commit` had pushed after the layer's finish. `refs/zn/pushed/R0338/2/d0668` still named the finish commit, so restack refused the push of the rebased layer.

**How to apply:** confirm the tip is yours: `git reflog refs/remotes/origin/<layer>` lists each `update by push` from this repository, and the restack state (`<git dir>/zn-restack.state`) names that tip as the layer's `orig`. Then record it, `git update-ref refs/zn/pushed/<layer> <origin's tip>`, and run `./zn restack <R-id>` again: it pushes the rebased layer with a lease. If the reflog does not show your push, it is someone else's work: stop and ask. That `GitPush` should record the tip as `NotePushed` does is the engine's to fix.
