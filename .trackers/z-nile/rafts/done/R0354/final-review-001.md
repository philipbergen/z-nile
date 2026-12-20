# Review 001: R0354 (final mode)
Inputs: commit 98f94c799fa659ed293cce01e9689452d560ece1 (code) / 38c6458e0da244e5e15aa1313c5605166039cf46 (trace skeleton), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0354/R0354.md`, `.trackers/z-nile/rafts/active/R0354/trace.md`, `.trackers/z-nile/issues/active/f0600/{f0600.md,guesses.md,check.sh,acceptance/budget_test.go}`, `./zn capture f0600`, `.cache/dispatch/R0354/answered-{1,2}.md`

### F1 [medium] `work` offers rework on a budget-blocked backlog raft instead of skipping it
Where: `z-nile/go/internal/cmd/work/workpick.go:177-196` (`raftReworkPick`) and `z-nile/go/internal/cmd/work/work.go:491-510` (`forBacklogRaft`)
Evidence: `applyBudgetBlocks` (`workread.go:1171-1188`) sets `r.BudgetWhy` on backlog rafts whose tributary envelope is spent or unreviewed, and `Claimable`, `Fixable`, and `issuePick` check `BudgetWhy`. However, `raftReworkPick` calls `raftReworkMember(r, all)` without checking `r.BudgetWhy != ""`, and `forBacklogRaft` returns `reworkDraftDecision(*m, all)` before reaching `case r.BudgetWhy != ""`. When a backlog raft has `BudgetWhy != ""` and a member with `ReworkOpen != nil`, `./zn work next` and `./zn work <R-id>` offer to start rework on that member instead of skipping/refusing it under the soft wall.
Critique: This bypasses AC3's soft-wall start refusal in `work` for backlog rafts that have open design/idea rework. A quick fix might only guard `forBacklogRaft`, leaving `raftReworkPick` (used by `work next`) open.
Consequences: Guarding `r.BudgetWhy != ""` in both `raftReworkPick` and `forBacklogRaft` keeps `work next` and `work <R-id>` consistent with `ready`, `start`, and `dispatch`, while leaving `active` rafts unaffected (`applyBudgetBlocks` only marks `Where == "backlog"` rafts). No new state or user decision is introduced; `skipped` / `work queue` already report `r.BudgetWhy` via `oneReason`.
Recommendation: In `raftReworkPick` (`workpick.go:177`), check `if r.BudgetWhy != "" { return nil, r.BudgetWhy }` before returning a rework member, and in `forBacklogRaft` (`work.go:491`), check `if r.BudgetWhy != "" { return of(r, "none", r.BudgetWhy, "", nil) }` before `raftReworkMember(r, all)`. Add a unit test in `z-nile/go/internal/cmd/work/` covering (a) a budget-blocked backlog raft with an open-rework member refused by both `Next` and `ForRaft`, and (b) an `active` raft in the same spent tributary continuing to drain.
Erred: zz-execute
Upstream: z-design

### F2 [low] Duplicate token-usage helper `agyTokenUsage` in `modelstep/adapters.go`
Where: `z-nile/go/internal/modelstep/adapters.go:265-283`
Evidence: `agyTokenUsage(v any) TokenUsage` has the exact same body as `snakeUsage(v any) TokenUsage` immediately above it (`input_tokens`, `cache_creation_input_tokens`, `cache_read_input_tokens`, `output_tokens`).
Critique: Unnecessary duplicated helper beyond what the Design requires (`code-simplify`).
Consequences: none
Recommendation: Delete `agyTokenUsage` and call `snakeUsage` at its two call sites (`agyStep` and `agyResult`).
Erred: none
Upstream: none

## Checks recorded (Code mode + Design mode for f0600)
- **Trace (`trace.md`)**: Filled all claim rows and changed source files; `./zn trace R0354 --check` passes (`ok: R0354`).
- **Correctness**: `z-nile/check.sh --affected` passes (`GATE PASSED (affected)` — `gofmt`, `go vet`, `sigguard`, all affected Go packages including `modtest` and `porttest`, and 5 un-suspended guard specs 21/21); `./zn check f0600` passes 7/7 (AC1–AC7). One soft-wall edge case in `work` flagged in F1.
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` lists `M .trackers/z-nile/issues/active/f0600/acceptance/budget_test.go` and `A .trackers/z-nile/issues/active/f0600/acceptance/watch.txt`. Both edits in `budget_test.go` (`previousMonth` RFC3339 layout fix and `seedBudgetRef` `-p <parent>` fast-forward fix) have explicit owner-approved sequestration waivers in `.cache/dispatch/R0354/answered-1.md` and `answered-2.md` without weakening `statebus.ValidateBudgetRow`; `watch.txt` was written by `./zn finish`.
- **Weak tests**: Acceptance and unit tests cover origin-only config, malformed rejections, two-clone `statebus.ChannelBudget` merge, ISO-week/UTC-month boundaries, review-gate rollover, no same-period bypass, duplicate `message.id` deduplication, inclusive `hard_cap_usd` kill (`budget-cap`), unmetered/unpriced fail-closed refusals, board `omitempty`/warning/review states, and CLI registration. Missing unit test for `work` backlog-raft rework soft-wall and active-raft drain noted in F1.
- **Design adherence & Design mode (`f0600`, no `design-review-NNN.md`)**: `f0600` (`risk: normal`, no `Level:` raise warranted) matches `./zn capture f0600` with no scope cuts, documents 5 well-founded guesses in `guesses.md`, defines 12 behavioral rules, and the implementation matches the Design.
- **Architecture rules (`zz-arch`)**: Go stdlib only, no CGO, `gofmt -l` empty, `go vet ./...` clean, exported identifiers documented in one line, pure/adapter split (`internal/budget` pure over text/data with IO in `origin.go` and `cmd/*`), single readers per format, fail-closed `origin/main` authority.
- **Performance**: `ReadOriginConfig` uses `gitx.SessionReader`, `ReadLedger` reads one orphan ref once per command, and `modelstep` stream metering is O(1) per event.
- **Repository safety**: All fixture writes stay under `.cache/` with `@example.invalid` identities and `ZN_LIVE=off`; `repo-fence.spec.luau`, `cache-paths.spec.luau`, `signal-jail.spec.luau`, and `sigguard` pass; no new `syscall.Kill` or shell group-kills.
- **Lessons**: `origin/main:z-nile/settings.toml` sets `lessons_harvest = "suspended"`; `./zn lessons` search returned no matching existing lessons.
- **Ruling line / Bounded commands / Overrides / Mutants / Comprehension goldfish / Evidence verification / Code simplification**: No ruling lines in diff; no unbounded commands introduced; `Overrides: none` verified (no promoted specs modified); `mutants = "suspended"` on `origin/main:z-nile/settings.toml`; all captured outcomes intact; Verification log evidence matches observed runs; F2 notes one duplicate helper.

## Judged criteria (final mode)
- (none — `f0600.md` declares no Judged criteria)

Verdict: changes
