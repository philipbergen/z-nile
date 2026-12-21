# Trace: R0352

Commit: 6fbe78aa36e9e8e3928b6750a8dbbddea57d7cae

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0248:P1: A raft is delivered today as one branch and one PR, however many issues it holds, so a reviewer, a revert and a failure all see the whole raft at once. The general model should be a **stacked PR set**: one layer per issue of the raft (a branch and a PR each), layer 1 on `main`, layer N on layer N-1, in the raft's Order (depends_on, then id). Each layer carries its issue's change, specs, spend and review; each is reviewed and gated on its own diff; layers merge bottom-up, each retargeted to `main` as the one below merges. A one-issue raft is a stack of one, so the model is general, not an exception. Streams (zz-execute Phase 2B) may still build a layer. | .trackers/z-nile/issues/active/c0248/c0248.md:77-102 | .trackers/z-nile/issues/active/c0248/check.sh:46 | z-nile/go/internal/cmd/done/done.go:88 |
| c0248:P2: What should happen: zz-rules, zz-execute, z-run, `./zn start`/`done`, the prompt template and the raft template say it. The raft's own PR record (Theme, Order) names the stack; `done` moves an issue to `done/` in its own layer; a red or blocked layer stops the layers above it and not the ones below. | .trackers/z-nile/issues/active/c0248/c0248.md:194-203 | .trackers/z-nile/issues/active/c0248/check.sh:74 | z-nile/go/internal/cmd/deliveryutil/prbody.go:18 |
| c0248:P3: Part of the z-nile vision (z-nile/README.md, section How it should work). Layer 1 of the vision raft, which is itself delivered as a stacked PR set, c0248 to c0254 in that order. The README edit in `.worktree/docs-znile-vision` rides in this layer. | .trackers/z-nile/issues/active/c0248/c0248.md:53-57 | .trackers/z-nile/issues/active/c0248/check.sh:76 | z-nile/go/internal/completion/completion.go:55 |
| c0248:P4: User (2026-11-07): "I want a model where a raft of multiple tickets is deliveered as a PR stack and where each ticket is worked on to completion before the next can be picked up and if we can stay in teh same worker for it all so that context remains that would be great." | .trackers/z-nile/issues/active/c0248/c0248.md:83-102 | .trackers/z-nile/issues/active/c0248/check.sh:46 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:222 |
| c0248:P5: Added by the user (2026-11-07): **each ticket is worked to completion before the next one in the raft is picked up.** Its layer is built, reviewed, full-force reviewed (c0262) and green before the next layer starts. Design settles whether "completion" means merged or ready on top of the layer below. **One worker carries every layer of the raft** (c0253), so its context remains from the first ticket to the last. | .trackers/z-nile/issues/active/c0248/c0248.md:83-102 | .trackers/z-nile/issues/active/c0248/check.sh:95 | z-nile/go/internal/cmd/work/work.go:559 |
| c0248:S1: Layer branch name `R0010-<n>-<issue-slug>`, base = the layer below. | .trackers/z-nile/issues/active/c0248/c0248.md:73 | .trackers/z-nile/issues/active/c0248/check.sh:46 | z-nile/go/internal/cmd/guardutil/layergit.go:845 |
| c0248:S2: Reuse the Phase 2B workstream worktrees as the way a layer is built. | .trackers/z-nile/issues/active/c0248/c0248.md:73 | .trackers/z-nile/issues/active/c0248/check.sh:74 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:222 |
| c0248:S3: Record the stack's layer-to-PR map in the raft folder. | .trackers/z-nile/issues/active/c0248/c0248.md:73 | .trackers/z-nile/issues/active/c0248/check.sh:70 | z-nile/go/internal/cmd/deliveryutil/prbody.go:18 |
| c0248:AC1: a `risk: risky` layer with no review in its issue folder is incomplete; non-risky (`easy`/`normal`) layers need no per-layer review. | .trackers/z-nile/issues/active/c0248/c0248.md:176-178 | .trackers/z-nile/issues/active/c0248/check.sh:33 | z-nile/go/internal/completion/completion.go:55 |
| c0248:AC2: missing `Verdict:`, unanswered finding, missing `consequences:`, deferred high, and raft-only ruling fail; issue-doc ruling passes. | .trackers/z-nile/issues/active/c0248/c0248.md:179-180 | .trackers/z-nile/issues/active/c0248/check.sh:36 | z-nile/go/internal/completion/completion.go:60 |
| c0248:AC3: currency checks `Commit:`/`Patch:`, refute fixed-only carry, and missing stamp fails closed. | .trackers/z-nile/issues/active/c0248/c0248.md:181-183 | .trackers/z-nile/issues/active/c0248/check.sh:39 | z-nile/go/internal/completion/completion.go:143 |
| c0248:AC4: `./zn commit` stamps layer reviews/refutes and refuses untrue stamps, bad `Inputs:`, deletion/rename; local `done/` is not landed. | .trackers/z-nile/issues/active/c0248/c0248.md:184-190 | .trackers/z-nile/issues/active/c0248/check.sh:42 | z-nile/go/internal/cmd/commit/commit.go:146 |
| c0248:AC5: `./zn start` and `./zn done` gate `risk: risky` layers, allow clean restack without new review, and land full bind. | .trackers/z-nile/issues/active/c0248/c0248.md:191 | .trackers/z-nile/issues/active/c0248/check.sh:46 | z-nile/go/internal/cmd/done/done.go:295 |
| c0248:AC6: `./zn done <R> --through <issue>` lands prefix with its own `final-review-NNN.md` and `trace-NNN.md`, keeps raft active, scopes members and skips `RC1+`. | .trackers/z-nile/issues/active/c0248/c0248.md:194-196 | .trackers/z-nile/issues/active/c0248/check.sh:49 | z-nile/go/internal/cmd/done/done.go:186 |
| c0248:AC7: `./zn done --through` refuses non-member, already-landed, wrong HEAD, and incomplete `risk: risky` layer. | .trackers/z-nile/issues/active/c0248/c0248.md:194 | .trackers/z-nile/issues/active/c0248/check.sh:52 | z-nile/go/internal/completion/completion.go:184 |
| c0248:AC8: layer above a landing is judged against its fork with no restack; `./zn stack` shows `landed` and `complete`. | .trackers/z-nile/issues/active/c0248/c0248.md:191 | .trackers/z-nile/issues/active/c0248/check.sh:55 | z-nile/go/internal/cmd/guardutil/layergit.go:768 |
| c0248:AC9: after early landing, `./zn stop` and `./zn ready` keep landed members in `done/` and `./zn start` resumes above them. | .trackers/z-nile/issues/active/c0248/c0248.md:198 | .trackers/z-nile/issues/active/c0248/check.sh:58 | z-nile/go/internal/cmd/stateutil/stophelper.go:449 |
| c0248:AC10: `./zn dispatch zz-review --mode code` files stamped review in risky issue folder and `--mode final --through` files `final-review-NNN.md` and `trace-NNN.md`. | .trackers/z-nile/issues/active/c0248/c0248.md:199-200 | .trackers/z-nile/issues/active/c0248/check.sh:62 | z-nile/go/internal/cmd/dispatch/step.go:1007 |
| c0248:AC11: `./zn ready` writes `layers: reviewed` and unmarked rafts refuse `--through`. | .trackers/z-nile/issues/active/c0248/c0248.md:192-193 | .trackers/z-nile/issues/active/c0248/check.sh:67 | z-nile/go/internal/cmd/ready/ready.go:297 |
| c0248:AC12: PR body names Theme, Order, and Stack table; failed `gh pr edit` only warns. | .trackers/z-nile/issues/active/c0248/c0248.md:202 | .trackers/z-nile/issues/active/c0248/check.sh:70 | z-nile/go/internal/cmd/deliveryutil/prbody.go:18 |
| c0248:AC13: `zz-execute`, `zz-rules`, `zz-review`, `z-work`, prompt template and raft template say the Go-era risky-only stacked delivery rules. | .trackers/z-nile/issues/active/c0248/c0248.md:221 | .trackers/z-nile/issues/active/c0248/check.sh:74 | z-nile/go/internal/cmd/work/work.go:559 |
| c0248:AC14: README Stacked delivery, Roadmap row, and `R0352` placement are updated with no `bottom-up` or R-vision sentences. | .trackers/z-nile/issues/active/c0248/c0248.md:221 | .trackers/z-nile/issues/active/c0248/check.sh:76 | z-nile/go/internal/completion/completion.go:55 |
| c0248:AC15: surviving fast stack/trace specs still pass. | .trackers/z-nile/issues/active/c0248/c0248.md:294 | .trackers/z-nile/issues/active/c0248/check.sh:93 | z-nile/go/internal/cmd/trace/trace.go:403 |
| c0248:AC16: `./zn work next` reviews finished `risk: risky` layer before next start, skips normal layer review, skips landed layers, and names `trace-NNN.md`. | .trackers/z-nile/issues/active/c0248/c0248.md:201 | .trackers/z-nile/issues/active/c0248/check.sh:95 | z-nile/go/internal/cmd/work/workread.go:419 |
| c0248:AC17: Go unit tests for `internal/completion` pass. | .trackers/z-nile/issues/active/c0248/c0248.md:103-173 | .trackers/z-nile/issues/active/c0248/check.sh:99 | z-nile/go/internal/completion/completion_test.go:11 |
| c0248:AC18: None. | .trackers/z-nile/issues/active/c0248/c0248.md:353 | .trackers/z-nile/issues/active/c0248/check.sh:99 | z-nile/go/internal/completion/completion.go:55 |
| c0248:AC19: None. | .trackers/z-nile/issues/active/c0248/c0248.md:356 | .trackers/z-nile/issues/active/c0248/check.sh:99 | z-nile/go/internal/completion/completion.go:55 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/check/promotecheck.go | c0248:AC6 |
| z-nile/go/internal/cmd/commit/commit.go | c0248:AC4 |
| z-nile/go/internal/cmd/commit/layer_review_test.go | c0248:AC3, c0248:AC4 |
| z-nile/go/internal/cmd/deliveryutil/derivedspend.go | c0248:AC6, c0248:AC8 |
| z-nile/go/internal/cmd/deliveryutil/derivedspend_test.go | c0248:AC6, c0248:AC8 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | c0248:AC5, c0248:AC8, c0248:AC9 |
| z-nile/go/internal/cmd/deliveryutil/prbody.go | c0248:AC12 |
| z-nile/go/internal/cmd/deliveryutil/prbody_test.go | c0248:AC12 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0248:AC6, c0248:AC9 |
| z-nile/go/internal/cmd/deliveryutil/session_model.go | c0248:AC4 |
| z-nile/go/internal/cmd/dispatch/cmd.go | c0248:AC10 |
| z-nile/go/internal/cmd/dispatch/step.go | c0248:AC10 |
| z-nile/go/internal/cmd/done/bound.go | c0248:AC6 |
| z-nile/go/internal/cmd/done/done.go | c0248:AC5, c0248:AC6, c0248:AC7, c0248:AC8, c0248:AC11, c0248:AC12 |
| z-nile/go/internal/cmd/done/partial_review_test.go | c0248:AC6, c0248:AC7, c0248:AC11 |
| z-nile/go/internal/cmd/finish/finish.go | c0248:AC12 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0248:AC1, c0248:AC2, c0248:AC3, c0248:AC4, c0248:AC5, c0248:AC8, c0248:AC11 |
| z-nile/go/internal/cmd/guardutil/layergit_risk_test.go | c0248:AC1, c0248:AC2, c0248:AC5 |
| z-nile/go/internal/cmd/guardutil/models.go | c0248:AC10 |
| z-nile/go/internal/cmd/query/find.go | c0248:AC6 |
| z-nile/go/internal/cmd/query/rounds.go | c0248:AC1, c0248:AC6, c0248:AC10 |
| z-nile/go/internal/cmd/ready/ready.go | c0248:AC9, c0248:AC11 |
| z-nile/go/internal/cmd/restack/restack.go | c0248:AC5, c0248:AC8, c0248:AC12 |
| z-nile/go/internal/cmd/specs/specs.go | c0248:AC1, c0248:AC5, c0248:AC10, c0248:AC16 |
| z-nile/go/internal/cmd/specs/specs_test.go | c0248:AC1, c0248:AC5, c0248:AC10, c0248:AC16 |
| z-nile/go/internal/cmd/stack/stack.go | c0248:AC8 |
| z-nile/go/internal/cmd/start/start.go | c0248:AC5, c0248:AC12 |
| z-nile/go/internal/cmd/stateutil/mergerecords.go | c0248:AC8 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0248:AC9 |
| z-nile/go/internal/cmd/trace/trace.go | c0248:AC6, c0248:AC8, c0248:AC10, c0248:AC11, c0248:AC15 |
| z-nile/go/internal/cmd/trace/trace_file_test.go | c0248:AC10, c0248:AC11 |
| z-nile/go/internal/cmd/work/hot.go | c0248:AC16 |
| z-nile/go/internal/cmd/work/hot_parity_test.go | c0248:AC16 |
| z-nile/go/internal/cmd/work/work.go | c0248:AC13, c0248:AC16 |
| z-nile/go/internal/cmd/work/work_test.go | c0248:AC6, c0248:AC16 |
| z-nile/go/internal/cmd/work/workread.go | c0248:AC6, c0248:AC16 |
| z-nile/go/internal/completion/completion.go | c0248:AC1, c0248:AC2, c0248:AC3, c0248:AC6, c0248:AC7, c0248:AC12, c0248:AC17 |
| z-nile/go/internal/completion/completion_test.go | c0248:AC17 |
| z-nile/go/internal/dispatch/dispatch_test.go | c0248:AC10 |
| z-nile/go/internal/dispatch/filing.go | c0248:AC10 |
| z-nile/go/internal/dispatch/prompt.go | c0248:AC10 |
| z-nile/go/internal/dispatch/steps.go | c0248:AC10 |
| z-nile/go/internal/porttest/port_cases_run_test.go | c0248:AC10 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | c0248:AC10 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__refused.txt | c0248:AC10 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__unfilable-review.txt | c0248:AC10 |
| z-nile/go/internal/publish/guard.go | c0248:AC11 |
| z-nile/go/internal/trackerindex/query.go | c0248:AC16 |
| z-nile/lib/ac.sh | c0248:AC6 |
| z-nile/tests/lib/cachepaths.luau | c0248:AC1, c0248:AC5, c0248:AC10, c0248:AC16 |
| z-nile/tests/lib/scratch.luau | c0248:AC16 |
