# z-nile

**You bring ideas and approve designs. AI agents carry everything in between.**

Stop babysitting five terminals. Workers pick up tickets, design, build, review and follow dependencies from the bottom. When they need a decision they record a guess and keep going. Nothing lands until you say yes.

## What it is

z-nile is a ticket tracker and delivery pipeline for software that AI agents build. It is a command, `./zn`, at the top of this repository, the skills the agents follow (`z-nile/skills/`), and a local test gate. Tickets, designs and their state are plain files in git, under `.trackers/`, pushed to `main`, so the repository itself is the queue.

It runs inside an AI CLI. Claude Code is the default, and `.models.toml` names the CLI and model for each stage and lists the other CLIs z-nile can drive.

This repository holds z-nile and the projects it builds: `z-nile/` is the tooling, and `pickman/`, the arcade (`arcade/`, `portal/`, `snake/`, `invaders/`, `asteroids/`) and `artillery/` are Roblox games, with their shared library and start place, built with it.

## What it does

- **Takes an idea to a merged, tested pull request.** You say what you want; agents write it up, design it, build it, review it and land it.
- **Decides how each ticket is proved before it is built.** Every design comes with a `check.sh` that names the tests the ticket must pass. For a normal or risky ticket the acceptance specs are written with the design, before any code; an easy ticket's test is written with the code, failing first. The builder may not change what the design wrote, and the final review checks that it did not.
- **Writes down every choice it makes for you.** Where a worker needs a decision it records a guess and keeps going. `./zn guesses <id>` lists them, and you read them before you approve.
- **Follows dependencies.** A worker delivers what a ticket depends on before the ticket itself, from the bottom up.
- **Reviews adversarially.** A clean reviewer, with none of the builder's context, checks the design against the idea and the code against the design, and sends the work back when it went off course.
- **Lands nothing without you.** `./zn done` refuses a ticket you have not approved, or one whose design changed after you did.
- **Keeps its tests off your repository.** Specs change only throwaway fixtures, and on macOS they run in a sandbox that cannot change the repository outside its own scratch folder, `.cache`.

## How it works

A ticket moves through seven stages:

1. **idea**: you describe the work with `/z-idea` in the AI CLI. An agent writes it as checkable outcomes, a reviewer challenges it, and you rule on any point the challenge leaves open.
2. **design**: an agent designs the ticket with `/z-design <id>`: what changes and the `check.sh` that proves it. A normal or risky ticket also gets its acceptance criteria and specs, written before any code; an easy ticket gets a short note, and its test is written with the code. A risky ticket also gets an adversarial design review.
3. **bundle**: tickets that belong together are delivered together, as one raft. By default each ticket is a raft of its own: `./zn ready <id>` makes it and claims it.
4. **code**: a worker builds the raft in a git worktree of its own, one ticket at a time, tests first, as a stack of pull requests.
5. **review**: one clean, adversarial review of the whole stack checks the result against the original ask, and can send it back.
6. **approval**: you read the guesses and approve each ticket with `./zn approve <id>`, in a terminal of your own: it refuses inside an agent session. It records a hash of the design, its checks and its guesses.
7. **landed**: `./zn done` merges the stack onto `main` once the test gate passes and every ticket is approved.

You act at the idea, at the approval, and wherever only you can decide. You can approve a design as soon as it is written: the worker builds meanwhile, and only the landing waits for you.

`/z-work` in the AI CLI is the worker: it takes the next step that can move, makes routine decisions as recorded guesses, and stops where only you can move it. The unattended launcher, `./zn dispatch <id>`, never guesses: where it needs a decision it stops and writes the question to `questions.md`, and goes on when you answer and run `./zn dispatch retry <id>`.

[z-nile/README.md](z-nile/README.md) is the map: the parts of z-nile, every skill, and the flow in detail.

## How to get started

Try z-nile here, in this repository. Using it in another repository is not supported yet.

1. **Fork it.** Fork [philipbergen/z-nile](https://github.com/philipbergen/z-nile) on GitHub. The tracker pushes its state to `main` on `origin` and opens pull requests there, so it needs a repository you can push to.
2. **Clone your fork.** First install the prerequisites in [SETUP.md](SETUP.md), the GitHub CLI `gh` among them, and sign in with `gh auth login`. The commands at the top of SETUP.md clone the original (upstream) address; clone your fork instead. So run `git clone git@github.com:<you>/z-nile.git` (this address needs an SSH key registered with GitHub) and, in the clone, point `gh` at your fork with `gh repo set-default <you>/z-nile`, so pull requests open there.
3. **Set up the host.** In the clone, run `z-nile/setup.sh`. It installs the pinned tools, checks the host with `./zn doctor` and runs the full test gate. You also need an AI CLI: Claude Code (`claude`) runs every stage by default, on the models `.models.toml` names; your account must offer them, or change the file. z-nile is built and tested on macOS; on Linux the specs run without the macOS sandbox.
4. **Capture a ticket.** Open Claude Code in the checkout and run `/z-idea` with what you want, in a sentence. The agent files it under a project (`z-nile` for the tooling) and lands it on `main`.
5. **Design it.** `/z-design <id>` writes the design and its checks, on a branch with its own pull request.
6. **Approve it.** In a terminal of your own, run `./zn approve <id>`.
7. **Ready it.** Once the design's pull request has merged, run `./zn ready <id>` in the main checkout (your clone, not a worktree). It makes the ticket's raft, claims it and prints the raft's id.
8. **Build it.** Run `/z-code <R-id>` with that raft's id. The worker builds it, reviews it and lands it.

Or run `/z-work` with nothing named: the worker takes the next ticket that can move, designs and readies it on recorded guesses, and stops where only you can move it. A fork carries this repository's own open tickets, so a worker with nothing named may take one of them. To work on your own ticket, name it: `/z-work <id>` with the ticket's id, or `/z-code <R-id>` for its raft, as in the build step.
