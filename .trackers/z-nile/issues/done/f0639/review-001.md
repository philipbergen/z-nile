Commit: 4134b2380544cc6b869ba54ec561253c37c773bb
Patch: 852b0209ea879b7e2cfe5d50a9bf73dbdc6dcc59
# Review 001: f0639 (code mode)
Inputs: 4134b2380544cc6b869ba54ec561253c37c773bb (`git diff origin/main...HEAD`, `f0639.md`, `guesses.md`, `decisions.md`, `check.sh`, `acceptance/digest_test.go`, `R0491.md`, `taste.md`, `z-nile/README.md`)

Verified checks:
- `ZN_PROOF_CACHE=off ./zn check f0639`: 6/6 criteria PASS (AC1-AC6).
- `z-nile/check.sh --affected`: static stages (`skills`, `doctor --parity`, `gofmt`, `go vet`, `go build zn/znlive`) and all touched Go packages (`internal/approvalrules`, `internal/boundcmd`, `internal/cmd/approve`, `internal/cmd/cli`, `internal/cmd/dispatch`, `internal/publish`, `internal/trackerstate`, `internal/modtest`, `internal/znguards`, `internal/znguards/repoguards`, `cmd/zn`) PASS; unrelated `cmd/znlive:TestDeadWorkersFreedWithinOneAndAHalfTicks` timed out under full parallel gate load and passed cleanly in isolated `go test -count=1 ./cmd/znlive ./internal/publish ./internal/approvalrules ./internal/trackerstate ./internal/boundcmd ./internal/cmd/dispatch ./internal/cmd/approve`.
- Sequestration: `check.sh` and `acceptance/digest_test.go` are unchanged against `origin/main` (only `acceptance/watch.txt` added by `./zn finish`).
- Repository safety, `Overrides: none`, `taste.md`, `z-nile/README.md` Avoid list, and `[gate] mutants = "suspended"` on `origin/main:z-nile/settings.toml` all checked.

### F1 [high] `zn approve --digest <run>` bypasses conflicting `rulings.tsv` entries, skips `applied.tsv` idempotency, and drops active-raft auto-land
Where: `z-nile/go/internal/cmd/approve/digest.go:292-331` (`digestApply`) and `z-nile/go/internal/cmd/approve/apply.go:130-169` (`apply`)
Evidence:
1. `digestApply` synthesizes `r := Ruling{Ticket: digestTicket, Guess: "-", Action: "approve", ...}` and calls `a.applyDigestApprove(r)` directly (`digest.go:322-324`) without inspecting `found.Rulings`. If a walkthrough recorded a `change` ruling (or an individual/raft ruling) on ticket `c0010` that appears in `digest.tsv`, running `zn approve --digest <run>` approves `c0010` over the owner's explicit `change` ruling, bypassing the bidirectional conflict check enforced by `RulingRefusalWithDigest` (`run.go:278-289`).
2. `digestApply` never checks `found.Applied`. Re-running `zn approve --digest <run>` after `digest` was already recorded in `applied.tsv` does not report "already applied" like `apply()` does via `unappliedRulings`; it re-enters `applyDigestApprove`, warns that every ticket no longer waits, and exits 1 with `no covered tickets remain eligible after re-verification` (or prompts again and appends a duplicate `digest` row to `applied.tsv` if any ticket still waits).
3. `applyDigestApprove` passes `"ZN_APPROVE_NO_DONE", "1"` to `batchCmd.batch` (`digest.go:271`) and appends active rafts of approved tickets to `a.touchedRafts` (`digest.go:277-286`), relying on the caller to run `zn done <raftID>` (`apply.go:130-169`). `digestApply` returns at lines 327-330 without ever processing `a.touchedRafts`, so ready active rafts approved via `--digest <run>` never auto-land (`f0512`).
4. Neither `approve_test.go` nor `acceptance/digest_test.go` executes `zn approve --digest <run>` end-to-end.
Critique: Treating `--digest <run>` as a thin wrapper around `applyDigestApprove` drops three lifecycle guarantees enforced by `--apply`. A narrow fix that only checks `found.Applied` still lets `--digest` override recorded `change` rulings and skips `f0512` auto-land for active rafts.
Consequences: Extracting `apply.go:130-169` into a shared `(a *applier) autoLandTouchedRafts() (int, error)` keeps `--apply` and `--digest` identical in dependency-ordered `zn done` execution and exit-code handling. Checking `found.Rulings` in `digestApply` must allow an already-written `digest approve` ruling (the normal case when a run has both a digest ruling and separate one-at-a-time rulings) while refusing any overlapping individual ticket or raft ruling.
Recommendation:
1. In `digestApply`, check `found.Applied` first (`slices.ContainsFunc(found.Applied, func(ap Applied) bool { return ap.answers(r) })`); if already recorded, print `%s: digest ruling already applied` and return `(0, nil)`.
2. Before calling `applyDigestApprove`, inspect `found.Rulings` (ignoring any `digest approve` row) using the same `unitOf` overlap check as `RulingRefusalWithDigest`, refusing with exit 1 and naming the conflicting ticket/raft when any ruling in `rulings.tsv` overlaps a ticket in `found.Digest`.
3. Extract `apply.go:130-169` into `(a *applier) autoLandTouchedRafts() (int, error)` and call it from both `apply()` and `digestApply()` (propagating a non-zero `done` exit code).
4. Add unit tests in `z-nile/go/internal/cmd/approve/approve_test.go` covering `zn approve --digest <run>` happy path, already-applied idempotency, refusal on conflicting `change`/individual ruling in `rulings.tsv`, and `Options.RunDone` invocation for a ready active raft.
Erred: zz-execute
Upstream: z-design

