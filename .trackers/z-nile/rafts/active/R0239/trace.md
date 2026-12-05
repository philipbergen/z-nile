# Trace: R0239

Commit: 4b570306284142fb41729028d2ee175304f2bed2

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0506:P1: The repository has no root README.md on `main` or on this branch, so developers who already use AI agents have no entry point. |  |  |  |
| c0506:S1: Add only a root README.md, opening with the user's exact hook and then exactly four parts: what it is, what it does, how it works (the stages, where the person acts, and that the unattended `./zn dispatch` never guesses), and how to get started in this repository, saying that another repository is not supported yet, with every command checked against main when written. |  |  |  |
| c0506:AC1: The root `README.md` opens with the owner's hook, word for word and nothing else before the first section: `# z-nile`, the bold line `You bring ideas and approve designs. AI agents carry everything in between.`, and the paragraph `Stop babysitting five terminals. Workers pick up tickets, design, build, review and follow dependencies from the bottom. When they need a decision they record a guess and keep going. Nothing lands until you say yes.` (R1) |  |  |  |
| c0506:AC2: After the hook come exactly four `##` sections, `What it is`, `What it does`, `How it works`, `How to get started`, in that order, each with text, and no other `##` heading. (R2) |  |  |  |
| c0506:AC3: The README carries no proof numbers: no digit in its prose outside code, link targets, HTML tags and ordered-list numbering. (R3) |  |  |  |
| c0506:AC4: `## How it works` names the seven stages in bold, in the order idea, design, bundle, code, review, approval, landed; names where the person acts (`/z-idea`, `./zn approve <id>`) and `./zn done`; and one paragraph says that `./zn dispatch` never guesses. (R4) |  |  |  |
| c0506:AC5: `## How to get started` says to fork, links `SETUP.md`, says `Using it in another repository is not supported yet.`, and gives, in order, `z-nile/setup.sh`, `/z-idea`, `/z-design <id>`, `./zn approve <id>`, `./zn ready <id>` and `/z-code <R-id>`. (R5) |  |  |  |
| c0506:AC6: Every `./zn` command the README names is one `./zn --help` lists, and every `/z-` or `/zz-` skill it names exists under `z-nile/skills/`. (R6) |  |  |  |
| c0506:AC7: Every relative link in the README resolves to a file or folder of the checkout. (R7) |  |  |  |
| c0506:AC8: `z-nile/README.md` and `SETUP.md` are unchanged from the branch point. (R8) |  |  |  |
| c0506:AC9: Outside the tracker folders, the branch changes only `README.md`, `z-nile/tests/acceptance/c0506/` and skill lessons. (R9) |  |  |  |
| c0506:AC10: JC1: Every claim the README makes is true on `main` and reads well to a developer who already uses AI agents. Rubric: the final reviewer checks each sentence of What it does, How it works and How to get started against the source the Design's "Sections and the facts each must state" names (or the code, where it moved since), and fails the criterion for any sentence that is false on the reviewed tree, any step of How to get started a newcomer in a fresh fork could not follow as written (a missing prerequisite, a wrong order, a command run in the wrong place), any jargon a newcomer would not know that the README uses without a plain meaning (raft, worktree, gate), or any wording of the hook other than the user's. Pass: none of these. |  |  |  |
| c0506:AC11: None. |  |  |  |

## Source files

| file | claims |
|---|---|
