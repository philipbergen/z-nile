# Trace: R0352

Commit: ad2ad5b0a5c6f15f6db894fe280112bac28555e2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0248:P1: A raft is delivered today as one branch and one PR, however many issues it holds, so a reviewer, a revert and a failure all see the whole raft at once. The general model should be a **stacked PR set**: one layer per issue of the raft (a branch and a PR each), layer 1 on `main`, layer N on layer N-1, in the raft's Order (depends_on, then id). Each layer carries its issue's change, specs, spend and review; each is reviewed and gated on its own diff; layers merge bottom-up, each retargeted to `main` as the one below merges. A one-issue raft is a stack of one, so the model is general, not an exception. Streams (zz-execute Phase 2B) may still build a layer. |  |  |  |
| c0248:P2: What should happen: zz-rules, zz-execute, z-run, `./zn start`/`done`, the prompt template and the raft template say it. The raft's own PR record (Theme, Order) names the stack; `done` moves an issue to `done/` in its own layer; a red or blocked layer stops the layers above it and not the ones below. |  |  |  |
| c0248:P3: Part of the z-nile vision (z-nile/README.md, section How it should work). Layer 1 of the vision raft, which is itself delivered as a stacked PR set, c0248 to c0254 in that order. The README edit in `.worktree/docs-znile-vision` rides in this layer. |  |  |  |
| c0248:P4: User (2026-11-07): "I want a model where a raft of multiple tickets is deliveered as a PR stack and where each ticket is worked on to completion before the next can be picked up and if we can stay in teh same worker for it all so that context remains that would be great." |  |  |  |
| c0248:P5: Added by the user (2026-11-07): **each ticket is worked to completion before the next one in the raft is picked up.** Its layer is built, reviewed, full-force reviewed (c0262) and green before the next layer starts. Design settles whether "completion" means merged or ready on top of the layer below. **One worker carries every layer of the raft** (c0253), so its context remains from the first ticket to the last. |  |  |  |
| c0248:S1: Layer branch name `R0010-<n>-<issue-slug>`, base = the layer below. |  |  |  |
| c0248:S2: Reuse the Phase 2B workstream worktrees as the way a layer is built. |  |  |  |
| c0248:S3: Record the stack's layer-to-PR map in the raft folder. |  |  |  |
| c0248:AC1: a `risk: risky` layer with no review in its issue folder is incomplete; non-risky (`easy`/`normal`) layers need no per-layer review. |  |  |  |
| c0248:AC2: missing `Verdict:`, unanswered finding, missing `consequences:`, deferred high, and raft-only ruling fail; issue-doc ruling passes. |  |  |  |
| c0248:AC3: currency checks `Commit:`/`Patch:`, refute fixed-only carry, and missing stamp fails closed. |  |  |  |
| c0248:AC4: `./zn commit` stamps layer reviews/refutes and refuses untrue stamps, bad `Inputs:`, deletion/rename; local `done/` is not landed. |  |  |  |
| c0248:AC5: `./zn start` and `./zn done` gate `risk: risky` layers, allow clean restack without new review, and land full bind. |  |  |  |
| c0248:AC6: `./zn done <R> --through <issue>` lands prefix with its own `final-review-NNN.md` and `trace-NNN.md`, keeps raft active, scopes members and skips `RC1+`. |  |  |  |
| c0248:AC7: `./zn done --through` refuses non-member, already-landed, wrong HEAD, and incomplete `risk: risky` layer. |  |  |  |
| c0248:AC8: layer above a landing is judged against its fork with no restack; `./zn stack` shows `landed` and `complete`. |  |  |  |
| c0248:AC9: after early landing, `./zn stop` and `./zn ready` keep landed members in `done/` and `./zn start` resumes above them. |  |  |  |
| c0248:AC10: `./zn dispatch zz-review --mode code` files stamped review in risky issue folder and `--mode final --through` files `final-review-NNN.md` and `trace-NNN.md`. |  |  |  |
| c0248:AC11: `./zn ready` writes `layers: reviewed` and unmarked rafts refuse `--through`. |  |  |  |
| c0248:AC12: PR body names Theme, Order, and Stack table; failed `gh pr edit` only warns. |  |  |  |
| c0248:AC13: `zz-execute`, `zz-rules`, `zz-review`, `z-work`, prompt template and raft template say the Go-era risky-only stacked delivery rules. |  |  |  |
| c0248:AC14: README Stacked delivery, Roadmap row, and `R0352` placement are updated with no `bottom-up` or R-vision sentences. |  |  |  |
| c0248:AC15: surviving fast stack/trace specs still pass. |  |  |  |
| c0248:AC16: `./zn work next` reviews finished `risk: risky` layer before next start, skips normal layer review, skips landed layers, and names `trace-NNN.md`. |  |  |  |
| c0248:AC17: Go unit tests for `internal/completion` pass. |  |  |  |
| c0248:AC18: None. |  |  |  |
| c0248:AC19: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go |  |
| z-nile/go/internal/cmd/commit/commit.go |  |
| z-nile/go/internal/cmd/commit/layer_review_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/derivedspend.go |  |
| z-nile/go/internal/cmd/deliveryutil/derivedspend_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go |  |
| z-nile/go/internal/cmd/deliveryutil/prbody.go |  |
| z-nile/go/internal/cmd/deliveryutil/prbody_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/deliveryutil/session_model.go |  |
| z-nile/go/internal/cmd/dispatch/cmd.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/done/bound.go |  |
| z-nile/go/internal/cmd/done/done.go |  |
| z-nile/go/internal/cmd/done/partial_review_test.go |  |
| z-nile/go/internal/cmd/finish/finish.go |  |
| z-nile/go/internal/cmd/guardutil/layergit.go |  |
| z-nile/go/internal/cmd/guardutil/layergit_risk_test.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
| z-nile/go/internal/cmd/query/find.go |  |
| z-nile/go/internal/cmd/query/rounds.go |  |
| z-nile/go/internal/cmd/ready/ready.go |  |
| z-nile/go/internal/cmd/restack/restack.go |  |
| z-nile/go/internal/cmd/specs/specs.go |  |
| z-nile/go/internal/cmd/specs/specs_test.go |  |
| z-nile/go/internal/cmd/stack/stack.go |  |
| z-nile/go/internal/cmd/start/start.go |  |
| z-nile/go/internal/cmd/stateutil/mergerecords.go |  |
| z-nile/go/internal/cmd/stateutil/stophelper.go |  |
| z-nile/go/internal/cmd/trace/trace.go |  |
| z-nile/go/internal/cmd/trace/trace_file_test.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/hot_parity_test.go |  |
| z-nile/go/internal/cmd/work/work.go |  |
| z-nile/go/internal/cmd/work/work_test.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/completion/completion.go |  |
| z-nile/go/internal/completion/completion_test.go |  |
| z-nile/go/internal/dispatch/dispatch_test.go |  |
| z-nile/go/internal/dispatch/filing.go |  |
| z-nile/go/internal/dispatch/prompt.go |  |
| z-nile/go/internal/dispatch/steps.go |  |
| z-nile/go/internal/porttest/port_cases_run_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__unfilable-review.txt |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/trackerindex/query.go |  |
| z-nile/lib/ac.sh |  |
| z-nile/tests/lib/cachepaths.luau |  |
| z-nile/tests/lib/scratch.luau |  |
