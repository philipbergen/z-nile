# Trace: R0516

Commit: d21cce0bf1f4ec36a0d7728f3c408168ce9fd983
Updated: 2026-12-28 (re-finished onto f493826375 with conflicts_test.go reject classification; review-006 approved)

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0394:P1: As of 2026-11-16 the tracker had 371 issues opened against 147 closed, about 2.5 opened for each one closed (z-nile alone: 264 opened, 88 done, 150 in the backlog). | .trackers/z-nile/issues/active/c0394/c0394.md:81 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/cmd/newcmd/added.go:19 |
| c0394:P2: About 60% of all issues (roughly 220 of the 371) cite a raft, a review finding or a one-off incident, so findings are the largest single source of opened issues and by themselves outnumber the 147 closed. | .trackers/z-nile/issues/active/c0394/c0394.md:81 | .trackers/z-nile/issues/active/c0394/check.sh:96 | z-nile/go/internal/cmd/newcmd/added.go:19 |
| c0394:P3: zz-rules "Emergent issues" ("Can be postponed: new issue into the backlog"), zz-execute's "Follow-ups filed" report line and the review skills' "deferred <id>" answer each tell an agent to open a backlog ticket for a finding. | .trackers/z-nile/issues/active/c0394/c0394.md:82 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/trackerfmt/rounds.go:233 |
| c0394:P4: AGENTS.md and every skill's Lessons section tell a lead that is not a prep or raft lead to capture a new lesson as an issue. | .trackers/z-nile/issues/active/c0394/c0394.md:91 | .trackers/z-nile/issues/active/c0394/check.sh:120 | z-nile/go/internal/cmd/guardutil/answers.go:81 |
| c0394:P5: No rule lets a first one-off tooling incident end as a lesson line instead of a z-nile ticket. | .trackers/z-nile/issues/active/c0394/c0394.md:92 | .trackers/z-nile/issues/active/c0394/check.sh:122 | z-nile/go/internal/cmd/idea/idea.go:386 |
| c0394:S1: A finding made while designing or delivering a raft (a review finding, a failed step, something noticed in passing) never opens a backlog ticket and is never parked in a list or a final-report section. | .trackers/z-nile/issues/active/c0394/c0394.md:82 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/cmd/newcmd/added.go:19 |
| c0394:S2: The agent that has the finding decides whether it is worth doing, and for one that is not it writes a lesson saying not to worry about it. | .trackers/z-nile/issues/active/c0394/c0394.md:84 | .trackers/z-nile/issues/active/c0394/check.sh:122 | z-nile/go/internal/cmd/guardutil/answers.go:81 |
| c0394:S3: A worth-doing finding under a stated size threshold is fixed in the raft that found it, with no new issue. | .trackers/z-nile/issues/active/c0394/c0394.md:85 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/trackerfmt/rounds.go:233 |
| c0394:S4: A larger worth-doing finding is added to the raft that found it as a new member issue, which the agent designs with recorded guesses, tells the user about, and does not implement before the user approves it. | .trackers/z-nile/issues/active/c0394/c0394.md:107 | .trackers/z-nile/issues/active/c0394/check.sh:96 | z-nile/go/internal/cmd/newcmd/added.go:19 |
| c0394:S5: The rest of that raft is implemented and its pull request merges without waiting for that approval, and the raft then stays in `active/` and is not done. | .trackers/z-nile/issues/active/c0394/c0394.md:117 | .trackers/z-nile/issues/active/c0394/check.sh:104 | z-nile/go/internal/cmd/done/done.go:206 |
| c0394:S6: The added issue never moves to the backlog, and once approved it is implemented on a further pull request of the same raft. | .trackers/z-nile/issues/active/c0394/c0394.md:116 | .trackers/z-nile/issues/active/c0394/check.sh:108 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:348 |
| c0394:S7: The raft is done when every member is implemented or the user has rejected the added issue. | .trackers/z-nile/issues/active/c0394/c0394.md:118 | .trackers/z-nile/issues/active/c0394/check.sh:110 | z-nile/go/internal/cmd/reject/reject.go:22 |
| c0394:S8: A worth-doing finding made while designing an issue that has no raft yet is added to that issue's own design when it is under the size threshold. | .trackers/z-nile/issues/active/c0394/c0394.md:85 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/cmd/newcmd/newcmd.go:262 |
| c0394:S9: A larger one becomes a new issue bound to the issue being designed, so z-raft always puts both in the same raft. | .trackers/z-nile/issues/active/c0394/c0394.md:142 | .trackers/z-nile/issues/active/c0394/check.sh:116 | z-nile/go/internal/cmd/query/cluster.go:122 |
| c0394:S10: Whoever learns a lesson writes it straight into the lessons file whatever its role (a subagent still reports it to its lead), and AGENTS.md and every skill's Lessons section (z-nile's and every project's) no longer tell any lead to capture a lesson as an issue. | .trackers/z-nile/issues/active/c0394/c0394.md:91 | .trackers/z-nile/issues/active/c0394/check.sh:120 | z-nile/go/internal/cmd/guardutil/answers.go:81 |
| c0394:S11: A z-nile tooling ticket is opened only when the user asks for it or when the same failure has happened a second time, and a first one-off incident gets a lesson line. | .trackers/z-nile/issues/active/c0394/c0394.md:92 | .trackers/z-nile/issues/active/c0394/check.sh:122 | z-nile/go/internal/cmd/idea/idea.go:386 |
| c0394:S12: zz-rules "Emergent issues", zz-execute's "Follow-ups filed" report line and the review skills' "deferred <id>" answer are changed so that no skill tells an agent to open a backlog ticket for a finding. | .trackers/z-nile/issues/active/c0394/c0394.md:82 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/trackerfmt/rounds.go:233 |
| c0394:AC1: `internal/added` places added issues in raft order, names the first waiting member and member below it, and refuses unknown `waits:` and invalid, self or cyclic `before:`. | .trackers/z-nile/issues/active/c0394/c0394.md:95 | .trackers/z-nile/issues/active/c0394/check.sh:94 | z-nile/go/internal/added/added.go:19 |
| c0394:AC2: `./zn new issue --raft --wait --found [--before]` publishes the active added issue and raft `issues:` line in one commit, leaves the layer clean, prints tell-the-user, and refuses invalid flags. | .trackers/z-nile/issues/active/c0394/c0394.md:107 | .trackers/z-nile/issues/active/c0394/check.sh:96 | z-nile/go/internal/cmd/newcmd/added.go:19 |
| c0394:AC3: adding an issue in front keeps existing layer branches and PRs unchanged, `stack` prints the new order, and `work next`, `list` and `board` show it waiting with `found:`. | .trackers/z-nile/issues/active/c0394/c0394.md:111 | .trackers/z-nile/issues/active/c0394/check.sh:98 | z-nile/go/internal/cmd/stack/stack.go:135 |
| c0394:AC4: `./zn done` lands nothing while an issue waits in front of every complete layer, and names the blocker. | .trackers/z-nile/issues/active/c0394/c0394.md:117 | .trackers/z-nile/issues/active/c0394/check.sh:100 | z-nile/go/internal/cmd/done/done.go:206 |
| c0394:AC5: after approve, an in-front issue opens with the next free layer number, the parked layer restacks cleanly staying reviewed, `worktree` checks out the last member's layer, and upper layers survive lower landings. | .trackers/z-nile/issues/active/c0394/c0394.md:112 | .trackers/z-nile/issues/active/c0394/check.sh:102 | z-nile/go/internal/cmd/guardutil/layergit.go:934 |
| c0394:AC6: `./zn done` with no `--through` lands through the member below the first waiting one, keeps the raft and waiting issue active with `audit` green, and refuses `--through` at or above a waiting member. | .trackers/z-nile/issues/active/c0394/c0394.md:117 | .trackers/z-nile/issues/active/c0394/check.sh:104 | z-nile/go/internal/cmd/done/done.go:206 |
| c0394:AC7: `./zn work next` gives `wait` with approve and reject commands when only a waiting member remains. | .trackers/z-nile/issues/active/c0394/c0394.md:120 | .trackers/z-nile/issues/active/c0394/check.sh:106 | z-nile/go/internal/cmd/work/work.go:650 |
| c0394:AC8: after approve, the last added issue starts on `origin/main` and `done` lands it and moves the raft to `done/`. | .trackers/z-nile/issues/active/c0394/c0394.md:116 | .trackers/z-nile/issues/active/c0394/check.sh:108 | z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:348 |
| c0394:AC9: `./zn reject` removes a waiting issue in one published commit only with a `not-worth-doing` lesson, re-points followers, unblocks behind, moves empty raft to `done/`, and `stop` keeps waiting members. | .trackers/z-nile/issues/active/c0394/c0394.md:118 | .trackers/z-nile/issues/active/c0394/check.sh:110 | z-nile/go/internal/cmd/reject/reject.go:22 |
| c0394:AC10: a raft with no added issue lands whole exactly as before. | .trackers/z-nile/issues/active/c0394/c0394.md:151 | .trackers/z-nile/issues/active/c0394/check.sh:112 | z-nile/go/internal/added/added.go:63 |
| c0394:AC11: review answers accept `dropped` (medium/low + `not-worth-doing` lesson) and `added` (high in front or ruled), across code, final and design refutes, and keep `deferred` as legacy. | .trackers/z-nile/issues/active/c0394/c0394.md:133 | .trackers/z-nile/issues/active/c0394/check.sh:114 | z-nile/go/internal/trackerfmt/rounds.go:464 |
| c0394:AC12: `./zn new issue --with --found` creates a bound issue in its parent's project with `idea: finding` that prepares without challenge, rafts/folds/unfolds/recombines together, and skips `ready`'s approval check. | .trackers/z-nile/issues/active/c0394/c0394.md:142 | .trackers/z-nile/issues/active/c0394/check.sh:116 | z-nile/go/internal/cmd/newcmd/newcmd.go:320 |
| c0394:AC13: `zz-rules` has `Findings` with the four ends, 50-line threshold and placement rule and no `Emergent issues` section; no skill/AGENTS/README sends findings or lessons to backlog; `zz-execute` has `Added` comment and report lines. | .trackers/z-nile/issues/active/c0394/c0394.md:82 | .trackers/z-nile/issues/active/c0394/check.sh:118 | z-nile/go/internal/cmd/newcmd/added.go:19 |
| c0394:AC14: `zz-rules` `Lessons` and `AGENTS.md` say every lead writes lessons directly with no `lesson-<slug>` capture, and every skill delegates or matches. | .trackers/z-nile/issues/active/c0394/c0394.md:91 | .trackers/z-nile/issues/active/c0394/check.sh:120 | z-nile/go/internal/cmd/guardutil/answers.go:81 |
| c0394:AC15: `z-idea` states the z-nile ticket rule, `ChallengePromptFor` applies it only to `z-nile` non-finding issues, and `lessons --check` accepts `not-worth-doing` lessons. | .trackers/z-nile/issues/active/c0394/c0394.md:92 | .trackers/z-nile/issues/active/c0394/check.sh:122 | z-nile/go/internal/cmd/idea/idea.go:386 |
| c0394:AC16: `./zn --help` lists `--wait`, `--before`, `--found`, `--with` and `reject`. | .trackers/z-nile/issues/active/c0394/c0394.md:181 | .trackers/z-nile/issues/active/c0394/check.sh:124 | z-nile/go/cmd/zn/main.go:52 |
| c0394:AC17: none | .trackers/z-nile/issues/active/c0394/c0394.md:313 | .trackers/z-nile/issues/active/c0394/check.sh:94 | z-nile/go/internal/added/added.go:1 |
| c0394:AC18: none | .trackers/z-nile/issues/active/c0394/c0394.md:316 | .trackers/z-nile/issues/active/c0394/check.sh:94 | z-nile/go/internal/added/added.go:1 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | c0394:AC9, c0394:AC16 |
| z-nile/go/cmd/zn/commands_test.go | c0394:AC9, c0394:AC16 |
| z-nile/go/cmd/zn/conflicts_test.go | c0394:AC9 |
| z-nile/go/cmd/zn/main.go | c0394:AC16 |
| z-nile/go/cmd/zn/wave_b.go | c0394:AC9 |
| z-nile/go/internal/added/added.go | c0394:AC1, c0394:AC10 |
| z-nile/go/internal/added/added_test.go | c0394:AC1, c0394:AC10 |
| z-nile/go/internal/cmd/approve/approve.go | c0394:AC5, c0394:AC8 |
| z-nile/go/internal/cmd/approve/batch.go | c0394:AC5, c0394:AC8 |
| z-nile/go/internal/cmd/approve/gather.go | c0394:AC5, c0394:AC6 |
| z-nile/go/internal/cmd/approve/infront_order_test.go | c0394:AC5, c0394:AC6 |
| z-nile/go/internal/cmd/approve/land.go | c0394:AC5, c0394:AC11 |
| z-nile/go/internal/cmd/approve/place.go | c0394:AC5, c0394:AC8 |
| z-nile/go/internal/cmd/approve/plumbing.go | c0394:AC5, c0394:AC8 |
| z-nile/go/internal/cmd/board/collect.go | c0394:AC3 |
| z-nile/go/internal/cmd/board/model.go | c0394:AC3 |
| z-nile/go/internal/cmd/board/waiting_test.go | c0394:AC3 |
| z-nile/go/internal/cmd/commit/commit.go | c0394:AC5 |
| z-nile/go/internal/cmd/deliveryutil/infront_order_test.go | c0394:AC5 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | c0394:AC5, c0394:AC8 |
| z-nile/go/internal/cmd/deliveryutil/prbody.go | c0394:AC3, c0394:AC5 |
| z-nile/go/internal/cmd/deliveryutil/ready_waiting_test.go | c0394:AC9 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0394:AC9, c0394:AC12 |
| z-nile/go/internal/cmd/deliveryutil/staged.go | c0394:AC5, c0394:AC6 |
| z-nile/go/internal/cmd/deliveryutil/staged_test.go | c0394:AC5, c0394:AC6 |
| z-nile/go/internal/cmd/dispatch/finding_design_test.go | c0394:AC12 |
| z-nile/go/internal/cmd/dispatch/finish.go | c0394:AC11 |
| z-nile/go/internal/cmd/dispatch/infront_finish_test.go | c0394:AC5, c0394:AC6, c0394:AC11 |
| z-nile/go/internal/cmd/dispatch/land.go | c0394:AC5, c0394:AC6 |
| z-nile/go/internal/cmd/dispatch/step.go | c0394:AC5, c0394:AC11 |
| z-nile/go/internal/cmd/done/done.go | c0394:AC4, c0394:AC6, c0394:AC8, c0394:AC10, c0394:AC11 |
| z-nile/go/internal/cmd/finish/finish.go | c0394:AC5 |
| z-nile/go/internal/cmd/fold/fold.go | c0394:AC12 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0394:AC9 |
| z-nile/go/internal/cmd/guardutil/answers.go | c0394:AC9, c0394:AC11 |
| z-nile/go/internal/cmd/guardutil/layergit.go | c0394:AC5, c0394:AC11 |
| z-nile/go/internal/cmd/guardutil/ordered_layers_test.go | c0394:AC5 |
| z-nile/go/internal/cmd/idea/cmd.go | c0394:AC15 |
| z-nile/go/internal/cmd/idea/idea.go | c0394:AC15 |
| z-nile/go/internal/cmd/newcmd/added.go | c0394:AC2 |
| z-nile/go/internal/cmd/newcmd/newcmd.go | c0394:AC2, c0394:AC12 |
| z-nile/go/internal/cmd/newcmd/newcmd_with_test.go | c0394:AC12 |
| z-nile/go/internal/cmd/query/added_order.go | c0394:AC1, c0394:AC3, c0394:AC5 |
| z-nile/go/internal/cmd/query/added_order_test.go | c0394:AC1, c0394:AC9 |
| z-nile/go/internal/cmd/query/cluster.go | c0394:AC12 |
| z-nile/go/internal/cmd/query/cluster_with_test.go | c0394:AC12 |
| z-nile/go/internal/cmd/query/list.go | c0394:AC3 |
| z-nile/go/internal/cmd/query/raftplan.go | c0394:AC12 |
| z-nile/go/internal/cmd/query/rounds.go | c0394:AC11 |
| z-nile/go/internal/cmd/ready/infront_on_test.go | c0394:AC5 |
| z-nile/go/internal/cmd/ready/ready.go | c0394:AC5 |
| z-nile/go/internal/cmd/recombine/recombine.go | c0394:AC12 |
| z-nile/go/internal/cmd/reject/reject.go | c0394:AC9 |
| z-nile/go/internal/cmd/reject/reject_test.go | c0394:AC9 |
| z-nile/go/internal/cmd/restack/restack.go | c0394:AC5 |
| z-nile/go/internal/cmd/rework/rework.go | c0394:AC5 |
| z-nile/go/internal/cmd/salvage/salvage.go | c0394:AC5 |
| z-nile/go/internal/cmd/stack/stack.go | c0394:AC3 |
| z-nile/go/internal/cmd/stateutil/bound.go | c0394:AC12 |
| z-nile/go/internal/cmd/stateutil/infront_order_test.go | c0394:AC5 |
| z-nile/go/internal/cmd/stateutil/raftplan.go | c0394:AC12 |
| z-nile/go/internal/cmd/stateutil/stackhold.go | c0394:AC5 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0394:AC5, c0394:AC9 |
| z-nile/go/internal/cmd/status/status.go | c0394:AC2, c0394:AC12 |
| z-nile/go/internal/cmd/stop/stop.go | c0394:AC9 |
| z-nile/go/internal/cmd/trace/trace.go | c0394:AC5, c0394:AC6 |
| z-nile/go/internal/cmd/unfold/unfold.go | c0394:AC12 |
| z-nile/go/internal/cmd/work/added_work_test.go | c0394:AC7, c0394:AC11 |
| z-nile/go/internal/cmd/work/work.go | c0394:AC3, c0394:AC7 |
| z-nile/go/internal/cmd/work/workread.go | c0394:AC3, c0394:AC7, c0394:AC11 |
| z-nile/go/internal/cmd/worktree/worktree.go | c0394:AC5 |
| z-nile/go/internal/completion/completion.go | c0394:AC11 |
| z-nile/go/internal/publish/guard.go | c0394:AC2, c0394:AC9 |
| z-nile/go/internal/publish/publish.go | c0394:AC9 |
| z-nile/go/internal/trackerfmt/rounds.go | c0394:AC11, c0394:AC12 |
| z-nile/go/internal/trackerindex/index.go | c0394:AC5, c0394:AC6, c0394:AC8 |
| z-nile/go/internal/trackerindex/staged_test.go | c0394:AC5, c0394:AC6, c0394:AC8 |
