---
name: z-stop
description: Undo z-ready, or abort a started raft. Gives the claim back, moves the raft and its issues out of `active/` on origin/main (stamped prepared), removes the prompt, and names the raft's branch and pull request, which it leaves as they are. Use for "stop R0010", "unready", "abort the raft", "/z-stop".
---

# Stop a raft

1. **Resolve the target.** It is normally a raft id (`R0010`). For an issue, look up its raft first (`zn status <id>`, then the document's `raft:`). Only an active issue whose raft is retired, missing or empty (audit's `dead-raft` or `raftless-active` error) is stopped by its own id: `zn stop <issue>` gives that one issue back to the backlog, stamped `prepared-…`, with its `check.sh` paths rewritten back; an issue whose raft is live is refused (stop the raft).
2. **Sync, then stop, in the main checkout.** Run `zn sync`, then `zn stop <R-id>`. It refuses anywhere but a clean `main` checkout with an origin. It is the only way to give back a readied raft: `status` refuses items in `active/`. It gives back exactly what the claim took: the raft and the issues carrying its own `active-…` stamp. An issue filed naming the raft after the claim keeps its status and is named in a warning; report it, and the human decides whether it belongs to the raft. A raft that carries no `active-…` claim stamp (an `active/` folder or status made by hand) is refused ("give it back by hand"): report it, and the human fixes the documents by pull request.
   - A readied raft (in `active/` on `origin/main`): one tracker-only commit moves it and its issues back to the backlog, stamped `prepared-…`, with their `check.sh` paths rewritten back. A member already in `done/` refuses, naming it.
   - A raft claimed by the legacy `start` (in the backlog, status `active`): a status-only publish gives the claim back, with no move.
   - Any other raft is refused with its status.
   - **Handoff first (f0627).** A worker that stops a raft it is building appends its entry to the raft's `handoff.md` and commits it on the top layer before this step (zz-execute, Handoff note); a raise-stop and a person stopping from a terminal write none.
3. **Report** the printed lines. `stop` deletes `prompt.md`, pulls the main checkout and prints `stopped <R-id> (<ids>)`. If the raft's branch exists it also prints `<branch> and its pull request <url> are left as they are: close or keep them yourself`.
   - The branch and the pull request are left to the human, who decides whether to close the PR (`gh pr close`) and remove the worktree (`git worktree remove`). Never close, delete or remove them yourself.
   - Waiting added issues published with `--raft --wait` are on `origin/main` and stay in the raft with their `waits:`, `found:`, and `before:` intact. Must-fix emergent issues that exist only on the raft's branch are not on `origin/main`, so `stop` does not see them.
   - For a raft with a layer branch (not a raise-stop), `stop` also prints `handoff: <layer>:<path> holds <n> entries, the last <heading>: the next worker reads it first`, or warns on stderr that the top layer holds none or that an entry breaks the format (f0627). It never refuses for it: report the line.
4. **Re-readying.** `z-ready` can ready the raft again later. Stopping a started raft whose top layer tip changed since `stopped_tip:` records `stops: <n>` and `stopped_tip: <sha>` on the raft document (an unchanged-tip re-stop does not increment `stops:`). Before re-readying, the stopping lead records `- escape stop <n> (erred <skill>): ...` (and any new lesson) in `<R>/harvest.md` via a `harvest-<R>` worktree PR (`tracker: harvest <R> stop <n>`); `zn ready` refuses the raft until that stop is harvested (`z-nile/README.md, Goals`). After a started raft, its old branch and PR still exist, and the human picks one of two ways. To start fresh, close the PR and delete the branch (`gh pr close <pr> --delete-branch`, then `git -C <root> branch -D <branch>` and remove its worktree), and `start` makes new ones. To keep them, run `start` on that branch in its worktree: it adds an empty commit, pushes, and reuses the open PR.
   - **Salvaging unraised siblings after a raise stop.** When a final review raised one or more tickets and `zn stop` emptied the raft, the unraised siblings return to `prepared` with no raft while their old layer branches remain intact. Once an unraised sibling is readied alone (`zn ready <id>`, or grouped into a named raft and readied), run `zn salvage <R-new> --from <R-old>` inside `<R-new>`'s worktree to cherry-pick every eligible unraised sibling's finished layer commit (those not depending directly or transitively on any raised ticket) instead of rebuilding them from scratch.
   - **The handoff goes with the branch (f0627).** Keeping the branch keeps its `handoff.md`, which the next worker reads first. Starting fresh deletes it with the branch: read it first (`git show <layer>:<path>`, the line `stop` printed).
5. **Whose claim.** Stop only a raft whose claim is yours; ask the user before stopping one you did not ready.

## Progress display
Read the `## Progress display` section of `z-nile/skills/zz-rules/SKILL.md` and follow it. Two steps (stop, report): `update_steps` is optional and the Status Block at the end is enough.

## Lessons
Read the `## Lessons` section of `z-nile/skills/zz-rules/SKILL.md` and follow it.
