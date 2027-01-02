# z-nile

```mermaid
flowchart LR
  subgraph skills["skills: z-nile/skills, project/skills"]
    direction LR
    zticket["z-idea"] --> zdesign["z-design"] --> zraft["z-raft"] --> zready["z-ready"] --> zwork["z-work"]
    zready -.-> zstop["z-stop"]
    zwork -.-> zstop
  end
  steps["zz-execute, zz-review, zz-rules, zz-arch, zz-test, zz-stats (called from inside a step)"] -.-> skills
  tracker[("tracker: ./zn, .trackers/z-nile, .trackers/pickman")]
  models[".models.toml: the model and CLI per step"]
  dispatcher["dispatcher: ./zn dispatch"]
  board["board: ./zn board, a tab per project"]
  skills <--> tracker
  models --> dispatcher
  dispatcher -->|"runs a skill on an item"| skills
  tracker --> board
  board -->|"copies the next command"| skills
```

z-nile takes a one-line idea to a merged, tested pull request. A person decides the idea and approves; AI workers carry everything in between. A ticket moves through seven stages: idea, design, bundle, code, review, approval, landed. Open README.html for the illustrated guide: intention, mechanics and how to use it.

z-nile is the tooling that tracks, designs, gates and delivers the work of every project in this repository. A game is a project: pickman is one, in `pickman/`. The arcade adds five more (c0183): the shared library `arcade`, the start place `portal`, and the games `snake`, `invaders` and `asteroids`, each in its own folder. `artillery` is registered too, a game with its own home `artillery/` (c0549). z-nile belongs to no game.

## Goals
**z-nile's goals, in order. When two conflict, the earlier one wins.**

1. **Every change is the intended change.** Every mistake is caught in review before it merges: in the idea, in the design and in the implementation. Nothing merges that needs rework, causes a regression or has a consequence nobody intended. *Target: no escape after a merge (no defect issue, no revert).*
2. **Humans review ideas and designs; agents do the rest.** Once a design is approved, agents implement, verify and merge without a human. A human is asked again only for what the approved idea and design did not decide.
3. **It costs as little as it can,** in tokens and in wall-clock time, without giving up goal 1 or 2.

**Only the human shortens a check.** An agent never skips or shortens a check that a design or a skill requires. If its cost looks too high, the agent stops and asks, and that question is an escape (the check was designed too expensive).

**An escape** is a mistake found at a later stage than the one that made it. The stages are idea, design, implementation, merge, and after the merge. Each of these is an escape:
- a review finding against an earlier stage's work (a design review that finds a hole in the idea; a code review that finds a hole in the design);
- a question to a human during implementation, verification or merge;
- a question to a human during design that the idea could have settled. A question only the design work could surface is not one; the agent records which it is, with its reason;
- rework: a stopped build, a redesign after approval, a defect issue, a reverted merge;
- a design or spec made stale by a moved `main`, when work was lost (a build already started). Rebasing a design before its build starts is upkeep, not an escape.

**Every escape leaves a lesson.** An escape means an earlier stage was underspecified or badly designed. Its harvest entry names the stage that should have caught it and a lesson (new, or a new source for an existing one), or `one-off: <reason>`. Lessons live in the lessons folder of that stage's skill, which is the system's memory and is read by every CLI. **Work with an escape that has no harvest entry cannot land**; the tracker refuses it, as it refuses an unharvested review finding today.

**The stage's reviewer checks the judgement.** Every "not avoidable" verdict on a design question and every `one-off` is challenged by the adversarial reviewer of that stage as part of its review.

**Measure.** Escapes after a merge: target zero. Escapes between earlier stages: counted per stage, each with its lesson, no numeric target; the count should fall. The 20% rework figure stays in the report as history.

This is the order in which ## Intent below is read when two objectives conflict.

The tracker sees an escape as a review finding whose Erred: or Upstream: step belongs to an earlier stage, a redesign after approval, a stop of a started raft, or an issue that reworks a merged one (zz-rules, Items); the entry names the stage whose work held the mistake (idea, design or implementation, the stage whose review should have caught it; verification and merge mistakes, final review included, are implementation, while merge and after the merge are where escapes are found); a recorded question is c0321's.

## Intent
z-nile exists so that people spend their time on ideas and designs, and agents carry everything after that to merge. This section is the intent, set by the user (2026-11-07, c0264); what of it is built is labelled sub-section by sub-section in How it should work.
- **People work at the idea and the design.** A person brings an idea. z-idea challenges it, keeps the person's words and every question and answer, writes the idea out clean, has it checked against what they said and confirms it with them. z-design turns the confirmed idea into a design with acceptance tests as code, reviewed back and forth, and a person approves it. Apart from resolving a block, and giving a rank when a person wants one, those are the only two stages that ask a person for anything.
- **Workers carry it to merge.** A worker is any AI CLI running `z-work`. It takes a raft and stays with it until it merges, one ticket at a time, then clears its context and takes the next raft.
- **The result stays true to the ask.** Reviews are back and forth, except for the last one, which just verifies that the diff matches the original ask. Before each ticket's layer is complete, that final full-force review compares the original ask, the design and the implementation, without the compromises made on the way, and sends the work back when it went off course.
- **It stays cheap.** Expensive models do every final review; cheaper, faster ones do the work on the way there; the cheapest do the waiting. An expensive model never orchestrates or waits.
- **Every decision has a name.** A ticket says whose idea it was, who approved its design, who unblocked it and which worker delivered it.

## How it should work
Status labels, on every sub-section below and every roadmap row (*captured* is this section's word for an issue that exists as a draft): **exists** (built and on `main`), **designed** (its issue's Design is ready, not built), **captured** (an issue exists as a draft with no design yet). Nothing below is described as built unless it is labelled *exists*. A feature's PR changes its own roadmap row and every label that names it. Older notes in this file written "(cNNNN, planned)" predate these labels and mean not built.

