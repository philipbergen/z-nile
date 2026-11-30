# R0099: questions for the owner

The final review (final-review-001.md, verdict: changes, 11 findings) found three things a worker may not
decide. Each changes something you approved. The other eight findings (F3 to F6, F8 to F11) are ordinary fixes
and need no answer; they wait until these are ruled, because the answers decide what the fixed code must do.

## 1. The raft's own check still expects five tickets, and it has four (F1)

Context: R0099 was approved as five tickets. c0283 was taken out on 2026-11-26 (#676) to be redesigned later.
The raft's `check.sh` was not updated, and `./zn done` runs it.

Problem: two of its lines can never pass now.
- RC1 lists c0283 as a required member. It prints `missing member c0283`.
- RC2 requires a table named `provenance.AGENT_VARS`. That table was c0283's to add. The code has the list
  under the name `provenance.AGENT_MARKERS`.

Options:
- (a) Re-record the raft for four tickets: RC1 names the four, RC2 names `AGENT_MARKERS`, and the raft's text
  stops describing c0283. c0283 adds its `AGENT_VARS` name later, on top. This needs a rafting pull request
  and its short raft review. Recommended by the reviewer and by me.
- (b) Put c0283 back in the raft. It must be redesigned first, so R0099 waits for that.

Which one?

## 2. c0263 promised that a restack stopped by a conflict puts everything back; main no longer works that way (F2)

Context: c0263's approved text (Behaviour 5 and AC6) says that when a restack hits a conflict it cannot settle,
it aborts and leaves "the branch, the origin ref and the tree as they were". After that was approved, d0434
landed on main: a stopped restack now stays in progress so the worker can resolve it and run `--continue`, or
run `--abort` to put things back.

Problem: the approved acceptance spec (`c0263/acceptance/restack.spec.luau`) was edited inside the layer on
2026-11-26 to add a `--abort` before it checks "as it was". A worker may not edit an approved spec, the file
no longer matches the hash in c0263's `approval.md`, and `./zn done` will refuse it.

Example: today a conflicted restack of this very raft stopped with the rebase open and four files to resolve.
Under c0263's approved wording it would have rolled back instead.

Options:
- (a) c0263 follows main: a stop is left in progress, and `--abort` restores the layer. Its AC6 text and spec
  are rewritten to say so in a redesign of c0263, which you approve again. Recommended.
- (b) You accept the edited spec as it stands, recorded as your decision in c0263, with a fresh approval. The
  AC6 sentence would still describe the old behaviour unless it is also changed.
- (c) Main goes back to rolling a stopped restack back by itself (undoes d0434).

Which one?

## 3. c0282 promised an actor for "a fallthrough's second attempt"; main no longer falls through (F2)

Context: c0282's approved AC4 says each dispatch attempt records its own actor, "a fallthrough's second
attempt its own". A fallthrough was the dispatcher trying the next CLI by itself when the first ran out of
quota. After approval, f0421 landed on main: the dispatcher now stops on a quota, and a second attempt happens
only when someone reruns it with `--cli <name>`.

Problem: the approved spec (`c0282/acceptance/dispatch.spec.luau`) was edited inside the layer to expect the
first dispatch to fail and to run a second one with `--cli grok`. Same consequences as question 2: the hash in
c0282's `approval.md` no longer matches and `./zn done` will refuse.

Options:
- (a) c0282's AC4 is reworded to "each attempt records its own actor, the second attempt being a `--cli`
  rerun", in a redesign of c0282, which you approve again. Recommended.
- (b) You accept the edited spec as it stands, recorded as your decision in c0282, with a fresh approval.
- (c) Main gets the automatic fallthrough back (undoes part of f0421).

Which one?

## For your information, no answer needed

- A spend file for c0283 (179 rows, about 106 minutes of spec runs, all from this worktree and all after the
  unfold) was committed on this stack by `./zn commit` (F7). It will be taken off this stack and its time
  counted to R0099's tickets when work resumes, unless you say otherwise.
- The review's findings are not harvested into lessons yet. That is owed when the raft resumes.
- R0099 could only be reviewed after two 90-minute restacks, because main moved during each one. It will need
  another before it can land.
