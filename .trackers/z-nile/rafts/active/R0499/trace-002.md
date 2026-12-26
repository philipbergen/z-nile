# Trace: R0499

Commit: 6457b96746a905e8437f4ae37ccce1f51ffe8cb1

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0420:P1: Today `./zn work <R>` stops the session the first time `./zn work next <R>` says `end` or `wait`, which can be well before the raft has landed (for example when a member still needs design or re-prep, the raft needs rafting or readying, or a layer is unfinished). | .trackers/z-nile/issues/active/f0420/f0420.md:54 | .trackers/z-nile/issues/active/f0420/check.sh:76 | z-nile/go/internal/cmd/work/workwalk.go:508, z-nile/go/internal/cmd/work/workwait.go:43, z-nile/go/internal/cmd/work/workrun.go:27 |
| f0420:S1: With a raft named, the session keeps taking that raft's next action, whatever its stage, and stops in exactly two cases: the raft has landed on main, or the only remaining next action is one that only the person can clear. | .trackers/z-nile/issues/active/f0420/f0420.md:54 | .trackers/z-nile/issues/active/f0420/check.sh:78 | z-nile/go/internal/cmd/work/workwalk.go:508, z-nile/go/internal/cmd/work/workrun.go:27 |
| f0420:S2: A person-only stop is a `wait` for `./zn approve`, or a blocked raft that has written `questions.md` and run `./zn stop <R>`. | .trackers/z-nile/issues/active/f0420/f0420.md:58 | .trackers/z-nile/issues/active/f0420/check.sh:76 | z-nile/go/internal/cmd/work/workwalk.go:318, z-nile/go/internal/cmd/work/workwait.go:127 |
| f0420:S3: When the session stops before the raft has landed, its last message names the raft, the stage it reached, and the exact command or answer the person owes. | .trackers/z-nile/issues/active/f0420/f0420.md:58 | .trackers/z-nile/issues/active/f0420/check.sh:74 | z-nile/go/internal/cmd/work/workwalk.go:652, z-nile/go/internal/cmd/work/workerlive.go:360 |
| f0420:S4: A `wait` that the session can clear itself (a gate, a review or a merge still running) is never a reason to stop: the session holds and then continues. | .trackers/z-nile/issues/active/f0420/f0420.md:147 | .trackers/z-nile/issues/active/f0420/check.sh:76 | z-nile/go/internal/cmd/work/workwait.go:171, z-nile/go/internal/cmd/work/workrun.go:178 |
| f0420:AC1: `raft-plan --closure <id>` bundles only the named ticket's transitive `depends_on` closure and never pulls in unrelated prepared tickets or folds into a raft holding unrelated tickets. | .trackers/z-nile/issues/active/f0420/f0420.md:71 | .trackers/z-nile/issues/active/f0420/check.sh:60 | z-nile/go/internal/cmd/query/cluster.go:458, z-nile/go/internal/cmd/query/raftplan.go:79, z-nile/go/internal/cmd/work/workpick.go:420, z-nile/go/internal/cmd/work/workwalk.go:483 |
| f0420:AC2: `./zn ready R --on A --on D` records `On: A D`, builds `<R>/base` as a merge of A's and D's top tips plus the tracker-restore commit, and `./zn start R` cuts layer 1 from it. | .trackers/z-nile/issues/active/f0420/f0420.md:87 | .trackers/z-nile/issues/active/f0420/check.sh:62 | z-nile/go/internal/trackerfmt/ready.go:24, z-nile/go/internal/cmd/ready/ready.go:64, z-nile/go/internal/cmd/deliveryutil/layergit_ext.go:151, z-nile/go/internal/cmd/guardutil/layergit.go:185 |
| f0420:AC3: Conflicting bases or more than 3 `--on` bases are refused at `ready`, naming the conflicting rafts and leaving `origin/main` unchanged. | .trackers/z-nile/issues/active/f0420/f0420.md:102 | .trackers/z-nile/issues/active/f0420/check.sh:64 | z-nile/go/internal/cmd/ready/ready.go:78, z-nile/go/internal/cmd/ready/ready.go:827 |
| f0420:AC4: Advancing a base's top layer makes `work next R --one` answer `restack`, `./zn restack R` replays layer 1 onto the rebuilt base, and `./zn done R` refuses while any base has not landed. | .trackers/z-nile/issues/active/f0420/f0420.md:112 | .trackers/z-nile/issues/active/f0420/check.sh:66 | z-nile/go/internal/cmd/work/workread.go:525, z-nile/go/internal/cmd/restack/restack.go:579, z-nile/go/internal/cmd/done/done.go:629, z-nile/go/internal/cmd/approve/apply.go:127, z-nile/go/internal/cmd/approve/gather.go:728 |
| f0420:AC5: `./zn work next --cli none` returns only mechanical actions (`ready`, `restack`, `done`, `release`, `wait`, `end`, `none`) and never model activities. | .trackers/z-nile/issues/active/f0420/f0420.md:123 | .trackers/z-nile/issues/active/f0420/check.sh:68 | z-nile/go/internal/cmd/work/cmd.go:512, z-nile/go/internal/cmd/work/work.go:228, z-nile/go/internal/cmd/work/workwalk.go:1143 |
| f0420:AC6: `./zn work release <unit> [--back]` refuses dirty tracked files and unpushed commits naming each, and succeeds once clean and pushed. | .trackers/z-nile/issues/active/f0420/f0420.md:131 | .trackers/z-nile/issues/active/f0420/check.sh:70 | z-nile/go/internal/cmd/work/workrelease.go:15, z-nile/go/internal/cmd/work/cmd.go:110 |
| f0420:AC7: `[workers] gate_slots` caps concurrent gating claims via `--limit` passed to `znlive claim`, answering `wait` (or a non-gating activity) when capped. | .trackers/z-nile/issues/active/f0420/f0420.md:137 | .trackers/z-nile/issues/active/f0420/check.sh:72 | z-nile/go/internal/cmd/guardutil/models.go:942, z-nile/go/internal/cmd/guardutil/models.go:1645, z-nile/go/internal/cmd/work/workerlive.go:330 |
| f0420:AC8: Unnamed `./zn work next` excludes units held by another live worker and reports the holder instead of handing out the held unit. | .trackers/z-nile/issues/active/f0420/f0420.md:144 | .trackers/z-nile/issues/active/f0420/check.sh:74 | z-nile/go/internal/cmd/work/workerlive.go:360 |
| f0420:AC9: `./zn work wait` exits 75 after `--timeout` with no deliverable work and wakes within 1.5 s returning exit 0 with the action when a relevant release fires. | .trackers/z-nile/issues/active/f0420/f0420.md:147 | .trackers/z-nile/issues/active/f0420/check.sh:76 | z-nile/go/internal/cmd/work/workwait.go:43, z-nile/go/internal/cmd/work/cmd.go:112 |
| f0420:AC10: `./zn work run --cli <stand-in> --once` claims one activity, runs one fresh session in its worktree with `ZN_WORKER` set, releases it on exit, and prints a summary line. | .trackers/z-nile/issues/active/f0420/f0420.md:161 | .trackers/z-nile/issues/active/f0420/check.sh:78 | z-nile/go/internal/cmd/work/workrun.go:27, z-nile/go/internal/cmd/work/workrun.go:240, z-nile/go/internal/cmd/work/cmd.go:114 |
| f0420:AC11: A ready commit carrying `Host: <other-host>` is shown `held on <other-host>` by `work` and is never claimed. | .trackers/z-nile/issues/active/f0420/f0420.md:174 | .trackers/z-nile/issues/active/f0420/check.sh:80 | z-nile/go/internal/cmd/guardutil/layergit.go:163, z-nile/go/internal/cmd/ready/ready.go:1328, z-nile/go/internal/cmd/work/work.go:258, z-nile/go/internal/cmd/work/work.go:589 |
| f0420:AC40: A session that runs `./zn work next` is registered in the live layer with its CLI, the pid of its terminal, its account label (when `ZN_ACCOUNT` is a short safe word) and what it can deliver, once however often it runs (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:82 | z-nile/go/internal/cmd/work/workerlive.go:181 |
| f0420:AC41: Every `./zn work next` raises the worker's `heard` time, and the unit and action it printed are the worker's claim in the daemon (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:84 | z-nile/go/internal/cmd/work/workerlive.go:289 |
| f0420:AC42: Two sessions with different pids on one tracker are both registered; the second is not given the unit the first holds, a named held unit answers `wait` naming the holder, and after the first releases the second takes it (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:86 | z-nile/go/internal/cmd/work/workerlive.go:290 |
| f0420:AC43: A worker's claim ends with its next action, and when its process ends the daemon frees the claim (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:88 | z-nile/go/internal/cmd/work/workerlive.go:289 |
| f0420:AC44: With `ZN_LIVE=off`, no daemon binary, or a refusing binary, `./zn work next` produces the same stdout/stderr/exit code, registers nothing, and calls a refusing layer once (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:90 | z-nile/go/internal/cmd/work/workerlive.go:290 |
| f0420:AC45: An unsafe `ZN_ACCOUNT` label is not sent and a spec's `./zn work next` in the default state folder registers no worker (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:92 | z-nile/go/internal/cmd/work/workerlive.go:192 |
| f0420:AC46: The worker module reads no credential, token, e-mail or CLI config, no dynamic variable, and only named modules (step 4b regression). | .trackers/z-nile/issues/active/f0420/f0420.md:61 | .trackers/z-nile/issues/active/f0420/check.sh:94 | z-nile/go/internal/cmd/work/workerlive.go:1 |
| f0420:AC19: none | .trackers/z-nile/issues/active/f0420/f0420.md:322 | .trackers/z-nile/issues/active/f0420/check.sh:60 | z-nile/go/cmd/zn/main.go:65 |
| f0420:AC20: none | .trackers/z-nile/issues/active/f0420/f0420.md:325 | .trackers/z-nile/issues/active/f0420/check.sh:60 | z-nile/go/cmd/zn/main.go:65 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go | f0420:AC1, f0420:AC2, f0420:AC5, f0420:AC6, f0420:AC9, f0420:AC10 |
| z-nile/go/internal/cmd/approve/apply.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/cmd/approve/f0420_test.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/cmd/approve/gather.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/cmd/deliveryutil/f0420_test.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/cmd/deliveryutil/layergit_ext.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | f0420:AC2, f0420:AC11 |
| z-nile/go/internal/cmd/done/done.go | f0420:AC4 |
| z-nile/go/internal/cmd/guardutil/f0420_test.go | f0420:AC7, f0420:AC11 |
| z-nile/go/internal/cmd/guardutil/layergit.go | f0420:AC2, f0420:AC4, f0420:AC11 |
| z-nile/go/internal/cmd/guardutil/models.go | f0420:AC7, f0420:AC9 |
| z-nile/go/internal/cmd/query/cluster.go | f0420:AC1 |
| z-nile/go/internal/cmd/query/cluster_test.go | f0420:AC1 |
| z-nile/go/internal/cmd/query/raftplan.go | f0420:AC1 |
| z-nile/go/internal/cmd/ready/ready.go | f0420:AC2, f0420:AC3, f0420:AC11 |
| z-nile/go/internal/cmd/ready/ready_test.go | f0420:AC2, f0420:AC3, f0420:AC11 |
| z-nile/go/internal/cmd/restack/restack.go | f0420:AC4 |
| z-nile/go/internal/cmd/work/cmd.go | f0420:AC5, f0420:AC6, f0420:AC9, f0420:AC10 |
| z-nile/go/internal/cmd/work/f0420_test.go | f0420:AC2, f0420:AC5, f0420:AC6, f0420:AC9, f0420:AC10 |
| z-nile/go/internal/cmd/work/fanout.go | f0420:AC4 |
| z-nile/go/internal/cmd/work/hot.go | f0420:AC2, f0420:AC4, f0420:AC11 |
| z-nile/go/internal/cmd/work/testdata/decisions.jsonl | f0420:AC2, f0420:AC5 |
| z-nile/go/internal/cmd/work/work.go | f0420:AC2, f0420:AC4, f0420:AC5, f0420:AC7, f0420:AC11 |
| z-nile/go/internal/cmd/work/workerlive.go | f0420:AC7, f0420:AC8, f0420:AC40, f0420:AC41, f0420:AC42, f0420:AC43, f0420:AC44, f0420:AC45, f0420:AC46 |
| z-nile/go/internal/cmd/work/workpick.go | f0420:AC1, f0420:AC2, f0420:AC4 |
| z-nile/go/internal/cmd/work/workread.go | f0420:AC2, f0420:AC4, f0420:AC11 |
| z-nile/go/internal/cmd/work/workrelease.go | f0420:AC6 |
| z-nile/go/internal/cmd/work/workrun.go | f0420:P1, f0420:S1, f0420:S4, f0420:AC10 |
| z-nile/go/internal/cmd/work/workwait.go | f0420:P1, f0420:S2, f0420:S4, f0420:AC9 |
| z-nile/go/internal/cmd/work/workwalk.go | f0420:P1, f0420:S1, f0420:S2, f0420:S3, f0420:AC1, f0420:AC2, f0420:AC4, f0420:AC5, f0420:AC11 |
| z-nile/go/internal/trackerfmt/ready.go | f0420:AC2, f0420:AC11 |
| z-nile/go/internal/trackerfmt/ready_test.go | f0420:AC2, f0420:AC11 |
| z-nile/go/internal/trackerindex/f0420_test.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/trackerindex/index.go | f0420:AC2, f0420:AC11 |
| z-nile/go/internal/trackerindex/query.go | f0420:AC2, f0420:AC4 |
| z-nile/go/internal/trackerindex/types.go | f0420:AC2, f0420:AC11 |
| z-nile/tests/lib/cachepaths.luau | f0420:AC10 |