```mermaid
flowchart LR
  subgraph eng["engineer end: any AI CLI, interactive"]
    direction TB
    cap["z-idea: interview, idea, idea review, confirm"]
    des["z-design: design, acceptance tests, review, approve"]
    res["resolve blocks: ./zn resolve"]
    cap --> des
  end
  stack[("ranked stack on origin: tickets, rafts and state on main, heartbeats on branches")]
  subgraph wrk["worker end: any AI CLI running z-work"]
    direction TB
    loop["claim the top raft: lost first, then rank"]
    layer["one ticket at a time: build, review, full-force review, finish its layer"]
    final["final review of the stack, then ./zn done lands it"]
    loop --> layer
    layer --> final
  end
  eng --> stack
  stack --> loop
  final -->|"raft merged: clear context"| loop
  layer -. blocked .-> esc["escalation.md, status blocked"]
  esc -->|"raft released: clear context"| loop
  esc --> res
  res --> stack
```

### Two ends, one stack
- **The engineer end.** You sit in any AI CLI (`claude` and `agent` today; another CLI once its skill support is checked, c0115) in the main checkout and run the front of the pipeline: `z-idea` to capture, `z-design` to sharpen an idea into a prepared issue, the design review. Everything you produce is tracker state merged on `main`: by pull request, or, for a capture or a claim, pushed straight to it (`./zn publish`, `./zn status`). *exists*
- **The worker end.** Any AI CLI runs the back of the pipeline: you start one by hand and run `z-work` in it, or a wrapper launches one headless (`./zn work`), on the same host or another. *captured* (c0253), on top of c0117's dispatcher (`./zn dispatch`, its chain, `.models.toml`, quota fallback, spend), which *exists* (c0117).
- **The only shared thing is `origin/main` and GitHub.** No daemon, no queue server. A worker on another machine needs a clone, its CLIs and a bot credential; the engineer sees it work on the board. *captured* (c0254)

### The idea stage
z-idea writes an idea as checkable outcomes and challenges it once before anything is designed. Today `./zn idea <id>` does this: the `idea` role writes the Problem, Solution and Non-goals, the `idea-challenge` role writes `idea-review-001.md`, the author answers each finding in `idea-refute-001.md`, and what stays disputed goes under `## Open to the human`. `./zn status <id> preparing` is refused, for a ticket captured since (one with an `idea:` key), until the review is on `origin/main` and every open point is ruled by a person. *exists*
- The ticket also keeps the person's ask verbatim, every message of it, dated, and every question z-idea asked with its answer, in order. *designed* (c0260)
- From all of that z-idea writes a clean, fully formed idea, and a clean adversarial reviewer on an expensive model checks that it says what the person said: nothing dropped, added or bent. *designed* (c0260)
- The person confirms the idea as it then stands, and the confirmation is recorded on the ticket. Only a confirmed idea goes to z-design, which works as it does today: a design, acceptance tests as code, a review, a person's approval. *designed* (c0260)
- c0247, which has z-idea confirm intent before it creates a ticket, comes first, and c0260 builds on it.

### The worker
Today a person can run `z-work` in the CLI they opened: that session takes the next prepared raft, or the one named (`./zn work <R>`), says what it took, and carries it layer by layer to `./zn done`. With a raft named it then stops; with none named it goes on to the next raft ready would accept, in the same context, and stops when none is claimable or after two rafts in a row are released as blocked. *exists*

A worker is an AI CLI running `z-work`: `kimi`, `agy`, `claude`, `grok`, `agent` or `deepseek`. *captured* (c0253); the CLIs beyond `claude`, `grok` and `agent`, `deepseek` through `opencode`: *captured* (c0175).
- It claims the first raft in the order and stays with it all the way to merge, delivering it as a PR stack, one ticket at a time.
- It keeps one context for the whole raft, so what it learned on one ticket carries to the next.
- A worker clears its context and picks up the next raft whenever a raft ends: when the raft is merged, or when it is blocked and the worker lets it go. No context carries from one raft to the next.
- It lets go of a raft only when the raft is blocked.
- With no raft named, the worker also designs and readies, on recorded guesses (`./zn guess`): every choice it makes for the person is written down for them to read (`./zn guesses <R-id>`), and nothing unapproved lands. It never guesses under `./zn dispatch`, an idea's open line, or a scope cut.
- When no raft is claimable the worker waits, polling `origin/main` from a plain `./zn` loop with no model running, and it may draft the design of a confirmed idea, which stops at a person's `./zn approve`.
- The worker itself runs on a cheap model: it never orchestrates on an expensive one, and its waiting (for a gate, CI or a review it handed to an expensive model) runs on the cheapest model.
- A CLI that cannot read skills gets the same instructions from a `./zn` command.

### Order
Tickets have no order today. They should: every issue and raft gets a `rank:` (integer, lower first; not the `rank` of `.models.toml`, where a higher one wins). *captured* (c0249)
- An unset `rank:` is the lowest rank, and equal or unset ranks fall back to the ticket number, so the order is always stable.
- Lost work comes first: anything in progress whose heartbeat is stale (`./zn lost` lists it) comes before anything not yet started, whatever its rank, even when a person started it without changing its rank. *designed* (c0265)
- The next item is the first in that order whose `depends_on` are all done, which is not blocked, and whose status is claimable. `depends_on` is a hard constraint; `rank` only orders what is free, so the order works around a blocked item without changing any rank.
- z-idea and z-design leave the rank unset, which appends; only a person sets one, with `./zn rank <id> top|after <id>|unset`. z-raft asks for a raft's rank when it makes the raft, and unset is a valid answer: with no one to answer, the rank stays unset. A rank given to a raft is the raft's own; an unset one takes its members' best. The board shows the stack in order.
- The board shows lost, parked and stale claims, lost first. *designed* (c0276)
- The z-nile app in Omarchy shows the same order, marks lost items, and reorders by drag and drop through `./zn rank`. *captured* (c0257)

