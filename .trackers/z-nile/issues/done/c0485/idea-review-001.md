# Idea review 001

## Findings

- F1: Solution sentence 1 does not make the Problem false, because its list (z-nile skills, prompt templates, harness hooks) leaves out other places that make a session type `./zn`. `AGENTS.md` is loaded every turn and names `./zn` on 7 lines; the projects' own skills (`pickman/skills`, `arcade/skills` and the rest) name it too. The engine's printed next-command lines also say `./zn` (for example the refusals in `z-nile/engine/boundcmd.luau` at lines 604, 606 and 780), and non-goal 2 can be read as forbidding a change to them. Separately, the `.claude/settings.json` allow list pre-approves only `Bash(./zn list:*)` and its siblings, so the swept skills' bare `zn list` loses its pre-approval. The idea needs to either name these in the Solution or fence them out in a non-goal.

## Verdict

revise
