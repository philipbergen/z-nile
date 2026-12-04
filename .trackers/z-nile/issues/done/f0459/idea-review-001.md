# Idea review 001

## Findings

- F1: The lifecycle-guard sentence ("refuses to run when an AI session's verified model is not the model of the activity it is recording") cannot be judged true or false for most sessions. `models.SESSION_READ` covers only claude and grok (plus agy after this idea), so a kimi or Cursor session has no verified model at all. A Claude Code session by rule runs each activity in a subagent on a model that is not its own (AGENTS.md, Subagents). The sentence does not say whether the command refuses or runs in either case, and one reading stops every kimi, Cursor and Claude lead session from committing.
- F2: "The idea activity maps every tier to light" answers none of the five Problem sentences. It moves the idea activity from heavy to light for every CLI (`[activities.idea] all = "heavy"` today), and the second non-goal has to carve out an exception for it. It is not part of the smallest solution to the stated problems.
- F3: "No command, check or document reads or mentions ZN_MODEL any more" has no boundary. ZN_MODEL appears in over 50 tracked files, including `done/c0458/results.txt`, the designs, specs and prototypes of c0251, c0253, c0254, c0325, f0421 and active c0348, and two z-design lessons. As written it is false unless finished records and other tickets' designs are rewritten.
- F4: The first non-goal fences off only opencode and kimi, but c0175 is already prepared (`design: ready`, size 750) with the agy-cli adapter and its own agy lineup inside it. The idea does not say what becomes of c0175's agy part, so the line between the two tickets is not drawn.

## Verdict

revise
