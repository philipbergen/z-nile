---
name: z-ready
description: Ready a raft for execution, which claims it, moves it and its issues to `active/` on origin/main with their `check.sh` paths rewritten, and writes the self-contained prompt to `<root>/rafts/active/<R-id>/prompt.md` (beside the raft, in its project root) for any agent (Opus, Grok, ...) to deliver one layer per ticket. An issue with no raft is readied alone: ready makes its single raft in the claim commit. Also used to regenerate the prompt. Use for "ready a raft", "ready R0010", "/z-ready".
---

# Ready a raft

1. **Resolve the target.** Given an issue ID in a raft, the target is its raft. A prepared issue in no raft is readied alone (f0464): `./zn ready <issue>` makes its `single: true` raft in the same tracker-only claim commit, so there is no rafting step. The raft is light (`light: true` in its document and a `Light: true` trailer) only when light.luau accepts the ticket (`design: ready`, `risk: easy`, no unlanded dependency, no `Overrides:` entry in its Regression guard, and a complete short note when it has no design review); a light raft skips the separate code review and the final review covers the code (c0458: every raft's one review is the final review), and any other single raft is built and reviewed as any raft. Outside `./zn dispatch`, `./zn ready <issue> --on <R-id>` builds it on the finished, unlanded raft that delivers its unmet dependencies (an `On: <R-id>` trailer). A prompt for an undesigned issue defeats the purpose: `ready` refuses an issue it cannot ready alone and names the reason.
2. **Check readiness.** First, **scope**: each member's title, Problem and Solution ideas match its capture (`./zn capture <id>`; z-design, **Scope is what was captured**) apart from added detail and decision lines, and a capture whose header carries any marker (`(no capture commit: …)`, `(ambiguous: …)` or `(history before … not followed: …)`) counts as not matching until the Problem has a `Scope decision (user, …)` line that confirms the item's scope. If one doesn't, stop and ask the user. Their answer lands as a `Scope decision` line through a pull request merged with the subject `tracker: scope <id> <what>` (a `tracker: new` subject would make the whole prepared document the new capture) before you ready the raft. If they restore the captured scope instead, the raft goes back to prep. Run `./zn ready <id>` in step 3 to check the raft's mechanical readiness; check the points below before running it.
   - Pre-code approval (`f0465`): `normal` and `risky` members must have a holding approval (and no open rework or rework newer than their approval) before `./zn ready` and before coding; `easy` members still ready without pre-code approval and wait at `./zn done` if they have guesses or `Lands: approved`. Approval is recorded via `./zn approve <id>`, run by the human in a terminal, from anywhere in the checkout (z-work skill, Guess mode). (Rule: under `./zn dispatch`, `ready` still asks for every member's approval first.)
   - The acceptance specs that each `check.sh` names exist. `ready` doesn't check this one, so look before you run it.
   - Every `depends_on` of a member issue that isn't a member of this raft names an item in `done/` (`./zn find <id>`), for example the chore that removes a promoted spec the issue overrides. If one isn't, stop and say which.
   - The executing agent starts from origin/main, so it must see the same files.
   - A raft built on a raft that has not landed is readied with `./zn ready <R-id> --on <R-id>`: its first layer is cut from the other raft's top layer (`<R-id>/base`), and `./zn work next` offers it only when that is the next action.
3. **Ready it.** Once readiness checks pass, run `./zn sync` and then `./zn ready <id>` in the main checkout; its published tracker-only commit rewrites item paths in `check.sh`, and git ignores the written `prompt.md`.
   - The prompt fills in `z-nile/templates/prompt.md` with this raft's theme, order and interfaces, and names every other file by path: the raft document, each issue's document, its `check.sh` and its `acceptance/` directory, the architecture map, and the skills the executor follows. Those skills are z-nile's `zz-execute`, `zz-rules`, `zz-arch`, `zz-test` and `zz-review`, then every skill of the raft's own project (`pickman/skills/*` for a pickman raft; none more for a z-nile raft), each from its real folder, with when to read it. None of their text is pasted.
   - Lessons are not listed. Search with `./zn lessons <terms>` when you are about to do something a lesson might cover.
   - The design-review history isn't included. Its outcomes are already folded into the documents.
   - Running it again on an active raft regenerates the prompt from the current documents and makes no commit.
4. **Report** the character count and a 3-line outline: mission, issues, and the number of Checked criteria, plus the plan's last line (`parallel: yes` or `parallel: no`, from `./zn workstreams <R-id>`). The next step is `/z-code <R>` in a Claude session started in the main checkout, which enters the raft's worktree (`./zn worktree <R>`) itself.

To change what every prompt contains, edit `z-nile/templates/prompt.md` or the skills. Don't hand-edit individual prompts.

## Progress display
Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. Two steps (ready, report): `update_steps` is optional and the Status Block at the end is enough.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
