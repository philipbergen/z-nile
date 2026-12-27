# Trace: R0471

Commit: ec2296bff31dae42af1083b0306684e905b9d737

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0423:P1: `./zn approve <issue-id>` records one ticket's approval and `./zn guesses` prints one ticket's guesses, but no command gathers every ticket in a tributary or raft that waits on approval and walks the owner through each guess. | .trackers/z-nile/issues/active/f0423/f0423.md:65 | .trackers/z-nile/issues/active/f0423/check.sh:34 | z-nile/go/internal/cmd/approve/walk.go:365 |
| f0423:P2: A raft whose ticket depends on a ticket in another, unapproved raft starts from `main` rather than from that ticket's layer branch, and a ticket whose guess sits at the idea or design stage has no layer branch for dependent work to build on. | .trackers/z-nile/issues/active/f0423/f0423.md:30 | .trackers/z-nile/issues/active/f0423/check.sh:34 | z-nile/go/internal/cmd/approve/gather.go:604 |
| f0423:P3: No command sends a ticket back to the stage that owns a rejected guess (idea, design or code), rebuilds what was built on top of it, or writes a lesson for the changed guess. | .trackers/z-nile/issues/active/f0423/f0423.md:73 | .trackers/z-nile/issues/active/f0423/check.sh:35 | z-nile/go/internal/cmd/rework/lessons.go:126 |
| f0423:S1: `./zn approve <tributary / raft / ticket>` lists every ticket in that scope that waits on approval and starts the owner's AI CLI on a walkthrough that, for each ticket, explains the ticket in plain terms and then each guess: what was open, what was chosen, the alternatives, their pros and cons, and what changing it now costs. | .trackers/z-nile/issues/active/f0423/f0423.md:65 | .trackers/z-nile/issues/active/f0423/check.sh:34 | z-nile/go/internal/cmd/approve/gather.go:595 |
| f0423:S2: The walkthrough records each approval per ticket with the existing design, checks and guesses hash, and no raft with an unapproved guess enters its final gating review. | .trackers/z-nile/issues/active/f0423/f0423.md:99 | .trackers/z-nile/issues/active/f0423/check.sh:38 | z-nile/go/internal/cmd/work/work.go:609 |
| f0423:S3: A raft that depends on a ticket in another, unapproved raft starts its first layer from that ticket's layer branch instead of `main`; when the prerequisite's guess sits at the idea or design stage, that ticket's prep branch is the base, and the dependent layers are restacked onto its layer branch once it exists. | .trackers/z-nile/issues/active/f0423/f0423.md:30 | .trackers/z-nile/issues/active/f0423/check.sh:34 | z-nile/go/internal/cmd/approve/gather.go:604 |
| f0423:S4: When every ticket in a chain of dependent rafts is approved, the rafts land from the bottom up, each with its existing `./zn done` merge. | .trackers/z-nile/issues/active/f0423/f0423.md:52 | .trackers/z-nile/issues/active/f0423/check.sh:36 | z-nile/go/internal/cmd/done/done.go:533 |
| f0423:S5: A change the owner asks for sends the ticket back to the stage that owns the guess, puts it back in the work queue once the change is made, restacks or rebuilds every layer and raft built on top of it, and writes one lesson per changed guess under the step that guessed wrong. | .trackers/z-nile/issues/active/f0423/f0423.md:73 | .trackers/z-nile/issues/active/f0423/check.sh:35 | z-nile/go/internal/cmd/rework/lessons.go:126 |
| f0423:AC1: `./zn approve <tributary> --queue` lists only the waiting tickets belonging to `<tributary>` (and upstream dependencies), handles `unsorted` and empty valid tributaries, and refuses an unknown tributary name while listing valid names. | .trackers/z-nile/issues/active/f0423/f0423.md:65 | .trackers/z-nile/issues/active/f0423/check.sh:34 | z-nile/go/internal/cmd/approve/gather.go:604 |
| f0423:AC2: `./zn rework <issue-id> --lessons` works without a terminal, writes one lesson file under the skill mapped from the guess's step (or stage when no guess; `z-idea` for `idea`), appends a matching `harvest.md` note, updates `--into` when specified, is idempotent on re-run, and refuses in the main checkout or for a missing `--into` target. | .trackers/z-nile/issues/active/f0423/f0423.md:73 | .trackers/z-nile/issues/active/f0423/check.sh:35 | z-nile/go/internal/cmd/rework/lessons.go:126 |
| f0423:AC3: `./zn lessons --check` accepts a single-item lesson tagged `ruled` with one harvest source (while still rejecting an untagged single-item lesson), and `./zn done` refuses a member whose `rework.md` has a `Lesson` entry missing its `harvest.md` note. | .trackers/z-nile/issues/active/f0423/f0423.md:89 | .trackers/z-nile/issues/active/f0423/check.sh:36 | z-nile/go/internal/cmd/done/done.go:533 |
| f0423:AC4: `./zn guess` prints up to 3 `ruled` lessons sharing words with `--open`, and `./zn approve <scope> --queue` includes up to 3 matching `ruled` lessons in `brief.md`. | .trackers/z-nile/issues/active/f0423/f0423.md:94 | .trackers/z-nile/issues/active/f0423/check.sh:37 | z-nile/go/internal/cmd/guess/guess.go:115 |
| f0423:AC5: `./zn work next <R>` pauses with `wait` before `final-review` when a built member has unapproved guesses (naming the member and `./zn approve <R>`), while keeping zero-guess `post-code` rafts moving through `final-review` to their single pre-land pause. | .trackers/z-nile/issues/active/f0423/f0423.md:99 | .trackers/z-nile/issues/active/f0423/check.sh:38 | z-nile/go/internal/cmd/work/workread.go:1123 |
| f0423:AC6: `./zn approve <scope> --queue` includes `- mockup: <itemDir>/mockup/index.html` in `brief.md` when that file exists (omitting it when absent), and `z-design`, `zz-review`, `z-approve`, `z-work`, `zz-execute`, and `zz-rules` document mockups (`philip-bergen.com` palette, zero purple), searching `ruled` lessons before guessing, and treating assumptions as guesses (`--open "assumed: ..."`). | .trackers/z-nile/issues/active/f0423/f0423.md:107 | .trackers/z-nile/issues/active/f0423/check.sh:39 | z-nile/go/internal/cmd/approve/gather.go:1067 |
| f0423:AC7: JC1: A human reviewer confirms the updated `z-design`, `zz-review`, `z-approve`, `z-work`, and `zz-execute` instructions read cleanly without contradicting existing `f0465` or `f0714` rules. Pass: every required instruction is explicit and unambiguous. Fail: any stale contradiction remains (e.g., calling `rework --lessons` unbuilt or using `z-ticket`). | .trackers/z-nile/issues/active/f0423/f0423.md:107 | .trackers/z-nile/issues/active/f0423/check.sh:39 | z-nile/go/internal/cmd/approve/run.go:488 |
| f0423:AC8: OC1: On a real UI ticket with `<issue-dir>/mockup/index.html` and one guess, run `./zn approve <R>` in a terminal, confirm the walkthrough opens/references the mockup beside the guess, request a change with `--lesson` and `--ask`, then run `./zn rework <id> --lessons` and confirm the new `ruled` lesson appears in `./zn lessons --tag ruled`. | .trackers/z-nile/issues/active/f0423/f0423.md:107 | .trackers/z-nile/issues/active/f0423/check.sh:39 | z-nile/go/internal/cmd/approve/run.go:488 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main_test.go | f0423:AC2 |
| z-nile/go/internal/cmd/approve/approve_test.go | f0423:AC1 |
| z-nile/go/internal/cmd/approve/gather.go | f0423:P1, f0423:P2, f0423:S1, f0423:S3, f0423:AC1, f0423:AC4, f0423:AC6 |
| z-nile/go/internal/cmd/approve/run.go | f0423:AC4, f0423:AC6, f0423:AC7, f0423:AC8 |
| z-nile/go/internal/cmd/approve/walk.go | f0423:P1, f0423:S1, f0423:AC1 |
| z-nile/go/internal/cmd/done/done.go | f0423:S4, f0423:AC3 |
| z-nile/go/internal/cmd/guess/guess.go | f0423:AC4 |
| z-nile/go/internal/cmd/rework/lessons.go | f0423:P3, f0423:S5, f0423:AC2, f0423:AC3 |
| z-nile/go/internal/cmd/rework/rework.go | f0423:P3, f0423:S5, f0423:AC2 |
| z-nile/go/internal/cmd/rework/rework_test.go | f0423:AC2 |
| z-nile/go/internal/cmd/work/work.go | f0423:S2, f0423:AC5 |
| z-nile/go/internal/cmd/work/work_test.go | f0423:AC5 |
| z-nile/go/internal/cmd/work/workread.go | f0423:S2, f0423:AC5 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__queue.txt | f0423:AC1 |
| z-nile/go/internal/porttest/testdata/port/golden-approve__walk.txt | f0423:AC1 |