### Claiming across hosts
A worker claims an item by publishing the status change on `origin/main`, as `status <id> preparing` and z-ready already do. The push is the lock: a lost race means taking the next item. Each step runs in its own worktree under `.worktree/` on the worker's host, and a worker pushes its layer branch after every commit, so a taker on any host recovers all committed work. The worker's identity (host, CLI, model) goes on its spend rows. *captured* (c0254) (the claim itself *exists*)
- A worker that holds an item beats a heartbeat on it every 5 minutes, as a commit on a heartbeat branch, not on `main`; the branch is deleted when the heartbeat drops or the task completes. An item in progress whose heartbeat is stale is lost. *designed* (c0265)
- Agents keep their claims alive without remembering to beat: the claim paths, every `./zn` command in a worktree, long commands and the dispatcher beat. *designed* (c0275)
- A lost claim is taken over by the next worker as a normal claim, which resumes it and is recorded, and its old owner is refused and told: the takeover deletes the old heartbeat branch and creates a new one, so a worker that comes back learns it lost the claim. *designed* (c0274)
- A takeover discards the old worker's worktree, and a numbered copy recovers its work: the old worker's work is kept, and a numbered copy of it continues the work. *designed* (c0277)

### Autonomous delivery
Unless something blocks, once a person has approved its design, an item is readied, executed, full-force reviewed (its raft's one review, c0458), tested and landed with no human in the loop. Rigor does not drop: tests first, sequestered `check.sh`, the full gate once at the merge, and a merge only when the stack is green and regression-free. This replaces c0117's "stops at a merge" gate: the stack lands through `./zn done`, with the dispatcher's credential, after its own checks. *captured* (c0252)

### Models per command and activity
`.models.toml` names a real model for each stage in its `[roles.*]` table: `idea`, `idea-challenge`, `design`, `design-challenge`, `raft`, `implementation` and `final-review`, each with its CLI, rank, token cap and effort and a fallback list, and spend records the model. No level has a name. *exists*
- Every review runs on an expensive role: `idea-challenge`, `design-challenge`, `final-review`, and `raft` for a raft's review. `idea-challenge` names the role that wrote the text as its `author`, which puts that model last (a review on the writer's own model is allowed, not preferred, and the record says so; the reviewer is still a clean context); `design-challenge` and a raft's review run on the same model as their author. The cheaper `implementation` role builds and the `idea` role drafts. *exists*
- A command refuses a design review or a final review recorded off its role's kind of model. *designed* (c0306)
- The cheapest do the waiting: the dispatcher no longer stops at a gate just to wait, and polls it on the cheapest model of the CLI, so no expensive model waits on a gate. *captured* (c0305)
- Metrics show the cost per model, from the real model on each spend row. *captured* (c0307)

### Reviews by different models
- A reviewer should run on a different model family than the author, and successive rounds rotate. `.models.toml` names `[families]` prefixes and a review pool; the dispatcher orders candidates in priority order (different from author and prior round, then different from author, then same-family fallback). *exists* (c0251); `idea-challenge` names an `author`, which puts that model last in its list (owner, 2026-11-24). *exists*
- Same-family review (Opus reviewing Opus) is fine, but it is the fallback and never the only choice: it runs only when no different-family CLI can (out of tokens or quota, CLI missing). It never blocks the chain.
- Every review records its model and `same-model` status in spend rows, and `[review] frontier` enforces a landing quality floor in `./zn done` (`zn dispatch zz-review <R-id> --mode final --frontier` runs an extra frontier round when needed). Every finding is still harvested into its item's `harvest.md`; `one-off: <reason>` is the default entry, and a lesson file is written only for a mistake that shipped as a defect, that recurs in a later item, or that two items cite.

### The full-force review
Once per raft, on the finished stack, a final review checks that each ticket's design covers its idea and that the implementation delivers the design. It is every raft's one adversarial review (c0458): there is no per-layer code review, so it also applies every check of zz-review's Code mode to `git diff origin/main...HEAD`, judges the design of each ticket with no passing design review (a design review is required only for a `risk: risky` ticket), and may raise a ticket (`Level: <ticket> <level>` in a raft of several), which stops the raft: `./zn stop` empties it, the raised ticket goes back to design and its other members are readied again, each alone (`./zn ready <id>`). Its model and its round cap come from the raft's highest `risk:` (`light`, `heavy`, `ultra`; 1, 2 or 3 rounds). `./zn trace <R-id>` prints a table with one row per claim of the Problem, Solution and acceptance criteria; the reviewer on the `final-review` role cites the design section, the test and the code for each, `./zn trace <R-id> --check` verifies it, `final-review-NNN.md` ends in a verdict, `approve` or `changes`, and `./zn done` refuses a stack without it. *exists*
- It runs in a fresh context with a limited view: the original ask (the verbatim ask, the interview and the confirmed idea), the design and the implementation as given. It sees no design reviews, refutes, harvests, PR comments or worker notes, so it judges the result on its merits and not through the compromises on the way. *designed* (c0262)
- It runs once per ticket, before the next layer starts, as part of that layer's completion. *designed* (c0262)
- Its verdict says plainly whether the work stayed on course, naming each gap against the ask or the design. *designed* (c0262)
- Off course means a redo: back to z-design when the design missed the idea, a rebuilt layer when the implementation missed the design, and then the review again. A second off-course verdict blocks the ticket. *designed* (c0262)

### Escalation to the human
A worker never guesses past a wall; it escalates formally. *exists* (c0250)
- **State.** The item goes to status `blocked` on `origin/main`, so every host and the board see it, with a `blocked:` reason from a closed list:

  | reason | meaning |
  |---|---|
  | `review-exhausted` | no further review round may run and findings remain open |
  | `design-gap` | the work needs a tool, library, dependency or scope the design did not cover |
  | `needs-decision` | an ambiguity only the human can settle |
  | `red-gate` | repeated fix attempts and the gate is still red |
  | `quota` | every CLI stayed out of quota past `quota_cap_hours` in `.models.toml` |
  | `tripwire` | a guard fired (foreign refs, unvetted push to `main`) |

