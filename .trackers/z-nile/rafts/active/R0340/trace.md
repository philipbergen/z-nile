# Trace: R0340

Commit: d1bd6f50f8fc74c667137cb4c2a4d017f6f0a2f1

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0618:P1: Capturing, preparing, bundling, approving, reworking, and closing tracker issues currently spawns physical git worktrees under `.worktree/` and requires separate GitHub pull-request round-trips before coding begins, inflating disk I/O, `fseventsd` load, and pre-coding cycle time. | .trackers/z-nile/issues/active/f0618/f0618.md:20-21, .trackers/z-nile/issues/active/f0618/f0618.md:30-37 | .trackers/z-nile/issues/active/f0618/check.sh:273-279 (AC1 through AC7 Go probes and staged_proof) | z-nile/go/internal/plumbing/stage.go:47-105, z-nile/go/internal/plumbing/pack.go:25-115, z-nile/go/internal/cmd/land/staged.go:31-110, z-nile/go/internal/cmd/dispatch/brokerland.go:19-70 |
| f0618:S1: Execute tracker-only transitions (`capture`, prepared `z-design` commits, `z-raft` bundling, `approve`, `rework`, and `close`) directly against the Git object database via `git hash-object`, `mktree`, `merge-tree --write-tree`, and `commit-tree` in under 150 ms with zero `.worktree/` checkout. | .trackers/z-nile/issues/active/f0618/f0618.md:27, .trackers/z-nile/issues/active/f0618/f0618.md:40-156, .trackers/z-nile/issues/active/f0618/f0618.md:231-274 | .trackers/z-nile/issues/active/f0618/check.sh:273-277 (AC1 pack-and-merge budget and AC2 through AC5 worktree-free transition suites) | z-nile/go/internal/gitx/plumbing.go:44-275, z-nile/go/internal/gitx/mergetree.go:22-119, z-nile/go/internal/plumbing/pack.go:25-145, z-nile/go/internal/cmd/closecmd/closecmd.go:146-227, z-nile/go/internal/cmd/approve/plumbing.go:25-170, z-nile/go/internal/cmd/land/staged.go:62-110 |
| f0618:S2: Allow validated prepared designs and raft bundles to land atomically via the tracker state broker without requiring separate GitHub pull-request merge round-trips before `zn ready`. | .trackers/z-nile/issues/active/f0618/f0618.md:28, .trackers/z-nile/issues/active/f0618/f0618.md:174-228 | .trackers/z-nile/issues/active/f0618/check.sh:278 (AC6 ac6_dispatch_test.go, ac6_broker_test.go, ac6_trackerstate_test.go) | z-nile/go/internal/publish/publish.go:79-142, z-nile/go/internal/cmd/dispatch/broker.go:16-95, z-nile/go/internal/cmd/dispatch/brokerland.go:19-70, z-nile/go/internal/cmd/stagegate/stagegate.go:146-320 |
| f0618:AC1: `internal/gitx` implements batched `HashObjectsEnv`, `BatchReadEnv`, batched `BuildTreeEnv` (`cat-file --batch` + `mktree --batch` + OID verification), `MergeTreeEnv`, `MergeTreeWithBaseEnv` (`git merge-tree --write-tree --merge-base=<base> --name-only -z`) and their one reader `ParseMergeTreeOutput` (an old Git's refusal is the actionable `git >= 2.38 required` error), `doctor.ParseGitVersion` with the 2.38 floor and `doctor`'s `prereq:git` check failing below it naming `SETUP.md`, and `internal/plumbing` implements the stage (`OpenStage` and `EnsureStage` writing the tracker root's generated `.luaurc` with absolute aliases, which is never packed, `EnsureStage` keeping staged files, `FindStage`, `PackStageCommit`, `MergeOntoMain`, `DropStage`), `ValidatePrepPaths` and `ValidatePrepEntries` (links, executable documents, deleted `<id>.md`/`check.sh`, `SKILL.md`/`graduated.tsv` and other items' files refused), completing a ten-file pack and its merge onto a moved main in under 150 ms at the median of five runs, with the same number of git processes (at most nine) for two files as for ten, and with zero working-tree, index or `HEAD` change and no worktree. | .trackers/z-nile/issues/active/f0618/f0618.md:40-156, .trackers/z-nile/issues/active/f0618/f0618.md:433, .trackers/z-nile/issues/active/f0618/f0618.md:450 | .trackers/z-nile/issues/active/f0618/check.sh:273 (ac1 runs TestF0618AC1_* in acceptance/ac1_gitx_plumbing_test.go plus gitx, publish, plumbing, doctor suites) | z-nile/go/internal/gitx/batch.go:19-106, z-nile/go/internal/gitx/plumbing.go:44-275, z-nile/go/internal/gitx/mergetree.go:22-119, z-nile/go/internal/cmd/doctor/doctor.go:28-67, z-nile/go/internal/plumbing/stage.go:47-215, z-nile/go/internal/plumbing/pack.go:25-145, z-nile/go/internal/plumbing/validate.go:25-95 |
| f0618:AC2: `zn close <id> --reason "<why>"` (without `--carry`) and `zn rework <id> --stage idea/design/code` execute directly from the main checkout through the batched Git plumbing AC1 pins with zero `.worktree/` directories created and zero main working-tree edits, while `zn close --carry` still refuses in the main checkout and every existing refusal and human-terminal guard holds. | .trackers/z-nile/issues/active/f0618/f0618.md:233-238, .trackers/z-nile/issues/active/f0618/f0618.md:434, .trackers/z-nile/issues/active/f0618/f0618.md:451 | .trackers/z-nile/issues/active/f0618/check.sh:274 (ac2 runs TestF0618AC2_* in acceptance/ac2_close_rework_test.go plus closecmd and rework suites) | z-nile/go/internal/cmd/closecmd/closecmd.go:70-74, z-nile/go/internal/cmd/closecmd/closecmd.go:146-227, z-nile/go/internal/publish/publish.go:344-415 |
| f0618:AC3: `zn approve <id>` (and `zn approve --apply <run>`) for `origin/main` designs executes directly via Git plumbing with zero `.worktree/.approve-<id>` checkout and brings a clean main checkout up so `zn approve <id> --check` passes at once; it persists failed or offline approvals in local ref `refs/zn/pending-approve/<id>`, which the queue shows as approved but not published, so `zn approve <id> --publish` publishes the exact recorded row and deletes the ref, `--publish` refuses once `origin/main`'s design changed and a plain `zn approve <id>` drops that stale ref and approves afresh; a design prepared only in its stage is refused, naming `./zn land --prep <id>`; every human-TTY/agent-marker refusal and active-raft top-layer approval behavior holds. | .trackers/z-nile/issues/active/f0618/f0618.md:239-247, .trackers/z-nile/issues/active/f0618/f0618.md:435, .trackers/z-nile/issues/active/f0618/f0618.md:452 | .trackers/z-nile/issues/active/f0618/check.sh:275 (ac3 runs TestF0618AC3_* in acceptance/ac3_approve_test.go plus approve suite) | z-nile/go/internal/cmd/approve/approve.go:120-210, z-nile/go/internal/cmd/approve/place.go:34-185, z-nile/go/internal/cmd/approve/plumbing.go:25-190, z-nile/go/internal/cmd/approve/gather.go:40-115 |
| f0618:AC4: Worktree-free capture (`zn new issue`, `zn stage <id>`, `zn idea <id>`, `zn guess <id> --stage`, `zn land --capture <id>`) executes against `.cache/plumbing/<id>/` + `refs/zn/stage/<id>` and lands atomically onto `origin/main` via `hash-object`, `mktree`, `merge-tree --write-tree`, and `commit-tree` (the plumbing AC1 pins) with zero `.worktree/capture-*` checkout and zero GitHub PR round-trip, under `CaptureScope`'s capture-completion rules (the stub's `idea: unchallenged -> challenged`, `risk:`, idea reviews/refutes and `guesses.md` while `origin/main` is unchallenged; afterwards only under an open idea rework; never `design:`; only `<id>`'s own folder, another issue's document refused by name), a dependency closed on `origin/main` (read from the merged tree) refused, an open idea rework's re-capture refused under a subject that does not name it and landed under one that does, a section edit after the challenge landed, each refusal through `zn land --capture` with its words, and a stage variable naming another item's stage refused. | .trackers/z-nile/issues/active/f0618/f0618.md:248-256, .trackers/z-nile/issues/active/f0618/f0618.md:436, .trackers/z-nile/issues/active/f0618/f0618.md:453 | .trackers/z-nile/issues/active/f0618/check.sh:276 (ac4 runs TestF0618AC4_* in acceptance/ac4_capture_test.go plus land, idea, guess, newcmd, stage suites) | z-nile/go/internal/cmd/newcmd/newcmd.go:100-230, z-nile/go/internal/cmd/stage/stage.go:22-115, z-nile/go/internal/cmd/idea/cmd.go:60-115, z-nile/go/internal/cmd/guess/guess.go:50-111, z-nile/go/internal/cmd/land/scope.go:60-210, z-nile/go/internal/cmd/land/staged.go:31-203 |
| f0618:AC5: Worktree-free `z-design` (the claim from the main checkout, `zn stage`, staged `zn check` past the `.cache/.git` sentinel and `zn promote-check` in a throwaway clone, `status prepared`, `zn land --prep <id>` over a concurrently advanced `origin/main`) and `z-raft` bundling (`zn new raft` reserving its id on `origin/main`, `zn fold`, `zn unfold`, `zn recombine` retiring the other raft, a multi-member `zn status <R-id> prepared` that needs a covering coherence review, `zn land --raft <R-id>`) operate with zero `.worktree/` checkout and land validated bundles atomically onto `origin/main` through the plumbing AC1 pins, while refusing non-tracker files, config files, other items' files, a skill's `SKILL.md`, an executable document, a removed `check.sh`, unruled open bullets, a staged spec naming a banned variable, a staged `check.sh` naming its own folder literally, missing coherence reviews, a member's document on a raft stage's disk, or merge conflicts, each leaving `origin/main` unchanged; `zn check-design` and `zn lessons --uncovered` read the staged item; a raft's members live in `refs/zn/stage/<R-id>`; and a staged spec of a game project loads its aliases through the generated `.luaurc` (the staged `zn check`/`zn promote-check` proof is `check.sh`'s `staged_proof`, G16). | .trackers/z-nile/issues/active/f0618/f0618.md:257-274, .trackers/z-nile/issues/active/f0618/f0618.md:437-438, .trackers/z-nile/issues/active/f0618/f0618.md:454 | .trackers/z-nile/issues/active/f0618/check.sh:277 (ac5 runs TestF0618AC5_* in acceptance/ac5_prep_raft_test.go, staged_proof, and plumbing, stage, status, land, fold, unfold, recombine, check, checkdesign, lessons suites) | z-nile/go/internal/cmd/stateutil/stage.go:20-215, z-nile/go/internal/cmd/status/status.go:175-260, z-nile/go/internal/cmd/check/staged.go:25-190, z-nile/go/internal/cmd/checkdesign/checkdesign.go:30-75, z-nile/go/internal/cmd/fold/fold.go:35-180, z-nile/go/internal/cmd/unfold/unfold.go:35-219, z-nile/go/internal/cmd/recombine/recombine.go:45-315, z-nile/go/internal/cmd/stagegate/stagegate.go:146-386, z-nile/lib/ac.sh:54-56 |
| f0618:AC6: Under `./zn dispatch`, `z-ticket`, `z-design`, `z-raft` and a design `zz-review` run in the main checkout with the item's stage and without creating `.worktree/` step checkouts (a retry keeps what the stage holds, and a nested review is filed into the stage); with `auto_merge = []` the step stops at the human gate (exit 4) naming `./zn land --prep <id>`, and a land inside a step with the broker variables unset is refused; a staged unruled open bullet stops at exit 3; a staged risky design is reviewed on the risky reviewer's model; the dispatcher's tracker state broker atomically validates and lands `kind: "prep"` and `kind: "raft"` commits onto `origin/main` without GitHub PR creation or `gh pr merge` round-trips before `zn ready` when `origin/main:.models.toml` `auto_merge` allows it, refuses (pinned on `brokerLand` itself) when `origin/main`'s `auto_merge` forbids it whatever the candidate says, on another run's token, a request for another item than the step's, a prep carrying a source file, another draft item or a ready item's `check.sh`, and a raft changing a member beyond its `raft:` line; and `vetMain` accepts broker-pushed SHAs and valid backlog `draft -> ready` preps of other items (`IsValidDraftToReadyPrep`, refusing such a move bundled with a source file, `.models.toml` or another item's file, or one already ready on its parent) while still tripping on code, config, already-prepared/active/done sequestered edits, and the run's own target moved to `design: ready` by any way but `brokerLand` (judged before the accept rules, so a document-only move trips too); a plain broker request refuses a commit that moves a backlog issue to `design: ready`. | .trackers/z-nile/issues/active/f0618/f0618.md:174-228, .trackers/z-nile/issues/active/f0618/f0618.md:439-441, .trackers/z-nile/issues/active/f0618/f0618.md:455 | .trackers/z-nile/issues/active/f0618/check.sh:278 (ac6 runs TestF0618AC6_* in acceptance/ac6_dispatch_test.go, acceptance/ac6_broker_test.go, acceptance/ac6_trackerstate_test.go plus trackerstate, dispatch, cmd/dispatch, publish suites) | z-nile/go/internal/cmd/dispatch/broker.go:16-95, z-nile/go/internal/cmd/dispatch/brokerland.go:19-70, z-nile/go/internal/cmd/dispatch/gitguard.go:65-165, z-nile/go/internal/cmd/dispatch/step.go:180-215, z-nile/go/internal/cmd/dispatch/step.go:345-404, z-nile/go/internal/cmd/dispatch/chain.go:40-150, z-nile/go/internal/dispatch/chain.go:50-130, z-nile/go/internal/dispatch/prompt.go:45-120, z-nile/go/internal/trackerstate/prep.go:14-88 |
| f0618:AC7: Active code-building layers (`zn ready`, `zn start`, `zn worktree <R-id>`, `zn finish`, `zn done`) retain isolated physical `.worktree/<R-id>` worktrees and Git tracker storage; all new and touched Go packages satisfy `zz-arch` Rule 2 (`gofmt`, `go vet`, stdlib-only/no-CGO, exported doc comments, `sigguard`, `TestLiveSpecsWatchEveryGoSource`, `TestNoGoSourceRecordsAnApproval`); `TestPort*` and twin-file `cmp` parity for every `c0594` golden and both shared case files pass; `z-nile/skills/{zz-rules,z-idea,z-design,z-raft,zz-arch}/SKILL.md` document worktree-free plumbing and atomic broker landing while `c0467`'s and `c0117`'s doc pins still pass; `SETUP.md` names Git `>= 2.38`; and the guard tables keep `.cache/plumbing` through the sweep, keep `ZN_STAGE_DIR`/`ZN_STAGE_ROOT` from specs and from Go fixtures (`gittest.isolated`), and allow the one `ac.sh` line. | .trackers/z-nile/issues/active/f0618/f0618.md:32-35, .trackers/z-nile/issues/active/f0618/f0618.md:425-430, .trackers/z-nile/issues/active/f0618/f0618.md:442, .trackers/z-nile/issues/active/f0618/f0618.md:456 | .trackers/z-nile/issues/active/f0618/check.sh:279 (ac7 runs TestF0618AC7_* in acceptance/ac7_hygiene_test.go plus non-goal suites, guards, gofmt, go vet, sigguard, c0594 twin cmp, TestPort*, and skill-doc pins) | z-nile/go/cmd/zn/commands.go:68, z-nile/go/cmd/zn/wave_b.go:29-56, z-nile/go/internal/gittest/gittest.go:32-39, z-nile/go/internal/testpool/types.go:40-58, z-nile/lib/scratch.sh:157, z-nile/tests/lib/cachepaths.luau:164-166, z-nile/tests/lib/fence.luau:107-108, z-nile/tests/lib/scratch.luau:30 |
| f0618:AC8: none | .trackers/z-nile/issues/active/f0618/f0618.md:458-459 (vacuous: ### Judged is none, not a criterion; ./zn trace derives a row from none) | .trackers/z-nile/issues/active/f0618/check.sh:281 (vacuous: ### Judged is none, so no judged check is owed; finish closes the 7 checked ACs) | z-nile/go/internal/plumbing/meta.go:1-14 (vacuous: ### Judged is none, so no separate source change is owed) |
| f0618:AC9: none | .trackers/z-nile/issues/active/f0618/f0618.md:461-462 (vacuous: ### Observed is none, not a criterion; ./zn trace derives a row from none) | .trackers/z-nile/issues/active/f0618/check.sh:281 (vacuous: ### Observed is none, so no observed check is owed; finish closes the 7 checked ACs) | z-nile/go/internal/plumbing/meta.go:1-14 (vacuous: ### Observed is none, so no separate source change is owed) |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | f0618:AC4, f0618:AC7 |
| z-nile/go/cmd/zn/commands_test.go | f0618:AC4, f0618:AC7 |
| z-nile/go/cmd/zn/wave_b.go | f0618:AC4, f0618:AC7 |
| z-nile/go/internal/cmd/approve/approve.go | f0618:S1, f0618:AC3 |
| z-nile/go/internal/cmd/approve/approve_test.go | f0618:AC3 |
| z-nile/go/internal/cmd/approve/gather.go | f0618:AC3 |
| z-nile/go/internal/cmd/approve/place.go | f0618:AC3 |
| z-nile/go/internal/cmd/approve/plumbing.go | f0618:S1, f0618:AC3 |
| z-nile/go/internal/cmd/check/check.go | f0618:AC5 |
| z-nile/go/internal/cmd/check/promotecheck.go | f0618:AC5 |
| z-nile/go/internal/cmd/check/staged.go | f0618:AC5 |
| z-nile/go/internal/cmd/check/staged_test.go | f0618:AC5 |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | f0618:AC5 |
| z-nile/go/internal/cmd/closecmd/closecmd.go | f0618:S1, f0618:AC2 |
| z-nile/go/internal/cmd/deliveryutil/checkpaths.go | f0618:AC5 |
| z-nile/go/internal/cmd/dispatch/broker.go | f0618:S2, f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/brokerland.go | f0618:P1, f0618:S2, f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/chain.go | f0618:S2, f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/cmd.go | f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/gate.go | f0618:S2, f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/gitguard.go | f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/guard_test.go | f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/run_test.go | f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/spend.go | f0618:S2, f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/spend_stage_test.go | f0618:AC6 |
| z-nile/go/internal/cmd/dispatch/step.go | f0618:AC6 |
| z-nile/go/internal/cmd/doctor/doctor.go | f0618:AC1, f0618:AC7 |
| z-nile/go/internal/cmd/fold/fold.go | f0618:S1, f0618:AC5 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | f0618:AC4, f0618:AC7 |
| z-nile/go/internal/cmd/guess/guess.go | f0618:AC4 |
| z-nile/go/internal/cmd/idea/cmd.go | f0618:S1, f0618:AC4 |
| z-nile/go/internal/cmd/idea/idea_test.go | f0618:AC4 |
| z-nile/go/internal/cmd/land/land.go | f0618:AC4, f0618:AC5 |
| z-nile/go/internal/cmd/land/scope.go | f0618:AC4 |
| z-nile/go/internal/cmd/land/staged.go | f0618:P1, f0618:S1, f0618:AC4, f0618:AC5, f0618:AC6 |
| z-nile/go/internal/cmd/model/autospend.go | f0618:AC6 |
| z-nile/go/internal/cmd/model/autospend_stage_test.go | f0618:AC6 |
| z-nile/go/internal/cmd/model/model.go | f0618:AC6 |
| z-nile/go/internal/cmd/model/modelguard_test.go | f0618:AC6 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | f0618:S1, f0618:AC4, f0618:AC5 |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go | f0618:AC4, f0618:AC5 |
| z-nile/go/internal/cmd/recombine/recombine.go | f0618:S1, f0618:AC5 |
| z-nile/go/internal/cmd/rework/rework.go | f0618:S1, f0618:AC2 |
| z-nile/go/internal/cmd/rework/rework_count_test.go | f0618:AC2 |
| z-nile/go/internal/cmd/stage/stage.go | f0618:AC1, f0618:AC4, f0618:AC5 |
| z-nile/go/internal/cmd/stagegate/stagegate.go | f0618:S2, f0618:AC5, f0618:AC6 |
| z-nile/go/internal/cmd/stateutil/provenance.go | f0618:AC3, f0618:AC5 |
| z-nile/go/internal/cmd/stateutil/render.go | f0618:AC4, f0618:AC5 |
| z-nile/go/internal/cmd/stateutil/stage.go | f0618:AC4, f0618:AC5 |
| z-nile/go/internal/cmd/status/status.go | f0618:AC5 |
| z-nile/go/internal/cmd/unfold/dead_test.go | f0618:AC5 |
| z-nile/go/internal/cmd/unfold/unfold.go | f0618:S1, f0618:AC5 |
| z-nile/go/internal/dispatch/chain.go | f0618:S2, f0618:AC6 |
| z-nile/go/internal/dispatch/prompt.go | f0618:AC6 |
| z-nile/go/internal/gittest/gittest.go | f0618:AC7 |
| z-nile/go/internal/gittest/gittest_test.go | f0618:AC7 |
| z-nile/go/internal/gitx/batch.go | f0618:S1, f0618:AC1 |
| z-nile/go/internal/gitx/mergetree.go | f0618:S1, f0618:AC1 |
| z-nile/go/internal/gitx/plumbing.go | f0618:S1, f0618:AC1 |
| z-nile/go/internal/plumbing/meta.go | f0618:AC1, f0618:AC8, f0618:AC9 |
| z-nile/go/internal/plumbing/pack.go | f0618:P1, f0618:S1, f0618:AC1 |
| z-nile/go/internal/plumbing/stage.go | f0618:P1, f0618:AC1 |
| z-nile/go/internal/plumbing/validate.go | f0618:AC1, f0618:AC5 |
| z-nile/go/internal/porttest/port_cases_run_test.go | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/port_golden_test.go | f0618:AC7 |
| z-nile/go/internal/porttest/stage_fix_test.go | f0618:AC5, f0618:AC6 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt | f0618:AC3, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt | f0618:AC3, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt | f0618:AC3, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__cap.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-ready.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__fails.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__files-a-review.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__flushes-a-run-row.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__nested-review.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__quota.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__rafting-gate.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__second-run-and-stop.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__unfilable-review.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-idea__refused.txt | f0618:AC4, f0618:AC7 |
| z-nile/go/internal/porttest/testdata/port/golden-work__takes-a-ready-raft.txt | f0618:AC6, f0618:AC7 |
| z-nile/go/internal/publish/guard.go | f0618:S2, f0618:AC5 |
| z-nile/go/internal/publish/publish.go | f0618:S2, f0618:AC2, f0618:AC6 |
| z-nile/go/internal/publish/publish_batch_test.go | f0618:AC1, f0618:AC2 |
| z-nile/go/internal/testpool/types.go | f0618:AC7 |
| z-nile/go/internal/trackerstate/prep.go | f0618:AC6 |
| z-nile/go/internal/trackerstate/trackerstate.go | f0618:AC6 |
| z-nile/lib/ac.sh | f0618:AC5, f0618:AC7 |
| z-nile/lib/scratch.sh | f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-approve__apply.txt | f0618:AC3, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-approve__publish.txt | f0618:AC3, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-approve__records.txt | f0618:AC3, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__cap.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-ready.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__fails.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__files-a-review.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__flushes-a-run-row.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__nested-review.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__other-review-modes.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__questions.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__quota.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__rafting-gate.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__second-run-and-stop.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__tripwire.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-dispatch__unfilable-review.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-idea__refused.txt | f0618:AC4, f0618:AC7 |
| z-nile/tests/acceptance/c0594/golden-work__takes-a-ready-raft.txt | f0618:AC6, f0618:AC7 |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go | f0618:AC6, f0618:AC7 |
| z-nile/tests/lib/cachepaths.luau | f0618:AC7 |
| z-nile/tests/lib/fence.luau | f0618:AC7 |
| z-nile/tests/lib/scratch.luau | f0618:AC7 |
