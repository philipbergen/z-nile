---
name: z-ready
description: Ready a raft for execution, which claims it, moves it and its issues to `active/` on origin/main with their `check.sh` paths rewritten, and writes the self-contained prompt to `<root>/rafts/active/<R-id>/prompt.md` (beside the raft, in its project root) for any agent (Opus, Grok, ...) to deliver one layer per ticket. An issue with no raft goes to z-raft first. Also used to regenerate the prompt. Use for "ready a raft", "ready R0010", "/z-ready".
---

# Ready a raft

1. **Resolve the target.** Given an issue ID, the target is its raft. If the issue has no raft, stop: z-raft makes one (`./zn raft-plan`, or `./zn new raft … <id> --project <name>`) in its rafting worktree and merges it. A prompt for an undesigned issue defeats the purpose. One exception, the light path: an issue in no raft that is `design: ready`, `risk: easy`, has no unlanded dependency and no `Overrides:` entry in its Regression guard is readied by `./zn ready <issue>` itself, which makes its `single: true` raft in the same tracker-only claim commit (with a `Light: true` trailer), so there is no rafting step (and, c0435, no design review when its design is a short note, z-design, The easy path); its raft's one review is the final review, as every raft's is (c0458). Any other raftless issue is refused, naming z-raft.
2. **Check readiness.** First, **scope**: each member's title, Problem and Solution ideas match its capture (`./zn capture <id>`; z-design, **Scope is what was captured**) apart from added detail and decision lines, and a capture whose header carries any marker (`(no capture commit: …)`, `(ambiguous: …)` or `(history before … not followed: …)`) counts as not matching until the Problem has a `Scope decision (user, …)` line that confirms the item's scope. If one doesn't, stop and ask the user. Their answer lands as a `Scope decision` line through a pull request merged with the subject `tracker: scope <id> <what>` (a `tracker: new` subject would make the whole prepared document the new capture) before you ready the raft. If they restore the captured scope instead, the raft goes back to prep. `./zn ready` enforces every rule below except the acceptance specs one, and refuses with the reason, naming the item; read them so you can explain a refusal.
   - The raft and every member are `design: ready`.
   - An approval is not needed to ready a raft: `./zn done` asks for it, and for a contract that changed since. A member with no approval still readies; its raft waits at `wait` in `./zn work next` until the person approves (`./zn approve <id>`, run by the human in a terminal, from anywhere in the checkout; z-work skill, Guess mode). (Rule: under `./zn dispatch`, `ready` still asks for every member's approval first.)
   - Every issue has a `check.sh` with at least one `check`.
   - The acceptance specs that each `check.sh` names exist. `ready` doesn't check this one, so look before you run it.
   - `./zn status <R-id>` prints `prepared`: the prep PR has merged and main is current.
   - Every `depends_on` of a member issue that isn't a member of this raft names an item in `done/` (`./zn find <id>`), for example the chore that removes a promoted spec the issue overrides. If one isn't, stop and say which.
   - The executing agent starts from origin/main, so it must see the same files.
   - A raft built on a raft that has not landed is readied with `./zn ready <R-id> --on <R-id>`: its first layer is cut from the other raft's top layer (`<R-id>/base`), and `./zn work next` offers it only when that is the next action.
3. **Ready it.** In the main checkout, run `./zn sync` first, then `./zn ready <id>`. It checks the main checkout is on `main` and clean, claims the raft, and publishes one tracker-only commit that moves the raft and its issues to `active/` on `origin/main`, with every item path in their `check.sh` files rewritten. It then pulls the main checkout (a fast-forward) and writes `<root>/rafts/active/<R-id>/prompt.md` beside the raft, which git ignores.
   - The prompt fills in `z-nile/templates/prompt.md` with this raft's theme, order and interfaces, and names every other file by path: the raft document, each issue's document, its `check.sh` and its `acceptance/` directory, the architecture map, and the skills the executor follows. Those skills are z-nile's `zz-execute`, `zz-rules`, `zz-arch`, `zz-test` and `zz-review`, then every skill of the raft's own project (`pickman/skills/*` for a pickman raft; none more for a z-nile raft), each from its real folder, with when to read it. None of their text is pasted.
   - Lessons are not listed. Search with `./zn lessons <terms>` when you are about to do something a lesson might cover.
   - The design-review history isn't included. Its outcomes are already folded into the documents.
   - Running it again on an active raft regenerates the prompt from the current documents and makes no commit.
4. **Report** the character count and a 3-line outline: mission, issues, and the number of Checked criteria, plus the plan's last line (`parallel: yes` or `parallel: no`, from `./zn workstreams <R-id>`). The next step is `/z-code <R>` in a Claude session started in the main checkout, which enters the raft's worktree (`./zn worktree <R>`) itself.

To change what every prompt contains, edit `z-nile/templates/prompt.md` or the skills. Don't hand-edit individual prompts.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
