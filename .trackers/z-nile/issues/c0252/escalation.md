# Escalation: c0252
Item: c0252
Reason: review-exhausted
From: preparing
Actor: agent:gemini-4-neon-medium effort unknown
Session: 81f23553-b51f-4a03-8f0c-236a74147ca1
When: 2027-01-02 10:03

## Question
Context: We are redesigning autonomous stack landing (`c0252`) from its November 2026 Luau design onto z-nile's native Go engine (`z-nile/go/`) with Go acceptance tests and verified promoted-spec overrides. Because `c0252` already carried `design-review-001.md` from November 2026, the Go redesign used rounds 2, 3, and 4—reaching the configured 4-round design-review ceiling at `design-review-004.md`.

Mechanism: `zn status c0252 prepared` refuses to mark an issue prepared while its latest design review ends in `Verdict: changes`, and the dispatcher cannot start round 5 without a human resolution. Every architectural finding from rounds 2 and 3 was already verified closed in `design-review-004.md`, and both remaining test-fixture findings from round 4 (`F1` and `F2`) have now been fixed in the stage (`design-refute-004.md`) and verified locally (`zn check-design c0252`, `zn decision check c0252`, `zn lessons --rounds c0252`, `zn explain c0252` exiting 0 on contract `a3efcf95888c`, and `acceptance/game_gate_test.go` running cleanly past `projects.Parse` and `gittest.Env`).

How should we proceed with `c0252`?

## What was tried
- Ported `c0252` onto Go (`internal/landcheck`, `internal/cmd/landcheck`, `zn -C <worktree>`, offline pre-push human `zn done`, agent-credential land requests, dispatched `zn block` prefix-first flow, `afterLand` with `acceptMainCommit`, `f0627` handoff escalations, expanded `SelfGating`, and 8 black-box Go acceptance tests).
- Completed 3 adversarial Go design-review rounds (`design-review-002.md`, `design-review-003.md`, `design-review-004.md` on top of the historical `design-review-001.md`), closing all architectural, guard, and override findings.
- Fixed both `design-review-004.md` findings (`F1`: switched all fixture tests to `gittest.Env`/`gittest.RealGit` and `[[project]]` TOML; `F2`: added GitHub-shaped origin + fake `gh` stubs in AC4, clean `RunCheck`/fresh `RunLander` in AC3, and concurrent main commit + `BlockRequest` prefix subtests in AC6), recorded `G1` in `guesses.md`, and verified `zn explain c0252` exits 0 (`contract a3efcf95888c`).
- Attempted `zn status c0252 prepared`, which refused because `design-review-004.md` ended with `Verdict: changes`.

## Open findings or error
- `zn status c0252 prepared` error: `c0252 design-review-004.md says "Verdict: changes": the final round must approve; edit the design and run the next round (z-design step 5.4)`
- `design-review-004.md F1 [high]` (fixed in `design-refute-004.md`, awaiting verification round): Sequestered fixtures used `[projects.*]` TOML and hand-rolled env instead of `[[project]]` and `gittest.Env`/`RealGit`.
- `design-review-004.md F2 [high]` (fixed in `design-refute-004.md`, awaiting verification round): AC4 used non-GitHub `origin.git` and AC3/AC6 omitted clean `RunCheck`, fresh `RunLander`, concurrent main commit, and `BlockRequest` prefix subtests.

## Options
- retry: Grant one verification design-review round (`design-review-005.md`) so a clean reviewer confirms `design-refute-004.md`'s fixture fixes and emits `Verdict: approve`. Pros: keeps full adversarial verification of the final sequestered Go tests with minimal cost (one short verification round; all design prose is already verified). Cons: costs one more review round before `zn approve c0252`. Next: `zn dispatch c0252` runs round 5, marks `c0252` prepared, and publishes the stage for approval. (recommended)
- amend-design: Send `c0252` back to `new` for a fresh design pass with a reset draft. Pros: allows re-scoping or simplifying the Go design from scratch. Cons: discards the verified rounds 2–4 progress and repeats the full design cycle. Next: `c0252` returns to `new` in the backlog.
- abort: Cancel this redesign attempt and leave `c0252` unready. Pros: stops spend immediately if autonomous merging is deferred. Cons: `c0252` remains blocked from execution. Next: `c0252` returns to backlog without publishing the Go redesign.

## Resume
./zn resolve c0252 retry --answer "<your answer>"
./zn resolve c0252 amend-design --answer "<your answer>"
./zn resolve c0252 abort --answer "<your answer>"
In an agent session, pass --said "<the user's exact words>".