### F2 [high] `matchesPathPrefix` allows `..` traversal in `### Touched modules` to bypass `path_prefixes` confinement
Where: `z-nile/go/internal/approvalrules/classify.go:63-70` (`matchesPathPrefix`) and `z-nile/go/internal/approvalrules/rules.go:154-159` (`ValidateRule`)
Evidence:
`matchesPathPrefix` trims only one leading `"./"` from `path` and checks `p == norm || strings.HasPrefix(p, norm+"/")` without rejecting `..` path segments. Against an approved rule `path_prefixes = ["z-nile/skills/"]`, a ticket listing ``- `z-nile/skills/../go/internal/publish/guard.go` `` in `### Touched modules` satisfies `strings.HasPrefix("z-nile/skills/../go/internal/publish/guard.go", "z-nile/skills/") == true` and classifies as `low-risk` despite touching `z-nile/go/internal/publish/guard.go`. Separately, `ValidateRule` (`rules.go:156`) accepts `path_prefixes = ["./z-nile/skills/"]`, whereas `matchesPathPrefix` does not trim `"./"` from `prefix`, so `norm` stays `"./z-nile/skills"` and never matches `"z-nile/skills/a.md"`.
Critique: Validating `..` only on rule `path_prefixes` leaves ticket `TouchedPaths` from untrusted issue documents able to escape a prefix boundary. Calling `path.Clean` blindly on `path` without rejecting `..` segments first would still accept `z-nile/skills/../skills/a.md` instead of failing closed on traversal syntax.
Consequences: Failing closed on absolute paths, backslashes, and any `..` segment in `matchesPathPrefix`, and rejecting non-canonical `./`, `.`, `\`, and `//` prefixes in `ValidateRule`, ensures any suspicious or unnormalized path classifies as `high-risk` while canonical relative paths continue to match on exact segment boundaries.
Recommendation:
1. In `matchesPathPrefix` (`classify.go:63-70`), fail closed (return `false`) if `path` or `prefix` is empty, starts with `/`, contains `\`, or contains any `..` segment; strip leading `./` segments (or clean after rejecting `..` and leading `/`, rejecting `"."`) before comparing `p == norm || strings.HasPrefix(p, norm+"/")`.
2. In `ValidateRule` (`rules.go:154-159`), also reject `path_prefixes` equal to `"."`, starting with `"./"`, containing `\`, `"//"`, or `"/./"` segments.
3. Add unit tests in `z-nile/go/internal/approvalrules/approvalrules_test.go` verifying that `z-nile/skills/../go/internal/publish/guard.go`, `/z-nile/skills/a.md`, and `./z-nile/skills/../../x` classify `high-risk`, and that `ValidateRule` rejects `./z-nile/skills/`.
Erred: zz-execute
Upstream: z-design

### F3 [high] `gather()` classifies tickets using local-checkout `tk.front` instead of the standing copy's `cli.LenientFront(doc)`
Where: `z-nile/go/internal/cmd/approve/gather.go:840-848`
Evidence:
At `gather.go:840-846`, `gather()` reads `doc` from the authoritative copy at `st.place` (`g.read(st, tk.item.Doc)`), then passes `tk.front` (read from the local checkout `g.env.RepoRoot` by `universe`) and `tk.front["raft"]` to `buildDigestCandidate`. By contrast, `applyDigestApprove` (`digest.go:228`) parses `front := cli.LenientFront(doc)`.
Because `trackerfmt.BuildContract` (`z-nile/go/internal/trackerfmt/contract.go:357-377`) does not hash `size:`, `tributary:`, `type:`, or `raft:`, a ticket whose `size:` increased from `20` to `250` (exceeding an approved rule's `max_size = 100`) or whose `tributary:` changed from `pipeline` to `core` on `origin/main` (after `fetchMain()` before the local main checkout is pulled) or in a prep worktree passes `g.checkPlace` with the same contract hash. `gather()` then classifies it using the stale local `tk.front` and puts a non-matching ticket into `digest.tsv` (and under `RefreshAll`, where `g.anyPlace = true`, even a `risk: risky` change in `doc` is masked by stale local `tk.front`).
Critique: Reusing `tk.front` saves one `cli.LenientFront` call at the cost of reading classification predicates from the wrong tree. Replacing only `tk.front["size"]` leaves `type`, `risk`, `tributary`, and `raft` drifted.
Consequences: Parsing `front := cli.LenientFront(doc)` and `raftID := cmp.Or(front["raft"], tk.front["raft"])` guarantees `gather()` and `applyDigestApprove` classify from the exact same document at `st.place`. Returning `doc` from `g.add` (or reading once per waiting ticket) also removes the duplicate `g.read(st, tk.item.Doc)` call on line 840.
Recommendation:
1. In `gather.go:840-848`, parse `front := cli.LenientFront(doc)` from `st.place`'s `doc` and pass `front` and `cmp.Or(front["raft"], tk.front["raft"])` to `buildDigestCandidate`.
2. Add a unit test in `z-nile/go/internal/cmd/approve/approve_test.go` where `origin/main` holds `size: 250` (above a rule's `max_size = 100`) or `tributary: core` while the unpulled local main checkout still holds `size: 20` and `tributary: pipeline` (same contract hash), verifying `--queue` classifies the ticket `high-risk` and omits it from `digest.tsv`.
Erred: zz-execute
Upstream: none

### F4 [medium] `decideRule` blindly overwrites concurrent rule changes on `origin/main`, and `VetApprovalRulesCommit` does not verify the subject `<rule-id> <action>` matches the rule delta
Where: `z-nile/go/internal/cmd/approve/rules.go:388-415` (`decideRule`) and `z-nile/go/internal/trackerstate/rulesvet.go:15-77` (`VetApprovalRulesCommit`)
Evidence:
1. After `decideRule` blocks on `c.confirm(...)` (`rules.go:383`), `build(snap)` (`rules.go:398-402`) unconditionally sets `next.Rules[at] = target` without verifying that `ruleID`'s entry in `snap` still equals the rule state shown before confirmation, and `guard.ValidateApprovalRules` (`rules.go:409-412`) ignores `existing`/`hasExisting` and only calls `approvalrules.Parse(content)`. If Terminal A starts `--rule-reject r1` on a live proposal and pauses at `[y/N]` while Terminal B approves `r1` on `origin/main`, pressing `y` in Terminal A overwrites the `approved` rule with `rejected` (bypassing `--rule-revoke`); similarly, `--rule-approve` silently overwrites concurrent edits to `r1`'s predicates.
2. `VetApprovalRulesCommit` (`rulesvet.go:12-77`) checks only that the subject matches `^tracker: approve-rule [a-z][a-z0-9-]{0,39} (approve|reject|revoke)$` and that the blob parses via `approvalrules.Parse`. It never captures `(ruleID, action)` from the subject or compares against `parent`'s `approval-rules.toml`, so a commit titled `tracker: approve-rule dummy revoke` that adds an `approved` rule `other-rule` or deletes/mutates unrelated rules returns `(true, "")` and is silently accepted by `dispatch/gitguard.go:acceptMainCommit`.
Critique: Validating only whole-file syntax instead of the single-rule transition weakens both the publish guard and the dispatch main-branch vetter (`zz-arch` rule 7: guards fail closed). Checking only `build(snap)` without tightening `VetApprovalRulesCommit` leaves `acceptMainCommit` blind to arbitrary multi-rule edits under any valid subject.
Consequences: Capturing the pre-confirmation rule snapshot (`wasPresent`, `origRule`) in `decideRule` lets unrelated concurrent rule updates in the same file retry cleanly while refusing any concurrent change to `ruleID` itself. Comparing `parent` vs `sha` in `VetApprovalRulesCommit` ensures every accepted `tracker: approve-rule <id> <action>` commit modifies or adds only `<id>` with the matching status (`approve` -> `approved`, `reject` -> `rejected`, `revoke` -> `revoked`).
Recommendation:
1. In `decideRule` (`rules.go`), record whether `ruleID` existed before confirmation and its exact `approvalrules.Rule` snapshot; inside `build(snap)` and `ValidateApprovalRules`, fail closed if `ruleID` appeared, disappeared, or changed compared to that snapshot, and verify no other rule changed.
2. In `VetApprovalRulesCommit` (`rulesvet.go`), capture `(ruleID, action)` from `approveRuleSubjRe`, read `parent`'s `<root>/approval-rules.toml` when `e.Status == "M"`, and require that `ruleID` exists in the new file with status matching `action` and that all other rules from `parent` remain unchanged.
3. Add unit tests in `z-nile/go/internal/trackerstate/trackerstate_test.go` (subject rule ID/action mismatch, unrelated rule mutated or deleted) and `z-nile/go/internal/cmd/approve/approve_test.go` (concurrent rule status change while waiting for `decideRule` confirmation).
Erred: zz-execute
Upstream: z-design

### F5 [medium] `applyDigestApprove` does not pin verified contract hashes across the `[y/N]` confirmation boundary when calling `batchCmd.batch`
Where: `z-nile/go/internal/cmd/approve/digest.go:265-275` and `z-nile/go/internal/cmd/approve/batch.go:173-345`
Evidence:
`applyDigestApprove` verifies `s.now.copy.Hash == row.Hash` and prints each ticket's `contract=%.12s` before blocking on `a.confirm(...)` (`digest.go:265-270`). After the owner confirms `y`, line 272 invokes `batchCmd.batch(verifiedIDs, false)`, which calls `c.fetchMain()` (`batch.go:173`) and approves whatever contract is then on `origin/main` (or the ticket's worktree/layer) without verifying that each ticket's live contract hash still equals `v.hash`. Every other confirmation-based approval path (`approve.go:522-537`, `approve.go:698-711`, `owner.go:295`) pins the confirmed hash so a contract edited while the prompt is open cannot be silently approved.
Critique: Calling `batchCmd.batch` directly reuses batch publishing, but `batch` was built for direct CLI invocations where no pre-verified hash existed. Re-checking hashes only before calling `batch` still leaves a TOCTOU race with `batch`'s own `fetchMain()`.
Consequences: Adding an optional `wantHashes map[string]string` field on `command` checked inside `batch.go` (`prepareMainItem`, `recordWorktreeBatch`, `approveOriginLayerBatch`) right after `BuildContract`/`CollectContract` closes the TOCTOU window without changing direct `zn approve id1 id2` behavior (`wantHashes == nil`). If any ticket drifts during confirmation, `batch` fails that ticket with a clear hash-mismatch error and returns non-zero so `applyDigestApprove` leaves `applied.tsv` unmarked.
Recommendation:
1. Add `wantHashes map[string]string` to `command` (`walk.go`) and check `c.wantHashes[id]` against `query.HashContract(parts)` in `batch.go` (`prepareMainItem`, `recordWorktreeBatch`, `approveOriginLayerBatch`), refusing any mismatch.
2. Populate `wantHashes` from `verified` on `batchCmd` in `applyDigestApprove` (`digest.go:271`).
3. Add a unit test in `z-nile/go/internal/cmd/approve/approve_test.go` that mutates a covered ticket's contract on `origin/main` inside `Options.ReadTerminal` (during confirmation) and asserts that `applyDigestApprove` refuses to approve the drifted contract.
Erred: zz-execute
Upstream: none

### F6 [medium] Missing `internal/publish` guard tests for `ValidateApprovalRules`, non-ASCII tributary mismatch in `Propose`, and dead/duplicated code (`BuildDigest`, unused parameters)
Where: `z-nile/go/internal/publish/guard.go:760-771`, `z-nile/go/internal/approvalrules/propose.go:93-155`, `z-nile/go/internal/approvalrules/classify.go:159-186`, `z-nile/go/internal/cmd/approve/gather.go:850-876`, `z-nile/go/internal/cmd/approve/rules.go:53,232,321`, `z-nile/go/internal/cmd/approve/digest.go:93-95`
Evidence:
1. `publish/guard.go:760-771` adds `approvalRulesRoot`, `Allowed` support, mode `100644` enforcement, and the fail-closed `opts.ValidateApprovalRules == nil` guard, with zero unit tests in `z-nile/go/internal/publish/` (unlike `ValidatePlan`, which has dedicated unit tests in `z-nile/go/internal/publish/plan_test.go`).
2. `ValidateRule` (`rules.go:143`) rejects non-ASCII `tributary` values (`!isASCII(trib)`), but `Propose` (`propose.go:93-155`) never checks `isASCII(trib)`. Five human-approved tickets with a non-ASCII tributary produce a proposed rule from `Propose` that subsequently fails `ValidateRule` when the owner runs `--rule-approve` or `--rule-reject`.
3. `approvalrules.BuildDigest` (`classify.go:159-186`) has zero production callers because `gather.go:850-876` manually duplicates its `Classify`/`NotabilityOf`/`DigestItem`/partition/sort loop (diverging from `f0639.md` Design, which specifies calling `approvalrules.BuildDigest`). In addition, `collectRuleHistory` (`rules.go:53-54`) discards `tracker *store.Tracker` (`_ = tracker`) while `showRules` (`rules.go:232`) and `decideRule` (`rules.go:321`) both call `store.OpenTracker(c.env.RepoRoot)` solely to pass it in, and `detectFailedCheck` (`digest.go:93-95`) takes unused `ctx` and `env`.
Critique: An untested fail-closed publish guard can regress silently, a `Propose` output that fails `ValidateRule` breaks the proposal-to-approval flow, and duplicating `BuildDigest` in `gather.go` invites drift between the pure package and its adapter.
Consequences: Adding `z-nile/go/internal/publish/approvalrules_test.go`, filtering `!isASCII(trib)` in `Propose`, calling `approvalrules.BuildDigest` per root in `gather.go` (merging `Covered`/`Individual` and sorting `Covered`), and dropping the unused parameters/dead `OpenTracker` calls keeps the pure/adapter boundary clean and eliminates dead code with no behavior regression.
Recommendation:
1. Add `z-nile/go/internal/publish/approvalrules_test.go` (mirroring `plan_test.go`) testing `Allowed` for `<root>/approval-rules.toml` (and non-matching paths), nil `ValidateApprovalRules` fail-closed refusal, non-`100644` mode refusal, and accept/reject validator callbacks.
2. In `approvalrules.Propose` (`propose.go:93`), skip tickets whose trimmed tributary fails `isASCII(trib)`, and add a unit test in `approvalrules_test.go` asserting every proposed rule passes `ValidateRule` and non-ASCII tributaries are skipped.
3. Update `gather.go:850-876` to group waiting candidates by `item.Root` and call `approvalrules.BuildDigest` per root (merging `Covered`/`Individual` and sorting `Covered`), and remove the unused `tracker` parameter from `collectRuleHistory` (and dead `store.OpenTracker` calls in `showRules`/`decideRule`) plus the unused `ctx`/`env` parameters from `detectFailedCheck`.
Erred: zz-execute
Upstream: none

Verdict: changes
