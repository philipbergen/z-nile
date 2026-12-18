# Trace: R0340

Commit: a75639bb71284b412e8c1e0e7797b3650bd9a4e5

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0618:P1: Capturing, preparing, bundling, approving, reworking, and closing tracker issues currently spawns physical git worktrees under `.worktree/` and requires separate GitHub pull-request round-trips before coding begins, inflating disk I/O, `fseventsd` load, and pre-coding cycle time. |  |  |  |
| f0618:S1: Execute tracker-only transitions (`capture`, prepared `z-design` commits, `z-raft` bundling, `approve`, `rework`, and `close`) directly against the Git object database via `git hash-object`, `mktree`, `merge-tree --write-tree`, and `commit-tree` in under 150 ms with zero `.worktree/` checkout. |  |  |  |
| f0618:S2: Allow validated prepared designs and raft bundles to land atomically via the tracker state broker without requiring separate GitHub pull-request merge round-trips before `zn ready`. |  |  |  |
| f0618:AC1: `internal/gitx` implements batched `HashObjectsEnv`, `BatchReadEnv`, batched `BuildTreeEnv` (`cat-file --batch` + `mktree --batch` + OID verification), `MergeTreeEnv`, `MergeTreeWithBaseEnv` (`git merge-tree --write-tree --merge-base=<base> --name-only -z`) and their one reader `ParseMergeTreeOutput` (an old Git's refusal is the actionable `git >= 2.38 required` error), `doctor.ParseGitVersion` with the 2.38 floor and `doctor`'s `prereq:git` check failing below it naming `SETUP.md`, and `internal/plumbing` implements the stage (`OpenStage` and `EnsureStage` writing the tracker root's generated `.luaurc` with absolute aliases, which is never packed, `EnsureStage` keeping staged files, `FindStage`, `PackStageCommit`, `MergeOntoMain`, `DropStage`), `ValidatePrepPaths` and `ValidatePrepEntries` (links, executable documents, deleted `<id>.md`/`check.sh`, `SKILL.md`/`graduated.tsv` and other items' files refused), completing a ten-file pack and its merge onto a moved main in under 150 ms at the median of five runs, with the same number of git processes (at most nine) for two files as for ten, and with zero working-tree, index or `HEAD` change and no worktree. |  |  |  |
| f0618:AC2: `zn close <id> --reason "<why>"` (without `--carry`) and `zn rework <id> --stage idea/design/code` execute directly from the main checkout through the batched Git plumbing AC1 pins with zero `.worktree/` directories created and zero main working-tree edits, while `zn close --carry` still refuses in the main checkout and every existing refusal and human-terminal guard holds. |  |  |  |
| f0618:AC3: `zn approve <id>` (and `zn approve --apply <run>`) for `origin/main` designs executes directly via Git plumbing with zero `.worktree/.approve-<id>` checkout and brings a clean main checkout up so `zn approve <id> --check` passes at once; it persists failed or offline approvals in local ref `refs/zn/pending-approve/<id>`, which the queue shows as approved but not published, so `zn approve <id> --publish` publishes the exact recorded row and deletes the ref, `--publish` refuses once `origin/main`'s design changed and a plain `zn approve <id>` drops that stale ref and approves afresh; a design prepared only in its stage is refused, naming `./zn land --prep <id>`; every human-TTY/agent-marker refusal and active-raft top-layer approval behavior holds. |  |  |  |
| f0618:AC4: Worktree-free capture (`zn new issue`, `zn stage <id>`, `zn idea <id>`, `zn guess <id> --stage`, `zn land --capture <id>`) executes against `.cache/plumbing/<id>/` + `refs/zn/stage/<id>` and lands atomically onto `origin/main` via `hash-object`, `mktree`, `merge-tree --write-tree`, and `commit-tree` (the plumbing AC1 pins) with zero `.worktree/capture-*` checkout and zero GitHub PR round-trip, under `CaptureScope`'s capture-completion rules (the stub's `idea: unchallenged -> challenged`, `risk:`, idea reviews/refutes and `guesses.md` while `origin/main` is unchallenged; afterwards only under an open idea rework; never `design:`; only `<id>`'s own folder, another issue's document refused by name), a dependency closed on `origin/main` (read from the merged tree) refused, an open idea rework's re-capture refused under a subject that does not name it and landed under one that does, a section edit after the challenge landed, each refusal through `zn land --capture` with its words, and a stage variable naming another item's stage refused. |  |  |  |
| f0618:AC5: Worktree-free `z-design` (the claim from the main checkout, `zn stage`, staged `zn check` past the `.cache/.git` sentinel and `zn promote-check` in a throwaway clone, `status prepared`, `zn land --prep <id>` over a concurrently advanced `origin/main`) and `z-raft` bundling (`zn new raft` reserving its id on `origin/main`, `zn fold`, `zn unfold`, `zn recombine` retiring the other raft, a multi-member `zn status <R-id> prepared` that needs a covering coherence review, `zn land --raft <R-id>`) operate with zero `.worktree/` checkout and land validated bundles atomically onto `origin/main` through the plumbing AC1 pins, while refusing non-tracker files, config files, other items' files, a skill's `SKILL.md`, an executable document, a removed `check.sh`, unruled open bullets, a staged spec naming a banned variable, a staged `check.sh` naming its own folder literally, missing coherence reviews, a member's document on a raft stage's disk, or merge conflicts, each leaving `origin/main` unchanged; `zn check-design` and `zn lessons --uncovered` read the staged item; a raft's members live in `refs/zn/stage/<R-id>`; and a staged spec of a game project loads its aliases through the generated `.luaurc` (the staged `zn check`/`zn promote-check` proof is `check.sh`'s `staged_proof`, G16). |  |  |  |
| f0618:AC6: Under `./zn dispatch`, `z-ticket`, `z-design`, `z-raft` and a design `zz-review` run in the main checkout with the item's stage and without creating `.worktree/` step checkouts (a retry keeps what the stage holds, and a nested review is filed into the stage); with `auto_merge = []` the step stops at the human gate (exit 4) naming `./zn land --prep <id>`, and a land inside a step with the broker variables unset is refused; a staged unruled open bullet stops at exit 3; a staged risky design is reviewed on the risky reviewer's model; the dispatcher's tracker state broker atomically validates and lands `kind: "prep"` and `kind: "raft"` commits onto `origin/main` without GitHub PR creation or `gh pr merge` round-trips before `zn ready` when `origin/main:.models.toml` `auto_merge` allows it, refuses (pinned on `brokerLand` itself) when `origin/main`'s `auto_merge` forbids it whatever the candidate says, on another run's token, a request for another item than the step's, a prep carrying a source file, another draft item or a ready item's `check.sh`, and a raft changing a member beyond its `raft:` line; and `vetMain` accepts broker-pushed SHAs and valid backlog `draft -> ready` preps of other items (`IsValidDraftToReadyPrep`, refusing such a move bundled with a source file, `.models.toml` or another item's file, or one already ready on its parent) while still tripping on code, config, already-prepared/active/done sequestered edits, and the run's own target moved to `design: ready` by any way but `brokerLand` (judged before the accept rules, so a document-only move trips too); a plain broker request refuses a commit that moves a backlog issue to `design: ready`. |  |  |  |
| f0618:AC7: Active code-building layers (`zn ready`, `zn start`, `zn worktree <R-id>`, `zn finish`, `zn done`) retain isolated physical `.worktree/<R-id>` worktrees and Git tracker storage; all new and touched Go packages satisfy `zz-arch` Rule 2 (`gofmt`, `go vet`, stdlib-only/no-CGO, exported doc comments, `sigguard`, `TestLiveSpecsWatchEveryGoSource`, `TestNoGoSourceRecordsAnApproval`); `TestPort*` and twin-file `cmp` parity for every `c0594` golden and both shared case files pass; `z-nile/skills/{zz-rules,z-idea,z-design,z-raft,zz-arch}/SKILL.md` document worktree-free plumbing and atomic broker landing while `c0467`'s and `c0117`'s doc pins still pass; `SETUP.md` names Git `>= 2.38`; and the guard tables keep `.cache/plumbing` through the sweep, keep `ZN_STAGE_DIR`/`ZN_STAGE_ROOT` from specs and from Go fixtures (`gittest.isolated`), and allow the one `ac.sh` line. |  |  |  |
| f0618:AC8: none |  |  |  |
| f0618:AC9: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/wave_b.go |  |
| z-nile/go/internal/cmd/approve/approve.go |  |
| z-nile/go/internal/cmd/approve/approve_test.go |  |
| z-nile/go/internal/cmd/approve/gather.go |  |
| z-nile/go/internal/cmd/approve/place.go |  |
| z-nile/go/internal/cmd/approve/plumbing.go |  |
| z-nile/go/internal/cmd/check/check.go |  |
| z-nile/go/internal/cmd/check/promotecheck.go |  |
| z-nile/go/internal/cmd/check/staged.go |  |
| z-nile/go/internal/cmd/check/staged_test.go |  |
| z-nile/go/internal/cmd/checkdesign/checkdesign.go |  |
| z-nile/go/internal/cmd/closecmd/closecmd.go |  |
| z-nile/go/internal/cmd/deliveryutil/checkpaths.go |  |
| z-nile/go/internal/cmd/dispatch/broker.go |  |
| z-nile/go/internal/cmd/dispatch/brokerland.go |  |
| z-nile/go/internal/cmd/dispatch/chain.go |  |
| z-nile/go/internal/cmd/dispatch/cmd.go |  |
| z-nile/go/internal/cmd/dispatch/gate.go |  |
| z-nile/go/internal/cmd/dispatch/gitguard.go |  |
| z-nile/go/internal/cmd/dispatch/guard_test.go |  |
| z-nile/go/internal/cmd/dispatch/run_test.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/doctor/doctor.go |  |
| z-nile/go/internal/cmd/fold/fold.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/guess/guess.go |  |
| z-nile/go/internal/cmd/idea/cmd.go |  |
| z-nile/go/internal/cmd/idea/idea_test.go |  |
| z-nile/go/internal/cmd/land/land.go |  |
| z-nile/go/internal/cmd/land/scope.go |  |
| z-nile/go/internal/cmd/land/staged.go |  |
| z-nile/go/internal/cmd/newcmd/newcmd.go |  |
| z-nile/go/internal/cmd/newcmd/newcmd_test.go |  |
| z-nile/go/internal/cmd/recombine/recombine.go |  |
| z-nile/go/internal/cmd/stage/stage.go |  |
| z-nile/go/internal/cmd/stagegate/stagegate.go |  |
| z-nile/go/internal/cmd/stateutil/provenance.go |  |
| z-nile/go/internal/cmd/stateutil/render.go |  |
| z-nile/go/internal/cmd/stateutil/stage.go |  |
| z-nile/go/internal/cmd/status/status.go |  |
| z-nile/go/internal/cmd/unfold/unfold.go |  |
| z-nile/go/internal/dispatch/chain.go |  |
| z-nile/go/internal/dispatch/prompt.go |  |
| z-nile/go/internal/gittest/gittest.go |  |
| z-nile/go/internal/gittest/gittest_test.go |  |
| z-nile/go/internal/gitx/batch.go |  |
| z-nile/go/internal/gitx/mergetree.go |  |
| z-nile/go/internal/gitx/plumbing.go |  |
| z-nile/go/internal/plumbing/meta.go |  |
| z-nile/go/internal/plumbing/pack.go |  |
| z-nile/go/internal/plumbing/stage.go |  |
| z-nile/go/internal/plumbing/validate.go |  |
| z-nile/go/internal/porttest/port_cases_run_test.go |  |
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-approve__apply.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-approve__publish.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-approve__records.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__cap.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-design.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__chain-ready.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__design-step.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__fails.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__files-a-review.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__flushes-a-run-row.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__nested-review.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new-in-a-project.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__new.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__other-review-modes.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__questions.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__quota.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__rafting-gate.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__second-run-and-stop.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire-main.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__tripwire.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-dispatch__unfilable-review.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-idea__refused.txt |  |
| z-nile/go/internal/porttest/testdata/port/golden-work__takes-a-ready-raft.txt |  |
| z-nile/go/internal/publish/publish.go |  |
| z-nile/go/internal/testpool/types.go |  |
| z-nile/go/internal/trackerstate/prep.go |  |
| z-nile/go/internal/trackerstate/trackerstate.go |  |
| z-nile/lib/ac.sh |  |
| z-nile/lib/scratch.sh |  |
| z-nile/tests/acceptance/c0594/golden-approve__apply.txt |  |
| z-nile/tests/acceptance/c0594/golden-approve__publish.txt |  |
| z-nile/tests/acceptance/c0594/golden-approve__records.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__cap.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-design.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__chain-ready.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__design-step.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__fails.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__files-a-review.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__flushes-a-run-row.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__nested-review.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__new-in-a-project.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__new.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__other-review-modes.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__questions.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__quota.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__rafting-gate.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__second-run-and-stop.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__tripwire-main.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__tripwire.txt |  |
| z-nile/tests/acceptance/c0594/golden-dispatch__unfilable-review.txt |  |
| z-nile/tests/acceptance/c0594/golden-idea__refused.txt |  |
| z-nile/tests/acceptance/c0594/golden-work__takes-a-ready-raft.txt |  |
| z-nile/tests/acceptance/c0594/port_cases_run_test.go |  |
| z-nile/tests/lib/cachepaths.luau |  |
| z-nile/tests/lib/fence.luau |  |
| z-nile/tests/lib/scratch.luau |  |
