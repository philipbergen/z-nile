# Harvest: R0516

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: forActiveRaft iterated past complete layers onto a tail waiting issue instead of breaking to forBuiltRaft scoped to <= below.
- final-review-001 F2 (erred zz-execute): one-off: reject checked waits: approval without checking approval.md on origin/main or existing layer branches.
- final-review-001 F3 (erred zz-execute): one-off: OrderedRaftMembers unioned local disk members without excluding local-only waits: issues absent from origin/main after reject.
- final-review-001 F4 (erred zz-execute): one-off: missed position-as-order sites across approve, work, restack --continue, guardutil, deliveryutil, stateutil, and rework; unified via guardutil.OrderedLayers/OrderedTopLayer.
- final-review-001 F5 (erred zz-execute): one-off: forgot to wire AnswerChecks into workread.go reviewState and dispatch/step.go code-mode filing.
- final-review-001 F6 (erred zz-execute, upstream z-design): one-off: readycheck.go and workread.go still required design: ready / OrderProblem / raftMode for draft waiting added issues after stop.
- final-review-001 F7 (erred zz-execute, upstream z-design): one-off: cluster.go split mixed-type with: blocks, excluded solo: true parents with with: children, and omitted with: from ClosureOf; CanRaftContain sites needed with: exemptions.
- final-review-001 F8 (erred zz-execute): one-off: missed 'deferred to a backlog issue' under Merging and reject table row in zz-rules/SKILL.md.
- final-review-001 F9 (erred zz-execute): one-off: board and list checked waits: approval without checking approval.md or done state.
- final-review-001 F10 (erred zz-execute): one-off: omitted editable package unit tests for internal/added and internal/cmd/reject and forgot to run/record Experiment E5.
- final-review-002 F1 (erred zz-execute): one-off: guardutil.OrderedLayers sorted members outside Order & dependencies alphabetically instead of calling trackerfmt.OrderMembers with depends_on.
- final-review-002 F2 (erred zz-execute): one-off: workread.go answerChecks checked HasNotWorthDoingLesson only on local disk instead of checking the landing top layer commit first.
- final-review-002 F3 (erred zz-execute): one-off: newcmd.go/stateutil/raftplan.go only exempted the with: child (not the parent) from CanRaftContain, and query/cluster.go allowed solo: true parents to couple with unrelated issues.
- final-review-002 F4 (erred zz-execute): zz-execute/final-lessons-ride-a-refinish