- **The note.** `escalation.md` in the item's folder, merged with the state: reason, what was tried, the open findings or error verbatim, the options with a recommendation, and the exact resume commands. It is in git, not `.cache`, so it works across hosts and replaces c0117's local `questions.md`.
- **The worker moves on.** A block on any ticket of a raft marks the raft blocked. The green layers below the blocked one land now, with one full gate on the top green one. The worker parks the branch and PR, releases its claim, clears its context and takes the next raft that does not depend on the blocked one.
- **You resolve.** The board lists blocked items first with the reason and the question. `./zn resolve <id> <decision>`, where the decision is `amend-design` (back to z-design with the note as input), `approve` (for example accept the new dependency, recorded in the design), `split` (carve out an issue), `retry` (more rounds or attempts) or `abort` (z-stop). The decision is committed to the item, with who made it, and the raft resumes at the blocked layer.
- Nothing else stops a worker.

### Handoff note
What a worker tried and failed survives a deliberate stop. *exists* (f0627)
- **When.** At `./zn stop`, at a switch to another CLI on quota, and when a dispatched step ends with its layer unfinished, the worker appends one entry to `handoff.md` in the raft's folder and commits it on the raft's top layer. A crash, kill, `/clear`, or context or time exhaustion writes none; nor does a finished raft or one a raise-stop emptied.
- **The file.** Entries appended oldest first and never edited, each `## YYYY-MM-DD, <the layer's issue>, <stop|quota|step>` with `### Decided and why`, `### Done and left`, `### Key files` and `### Tried and failed` (`none` when a part has nothing), at most 60 lines each. `z-nile/go/internal/handoff` is its one reader (`Parse`, `Latest`) and holds the two sentences (`ReadFirst`, `WriteAtStop`) that zz-execute, z-work, the raft prompt and the dispatch prompt carry; its own test pins them, the four parts and the cap.
- **Read first.** The next worker reads it before anything else and retries no approach under Tried and failed without first saying in a comment on the raft's pull request what differs this time. `./zn stop` names it (`handoff: <layer>:<path> holds <n> entries, ...`) or warns that the top layer holds none.
- **Landing.** `./zn done` removes it in the binding commit: main never carries one.
- **Notes that stand in for it.** A blocked raft's `escalation.md` (c0250) and a taken-over raft's recovery note (c0277) show the same four parts instead of a second file, rendered with `handoff.Render` and checked with `handoff.NoteProblems`; `handoff.WriterProblems`, run by the package's own test, fails a package that names either note without them.

### Provenance
Every ticket says who did what to it.
- The record is kept on the ticket and appended by the record's command. *exists* (c0263)
- The record holds who confirmed the idea and who set the rank as well: c0260 writes the first row and c0249 the second, through the record's small API. *exists* (c0263)
- `./zn who <id>` prints a ticket's history, oldest first: whose idea it was (the author of the ticket's capture commit), each status change, the merge, and the worker of each delivered layer, read from the ticket's spend rows; what git already knows is read from git and never stored. *exists* (c0280)
- The record gets a row, with its actor, when a ticket is unblocked, rafted or delivered. *exists* (c0282)
- A person approves a design with `./zn approve <id>`, which verifies and opens `<issue-dir>/explainer.html`, asks for `y/n` confirmation, and records the person and a hash of the design sections, the acceptance specs and `check.sh` in the issue's `approval.md`; `ready` and `done` refuse a design that changed since. *exists*
- `./zn approve` appends an `approved` row to the issue's `provenance.md` (the person and the first 12 hex of the design hash, no words; agent-session refusal is already live). *exists* (c0283)
- The board shows each ticket's provenance, the same entries `./zn who` prints. *exists* (c0284)

### Trust
*exists* (c0117).

Workers run with a bot credential that can push branches and open PRs but cannot merge or bypass `main`'s protection; only the dispatcher merges. The guards (git/gh wrapper, publish broker, tripwire) catch honest mistakes and casual misbehaviour; none is a boundary against a determined agent (c0117).

### Roadmap
| piece | issue | state |
|---|---|---|
| `.models.toml`, dispatcher, chain, quota fallback, bot credential | c0117 | exists |
| board, a tab per project | c0118 | exists |
| remote runtimes (`claude-cloud`, `grok-bot`, `cursor-app`) | c0142 | captured |
| nightly dream: `./zn dream`, `./zn dream schedule` | f0533 | exists |
| `agy`, `kimi` and `deepseek` as CLIs | c0175 | captured |
| a raft delivered as a stacked PR set, one layer per issue, each finished before the next | c0248 | exists |
| `rank`, `./zn rank`, `./zn next`, lost first | c0249 | captured |
| `blocked`, `escalation.md`, `./zn resolve` | c0250 | exists |
| cross-model review pool, same-family fallback | c0251 | exists |
| the dispatcher lands a green stack | c0252 | captured |
| `./zn work` pull loop (the interactive session worker exists; the headless loop does not) | c0253 | captured |
| workers on several hosts, worker identity in spend | c0254 | captured |
| the z-nile app in Omarchy: order, lost items, drag and drop | c0257 | captured |
| `./zn publish` usage and a cheap retry | c0258 | exists |
| the capture interview, idea review and confirmation | c0260 | designed |
| the full-force review: limited view, verdict, redo | c0262 | designed |
| provenance: the record and its command | c0263 | exists |
| the heartbeat branch, `./zn beat`, lost work | c0265 | designed |
| take over a lost claim, the old owner told | c0274 | designed |
| automatic heartbeats | c0275 | designed |
| the board shows lost work | c0276 | designed |
| discard and recover a worktree: the numbered copy | c0277 | designed |
| `./zn who`, the history from git | c0280 | exists |
| provenance rows: unblocked, rafted, delivered | c0282 | exists |
| approved provenance row in `./zn approve` and publish | c0283 | exists |
| the board shows provenance | c0284 | exists |
| the dispatcher waits on a cheap model | c0305 | captured |
| commands refuse a review off the review models | c0306 | designed |
| metrics show cost per model | c0307 | captured |

c0248 lands in its single-ticket chore raft `R0352` on the Go engine (`z-nile/go/`). The other worker tickets (c0262, c0280, c0282, c0284, c0307, c0276) are designed one at a time with the user and then rafted; c0264 is this README chore. c0258 (a capture merges with `./zn publish`, which should print usage on `--help` and retry cheaply when `main` moves) is separate.

