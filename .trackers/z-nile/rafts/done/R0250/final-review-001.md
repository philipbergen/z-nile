# Review 001: R0250 (final mode)
Inputs: `git diff origin/main...HEAD` at aa38b68a0 (layer commit f3e46b9ff, f0526), after `./zn sync --fetch`; R0250.md, f0526.md, guesses.md, check.sh, mutants.md, both acceptance specs, `./zn capture f0526`, trace.md (filled by this review).

### F1 [medium] Four rules in the new Go code can be broken with every test green, and `mutants.md` has no row for them
Where: z-nile/go/internal/live/ops.go:503-517 (`sessionOf`), z-nile/go/internal/livecmd/term.go:67-78 (effective status), z-nile/go/internal/livecmd/term.go:96 (title text); .trackers/z-nile/issues/active/f0526/mutants.md
Evidence: I applied each mutant to a scratch copy of `z-nile/go` and ran the Progress, Session, Term, FormatTerm and Antigravity tests of `internal/live` and `internal/livecmd`. All of these survived:
- `sessionOf`: `if _, holds := c.held[w.ID]; holds {` -> `if false {`. The worker that holds a claim is no longer preferred. `TestSessionJoin` puts one worker in each session, so the rule never decides anything.
- `FormatTerm`: the branch `case prog.Status != "": status = prog.Status` removed. Every case with a non-blocked status uses an agent state of the same word ("working"), or is idle and unfinished.
- `FormatTerm`: `prog.DoneCount < prog.Total` -> `true`. No case has an idle agent with every step counted and a status other than done or blocked.
- `titleLine`: `firstOf(prog.Now, prog.Next, prog.Done)` -> `firstOf(prog.Now, prog.Done, prog.Next)`, and also with `prog.Done` dropped. No title case has `Next` and `Done` without `Now`, or `Done` alone.
The acceptance specs do not reach them either, by reading: they use one worker per session, agent state "working" with status "working", and always set `--now`.
The last three are rules the Design states (f0526.md:91, f0526.md:93). The first is a rule the build added: the Design says "the live worker whose `Session == r.Session` (if any)", and the Verification log's deviations do not name it.
Critique: the title after the last step is done is exactly what the Problem asks for ("how far it got, or what happens next"). In that state there is no `Now`, so it is the `Done` fallback that shows. The tempting fix is to add four rows to `mutants.md` only, which leaves the tests as blind as before.
Consequences: the cases are table rows in existing tests, so no new state or user decision. Keeping the claim-holder preference means recording it as a deviation with its reason (two terminals or a subagent can share one session).
Recommendation: add to `TestFormatTermModes` a title with `Next` and `Done` and no `Now` (expects `Next`), a title with only `Done` and status done (expects `Done`), an agent state other than "working" and "idle" with status "working" (expects "working"), and an idle agent with `DoneCount == Total` and status "working" (expects "working"). Add to `TestSessionJoin` two workers sharing one session where the second by id holds the claim (expects that worker and its claim). Add the rows to `mutants.md` with the observed kills, and name the claim-holder rule in the Verification log's deviations.
Erred: zz-execute
Upstream: none

### F2 [low] The Go daemon tests still inherit the host's `ANTIGRAVITY_CONVERSATION_ID`
Where: z-nile/go/cmd/znlive/znlive_test.go:80 (`rig.env`)
Evidence: the rig clears `CLAUDE_CODE_SESSION_ID`, `KIMI_SESSION_ID` and `GROK_SESSION_ID`, the three names `sessionEnv` held before this change. The fourth, added in opts.go:61, is cleared in `tests/lib/live.luau` and not here. Run from an agy session, every worker these tests register now gets the host's conversation id as its session. Nothing fails today: `ANTIGRAVITY_CONVERSATION_ID=host-conv go test ./cmd/znlive ./internal/livecmd ./internal/live ./internal/web` passes.
Critique: a later case about two sessions or an empty session would pass in one CLI and fail in agy.
Consequences: none.
Recommendation: add `"ANTIGRAVITY_CONVERSATION_ID="` to that list.
Lesson: zz-test/specs-set-host-markers-explicitly
Erred: zz-execute
Upstream: z-design

### F3 [low] The new allow entries separate a comment from what it describes
Where: z-nile/tests/tooling/repo-fence.spec.luau:368
Evidence: "The guard's own hooks (and their helper .repo.sh) name what they guard." described `EXEMPT_DIRS` on the next line. The f0526 block was inserted between them, so the comment now reads as the heading of the agy hook's entries, which are not the guard's hooks.
Critique: this list decides who may name a fence marker, and a reader would take the agy hook for part of the guard.
Consequences: none.
Recommendation: move the f0526 comment and its two `ALLOWED` entries above that comment.
Erred: zz-execute
Upstream: none

