Commit: 1ac86aa89d1219252a7fd3edfe87cc2ab1999870
Patch: 79850ebddf90b1c6d9f3acb5dd460b153e0135de
# Review 001: f0450 (code mode)
Inputs: 1ac86aa89d1219252a7fd3edfe87cc2ab1999870 (origin/main...HEAD, .trackers/z-nile/issues/active/f0450/f0450.md, check.sh, guesses.md, decisions.md, acceptance/*.go)

### F1 [high] `CheckSplitGroup` falls back to scanning the whole document when `## Solution` is empty or absent, and `solutionBodyText` ignores fences/comments
Where: `z-nile/go/internal/trackerfmt/closing.go:249-272` (`solutionBodyText`) and `z-nile/go/internal/trackerfmt/closing.go:404-412` (`CheckSplitGroup`)
Evidence:
In `CheckSplitGroup`:
```go
for _, id := range group {
	raw := currentSolutions[id]
	if body := solutionBodyText(raw); body != "" {
		raw = body
	}
	normCur[id] = strings.Join(solutionBlocks(raw), " ")
}
```
When `currentSolutions[id]` is a full issue document whose `## Solution` section is empty (`## Solution\n## Design\n...`) or deleted, `solutionBodyText(raw)` returns `""`. Because `if body != ""` fails, `raw` stays the entire document (`## Problem`, `## Design`, `## Acceptance criteria`, `Scope decision`), and `solutionBlocks(raw)` only skips `###` headings, indexing every section into `normCur[id]`. Concrete failing scenario: pre-split `f0010.md` has `Alpha runs.` in both `## Problem` and `## Solution` and `Beta runs.` in `## Solution`; post-split `f0010.md` empties `## Solution` (`## Solution\n## Design\n...`) while `f0011.md` keeps only `Beta runs.` in `## Solution`. `solutionBodyText` returns `""`, `normCur["f0010"]` indexes `## Problem`'s `Alpha runs.`, and `CheckSplitGroup` reports zero problems even though `Alpha runs.` was dropped from `## Solution`. Conversely, mentioning `Beta runs.` in `f0010`'s `## Design` while `## Solution` is empty falsely flags `Beta runs.` as duplicated on `f0010`. Separately, `solutionBodyText` checks `strings.HasPrefix(trimmed, "## ")` without tracking code fences or HTML comments, so a `## ` line inside a fenced code block in `## Solution` truncates the section early.
Critique:
This defeats AC8 / Solution bullet 8 (checking pre-split `## Solution` sentences against each split ticket's `## Solution`). The author will be tempted to unconditionally assign `raw = solutionBodyText(raw)` in `CheckSplitGroup`.
Consequences:
Unconditionally using `solutionBodyText(raw)` would return `""` if a caller passes a bare solution snippet without a `## Solution` heading, and would still truncate `## Solution` at a fenced `## ` heading unless `solutionBodyText` tracks code fences and HTML comments consistently with `solutionBlocks`.
Recommendation:
Update `solutionBodyText(docText string)` to return `(body string, found bool)` while tracking fenced code blocks (`` ``` `` / `~~~`) and HTML comments (`<!-- ... -->`) so `## ` headings inside fences or comments never start or terminate `## Solution`. In `CheckSplitGroup`, when `found` is true always use `body` (even when `""`); when `!found`, treat `raw` as `""` if the text contains any top-level `## ` heading (a document missing `## Solution`) and only treat `raw` as a bare solution body if no `## ` heading is present. Add unit tests in `z-nile/go/internal/trackerfmt/closing_test.go` covering: (1) a split ticket with an empty `## Solution` whose dropped sentence still appears in `## Problem`/`## Design`; (2) a split ticket missing `## Solution` entirely; and (3) a `## Solution` containing a fenced `## Example` heading followed by a real sentence.
Erred: zz-execute
Upstream: none

### F2 [high] `done` lets a branch bypass `Split:` `Scope decision` peer checks by shrinking `Split:` on the branch
Where: `z-nile/go/internal/cmd/done/closing.go:104-130` (`checkClosingDone`)
Evidence:
```go
originDoc, hasOrigin := readIssueDocOnOrigin(ctx, e, m)
originPeers, originSplit, oerr := trackerfmt.ParseSplit(originDoc)
...
localPeers, localSplit, lerr := trackerfmt.ParseSplit(localDoc)
...
if originSplit && !localSplit {
	return stateutil.CLIFailf("%s: %s removed Split: line that exists on origin/main", raft.ID, m.ID)
}
peers := localPeers
if !localSplit {
	peers = originPeers
}
```
If `origin/main` records `Split: f0011, f0012` on `f0010`, and the branch edits `f0010.md` to `Split: f0011` (removing `f0012` instead of removing the whole `Split:` line), `originSplit && !localSplit` is `false`, `peers` is set to `localPeers` (`["f0011"]`), and `originPeers`'s `f0012` is silently dropped before `HasScopeDecisionForIDs(rulingTexts, peers)`. `./zn done` then accepts a closing raft whose `Scope decision` omits `f0012`.
Critique:
This violates `zz-arch` rule 7 (guards fail closed; guard configuration is read from `origin/main`, never narrowed by the branch) and allows bypassing AC10 on any 3-way or wider split. The author will be tempted to simply set `if originSplit { peers = originPeers }`.
Consequences:
Using only `originPeers` would ignore a newly added peer in `localPeers` and would not explicitly reject a branch silently stripping a peer from `origin/main`'s `Split:`. Also, `readIssueDocOnOrigin` checks only `origin/main`, whereas `ReadRaftDocForClosing` checks `origin/main` then `main` (so local-only fixtures without an origin behave consistently).
Recommendation:
In `checkClosingDone`, when `originSplit` is true, verify that every peer in `originPeers` is present in `localPeers` and refuse explicitly naming the dropped peer ID(s) if any were removed on the branch. Then check `HasScopeDecisionForIDs` against the deduplicated union of `originPeers` and `localPeers` so neither `origin/main` peers nor branch-added peers can be skipped. Add a test in `z-nile/go/internal/cmd/done` confirming that shrinking `Split: f0011, f0012` on `origin/main` to `Split: f0011` on the branch is refused by `done`, and that adding a peer on the branch is also enforced.
Erred: zz-execute
Upstream: z-design

### F3 [high] `AppendGuess` corrupts `guesses.md` when an existing file ends with trailing blank lines
Where: `z-nile/go/internal/trackerfmt/contract.go:135-137` (`ParseGuesses`) and `z-nile/go/internal/trackerfmt/contract.go:246-253` (`AppendGuess`)
Evidence:
`ParseGuesses` trims trailing empty lines (`for len(lines) > 0 && lines[len(lines)-1] == "" { lines = lines[:len(lines)-1] }`), so a hand-edited `guesses.md` ending in `\n\n` (for example after appending `G1 moved to f0500\n\n`) parses cleanly. `AppendGuess` now does:
```go
prefix := guessHeaderLine + "\n"
if existing != "" {
	prefix = NormalizeContractText(existing)
}
line := fmt.Sprintf("- %s (%s, %s): %s%s%s%s%s\n", newID, step, when, open, guessChoseMark, chose, guessWhyMark, why)
return prefix + line, newID, nil
```
Because `NormalizeContractText(existing)` preserves trailing `\n\n`, appending `- G2 ...` inserts an interior blank line (`G1 moved to f0500\n\n- G2 ...`). On the very next read, `ParseGuesses` rejects the file with `line 4 is not a guess: ""`. Before this commit, `AppendGuess` serialized via `RenderGuesses(list)` and never produced an interior blank line, so this is a regression.
Critique:
Solution bullet 9 explicitly expects `G<n> moved to <id>` to be appended to `guesses.md`, where a trailing blank line is an easy hand-edit; once `./zn guess` runs after it, `guesses.md` becomes unparseable for `approve`, `done`, `audit`, and `guesses`. The author will be tempted to revert `AppendGuess` to `RenderGuesses(list)`.
Consequences:
Reverting to `RenderGuesses(list)` would reorder moved lines appended after later guesses (e.g., `G1` moved after `G2` was recorded), breaking the Design's R5 append-only prefix-hash invariant that `trustfacts.Covered` relies on. Trimming only trailing `\n` from `NormalizeContractText(existing)` before adding one `\n` keeps every existing non-empty line in place verbatim.
Recommendation:
In `AppendGuess`, set `prefix = strings.TrimRight(NormalizeContractText(existing), "\n") + "\n"` when `existing != ""`. Add a unit test in `z-nile/go/internal/trackerfmt/closing_test.go` passing an `existing` file with trailing blank lines (`\n\n`) and a moved line placed after a later guess, asserting that the returned text parses cleanly with `ParseGuesses` and preserves all prior lines in order.
Erred: zz-execute
Upstream: none

### F4 [medium] `trackerindex` retains moved guesses in `item.Guesses`, leaking them into `/api/approvals` and disagreeing with `GuessesCount`
Where: `z-nile/go/internal/trackerindex/index.go:892-900` (`buildIndexedItem`)
Evidence:
```go
if gs, gerr := trackerfmt.ParseGuesses(gText); gerr == nil {
	facts := make([]GuessFact, 0, len(gs))
	for _, g := range gs {
		facts = append(facts, GuessFact{
			ID: g.ID, Step: g.Step, When: g.When, Open: g.Open, Chose: g.Chose, Why: g.Why,
		})
	}
	item.Guesses = facts
	item.GuessesCount = trackerfmt.CountActiveGuesses(gs)
}
```
`item.GuessesCount` counts only active guesses, while `item.Guesses` copies all guesses including moved ones. `trackerindex/index.go:2349` (`WorktreeWaiting`) and `trackerindex/webviews.go:827,892` emit `Guesses` directly into `/api/approvals`. For a ticket with 1 active guess (`G1`) and 1 moved guess (`G2 moved to f0011`), `/api/approvals` reports `Why: "no approval (1 guesses)"` while still displaying both `G1` and the moved `G2`.
Critique:
This violates Solution bullet 9 ("The original's approval walk then leaves out a moved guess") and the Design's own contract for `trackerindex/index.go` ("filters or counts `trackerfmt.ActiveGuesses(gs)` consistently"). The author will be tempted to filter `gs` in `buildIndexedItem`.
Consequences:
Every caller of `item.Guesses` in `trackerindex/` (`itemview.go:238`, `index.go:2349`, `webviews.go:827,892`) renders user-facing approval/item guess lists, while contract hashing (`index.go:1002`) and worktree comparison (`index.go:2205`) read `item.GuessesText` (the raw file). Filtering `item.Guesses` to `trackerfmt.ActiveGuesses(gs)` preserves G4 contract hashing and restores the invariant `len(item.Guesses) == item.GuessesCount`.
Recommendation:
In `z-nile/go/internal/trackerindex/index.go:893`, iterate `for _, g := range trackerfmt.ActiveGuesses(gs)` when populating `item.Guesses`. Add a test in `z-nile/go/internal/trackerindex` verifying that a ticket with a moved guess exposes only active guesses in `item.Guesses`, `item.GuessesCount`, and `/api/approvals` while `ApprovalHash` still hashes the full `guesses.md`.
Erred: zz-execute
Upstream: none

### F5 [medium] `workread.go` silently swallows `ParseCloses` and `LoadClosesDiffs` errors on active closing rafts
Where: `z-nile/go/internal/cmd/work/workread.go:806-810` (`raftFact`)
Evidence:
```go
if _, isClosing, cerr := trackerfmt.ParseCloses(text); cerr == nil && isClosing {
	if diffs, _, derr := deliveryutil.LoadClosesDiffs(r.ctx, r.env.RepoRoot, r.env.Environ, text); derr == nil {
		fact.ClosesDiffs = diffs
	}
}
```
When an active closing raft on `origin/main` has a malformed `Closes:` line (`cerr != nil`) or an unresolvable/unreadable `Closes:` commit (`derr != nil`), `raftFact` discards both errors and leaves `fact.ClosesDiffs` empty. `forLayer` and `forBuiltRaft` then emit code-review and final-review briefs with zero merged-commit diffs and no warning or failure, contradicting `dispatch/step.go:588-590` (which fails closed on `derr != nil`) and `zz-arch` rules 2 ("errors returned and never swallowed") and 7 ("Guards fail closed").
Critique:
Swallowing the error silently turns a broken closing raft into an ordinary review brief, hiding the merged commits from the reviewer until `done` rejects the landing. The author will be tempted to `return RaftFact{}, err` directly from `raftFact`.
Consequences:
Returning a hard error from `raftFact` would abort unnamed `zn work next` across every raft in the repository whenever any single active closing raft has a broken `Closes:` line or missing object. Recording the error on `RaftFact` (matching `RoundsProblem`, `LevelProblem`, and `ApprovalProblem` in `workread.go`) fails closed for that raft without blocking unrelated rafts.
Recommendation:
Add `ClosesProblem string` to `work.RaftFact`, populate it in `workread.go` whenever `ParseCloses` or `LoadClosesDiffs` returns an error on an active raft, and check `r.ClosesProblem != ""` in `work.go` so review/landing decisions for that raft fail closed naming the raft and error. Add a unit test in `z-nile/go/internal/cmd/work` covering a closing raft with a non-empty `ClosesProblem`.
Erred: zz-execute
Upstream: none

### F6 [medium] `auditMovedGuesses` silently skips unparseable `guesses.md` files on the source ticket
Where: `z-nile/go/internal/cmd/audit/split.go:210-215` (`auditMovedGuesses`)
Evidence:
```go
gs, err := trackerfmt.ParseGuesses(string(raw))
if err != nil {
	errByID[id] = err.Error()
	continue
}
```
No other pass in `z-nile/go/internal/cmd/audit` parses `guesses.md`. When an issue's `guesses.md` contains an invalid moved-guess line (such as `G99 moved to f0011` referencing an undeclared guess, or a duplicate `G1 moved to f0012` after `G1 moved to f0011`), `ParseGuesses` returns an error, `auditMovedGuesses` omits that issue from `parsedByID`, and `./zn audit` reports zero errors (exit 0) unless another issue happens to move a guess to that broken ticket.
Critique:
Invalid move lines are meant to be caught by repository integrity checks, yet `audit` silently ignores parse errors on the very file carrying the bad move line. The author will be tempted to report `errByID[id]` unconditionally for every issue in `found`.
Consequences:
Reporting errors for archived `done/` issues could surface legacy historical `guesses.md` parse issues if any exist in `done/`; verify whether existing `done/` `guesses.md` files all parse cleanly, and if any historical `done/` file does not, scope the `guesses.md` parse error in `auditMovedGuesses` to non-`done/` issues (backlog and `active/`) so live splits and active tickets fail closed without breaking `audit` on archived history.
Recommendation:
Emit an `error` finding in `auditMovedGuesses` for any issue whose `guesses.md` fails `trackerfmt.ParseGuesses` (for all issues if every existing `done/` `guesses.md` parses cleanly, or for all non-`done/` issues otherwise). Add a test in `z-nile/go/internal/cmd/audit` verifying that a ticket with an undeclared `G99 moved to f0011` or duplicate `G1 moved to f0012` fails `audit`.
Erred: zz-execute
Upstream: none

### F7 [low] Unreachable dead branch in `GuessesExtend`
Where: `z-nile/go/internal/trackerfmt/closing.go:523-533` (`GuessesExtend`)
Evidence:
```go
if len(after) < len(before) {
	lost := "G1"
	if len(before) > 0 {
		if len(after) < len(before) {
			lost = before[len(after)].ID
		} else {
			lost = before[0].ID
		}
	}
	return false, lost
}
```
Inside `if len(after) < len(before)`, `len(after) >= 0` guarantees `len(before) > 0` and `len(after) < len(before)` are always true, making `lost := "G1"` and the `else` branch dead code.
Critique:
Redundant nested checks add clutter (`code-simplify`).
Consequences:
None.
Recommendation:
Replace lines 523-533 with `if len(after) < len(before) { return false, before[len(after)].ID }`.
Erred: none
Upstream: none

Verdict: changes