### Stacked delivery
A raft is delivered as a stack: `./zn start` opens one layer per ticket (a branch and a draft PR on the layer below), in the raft's Order, `./zn finish` makes a layer one commit, `./zn restack` brings the stack onto a moved `main`, and `./zn done` lands it with one `--no-ff` bind after its final review and affected gate. A one-issue raft is a stack of one. *exists* (c0248)
- Each ticket is worked to completion before the next is picked up, by one worker in order, so its context carries over: on a raft readied with `layers: reviewed`, a layer is complete when it is finished, green, and—when its ticket is `risk: risky`—its newest `review-NNN.md` in its issue's folder is settled and current for the finish commit or its patch (`easy`/`normal` layers are reviewed by the landing's final review). A blocked layer stops the layers above it, not the ones below: `./zn done <R> --through <issue>` lands the green prefix with one bind (its own `final-review-NNN.md` and `trace-NNN.md`), keeps the raft in `active/`, and judges the lowest remaining layer against its fork with `main`. *exists* (c0248)

## The five parts
- **The tracker.** `./zn` at the repository root runs the engine, the `zn` program in `z-nile/go/` (Go; `./zn` builds it into `.cache/bin/zn` when its sources changed). Each project keeps its issues and rafts in its own root, `.trackers/<project>/` (z-nile's in `.trackers/z-nile/`), listed in `z-nile/projects.toml`. A repository may optionally register at most one catch-all root project (`root = ".trackers/__root__"`, derived `home = "."`, never named `z-nile`) to own repository-root files outside other registered homes, with root `skills/` and `tests/`; this repository registers none. One counter, `.trackers/next`, numbers every project. The rules are in the zz-rules skill.
- **The skills.** z-nile's skills live in `z-nile/skills/`, and a project's own in `<project>/skills/`. `.claude/skills/<name>` is a committed relative link to each, written by `./zn skills` and checked by `./zn skills --check` in the gate. The `z-` skills are the pipeline, in the order above; the `zz-` skills are called only from inside a step. Both prefixes are z-nile's: a project's skills are named `<project>-…`.
- **The dispatcher.** `./zn dispatch <id>` runs the chain on an item from its tracker state (ticket, design, raft, ready, run), headless and unattended, up to the run's pull request: script steps (`ready`, `raft-plan`, `spend`, …) it runs itself, model steps on the CLIs `.models.toml` orders, moving down the order only when a CLI fails on quota. It stops at a merge gate, at a step's `questions.md` and at a failure, and records each step's tokens and model on its spend row. A running step appends one short line per action (the tool and its target, or the first words of a message) to `.cache/dispatch/<id>/trail.log`, and `./zn dispatch status <id>` prints the last of those lines and the running token count before the step's JSON. Agents run with `z-nile/bin/git` and `gh` first on their PATH. Agents run as your own OS user, so its guards (the wrapper, the publish broker, the tripwire, the merge gates) detect honest mistakes and casual misbehaviour; none of them is a security boundary against a determined agent. A run accepts `main` as it is when it starts, and during the run a rewritten `main` or a commit that is not tracker state and not a pull request's merge stops it. Answers to a waiting question pass via `./zn dispatch retry <id> --answer <text>` (or `--answer-file <path>`) and are kept in order under `exchange/`. The rules are in the zz-rules skill, Dispatch.
- **`.models.toml`.** It says, per model step and CLI (`claude`, `grok`, `agent`), the model, its rank, runtime and `max_tokens`, and the CLI priority order, stacking from the repository root down to the work, as `.gitignore` does.
- **Provenance.** `<ID>/provenance.md` records who decided what that git cannot tell (append-only rows, `./zn provenance record`, checked by `./zn audit`; zz-rules skill, Provenance); `./zn who <id>` derives what git already knows (`idea`, status changes, `unblocked`, `rafted`, `delivered`, `merged`, plus the worker from spend rows) and merges it with the record oldest first (c0280); the engine's merges of `origin/main` unite two writers of it, and zz-rules, Provenance, says how to merge when `./zn sync` stops, and names the actor options (`--actor`, `ZN_ACTOR`) and the shared session markers (`AgentMarkers` in `z-nile/go/internal/boundcmd`); `status <id> new`, `new raft`, `fold`, `recombine` and `done` write the `unblocked`, `rafted` and `delivered` rows (c0282).
- **The board.** `./zn board` writes the whole tracker as one page (`.cache/board.html`): a tab per project, a Flow view of what can be worked now (open rafts and raftless issues in bands by how many steps from workable, each with how many units it unblocks), a Board of its issues as cards in the pipeline's columns with each raft a band behind its members, the review charts, and the next command for each row (c0118). Each item's view lists its Provenance, the same entries `./zn who` prints (c0284). `./zn board --serve` (c0121, planned) serves the same page live.
- **The app.** `./zn app [--open]` makes the live daemon (f0424) serve the app on `127.0.0.1` and prints its URL (`http://127.0.0.1:PORT/`; the port is the OS's pick, or `--port N`; the address is kept in `<state>/http` while it serves, until the next start after a crash, and the port in `<state>/http.last` so that a restarted daemon is asked for the same one and an open tab finds it again; it needs a build of `znlive` that knows `app`: `./zn live build` after the change is on main). Serving is opt-in: a daemon that `emit` or `register` starts opens no port. The daemon answers only GET, only with Host `127.0.0.1:PORT` or `localhost:PORT`, and sends no CORS header, so no other page can read it. `/` is `z-nile/app/index.html` (the app page: its registry of surfaces, a marked mock block for each surface not live yet, and one script line that loads the data layer; read at each request from the checkout you ran from; the daemon itself accepts only a regular `index.html` in a `z-nile/app` folder of the repository or one of its worktrees, up to 4 MiB, and falls back to the main checkout's), `/live.js` is the page's data layer, `/api/state` is the workers and claims as the daemon holds them, and `/api/events` streams a message for every event (state and events carry what the page shows: no host name or pid; at most 64 connections and 16 event streams, and a reader that stops reading is dropped). A public display would need a per-launch token and its own review. Each surface of the page (a view, or a named part of one) is live, painted from the daemon's facts, or mock, drawn inside an outline labelled with the ticket that makes it real ("Mock · f0446"); the rail shows how many are live out of all, and its Coverage view lists every surface with that ticket's status (f0578). Opened from `file://` nothing is fetched and nothing is live. *exists* (f0437, f0578)

## Skills
| skill | step | what it does |
|---|---|---|
| `z-idea` | 1 | after the user confirms a restatement of the request, captures a feature, defect or chore as a backlog issue, in a `capture-<slug>` worktree, merged with `./zn publish` |
| `z-pdi` | pre-idea | records a hunch as a read-only investigation under `<root>/pdis/PNNNN/`, verifies write isolation, and promotes to `z-idea` or closes outside the backlog |
| `z-design` | 2 | designs one issue to `design: ready` and `prepared`: Design, `size:`, `check.sh`, acceptance specs, experiments, the adversarial design review. It makes no raft |
| `z-raft` | 3 | groups prepared issues into rafts only from the members a person names (by default `./zn ready <issue>` readies each ticket alone), writes each raft's Theme, Order and interfaces, and runs a short coherence review for a raft of several issues |
| `z-ready` | 4 | from the main checkout: claims a prepared raft, moves it to `active/`, writes its `prompt.md` |
| `z-work` | 5 | the worker a person starts (`./zn work`, or `./zn work R0010`): one raft, one next action at a time, until it lands or is released |
| `z-code` | 5 | `/z-code R0010` is z-work with that raft named. Under `./zn dispatch` it is the headless code step |
| `z-run`, `z-ticket` | aliases | the old names of `z-code` and `z-idea` (c0436): each is one line that hands over to the new skill, so a session that types the old name still works |
| `z-stop` | any | gives a readied or started raft back; its branch and PR stay |
| `z-approve` | any | walks the owner through every ticket that waits for approval (`./zn approve <R-id>` starts it, `/z-approve <run>` joins a session), one guess at a time, and writes only the rulings the owner states; only `./zn approve --apply`, with a `y` at the terminal, records |
| `zz-execute` | from z-work | the execution protocol: one branch, one PR, experiments, tests first, review, done, merge |
| `zz-review` | from z-design, z-raft and zz-execute | the clean adversarial reviewer: design, raft and final modes (final applies the Code mode checks) |
| `zz-rules` | every step | the tracker's rules: ids, roots, lifecycle, worktrees, merging, spend |
| `zz-arch` | design and build of the tooling | the tooling's code structure |
| `zz-test` | every step | the gate, the spec runner, `check.sh`, sequestration and the guards |
| `zz-stats` | on demand | cost per issue and the rework rate |
| `pickman-arch`, `pickman-test` | pickman's design and build | pickman's code structure, and its game spec tiers |
| `arcade-arch`, `arcade-test`, `portal-arch`, `portal-test`, `snake-arch`, `snake-test`, `invaders-arch`, `invaders-test`, `asteroids-arch`, `asteroids-test`, `artillery-arch`, `artillery-test` | the arcade's design and build (c0184; artillery's, c0549) | each project's code structure (pickman's rules, with the changes the skill states) and its spec tiers |

