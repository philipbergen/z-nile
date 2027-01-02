# Trace: R0632

Commit: 69be38b0649c32ed74f6340731e59edefc97a6de

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0250:P1: When a worker fails in a way it cannot fix (review rounds exhausted, a tool or library the design did not cover, an ambiguity, a red gate after N attempts, every CLI out of quota, a guard fired) there is no formal way to push the item back to the human. c0117 only writes a local `.cache/dispatch/<id>/questions.md`, which another host cannot see. |  |  |  |
| c0250:P2: What should happen: a new status `blocked` on `origin/main` with `blocked: review-exhausted / design-gap / needs-decision / red-gate / quota / tripwire`; an `escalation.md` in the item's folder, landed with it, holding the reason, what was tried, the open findings or error verbatim, the options with a recommendation and the resume commands; the worker parks the branch and PR, releases its claim, and moves on to the next unblocked item that does not depend on it; `./zn resolve <id> amend-design/approve/split/retry/abort` records the human's decision and the item rejoins the stack at its old rank; the board lists blocked items first. |  |  |  |
| c0250:P3: Part of the z-nile vision (z-nile/README.md, section How it should work). To be delivered in the raft **R-vision** as one **stacked PR set**, one layer per ticket in this order: c0248, c0249, c0250, c0251, c0252, c0253, c0254. |  |  |  |
| c0250:P4: User (2026-11-07): "we want the agent instances to stay with a particular raft all the way to merge. Only if it is blocked would it let go, at which case it marks the raft blocked and clears its context and grabs the next raft. We need a concept of blocked" |  |  |  |
| c0250:P5: Added by the user (2026-11-07): |  |  |  |
| c0250:P6: A worker holds a whole raft (c0253). When any ticket of the raft blocks, **the raft is marked blocked** and the worker lets go of it. It clears its context and grabs the next raft. |  |  |  |
| c0250:P7: A blocked layer stops the layers above it, not the ones below (c0248). |  |  |  |
| c0250:P8: Resolving a block records who unblocked it (c0263). |  |  |  |
| c0250:S1: Closed reason list in the engine, one lifecycle edge per `resolve` decision. |  |  |  |
| c0250:S2: Replaces `questions.md` in c0117's design. |  |  |  |
| c0250:AC1: `blocked` is a status with the edges `preparing>blocked`, `active>blocked`, `blocked>new` and `blocked>prepared`, stamped and parsed like the others; `./zn status` neither blocks nor unblocks. |  |  |  |
| c0250:AC2: `internal/escalation` parses and checks a note (every section, every option naming a decision, exactly one recommendation, f0627 handoff parts for rafts), stamps its header and one resume command per option, keeps the reason and decision lists closed, and maps each decision from `preparing` and from `active` to its status and edits. |  |  |  |
| c0250:AC3: `./zn block <issue> <reason>` on a `preparing` issue publishes one commit with the `blocked-…` status, `blocked: <reason>` and `escalation.md`, and refuses an unknown reason, a bad note, a note that already holds a resolution, the main checkout, a member of an active raft (naming its raft and `--layer`) and the reason `tripwire` in an agent session; on a blocked item whose note is missing or unreadable it re-files the note without a move. |  |  |  |
| c0250:AC4: `./zn block <R> <reason>` on an active raft moves it and its active members to the backlog blocked (a member in `done/` stays), adds the note to the raft's folder, enforces f0627 handoff parts, removes the prompt and claim file, names the parked branches and PRs and comments on the Layer's PR; a second block keeps the resolved note as `escalation-NNN.md`; the Layer is `--layer`, required when two or more members are still in `active/`, or else the only member still there, never the current branch, a done `--layer` is refused. |  |  |  |
| c0250:AC5: `./zn resolve` is refused with `ZN_DISPATCH` or `ZN_HEADLESS` set, requires `--said` in an agent session and records it quoted, requires none in a terminal, refuses a resolve from the session that filed the block and an item that is not blocked, needs one `--rule` per open id of a `review-exhausted` note, and quotes `--said` in an agent session's Decided line. |  |  |  |
| c0250:AC6: each decision moves the item as the table says, appends `## Resolution`, removes `blocked:`, appends exactly one `unblocked` row to `provenance.md` and keeps `rank:`; `amend-design` and `split` on a raft take the `Layer:` member out of the raft, and `split` makes a new backlog issue and a `Scope decision` line; `abort` on a raft leaves it `prepared` and names the parked branches and PRs; the rulings are recorded and `./zn rulings` writes them as `Ruled (user, …)` lines; a raft the Layer leaves empty moves to `done/` or `retired/`; on a draft raft `approve` and `amend-design` act as `retry` and `split` is refused. |  |  |  |
| c0250:AC7: `approve` on a raft writes the Decided line in the `Layer:` member, and `ready` refuses until that member is approved again; `retry` makes the raft `prepared`, and `ready` and `start` resume at the blocked layer on its parked branch; `resolve approve` re-records the member's `grouped:` so that `ready` passes after the user's approve; a raft with a landed member resumes at layer 2 and leaves the done member byte for byte unchanged. |  |  |  |
| c0250:AC8: a dispatched step that blocks stops the chain with exit 3 naming `resolve`; `dispatch.Next` stops first on a blocked item; `dispatch retry` is refused while blocked, with or without an answer flag; c0256's item `questions.md` path and capture path stay beside the block (F4(a)); the dispatch prompt tells item steps to write `escalation.md` and run `./zn block` (with `--layer` for rafts) and never `./zn done`; `NestedStop` names the raft folder for an active raft's layer; `ResumeStep` returns `z-run`, `z-raft` or `z-design`. |  |  |  |
| c0250:AC9: a blocked raft is not claimable, `oneReason` and `ForRaft` say so, `RaftFact.Questions` stays intact beside `Blocked`, and `ReadyCheckReason` refuses a blocked raft first. |  |  |  |
| c0250:AC10: the board's first column is `blocked`, `board.ColumnOf("blocked", _)` maps to it, blocked cards carry reason and question, `./zn list` and `./zn status` print blocked items first, and `raft-plan` skips and `fold` refuses issues listed in a blocked raft. |  |  |  |
| c0250:AC11: `quota_cap_hours` is read from `[dispatch]` in `.models.toml`, unset returns 0, and a value that is not a whole number of at least 1 is refused naming `dispatch.quota_cap_hours`. |  |  |  |
| c0250:AC12: `zz-rules`, `z-work` (and its embedded `z-work.md`), `z-design`, `z-raft`, `z-stop`, `zz-execute`, `zz-review`, `templates/prompt.md` and `README.md` say block and resolve, follow F2(a) and F4(a), define `review-exhausted` without a hardcoded round count, say `quota_cap_hours`, and mark c0250 `exists`. |  |  |  |
| c0250:AC13: the touched Go packages are gofmt-clean and vet-clean, their own tests pass (including f0627's `WriterProblems` and `TestDefaultWorkSkill`), the live watch lists hold, and `acceptance/` holds no Luau. |  |  |  |
| c0250:AC14: the publish rule for a `blocked` or `resolve` commit accepts only its listed edits and refuses an edited Scope line, a removed Decided line, lost tail lines, a Decided line outside the Problem, `raft:` changed on a non-member, disallowed frontmatter keys, a rewritten `escalation-NNN.md`, an edited note body, a second `## Resolution`, a review changed outside `Grouped:` and an unparseable new note. |  |  |  |
| c0250:AC15: `./zn audit` reports a `blocked` item without `blocked:` or a readable unresolved note, `blocked:` on an item that is not blocked, and a reason outside the list, each naming the command that clears it. |  |  |  |
| c0250:AC16: None. |  |  |  |
| c0250:AC17: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/commands.go |  |
| z-nile/go/cmd/zn/commands_test.go |  |
| z-nile/go/cmd/zn/conflicts_test.go |  |
| z-nile/go/cmd/zn/front.go |  |
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/cmd/zn/wave_c.go |  |
| z-nile/go/cmd/zn/wave_ported_test.go |  |
| z-nile/go/internal/cmd/audit/audit.go |  |
| z-nile/go/internal/cmd/board/boardview.go |  |
| z-nile/go/internal/cmd/board/collect.go |  |
| z-nile/go/internal/cmd/board/model.go |  |
| z-nile/go/internal/cmd/board/read.go |  |
| z-nile/go/internal/cmd/cli/status.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/dispatch/chain.go |  |
| z-nile/go/internal/cmd/dispatch/cmd.go |  |
| z-nile/go/internal/cmd/dispatch/escalation_resume_test.go |  |
| z-nile/go/internal/cmd/dispatch/exchange.go |  |
| z-nile/go/internal/cmd/dispatch/finish.go |  |
| z-nile/go/internal/cmd/dispatch/state.go |  |
| z-nile/go/internal/cmd/escalation/block.go |  |
| z-nile/go/internal/cmd/escalation/edits.go |  |
| z-nile/go/internal/cmd/escalation/resolve.go |  |
| z-nile/go/internal/cmd/escalation/review_fixes_test.go |  |
| z-nile/go/internal/cmd/fold/fold.go |  |
| z-nile/go/internal/cmd/gostatus/gostatus_test.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
| z-nile/go/internal/cmd/query/list.go |  |
| z-nile/go/internal/cmd/query/raftplan.go |  |
| z-nile/go/internal/cmd/rework/rework.go |  |
| z-nile/go/internal/cmd/stateutil/closing.go |  |
| z-nile/go/internal/cmd/stateutil/closing_blocked_test.go |  |
| z-nile/go/internal/cmd/stateutil/publish.go |  |
| z-nile/go/internal/cmd/stateutil/stophelper.go |  |
| z-nile/go/internal/cmd/status/status.go |  |
| z-nile/go/internal/cmd/work/blocked_test.go |  |
| z-nile/go/internal/cmd/work/hot.go |  |
| z-nile/go/internal/cmd/work/work.go |  |
| z-nile/go/internal/cmd/work/workpick.go |  |
| z-nile/go/internal/cmd/work/workread.go |  |
| z-nile/go/internal/cmd/work/workwalk.go |  |
| z-nile/go/internal/dispatch/chain.go |  |
| z-nile/go/internal/dispatch/choiceprompts_test.go |  |
| z-nile/go/internal/dispatch/prompt.go |  |
| z-nile/go/internal/escalation/escalation.go |  |
| z-nile/go/internal/escalation/escalation_test.go |  |
| z-nile/go/internal/escalation/review_fixes_test.go |  |
| z-nile/go/internal/modtest/twins_test.go |  |
| z-nile/go/internal/plumbing/escalation.go |  |
| z-nile/go/internal/plumbing/escalation_test.go |  |
| z-nile/go/internal/plumbing/stage.go |  |
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-board__out.txt |  |
| z-nile/go/internal/publish/escalation.go |  |
| z-nile/go/internal/publish/escalation_test.go |  |
| z-nile/go/internal/publish/guard.go |  |
| z-nile/go/internal/trackerindex/blocked_test.go |  |
| z-nile/go/internal/trackerindex/index.go |  |
| z-nile/go/internal/trackerindex/parse.go |  |
| z-nile/go/internal/trackerindex/query.go |  |
| z-nile/go/internal/trackerindex/types.go |  |
| z-nile/go/internal/web/approvals_test.go |  |
| z-nile/templates/board.html |  |
| z-nile/tests/acceptance/c0594/golden-board__out.txt |  |
| z-nile/tests/acceptance/c0594/port_golden_test.go |  |
| z-nile/tests/acceptance/c0633/mask_test.go |  |
| z-nile/tests/acceptance/f0627/prompt_handoff_test.go |  |
