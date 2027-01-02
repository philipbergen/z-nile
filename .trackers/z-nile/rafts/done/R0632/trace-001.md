# Trace: R0632

Commit: 69be38b0649c32ed74f6340731e59edefc97a6de

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0250:P1: When a worker fails in a way it cannot fix (review rounds exhausted, a tool or library the design did not cover, an ambiguity, a red gate after N attempts, every CLI out of quota, a guard fired) there is no formal way to push the item back to the human. c0117 only writes a local `.cache/dispatch/<id>/questions.md`, which another host cannot see. | .trackers/z-nile/issues/active/c0250/c0250.md:198-264 | .trackers/z-nile/issues/active/c0250/check.sh:112-123 | z-nile/go/internal/escalation/escalation.go:25-41, z-nile/go/internal/cmd/escalation/block.go:42-286 |
| c0250:P2: What should happen: a new status `blocked` on `origin/main` with `blocked: review-exhausted / design-gap / needs-decision / red-gate / quota / tripwire`; an `escalation.md` in the item's folder, landed with it, holding the reason, what was tried, the open findings or error verbatim, the options with a recommendation and the resume commands; the worker parks the branch and PR, releases its claim, and moves on to the next unblocked item that does not depend on it; `./zn resolve <id> amend-design/approve/split/retry/abort` records the human's decision and the item rejoins the stack at its old rank; the board lists blocked items first. | .trackers/z-nile/issues/active/c0250/c0250.md:198-276 | .trackers/z-nile/issues/active/c0250/check.sh:109-127 | z-nile/go/internal/escalation/escalation.go:345-560, z-nile/go/internal/cmd/escalation/resolve.go:53-282, z-nile/go/internal/cmd/board/boardview.go:15-79 |
| c0250:P3: Part of the z-nile vision (z-nile/README.md, section How it should work). To be delivered in the raft **R-vision** as one **stacked PR set**, one layer per ticket in this order: c0248, c0249, c0250, c0251, c0252, c0253, c0254. | .trackers/z-nile/issues/active/c0250/c0250.md:188-197 | .trackers/z-nile/issues/active/c0250/check.sh:130-131 | z-nile/go/internal/dispatch/prompt.go:197-205 |
| c0250:P4: User (2026-11-07): "we want the agent instances to stay with a particular raft all the way to merge. Only if it is blocked would it let go, at which case it marks the raft blocked and clears its context and grabs the next raft. We need a concept of blocked" | .trackers/z-nile/issues/active/c0250/c0250.md:239-270 | .trackers/z-nile/issues/active/c0250/check.sh:114-115, .trackers/z-nile/issues/active/c0250/check.sh:124-125 | z-nile/go/internal/cmd/escalation/block.go:135-285, z-nile/go/internal/cmd/work/work.go:336-339 |
| c0250:P5: Added by the user (2026-11-07): | .trackers/z-nile/issues/active/c0250/c0250.md:188-197 | .trackers/z-nile/issues/active/c0250/check.sh:114-121 | z-nile/go/internal/cmd/escalation/edits.go:81-203 |
| c0250:P6: A worker holds a whole raft (c0253). When any ticket of the raft blocks, **the raft is marked blocked** and the worker lets go of it. It clears its context and grabs the next raft. | .trackers/z-nile/issues/active/c0250/c0250.md:239-270 | .trackers/z-nile/issues/active/c0250/check.sh:114-115, .trackers/z-nile/issues/active/c0250/check.sh:124-125 | z-nile/go/internal/cmd/escalation/block.go:97-103, z-nile/go/internal/cmd/escalation/edits.go:103-179, z-nile/go/internal/cmd/work/work.go:336-339 |
| c0250:P7: A blocked layer stops the layers above it, not the ones below (c0248). | .trackers/z-nile/issues/active/c0250/c0250.md:242-254 | .trackers/z-nile/issues/active/c0250/check.sh:114-115, .trackers/z-nile/issues/active/c0250/check.sh:120-121 | z-nile/go/internal/cmd/escalation/edits.go:103-179, z-nile/go/internal/cmd/escalation/edits.go:356-361 |
| c0250:P8: Resolving a block records who unblocked it (c0263). | .trackers/z-nile/issues/active/c0250/c0250.md:249-254 | .trackers/z-nile/issues/active/c0250/check.sh:118-119 | z-nile/go/internal/cmd/escalation/resolve.go:183-213, z-nile/go/internal/cmd/escalation/edits.go:286-291 |
| c0250:S1: Closed reason list in the engine, one lifecycle edge per `resolve` decision. | .trackers/z-nile/issues/active/c0250/c0250.md:198-228 | .trackers/z-nile/issues/active/c0250/check.sh:109-111 | z-nile/go/internal/escalation/escalation.go:25-41, z-nile/go/internal/escalation/escalation.go:513-559, z-nile/go/internal/cmd/stateutil/publish.go:107-113 |
| c0250:S2: Replaces `questions.md` in c0117's design. | .trackers/z-nile/issues/active/c0250/c0250.md:256-264 | .trackers/z-nile/issues/active/c0250/check.sh:122-123 | z-nile/go/internal/dispatch/prompt.go:197-205, z-nile/go/internal/cmd/dispatch/exchange.go:477-600 |
| c0250:AC1: `blocked` is a status with the edges `preparing>blocked`, `active>blocked`, `blocked>new` and `blocked>prepared`, stamped and parsed like the others; `./zn status` neither blocks nor unblocks. | .trackers/z-nile/issues/active/c0250/c0250.md:221-228, .trackers/z-nile/issues/active/c0250/c0250.md:404 | .trackers/z-nile/issues/active/c0250/check.sh:109 | z-nile/go/internal/cmd/cli/status.go:47, z-nile/go/internal/trackerindex/parse.go:21-54, z-nile/go/internal/cmd/stateutil/publish.go:107-113, z-nile/go/internal/cmd/status/status.go:104-109, z-nile/go/internal/cmd/status/status.go:560-562 |
| c0250:AC2: `internal/escalation` parses and checks a note (every section, every option naming a decision, exactly one recommendation, f0627 handoff parts for rafts), stamps its header and one resume command per option, keeps the reason and decision lists closed, and maps each decision from `preparing` and from `active` to its status and edits. | .trackers/z-nile/issues/active/c0250/c0250.md:198-220, .trackers/z-nile/issues/active/c0250/c0250.md:405 | .trackers/z-nile/issues/active/c0250/check.sh:110-111 | z-nile/go/internal/escalation/escalation.go:25-41, z-nile/go/internal/escalation/escalation.go:133-464, z-nile/go/internal/escalation/escalation.go:513-559 |
| c0250:AC3: `./zn block <issue> <reason>` on a `preparing` issue publishes one commit with the `blocked-…` status, `blocked: <reason>` and `escalation.md`, and refuses an unknown reason, a bad note, a note that already holds a resolution, the main checkout, a member of an active raft (naming its raft and `--layer`) and the reason `tripwire` in an agent session; on a blocked item whose note is missing or unreadable it re-files the note without a move. | .trackers/z-nile/issues/active/c0250/c0250.md:241-248, .trackers/z-nile/issues/active/c0250/c0250.md:406 | .trackers/z-nile/issues/active/c0250/check.sh:112-113 | z-nile/go/internal/cmd/escalation/block.go:42-246, z-nile/go/internal/cmd/escalation/edits.go:81-203 |
| c0250:AC4: `./zn block <R> <reason>` on an active raft moves it and its active members to the backlog blocked (a member in `done/` stays), adds the note to the raft's folder, enforces f0627 handoff parts, removes the prompt and claim file, names the parked branches and PRs and comments on the Layer's PR; a second block keeps the resolved note as `escalation-NNN.md`; the Layer is `--layer`, required when two or more members are still in `active/`, or else the only member still there, never the current branch, a done `--layer` is refused. | .trackers/z-nile/issues/active/c0250/c0250.md:241-248, .trackers/z-nile/issues/active/c0250/c0250.md:407 | .trackers/z-nile/issues/active/c0250/check.sh:114-115 | z-nile/go/internal/cmd/escalation/block.go:135-332, z-nile/go/internal/cmd/escalation/edits.go:103-179 |
| c0250:AC5: `./zn resolve` is refused with `ZN_DISPATCH` or `ZN_HEADLESS` set, requires `--said` in an agent session and records it quoted, requires none in a terminal, refuses a resolve from the session that filed the block and an item that is not blocked, needs one `--rule` per open id of a `review-exhausted` note, and quotes `--said` in an agent session's Decided line. | .trackers/z-nile/issues/active/c0250/c0250.md:249-254, .trackers/z-nile/issues/active/c0250/c0250.md:408 | .trackers/z-nile/issues/active/c0250/check.sh:116-117 | z-nile/go/internal/cmd/escalation/resolve.go:53-213, z-nile/go/internal/escalation/escalation.go:637-643 |
| c0250:AC6: each decision moves the item as the table says, appends `## Resolution`, removes `blocked:`, appends exactly one `unblocked` row to `provenance.md` and keeps `rank:`; `amend-design` and `split` on a raft take the `Layer:` member out of the raft, and `split` makes a new backlog issue and a `Scope decision` line; `abort` on a raft leaves it `prepared` and names the parked branches and PRs; the rulings are recorded and `./zn rulings` writes them as `Ruled (user, …)` lines; a raft the Layer leaves empty moves to `done/` or `retired/`; on a draft raft `approve` and `amend-design` act as `retry` and `split` is refused. | .trackers/z-nile/issues/active/c0250/c0250.md:214-219, .trackers/z-nile/issues/active/c0250/c0250.md:249-255, .trackers/z-nile/issues/active/c0250/c0250.md:409 | .trackers/z-nile/issues/active/c0250/check.sh:118-119 | z-nile/go/internal/escalation/escalation.go:467-631, z-nile/go/internal/cmd/escalation/edits.go:206-515, z-nile/go/internal/cmd/escalation/resolve.go:215-375, z-nile/go/internal/plumbing/escalation.go:18-139 |
| c0250:AC7: `approve` on a raft writes the Decided line in the `Layer:` member, and `ready` refuses until that member is approved again; `retry` makes the raft `prepared`, and `ready` and `start` resume at the blocked layer on its parked branch; `resolve approve` re-records the member's `grouped:` so that `ready` passes after the user's approve; a raft with a landed member resumes at layer 2 and leaves the done member byte for byte unchanged. | .trackers/z-nile/issues/active/c0250/c0250.md:253, .trackers/z-nile/issues/active/c0250/c0250.md:410 | .trackers/z-nile/issues/active/c0250/check.sh:120-121 | z-nile/go/internal/cmd/escalation/edits.go:356-459, z-nile/go/internal/escalation/escalation.go:746-761 |
| c0250:AC8: a dispatched step that blocks stops the chain with exit 3 naming `resolve`; `dispatch.Next` stops first on a blocked item; `dispatch retry` is refused while blocked, with or without an answer flag; c0256's item `questions.md` path and capture path stay beside the block (F4(a)); the dispatch prompt tells item steps to write `escalation.md` and run `./zn block` (with `--layer` for rafts) and never `./zn done`; `NestedStop` names the raft folder for an active raft's layer; `ResumeStep` returns `z-run`, `z-raft` or `z-design`. | .trackers/z-nile/issues/active/c0250/c0250.md:256-264, .trackers/z-nile/issues/active/c0250/c0250.md:411 | .trackers/z-nile/issues/active/c0250/check.sh:122-123 | z-nile/go/internal/dispatch/chain.go:274-279, z-nile/go/internal/dispatch/chain.go:411-435, z-nile/go/internal/dispatch/prompt.go:197-205, z-nile/go/internal/cmd/dispatch/chain.go:139-156, z-nile/go/internal/cmd/dispatch/chain.go:319-333, z-nile/go/internal/cmd/dispatch/cmd.go:484-495, z-nile/go/internal/cmd/dispatch/exchange.go:477-600 |
| c0250:AC9: a blocked raft is not claimable, `oneReason` and `ForRaft` say so, `RaftFact.Questions` stays intact beside `Blocked`, and `ReadyCheckReason` refuses a blocked raft first. | .trackers/z-nile/issues/active/c0250/c0250.md:265-270, .trackers/z-nile/issues/active/c0250/c0250.md:412 | .trackers/z-nile/issues/active/c0250/check.sh:124-125 | z-nile/go/internal/cmd/work/work.go:336-339, z-nile/go/internal/cmd/work/work.go:427-433, z-nile/go/internal/cmd/work/work.go:559-565, z-nile/go/internal/cmd/deliveryutil/readycheck.go:701-703 |
| c0250:AC10: the board's first column is `blocked`, `board.ColumnOf("blocked", _)` maps to it, blocked cards carry reason and question, `./zn list` and `./zn status` print blocked items first, and `raft-plan` skips and `fold` refuses issues listed in a blocked raft. | .trackers/z-nile/issues/active/c0250/c0250.md:268-274, .trackers/z-nile/issues/active/c0250/c0250.md:413 | .trackers/z-nile/issues/active/c0250/check.sh:126-127 | z-nile/go/internal/cmd/board/boardview.go:15-79, z-nile/go/internal/cmd/board/read.go:135-145, z-nile/go/internal/cmd/board/collect.go:154-155, z-nile/templates/board.html:121-269, z-nile/go/internal/cmd/query/list.go:579-590, z-nile/go/internal/cmd/status/status.go:192-212, z-nile/go/internal/trackerindex/query.go:92-95, z-nile/go/internal/cmd/query/raftplan.go:205-247, z-nile/go/internal/cmd/fold/fold.go:129-147 |
| c0250:AC11: `quota_cap_hours` is read from `[dispatch]` in `.models.toml`, unset returns 0, and a value that is not a whole number of at least 1 is refused naming `dispatch.quota_cap_hours`. | .trackers/z-nile/issues/active/c0250/c0250.md:275, .trackers/z-nile/issues/active/c0250/c0250.md:414 | .trackers/z-nile/issues/active/c0250/check.sh:128-129 | z-nile/go/internal/cmd/guardutil/models.go:97, z-nile/go/internal/cmd/guardutil/models.go:988-993, z-nile/go/internal/cmd/guardutil/models.go:1297-1299 |
| c0250:AC12: `zz-rules`, `z-work` (and its embedded `z-work.md`), `z-design`, `z-raft`, `z-stop`, `zz-execute`, `zz-review`, `templates/prompt.md` and `README.md` say block and resolve, follow F2(a) and F4(a), define `review-exhausted` without a hardcoded round count, say `quota_cap_hours`, and mark c0250 `exists`. | .trackers/z-nile/issues/active/c0250/c0250.md:277-280, .trackers/z-nile/issues/active/c0250/c0250.md:415 | .trackers/z-nile/issues/active/c0250/check.sh:130-131 | z-nile/go/internal/dispatch/prompt.go:197-205 |
| c0250:AC13: the touched Go packages are gofmt-clean and vet-clean, their own tests pass (including f0627's `WriterProblems` and `TestDefaultWorkSkill`), the live watch lists hold, and `acceptance/` holds no Luau. | .trackers/z-nile/issues/active/c0250/c0250.md:198-203, .trackers/z-nile/issues/active/c0250/c0250.md:416 | .trackers/z-nile/issues/active/c0250/check.sh:132-133 | z-nile/go/cmd/zn/commands.go:10-82, z-nile/go/internal/escalation/escalation.go:18-41 |
| c0250:AC14: the publish rule for a `blocked` or `resolve` commit accepts only its listed edits and refuses an edited Scope line, a removed Decided line, lost tail lines, a Decided line outside the Problem, `raft:` changed on a non-member, disallowed frontmatter keys, a rewritten `escalation-NNN.md`, an edited note body, a second `## Resolution`, a review changed outside `Grouped:` and an unparseable new note. | .trackers/z-nile/issues/active/c0250/c0250.md:229-238, .trackers/z-nile/issues/active/c0250/c0250.md:417 | .trackers/z-nile/issues/active/c0250/check.sh:134-135 | z-nile/go/internal/publish/escalation.go:130-389, z-nile/go/internal/publish/guard.go:650-746, z-nile/go/internal/publish/guard.go:948-963, z-nile/go/internal/publish/guard.go:1049-1054 |
| c0250:AC15: `./zn audit` reports a `blocked` item without `blocked:` or a readable unresolved note, `blocked:` on an item that is not blocked, and a reason outside the list, each naming the command that clears it. | .trackers/z-nile/issues/active/c0250/c0250.md:276, .trackers/z-nile/issues/active/c0250/c0250.md:418 | .trackers/z-nile/issues/active/c0250/check.sh:136-137 | z-nile/go/internal/cmd/audit/audit.go:538-555 |
| c0250:AC16: None. | .trackers/z-nile/issues/active/c0250/c0250.md:420-421 | .trackers/z-nile/issues/active/c0250/check.sh:138 | z-nile/go/internal/escalation/escalation.go:18 |
| c0250:AC17: None. | .trackers/z-nile/issues/active/c0250/c0250.md:423-424 | .trackers/z-nile/issues/active/c0250/check.sh:138 | z-nile/go/internal/escalation/escalation.go:18 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go | c0250:AC3, c0250:AC5, c0250:AC6, c0250:AC13 |
| z-nile/go/cmd/zn/commands_test.go | c0250:AC13 |
| z-nile/go/cmd/zn/conflicts_test.go | c0250:AC13 |
| z-nile/go/cmd/zn/front.go | c0250:AC13 |
| z-nile/go/cmd/zn/main.go | c0250:AC3, c0250:AC5, c0250:AC6, c0250:AC13 |
| z-nile/go/cmd/zn/wave_c.go | c0250:AC3, c0250:AC5, c0250:AC6, c0250:AC13 |
| z-nile/go/cmd/zn/wave_ported_test.go | c0250:AC13 |
| z-nile/go/internal/cmd/audit/audit.go | c0250:AC15 |
| z-nile/go/internal/cmd/board/boardview.go | c0250:P2, c0250:AC10 |
| z-nile/go/internal/cmd/board/collect.go | c0250:P2, c0250:AC10 |
| z-nile/go/internal/cmd/board/model.go | c0250:P2, c0250:AC10 |
| z-nile/go/internal/cmd/board/read.go | c0250:P2, c0250:AC10 |
| z-nile/go/internal/cmd/cli/status.go | c0250:P2, c0250:S1, c0250:AC1 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | c0250:AC9 |
| z-nile/go/internal/cmd/dispatch/chain.go | c0250:S2, c0250:AC8 |
| z-nile/go/internal/cmd/dispatch/cmd.go | c0250:S2, c0250:AC8 |
| z-nile/go/internal/cmd/dispatch/escalation_resume_test.go | c0250:AC8, c0250:AC13 |
| z-nile/go/internal/cmd/dispatch/exchange.go | c0250:S2, c0250:AC8 |
| z-nile/go/internal/cmd/dispatch/finish.go | c0250:AC8 |
| z-nile/go/internal/cmd/dispatch/state.go | c0250:S2, c0250:AC8 |
| z-nile/go/internal/cmd/escalation/block.go | c0250:P1, c0250:P2, c0250:P4, c0250:P6, c0250:AC3, c0250:AC4 |
| z-nile/go/internal/cmd/escalation/edits.go | c0250:P5, c0250:P6, c0250:P7, c0250:P8, c0250:AC3, c0250:AC4, c0250:AC6, c0250:AC7 |
| z-nile/go/internal/cmd/escalation/resolve.go | c0250:P2, c0250:P8, c0250:AC5, c0250:AC6 |
| z-nile/go/internal/cmd/escalation/review_fixes_test.go | c0250:AC6, c0250:AC13 |
| z-nile/go/internal/cmd/fold/fold.go | c0250:AC10 |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go | c0250:AC13 |
| z-nile/go/internal/cmd/guardutil/models.go | c0250:AC11 |
| z-nile/go/internal/cmd/query/list.go | c0250:P2, c0250:AC10 |
| z-nile/go/internal/cmd/query/raftplan.go | c0250:AC10 |
| z-nile/go/internal/cmd/rework/rework.go | c0250:AC1, c0250:AC15 |
| z-nile/go/internal/cmd/stateutil/closing.go | c0250:AC1, c0250:AC15 |
| z-nile/go/internal/cmd/stateutil/closing_blocked_test.go | c0250:AC1, c0250:AC13, c0250:AC15 |
| z-nile/go/internal/cmd/stateutil/publish.go | c0250:S1, c0250:AC1 |
| z-nile/go/internal/cmd/stateutil/stophelper.go | c0250:AC4, c0250:AC7, c0250:AC13 |
| z-nile/go/internal/cmd/status/status.go | c0250:AC1, c0250:AC10 |
| z-nile/go/internal/cmd/work/blocked_test.go | c0250:AC9, c0250:AC13 |
| z-nile/go/internal/cmd/work/hot.go | c0250:AC9 |
| z-nile/go/internal/cmd/work/work.go | c0250:P4, c0250:P6, c0250:AC9 |
| z-nile/go/internal/cmd/work/workpick.go | c0250:AC9 |
| z-nile/go/internal/cmd/work/workread.go | c0250:AC9 |
| z-nile/go/internal/cmd/work/workwalk.go | c0250:AC9 |
| z-nile/go/internal/dispatch/chain.go | c0250:AC8 |
| z-nile/go/internal/dispatch/choiceprompts_test.go | c0250:AC8, c0250:AC13 |
| z-nile/go/internal/dispatch/prompt.go | c0250:P3, c0250:S2, c0250:AC8, c0250:AC12 |
| z-nile/go/internal/escalation/escalation.go | c0250:P1, c0250:P2, c0250:S1, c0250:AC2, c0250:AC5, c0250:AC6, c0250:AC7, c0250:AC13, c0250:AC16, c0250:AC17 |
| z-nile/go/internal/escalation/escalation_test.go | c0250:AC2, c0250:AC6, c0250:AC13 |
| z-nile/go/internal/escalation/review_fixes_test.go | c0250:AC2, c0250:AC6, c0250:AC13 |
| z-nile/go/internal/modtest/twins_test.go | c0250:AC13 |
| z-nile/go/internal/plumbing/escalation.go | c0250:AC3, c0250:AC6 |
| z-nile/go/internal/plumbing/escalation_test.go | c0250:AC6, c0250:AC13 |
| z-nile/go/internal/plumbing/stage.go | c0250:AC3, c0250:AC6 |
| z-nile/go/internal/porttest/port_golden_test.go | c0250:AC8, c0250:AC13 |
| z-nile/go/internal/porttest/testdata/port/golden-board__out.txt | c0250:AC10, c0250:AC13 |
| z-nile/go/internal/publish/escalation.go | c0250:AC14 |
| z-nile/go/internal/publish/escalation_test.go | c0250:AC13, c0250:AC14 |
| z-nile/go/internal/publish/guard.go | c0250:AC14 |
| z-nile/go/internal/trackerindex/blocked_test.go | c0250:AC9, c0250:AC10, c0250:AC13 |
| z-nile/go/internal/trackerindex/index.go | c0250:AC1, c0250:AC9, c0250:AC10 |
| z-nile/go/internal/trackerindex/parse.go | c0250:AC1 |
| z-nile/go/internal/trackerindex/query.go | c0250:AC9, c0250:AC10 |
| z-nile/go/internal/trackerindex/types.go | c0250:AC9, c0250:AC10 |
| z-nile/go/internal/web/approvals_test.go | c0250:AC13 |
| z-nile/templates/board.html | c0250:P2, c0250:AC10 |
| z-nile/tests/acceptance/c0594/golden-board__out.txt | c0250:AC10 |
| z-nile/tests/acceptance/c0594/port_golden_test.go | c0250:AC8 |
| z-nile/tests/acceptance/c0633/mask_test.go | c0250:AC8 |
| z-nile/tests/acceptance/f0627/prompt_handoff_test.go | c0250:AC8 |