### F4 [low] `TermInput.Model` is read and never used
Where: z-nile/go/internal/livecmd/term.go:32, z-nile/go/internal/livecmd/term.go:186
Evidence: no formatting rule uses the model, and `FormatTerm` never reads it. It is also read as a string, while the payload `TestTermNoAutoStartAndFallback` itself uses has `"model":{"id":"m"}`, for which the field stays empty.
Critique: dead code that suggests the model can appear on the line.
Consequences: the Design lists the field, so removing it is a deviation to record. No output changes.
Recommendation: remove the field and its read, and record the deviation.
Erred: z-design
Upstream: none

### F5 [low] A pending tool approval can still read as "working"
Where: z-nile/go/internal/livecmd/term.go:67-78
Evidence: only `agent_state == "idle"` turns unfinished progress into "waiting". The installed agy's status payload also has a `tool_confirmation_pending` field (its changelog: true while a tool approval is queued), which `termInput` does not read. With a step in progress and any agent state other than idle, the line says "working" while agy waits for the person. I did not observe which agent state agy sends at that moment.
Critique: it is one of the pauses on the person the ticket is about, though the prompt itself is on screen. The Design does not mention it, so this is not a deviation.
Consequences: one more input to the status rule, which must not hide "blocked" or "done", and one more mutant row.
Recommendation: check it when OC1 is run. If agy sends a state other than idle, read the boolean and treat it as idle is treated, with a `TestFormatTermModes` case for it pending and one for it pending while blocked.
Erred: z-design
Upstream: none

## Code checks
- **Correctness**: the first `ZN_LUAU_SPECS=run ./zn check f0526` was 3/4. AC3 failed on `TestShutdownCancelsWaits` in `internal/wire`, while I had the gate running beside it. Run alone it is 4/4. The flake is not this diff's: the package is unchanged, the test passed 200 of 200 alone, and under the same load (40 processes at once) its binary built from `origin/main` failed in 40 of 240 processes and the branch's in 49 of 240. `z-nile/check.sh --project z-nile --affected` passed (46 specs in 6 files; the rest are skipped because `origin/main` suspends them). With a real daemon I drove the hook's own parser, `znlive progress` and `agy-status.sh` through titles that look like flags, shell metacharacters, C1 control characters, empty steps, an ASCII locale, a missing folder, `/`, empty input and a stopped daemon: each printed one sane line and exited 0, and shutdown wrote the progress to the snapshot (the acceptance spec covers reading it back). `term` through the script took about 30 ms. I did not run the whole hook end to end, because this session is headless and the hook stands down; its specs cover that path.
- **Sequestration**: the only addition is `acceptance/watch.txt`, which `./zn finish` generates (zz-review/finish-watch-is-generated); its 16 paths are this layer's source files. No spec or `check.sh` changed.
- **Weak tests**: F1. The tests with time limits (`TestTerm*`) did not fail in 204 processes of 10 runs each, at up to 40 at once.
- **Design adherence**: matches, apart from the unrecorded rule in F1. The recorded deviations hold up. The `ZN_DISPATCH` stand-down follows the Non-goal on headless runs.
- **Architecture rules**: `FormatTerm` is pure, the core does no I/O, reads stay at the edge, and `session` and `term` never start a daemon.
- **Performance**: progress is capped at 64 entries and writes no event; the hook's call is limited to 0.5 s and `term` to 300 ms.
- **Repository safety**: the new specs work in fixtures under `.cache` with `@example.invalid` identities. The two `repo-fence` allowances name one file and one marker each; the hook reads the markers only to do nothing, and the spec clears them only for the hook and status processes. No guard is weakened.
- **Everything in the first round**: the whole diff was read, skills and documentation included.
- **Lessons**: F2 repeats one. The raft adds no lesson.
- **Ruling line**: the diff adds none.
- **Bounded commands**: nothing in the diff starts a process that nothing stops; my probes ran through `./zn run`.
- **Overrides**: `Overrides: none` is right, no promoted acceptance spec changed.
- **Mutants**: 53 rows, all recorded killed; I did not re-run them. F1 names the missing ones.
- **Evidence**: the design's two unknowns were settled by reading only. The installed agy confirms both: its hooks guide gives `conversationId`, `cwd` and `toolCall.args`, a recorded `update_steps` call has `steps` with `title` and `status`, its five statuses are the ones the hook reads, and its binary has `agent_state` and `current_dir`. I could not confirm the `settings.json` shape SETUP.md shows; OC1 will.
- **Code simplification**: F4.

## Design check (f0526, normal, no design review)
The captured Problem, Non-goals and Solution are unchanged, every outcome has a criterion, and G1 (risk normal) is fair: the change is additive and touches no gate. No level change is needed.

## Trace
`trace.md` is filled and `./zn trace R0250 --check` answers ok. Skill, template and SETUP.md changes are named in prose, because the check accepts only source files as code.

## Judged criteria (final mode)
None: f0526 has no Judged criterion. OC1 is Observed and is a person's step after the merge; it has not been run.

Verdict: changes
