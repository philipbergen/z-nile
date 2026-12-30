# Trace: R0600

Commit: 0c2d79f2c3a9782aa3663101e56f0c622329f41c

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0247:P1: z-ticket: confirm that what the user described is what they mean, before the ticket is created |  |  |  |
| c0247:P2: User (2026-11-05): "It should use plan mode to make sure that what the user describe is what they mean". |  |  |  |
| c0247:P3: Now z-ticket sharpens the user's words into the Problem and never checks them with the user, so a misreading survives until prep, where a design review has to find it. Before `./zn new`, z-ticket should show the user what it understood and create the stub only once they approve. |  |  |  |
| c0247:S1: Before creating anything, z-ticket restates the request: the outcome, who is affected, the non-goals, the type (feature, defect or chore) and the project. The user approves or corrects it, and the stub is created from the approved version. |  |  |  |
| c0247:S2: In Claude Code this is plan mode (the restatement is the plan). The skill text states the rule so that other agents confirm in their own way. |  |  |  |
| c0247:S3: A message with several tickets gets one restatement covering all of them, not one stop per ticket. |  |  |  |
| c0247:AC1: z-idea restates the request (title, outcome, who, non-goals, Solution ideas, type, project, overlaps) before anything is created and creates nothing until the user approves. |  |  |  |
| c0247:AC2: a dispatched run asks via questions.md first and exclusively; otherwise plan mode where EnterPlanMode is offered or deferred, and printing or a subagent's return to its lead, in that order. |  |  |  |
| c0247:AC3: one restatement per message, no added design or scope, already-approved restatements count, and only a ticket made from the agent's own finding is filed at once. |  |  |  |
| c0247:AC4: the confirm-intent paragraph appears once, before step 0, unwrapped in comments, and step 0 waits for the confirmation. |  |  |  |
| c0247:AC5: the README's Skills table and flow step 1 name the confirmation, and z-ticket stays a redirect alias. |  |  |  |
| c0247:AC6: z-idea's numbered steps stay strictly sequential starting at `0. **Open a capture worktree first**` (at least 7 headings). |  |  |  |
| c0247:AC7: promoted Go acceptance checks (`c0135`, `c0436`, `f0618`, `f0744`) stay green, acceptance has no .luau, and gofmt is clean. |  |  |  |
| c0247:AC8: None. |  |  |  |
| c0247:AC9: OC1: in a Claude Code session, run `/z-idea` with a one-line request. Plan mode opens with the restatement (title, outcome, who, non-goals, Solution ideas, type, project, overlaps); no `capture-` worktree exists and `zn list backlog` shows no new id until you approve. Reject it once with a correction: a new restatement follows. Then approve, once with each approve choice you use (keep manual approval, and clear context if offered): the ticket is captured through steps 0 to 6 in both cases, with no second restatement and without leaving an unexpected permission mode. |  |  |  |

## Source files

| file | claims |
|---|---|
