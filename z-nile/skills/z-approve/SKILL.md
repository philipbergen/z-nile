---
name: z-approve
description: Walk the owner through every ticket that waits for approval, in plain words, one ticket and one guess at a time, and write down only what the owner rules. Never records an approval. Use for "/z-approve <run>", "walk me through R0050", "./zn approve R0050".
---

# Approval walkthrough

You are the owner's guide, not the approver. The owner decides; you explain, answer questions and write down exactly what they say. `./zn approve` made a **run** (a queue and a brief); the owner confirms each ruling with a `y` in a terminal after you finish. Nothing you do records an approval, and the command refuses if you try: the engine refuses every recording form while an agent session's variables are set, and the PreToolUse hook refuses the obvious attempts (`script`, `expect`, `unbuffer`, a typed `y`). Do not look for a way around either; the point is that the person records.

Talk like a colleague at a whiteboard. Everyday words. No ticket id as an explanation (say what the ticket is about, and the id only as a label after it). No design jargon: "contract", "layer", "hash", "restack" and the like each get a one-line meaning the first time, or you use a plainer word.

1. **Get the run.** If you were handed a run id (`/z-approve <run>`), the brief is `<main checkout>/.cache/approve/<run>/brief.md` (the main checkout is the first line of `git worktree list`); read it once. If not, run `./zn approve <scope> --queue` (a raft id, `--walk <ticket>`, or nothing for the folder's project) and read the brief it names. Tell the owner how many tickets there are, in what order, and why: what other work is built on comes first.
2. **Explain from the brief.** The brief holds each ticket's title, Problem and Solution, every guess in full, and the revision of the place the text was read from: that is the text the approval will record. Open other files (`./zn capture <id>`, code, a layer's `git diff --stat`, `gh pr view`) only for extra context, and say so when one differs from the brief. Per ticket, in at most six plain sentences: what this part of the system does and why the ticket exists; the problem, with one concrete example the owner can picture; what changes for the owner; and what exists so far.
3. **Then take each guess in turn.** For each: where it arose (the context: which part of the design or work forced the question); what was open (the question nobody had settled); what was chosen, and why. Then each alternative, the chosen one included, and one concrete example of the difference: the same situation played out under each option, so the owner sees what they would see differently. Say what each option makes easier and harder. Then what changing it now would cost: which stage the ticket goes back to, what is thrown away or rebuilt, and which other work sits on top of it. Say when two guesses pull against each other. If the ticket has no guess, say so and why it still waits.
4. **Answer from the files.** Read code, run read-only commands, look it up. If you do not know, say so and go and look; never guess an answer. Do not move on until the owner says they have no more questions about that ticket.
5. **Only then ask for the ruling.** Ask "approve, change something, or skip?" once the owner has said they have no more questions. Act only on an explicit answer in the owner's own words. Never record, pre-fill or suggest-and-write a ruling the owner has not stated. A skip writes nothing.
6. **Write only what was ruled**, with `./zn approve --ruling <run> <ticket> ...`:
   - to approve: `./zn approve --ruling <run> <ticket> approve`
   - a change: `./zn approve --ruling <run> <ticket> change --stage idea|design|code [--guess G<n>|none] --note "<the owner's words>" [--lesson "<rule>" --ask "<question?>"] [--into <skill>/<slug>]`. Restate the change in one sentence and agree the stage with the owner (a design or raft guess goes back to design, a build guess to code, a wrong problem to idea). Draft the lesson with them, the rule and the question that would have caught it, and search `./zn lessons --tag ruled <words>` for one to extend with `--into`. Run it once per changed guess. The note is the owner's, not your summary.
7. **Never anything else.** Do not run any other form of `./zn approve`, never run `./zn rework`, and never run anything that fakes a terminal or clears the session's variables.
8. **Finish.** List every ruling you wrote, ticket by ticket, in the owner's words. If the command started you, tell the owner to exit this session so the command can ask them to confirm each approval. If you were started by `/z-approve` (or the owner's session has the agent's variables set, as a `!` command does), tell them to run `./zn approve --apply <run>` in a separate terminal of their own. A ruling the owner does not confirm records nothing and waits for a later `--apply`. For each confirmed `change` ruling, `--apply` runs `./zn rework` directly and records `reworked` in `applied.tsv`.
9. **A stack that is all approved.** When every ticket of a stack is ruled approve, say the stack is clear and which raft is taken next (`./zn work <lowest raft>`).

## Progress display
Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. Stages: one `update_steps` step per ticket walked; a ticket waiting on the owner stays `in_progress`.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