## A project's home
A project with code has a home, `<name>/`, with its tracker root at `.trackers/<name>/`. `pickman/`, the arcade's five (`arcade/`, `portal/`, `snake/`, `invaders/` and `asteroids/`, c0184) and `artillery/` (c0549) have the same home; the gate checks it for every project of `z-nile/projects.toml` except z-nile, whose home holds the tooling:
- `check.sh`: the project's gate, `exec bash "$(dirname "$0")/../z-nile/check.sh" --project <name> "$@"`.
- `.luaurc`, with the aliases `logic`, `shared`, `tests` and `znile` pointed at the home's own folders (`znile` at `../z-nile`), `arcade` at the library's `src/shared` (`../arcade/src/shared`, the same line in every home, the library's included), and `stylua.toml` and `selene.toml`, the root's.
- `default.project.json`, and any other `*.project.json`: the places the home builds. Every `$path` is a folder of the home, but for the library's two (`../arcade/src/shared` and `../arcade/src/server`), which the default place maps as `ReplicatedStorage.Arcade` and `ServerStorage.Arcade` in every home (c0185). The shared game place is the one other exception (c0648): `portal/games.project.json` may map a registered game's `src/shared`, `src/server` and `src/client`, and only at `ReplicatedStorage.<Game>`, `ServerStorage.Games.<game>` and `ReplicatedStorage.Games.<game>`. A file's `@game` requires resolve through the project file of its place folder that maps the file, `default.project.json` first, and the gate type-checks the folders only another place maps against that place's own sourcemap. A `$path` is a string or `{"optional": "<path>"}`; any other value is reported, because the reader of the project files cannot follow it. The rule also asks Rojo itself what each project file builds, reports a file Rojo reads from outside the home and the library's two folders, a library file Rojo puts anywhere but at its node, and a project file Rojo loads from a mapped folder.
- `src/shared/Logic/` and `src/server/`, and `src/client/` for a place with a client.
- `tests/run.luau` (the shared runner, run from the home), `tests/lib/t.luau` and `renamed.luau` (its re-exports), and `tests/meta/architecture.spec.luau`, `fence.spec.luau` and `home.spec.luau`: the structural rules of pickman-arch, the repository-fence spec and this home rule, each run from the home. `tests/lib/place.luau` (the shared place harness, re-exported) and `tests/place/library.spec.luau` (the shared place spec, called with it) are the home's place tier.
- `skills/<name>-arch/SKILL.md` and `skills/<name>-test/SKILL.md`, linked into `.claude/skills/` by `./zn skills`.
- In its home, `architecture.md`, with one `deps` block.

A new project with code needs its registry entry, its root and `deploy.yml` entry (zz-rules skill, Projects) and this home. Make the home by copying a sibling's and renaming it; the gate's home rule names whatever is missing.

## Design checklists
z-design reads the checklist for the issue's type before it writes the Design:
- `z-nile/skills/z-design/checklists/feature.md`
- `z-nile/skills/z-design/checklists/defect.md`
- `z-nile/skills/z-design/checklists/chore.md`

## Steelman and Avoid
Two short notes keep agents from building on a wrong premise or on an approach the owner already turned down (f0530).
- **Steelman.** Every issue document has a `## Steelman` section after its Solution. z-idea writes a line that starts `Premise:` before a capture whose `risk:` is not `easy` merges: the premise of the ask that may be missing or wrong, with its evidence (a quoted line, or a file in backticks), or `none found`; `./zn publish` refuses a `tracker: new` capture without it. z-design writes a line that starts `Simpler:` before the acceptance checks of a `normal` or `risky` design: the simpler architecture it would choose if the project were its own; `./zn check-design` and `./zn status <id> prepared` refuse a design without it. Both are derived text: they need no anchor in the ask, and nothing blocks on what they suggest.
- **Avoid / Tried & rejected.** An approach the owner rejected is one dated entry in a `## Avoid / Tried & rejected` section, `- YYYY-MM-DD, <where the owner said it>: <the approach>. <why, or what to do instead>` (a continuation line starts with two spaces). The section is added with its first entry and is never empty. An issue keeps the rejections that concern only it in its own document; each project keeps its list in one doc:

| project | its list |
|---|---|
| z-nile | `z-nile/README.md` (its last section) |
| arcade | `arcade/architecture.md` |
| every game and the portal | `<home>/game-design.md` |

z-design reads the issue's own list, its project's and that of every other project a Touched path lies in, and proposes no listed approach without the owner's words in its Design, `Avoid override (user, YYYY-MM-DD): "<their words>" for <the entry's date and ref>`. zz-review raises a high finding when a design or a diff re-proposes one (Design mode and Code mode, **Avoid list**), fixed in its raft (c0394).

## Owner taste
The owner's enduring rulings live in one file for the whole repository, `taste.md` at the checkout's top (f0531), so a fresh agent does not guess against them. It holds at most 60 lines: the Go test `TestRepositoryTasteWithinCap` (`z-nile/go/internal/taste`), which every full gate and every gate that touches `z-nile/go` runs, fails when it holds more or is missing. After its title, `# Taste`, its sections come in this order:
- `## Always` and `## Never`: one rule per line, `- <the rule> (YYYY-MM-DD, <item id>[ <where in it>])`, naming the date and the item of the owner's ruling it distils.
- `## Loved` and `## Hated`: 3 to 5 examples each, `- <the example>: <why, one line> (YYYY-MM-DD, <item id>[ <where in it>])`.
- `## The bar`: the few lines every piece of work is held to.

z-design (step 2), z-work's guess mode and zz-review (Design mode and Code mode, **Taste**) read it, and a finding quotes the exact line a design or a diff breaks; none of them edits it. Only the owner edits `taste.md`, by hand, in a pull request.

Candidates wait in the ignored `<main checkout>/.cache/taste-candidates.md`, which no skill reads. Its first line is `# Taste candidates`, and every other line is one candidate, with no colon before the one that ends its source:
- `./zn approve --ruling <run> <issue-id> approve|change ... --taste "<rule>"` appends `- YYYY-MM-DD, <ticket>[ G<n>] run <run>: <the rule>` (the UTC date of the ruling; no guess for a ruling on none).
- `./zn taste mine [--last N]` writes nothing: it prints the latest N (default 30) owner rulings on `origin/main`, newest first, in the same form, to copy by hand: `- YYYY-MM-DD, <item id> <Ruled|Scope decision|Decided> line <n>: <the owner's words>` for a `Ruled (user, YYYY-MM-DD)`, `Scope decision (user, YYYY-MM-DD)` or `Decided with the user (YYYY-MM-DD)` line of an issue or raft document, and `- YYYY-MM-DD, <item id> rework W<n>: <the owner's words>` for an entry of a `rework.md`.

## The seven stages
A person reads one set of names for where a ticket is: **idea, design, bundle, code, review, approval, landed** (c0436). A bundle is the tickets that belong together, delivered together; z-nile calls one bundle a raft, and its id, its commands and its folders keep that word. The stored `status:` values and folders stand for the stages like this (they are not renamed):

| stage | skill | `status:` | folder |
|---|---|---|---|
| idea | `z-idea` | `new` | `issues/` |
| design | `z-design` | `preparing` → `prepared` | `issues/` |
| bundle | `z-raft` | `prepared` (the ticket gains its raft) | `rafts/` |
| code | `z-code` (`z-work`) | `active` | `active/` |
| review | `z-work`, `zz-execute` | `active` | `active/` |
| approval | `z-approve` | `active`, with an `approval.md` once the owner approves | `active/` |
| landed | `z-work` | `done` | `done/` |

A ticket or raft that left the flow without landing is closed (`./zn close`, `rafts/retired/`).

## The flow
Dominant type per raft: feature (`f`), defect (`d`) or chore (`c`); supporting chore layers may join feature or defect rafts, while chore rafts reject features/defects and feature and defect rafts never mix. Concept-coupled backlog issues pack together under the concept-boundary rule (one cohesive concept stays one ticket regardless of line count). Every project root holds all three, z-nile's included (c0266): a wrong spec is a chore, and a z-nile command, gate or guard that does the wrong thing is a defect (z-idea). A lone issue still gets a raft.
1. **z-idea**: the user confirms a restatement of the request first (plan mode in Claude Code); then, in `capture-<slug>`, the issue merges to `main` with `design: draft` and status `new`. No PR.
2. **z-design**, in `prep-<slug>`: `status <id> preparing` claims one issue; its design, checks and specs are written and reviewed; then `design: ready`, status `prepared`, and its design PR merges. It has no raft yet.
3. **z-raft**, in `raft-<slug>` (the bundle stage, optional — only when a person names several prepared issues to bundle together): each raft is claimed (its status only) and its members' `raft:` lines are written; the raft's own design and, for several issues, a coherence review; then the rafting PR merges.
4. **z-ready**, from the main checkout: the raft and its issues move to `active/`, and the prompt is written (ignored by git). A prepared issue in no raft is readied alone: `./zn ready <id>` makes its single raft in the claim commit.
5. **z-work**: `./zn work` (or `./zn work R0010`) in a session a person opened takes the next prepared raft, or that one, and follows zz-execute one layer at a time. `start` opens a draft PR; experiments, tests, the change, the trace and one clean final review of the stack; `./zn done` promotes the specs, moves the items to `done/` and marks the PR ready; the PR merges when the gate and CI are green. `/z-code R0010` is z-work with that raft named. The session ends when the raft lands or is released.
6. **z-stop**, from the main checkout: an `active` raft goes back to `prepared` and its prompt is deleted. The PR stays open.

`design:` is separate from status: z-design changes an issue's and z-raft a raft's, `draft` → `reviewed` → `ready`.

```mermaid
stateDiagram-v2
  direction LR
  [*] --> new: z-idea
  new --> preparing: z-design claims
  preparing --> new: release the claim
  preparing --> prepared: design ready
  prepared --> preparing: prep again
  prepared --> active: z-ready
  active --> prepared: z-stop
  active --> done: z-work and zz-execute, done, merge
  done --> [*]
```

## Where the work lives
The main checkout stays on `main`; every edit is made under `.worktree/` (zz-rules skill, Worktrees).

| work | worktree |
|---|---|
| capture | `capture-<slug>` |
| prep | `prep-<slug>` |
| rafting | `raft-<slug>` |
| execution | `R0010`, branch `R0010-<slug>`, one PR |
| a skill, doc or config edit | `<area>-<slug>` |

## Adding z-nile to another repository
For zero-copy CLI onboarding in an existing repository, build and install `zn` once from a `z-nile` checkout (`./zn install`) and run `zn init` in the target repo. To vendor `z-nile/` directly in-repo with its own projects and git history:
1. **Prerequisites**: install `git`, `gh` (`gh auth login`), `curl`, `unzip`, `go` 1.24+ (it builds `zn` and `znlive`) and `node` (for board tests).
2. **Copy the tooling**: add `z-nile/` (keeping only the shared test harness under `z-nile/tests/`—`z-nile/tests/run.luau` and `z-nile/tests/lib/`—omitting `z-nile`'s own `z-nile/tests/{acceptance,tooling,meta}/` and `z-nile/tests/slow.tsv`, and clearing this repo's lesson history—`z-nile/skills/*/lessons/*.md`, `z-nile/skills/legacy-lessons.txt`, and `z-nile/skills/graduated.tsv`), `zn`, `scripts/hooks/`, `rokit.toml`, `stylua.toml`, `selene.toml`, `.luaurc`, and `.gitignore` entries (`.cache/`, `.worktree/`, `/.trackers/*/rafts/active/*/prompt.md`).
3. **Register projects in `z-nile/projects.toml`**: include `z-nile` (`root = ".trackers/z-nile"`) plus either named project homes (`[[project]]` with `name = "<app>"` and `root = ".trackers/<app>"`) or one optional root catch-all project (`root = ".trackers/__root__"`, derived `home = "."`, `f0490`).
4. **Initialize tracker state and model config**: create `.trackers/next` (`issue 1 seed` and `raft 1 seed`), `<root>/tributaries.toml` for each registered project, and `.models.toml` at the repository root configuring your installed CLIs (`claude`, `agy`, `grok`, `agent`, `kimi`).
5. **Bootstrap tools, then link skills and hooks**: run `z-nile/setup.sh --tools` first so Rokit and `lune` are on `PATH` before running `./zn skills` (writes `.claude/skills/*` links and `.agents/skills.json`), add `.claude/settings.json`, `.agents/hooks.json`, and `.agents/agents/verifier.md`, and create a root `AGENTS.md` (with `CLAUDE.md` containing `@AGENTS.md`).
6. **Bootstrap and verify**: once parity files and the repo's suites are in place, run `z-nile/setup.sh` (or verify directly with `./zn doctor`, `./zn doctor --models`, `./zn audit`, and `z-nile/check.sh --affected`).

## Per-project 3D model override (`<game>/.models.toml`)
`.models.toml` files stack like `.gitignore` (`z-nile/go/internal/cmd/guardutil/models.go`): a closer file overrides only the keys it sets while inheriting all other aliases, review tables, and activity budgets from the root `.models.toml`. For a 3D game project whose spatial geometry, camera, or rendering tasks need Claude Opus on `agy`:

```toml
# <game>/.models.toml (and .trackers/<game>/.models.toml in unified-tracker repos)
[clis.agy]
heavy = { model = "claude-opus-5-5-high" }
ultra = { model = "claude-opus-5-5-high" }
```

- **Where the walk reads**: `WalkAt` (in `models.go`) walks folder ancestors of the target directory on `origin/main`. `<game>/.models.toml` applies to home-scoped steps (`z-idea` in `<game>/`, or repositories whose tracker lives under `<game>/`). In a unified-tracker layout (`.trackers/<game>/`, `c0489`), place the same override in `.trackers/<game>/.models.toml` so item and raft steps (`z-design`, `z-raft`, `z-code`, `zz-review`, `./zn model --for <id>`) inherit it as well.
- **Governance and verification**: `.models.toml` is read from `origin/main` (merge changes through a reviewed PR; never edited by automated steps). Use `./zn doctor --models` to check root `.models.toml` CLI catalog availability (and `agy models` for `claude-opus-5-5-high`), and once the override merges to `origin/main`, verify per-project resolution from any terminal with `./zn dispatch z-design <id> --cli agy --dry-run` (or inside an `agy` session with `./zn model design --for <id>` and `./zn model final-review --for <R-id>`).

## Avoid / Tried & rejected
- 2026-11-23, f0437 G40: clipping a waiting ticket's design text in the approval walk or its expand ("first 1,500 of N characters").
  The walk shows every section of every contract part whole; only the hard cap of 400,000 characters per section cuts.
