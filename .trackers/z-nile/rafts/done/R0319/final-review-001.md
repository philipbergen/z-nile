# Review 001: R0319 (final mode)
Inputs: HEAD e276adabe (trace skeleton) on `R0319/1/c0524`; finish commit 724e9912e; merge base 6cf6759c3; origin/main 6955d2bd3 after `./zn sync --fetch`. Read: `git diff origin/main...HEAD` (1,241 files, +22,365 / −190,791), `c0524.md` with its guesses, design reviews 001 to 003, `check.sh` and the eight acceptance specs, `R0319.md`, the capture (`./zn capture c0524`), the owner's answers in `.cache/dispatch/R0319/answered-1.md` and `answered-2.md`, and PR #1396's description. Run by me on 2026-12-16 (Pacific time): `./zn trace R0319 --check`, `./zn approve c0524 --check`, `z-nile/check.sh --affected` three ways (plain, which was a proof-receipt hit and ran nothing; `ZN_PROOF_CACHE=off ZN_LUAU_SPECS=run`; `ZN_LUAU_SPECS=run` with an empty receipt folder), `./zn check c0524` twice (plain, also a receipt hit; `ZN_PROOF_CACHE=off`), the 23 failing spec files again in a clone of the merge base under `$TMPDIR`, and three bounded probes (`./zn run`). Reviewer model: claude-fable-5-2 (`./zn model final-review --for R0319`; the builder's model is recorded as a guess, so same-model is not reported). Round 1 of 3 (risky).

`trace.md` is filled and `./zn trace R0319 --check` prints `ok: R0319`; no stale line. Eleven claim rows and 443 source rows. The cited case names with a comma in them are written as prose ("line N (case)"), because the checker's `::` form stops at a comma; each row also cites its `check.sh` line, which the checker verifies.

### F1 [high] Fifteen promoted and tooling specs the diff does not touch pass at the merge base and fail on the branch, and the Overrides line names none of them
Where: `.trackers/z-nile/issues/active/c0524/c0524.md:654` (Overrides), `:724` (step 7: "`ZN_LUAU_SPECS=run z-nile/check.sh --full`"); the specs listed under Evidence.
Evidence: `ZN_LUAU_SPECS=run z-nile/check.sh --affected` with an empty `ZN_PROOF_CACHE_DIR` ends `1297 passed, 29 failed, 365 spec files`, exit 1. The same 23 failing files, run in a clone of 6cf6759c3 (`lune run tests/run`, `ZN_LUAU_SPECS=run`), end `48 passed, 10 failed`. Fifteen files are green there and red here, and `git diff 6cf6759c3 HEAD` shows none of them changed:
- Pins of files this diff deleted or narrowed: `c0060/retrofit` (3/0 at the base, 1/2 here: it lists the deleted `c0001/tracker-lifecycle`), `c0172/narrowed` (pins whole-file digests of the narrowed `c0114/gate-cover` and `c0114/layout`), `c0266/pinned` (deleted `c0114/classified`), `c0283/overrides` (deleted c0369 specs), `c0302/fixtures` (deleted `c0001/tracker-lifecycle`), `c0322/expectation` (deleted `c0084/commit-phase`), `c0371/uses-module` (retired `c0120/check-paths`), `c0447/overrides` (digest of `c0193/finishes`, narrowed under Q1), `c0572/overrides-pinned` (deleted `c0117/models`, `c0474/pin-scope`, `tooling/models-pin`), `c0500/isolated-pins` (1/1 at the base, 0/2 here) and `c0500/tooling-specs` (1/1 at the base, "could not load spec" here).
- Behaviour specs of the gate stages this ticket ported: `c0613/gate-proof-cache` (2/0 to 0/2: `gate-proof-cache.spec:204: missing z-nile/proof-cache.luau`), `c0614/home-static-cache` and `c0614/luau-incremental` (2/0 to 0/2 each: `missing z-nile/static-cache.luau`). Their fixtures copy the two deleted scripts.
- `tooling/slow-tier` (4/0 to 2/2: `slow-tier.spec:43: expected 104, got 65`): the diff trimmed `z-nile/tests/slow.tsv` and the spec pins the old count.

The Verification log records no unsuspended run of the unchanged specs: finish "ran 137 files and skipped 232 under the suspension", and the gate run it cites covered 133 files. Step 7's unsuspended full gate is not in the log. Seven more files are red in both trees and are not this raft's: `c0120/runner-home`, `c0266/docs`, `c0520/proc-fsx`, `c0585/go-runner`, `f0459/delegation-docs`, `tooling/lock-start-ids`, `tooling/run-guard-relaunch`.
Critique: these are regressions the suspension hides. The watch net runs with `ZN_LUAU_SPECS=run`, so main's net goes red on the first round after landing, and the three c0613/c0614 specs are the only black-box proof of the proof-cache and static-cache stages the ticket rewrote. AC8 cannot see it: it runs only the specs the diff changed, so an implementation that breaks every untouched spec passes all eight criteria. This is the same class the owner ruled on in Q1 ("narrow each onto its Go form, keeping every case"), found then only for the eleven that happened to stop `reach-check`. The tempting fix is to delete the pins or re-digest them blind.
Consequences: narrowing any of the fifteen changes files outside AC8's `ALLOWED_OVERRIDES` and `SURVIVING_TOOLING`, so the sequestered guard and the Overrides line must change again, and the contract needs the owner's approval again (see F4). A pin whose target was narrowed must be re-pinned to the committed text of that target, in the same commit, or the pin proves nothing. A pin whose target was retired under Q3C loses that row, which is a retirement the owner has to rule on, as in Q2. The three c0613/c0614 specs keep every case if their fixtures copy `zn` in place of the deleted scripts.
Recommendation: escalate to the user: the author may not edit the sequestered guard, and Q1's ruling names eleven specs, not these. Options to put: (A) extend Q1 and Q2 to the fifteen: re-pin the digests of narrowed targets, drop only the rows whose target Q3C retired, rewire the three gate-cache fixtures and `slow-tier` onto the cutover tree with every case kept, and name each on the Overrides line and in AC8's lists; cost: one more sequestered edit, re-approval, one run. (B) keep the pins unchanged by keeping their targets, which means restoring white-box specs of a deleted engine and is not possible without undoing the cutover. Before asking, run step 7 as written (`ZN_LUAU_SPECS=run z-nile/check.sh --full`, with `ZN_PROOF_CACHE=off` once F3 is fixed) and the same failing list in a clone of the merge base, and put both outputs in the Verification log, so the question lists every spec once. The next round checks that an unsuspended affected run fails only on the seven base-red files.
Erred: zz-execute
Upstream: z-design

### F2 [high] The Go approvals refresh writes a title that is not valid UTF-8 instead of failing, so `f0481/refresh-approvals` is red
Where: `z-nile/go/internal/cmd/livefacts/jsoncompat.go:45` (`encodeFacts`), `z-nile/go/internal/cmd/livefacts/approvalfacts.go:251` (`EncodeApprovals`); `z-nile/tests/acceptance/f0481/refresh-approvals.spec.luau:149-157`.
Evidence: the spec's step 5 puts byte 255 in a ticket title on origin/main, runs `./zn board`, and expects `approvals.json` unchanged ("Failure in approval refresh keeps earlier approvals.json"). At 6cf6759c3 the case passes. On the branch it fails at line 157, alone and in a clean environment: the file is rewritten with `"scope":""` and the title `"Second waiting \ufffd"`. Go's `encoding/json` replaces invalid bytes silently; the Luau encoder refused them. `board`, `sync` and `approve` were not in `nativeGoCommands` at the merge base, so this diff is what makes the Go form live.
Critique: the ticket's own checklist says every command keeps its output, and a promoted case pins this one. The approvals page would show a replacement character and lose the scoped queue a person had open. The tempting fix is to edit the spec's expectation, which is an unnamed override.
Consequences: refusing invalid UTF-8 in the shared encoder also applies to `themes.json` and `units.json`. The spec expects `./zn board` to exit 0 and `themes.json` to exist after the failure, so the refusal must stay a skipped refresh, never a failed command.
Recommendation: make the facts encoders return an error when any string is not valid UTF-8 (`utf8.Valid` on the encoded bytes before the replacement, or a walk of the facts), keep the earlier file on that error as on any other, and add a Go test in `internal/cmd/livefacts` with a title holding byte 255 for approvals, themes and units: error returned, prior file byte-identical, refresh reported as skipped. `f0481/refresh-approvals` must pass unchanged.
Erred: zz-execute
Upstream: z-design

### F3 [high] The new proof-cache and static-cache Go tests read the caller's `ZN_PROOF_CACHE` and `ZN_STATIC_CACHE`, so the gate's Go stage and AC7 fail whenever those switches are off
Where: `z-nile/go/internal/cmd/proofcache/cmd_test.go:236` (and `:161`, `:183`, `:252`), `z-nile/go/internal/cmd/staticcache/staticcache_test.go:48`, `:213`; `z-nile/go/internal/gittest/gittest.go:39`; `z-nile/go/internal/cmd/watchcmd/net.go:246-249`; `z-nile/go/internal/cmd/done/done.go:655`.
Evidence: `ZN_PROOF_CACHE=off pickman_signal_jail -- go test -count=1 ./internal/cmd/proofcache` fails `TestProofCacheKeyRoundTrip` (`cmd_test.go:252: ... exit 0 out "SKIP\n"`) and `TestProofCacheOffSwitch` (`:161`, `:183`); `ZN_STATIC_CACHE=off ... ./internal/cmd/staticcache` fails `TestCheckAndRecordRoundTrip` (`staticcache_test.go:213: first check: exit 0 out "MISS\n"`). With both unset all four packages pass. `ZN_PROOF_CACHE=off ZN_LUAU_SPECS=run z-nile/check.sh --affected` stops at "go test FAILED", and `ZN_PROOF_CACHE=off ./zn check c0524` ends `7/8 criteria passed` with AC7 red. `gittest.Env` drops an inherited value only for the names a test passes, and these tests pass neither switch.
Critique: the watch net sets both switches for every round (`net.go:248-249`), and `done.go:655` tells a person to run `ZN_PROOF_CACHE=off ./zn done <id>`. After landing, each of those runs fails in the Go stage for a reason unrelated to the code under test. Adding the two names to the two failing tests would fix today's failures and leave the next variable to leak the same way.
Consequences: the fix belongs in the shared helper, so every test of a command that reads `ZN_PROOF_CACHE`, `ZN_PROOF_CACHE_DIR`, `ZN_STATIC_CACHE`, `ZN_STATIC_CACHE_DIR`, `ZN_GO_TEST_CACHE` or `ZN_LUAU_SPECS` starts without the session's value; a test that wants a switch off then sets it itself, as `TestProofCacheOffSwitch` already does for one leg.
Recommendation: have `gittest.Env` (or one helper these two packages share) drop the session's gate switches by default, and add one test per package that re-runs its round-trip case with the switch exported in the process environment (`t.Setenv`) and expects the same result. Record a run of `ZN_PROOF_CACHE=off ZN_STATIC_CACHE=off pickman_signal_jail -- go test -count=1 ./...` in the Verification log.
Lesson: zz-execute/go-test-fixtures-isolate-git-and-the-session
Erred: zz-execute
Upstream: none

### F4 [high] Sequestered files changed during execution, part of it without a ruling, and the approval no longer covers the contract
Where: `.trackers/z-nile/issues/active/c0524/check.sh:32-55` (`run_ac7`), `.trackers/z-nile/issues/active/c0524/acceptance/overrides-guard.spec.luau:92-98`, `:158-173`, `:193-194`, `:224-225`, `:233-240`, `:603-610`.
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD` on the sequestration paths lists `M .../c0524/check.sh`, `M .../acceptance/overrides-guard.spec.luau` and `A .../acceptance/watch.txt`. `./zn approve c0524 --check` exits 1: "c0524's contract changed since approval: check.sh, overrides-guard.spec.luau". The owner's answers cover the eleven Q1 specs, the three Q2 edits and Q5's isolated tree. Nothing in them covers the five c0594 entries (`overrides-guard.spec.luau:94-98`), `c0114/finished` and `c0463/promote-cli` (`:172-173`), the c0500 entry by folder (`:165`), or the change to how dropped cases are compared (`:603-610`). The author reported those as "done without asking" in the text above the second set of questions, and the answers live only in the main checkout's ignored `.cache/dispatch/R0319/`; PR #1396's description names none of them.
Critique: the guard that decides which promoted specs may change was widened by the session it guards, and a reader of the branch cannot tell the owner's words from the author's. The edits themselves look right to me (each added file is one the design names, and the rename table holds only the two G7 cases), so this is about authority and record, not about a wrong allowance.
Consequences: F1 needs the same guard widened again, so one approval after both is cheaper than two. Until `./zn approve c0524 --check` passes, `done` should refuse.
Recommendation: escalate to the user: the owner re-approves the changed contract with `./zn approve c0524` after the F1 decision, having seen the unruled entries listed one by one. The author copies each ruling (the question, the answer, the date) into `c0524.md` under the Verification log and names in the PR description where the owner said it, without touching the sequestered files further unless a ruling says so.
Erred: zz-execute
Upstream: z-design

### F5 [medium] `./zn reach-check` passes silently when `z-nile/engine` is a symlink to a folder of Luau, or holds a folder it cannot read
Where: `z-nile/go/internal/cmd/reachcheck/reachcheck.go:160-184` (`walkFiles`), `:51-55`.
Evidence: in a `.cache` fixture, `z-nile/engine -> ../../elsewhere` with `elsewhere/main.luau` gives exit 0 and no output; `z-nile/engine/sub` at mode 000 holding `main.luau` gives exit 0 and no output; a plain `z-nile/engine/main.luau` gives exit 1 naming it. `walkFiles` hands a walk error to `visit` as a path, and the callers only test for a `.luau` suffix; `WalkDir` does not follow a symlinked root.
Critique: AC3 and R3 say the gate "fails closed" on any stray engine Luau, and zz-arch rule 7 says a guard treats every outcome but its one "no" as guarded. A symlink can be committed. `reachcheck_test.go` has no case for either.
Consequences: reporting walk errors as problems makes an unreadable folder under any registered home's `tests/` fail the gate too, which is the fail-closed reading; `done/` trees stay exempt because the walk never enters `.trackers`.
Recommendation: report every walk error as a problem naming the path, and treat a symlink at `z-nile/engine`, `z-nile/lib`, root `scripts` or a home's `tests` as a problem (or resolve it and walk the target). Add both fixtures to `TestEveryRuleFailsClosedNamingThePath`.
Erred: zz-execute
Upstream: z-design

### F6 [medium] `./zn done` now reads five tracker formats through private Luau copies in the test harness, beside the Go readers
Where: `z-nile/tests/lib/donecheck.luau:1-10` (2,682 lines), `z-nile/go/internal/proofcache/donevalidate.go:382`; `c0524.md:95` (G9), `:751` (Deviations).
Evidence: the file's header says the engine's readers of frontmatter, `provenance.md`, `results.txt`, `watch.txt` and the `check.sh` lint "moved with it, unchanged, as private copies". G9 describes moving two pure functions that require only `./graph`, `./testprojects`, `./fencerules`, `./cachepaths`. The log lists "the done-tree rules exist twice" as a deviation; there is no guess and no test that holds the Luau and Go readers to the same answer.
Critique: zz-arch rule 5 is one reader per format. The next change to a tracker format lands in Go, and `done`'s proof reuse keeps judging by the old Luau copy until someone notices. `c0613/done-proof-reuse` covers the rules well today, but only as they are today.
Consequences: handing the parsed facts from Go to the Luau check removes the copies but widens the JSON input, which then needs its own shape check on the Luau side; a parity test is smaller but keeps two readers.
Recommendation: let Go read the five formats with its own readers and pass the facts in `DoneValidateInput`, leaving in Luau only the rules whose owners are Luau (`fencerules`, `cachepaths`, graph's requires), with a spec case that fails when `donecheck.luau` opens a tracker file itself. If that does not fit this round, record the choice with `./zn guess` and add a Go test that runs both readers over one fixture per format and compares the results.
Erred: zz-execute
Upstream: z-design

### F7 [low] The light path does not protect the scripts that now build the engine
Where: `z-nile/go/internal/cmd/deliveryutil/readycheck.go:44-66`.
Evidence: `lightProtectedFiles` names `zn`, `z-nile/check.sh` and three `z-nile/lib/*.sh` files, and `z-nile/go/` is a protected folder. `z-nile/lib/gobuild.sh`, `znbuild.sh` and `goenv.sh` are not listed, and after this change `gobuild.sh --cmd zn` builds the binary every `./zn` call runs (`zn:14-16`).
Critique: an easy ticket could change the build flags or the source the engine is built from on the light path.
Consequences: an easy ticket that touches one of the three is raised to a full design, which is the intent.
Recommendation: add the three files to `lightProtectedFiles` with a case in `deliveryutil_test.go`.
Erred: z-design
Upstream: none

### F8 [low] Judgement calls made during execution have no guess, and some are recorded only in an ignored folder
Where: `z-nile/tests/lib/fencerules.luau:89-91`; `c0524.md:741-752` (Deviations).
Evidence: the fence gains an allowance (`GIT_DIR` for `tooling/tracker-guarded.spec.luau`) that the design's section 10 does not name; it is contained (both repositories are `.cache` fixtures), but it is a new exemption in a guard's rule file. `guesses.md` ends at G12, a design guess. The log's last deviation line points at `.cache/c0524-work/` for "the agents' own deviations", which is not in the tree.
Critique: the owner approves guesses, and these never reach that list.
Consequences: none.
Recommendation: record each with `./zn guess` (the fence allowance, `ZN_RUN_ROW`, the six hand-written watch files, `reap` treating `zn` as a deadline target, the three light-path additions) and move what matters from `.cache/c0524-work/` into the Verification log.
Erred: zz-execute
Upstream: none

### F9 [low] Three places still describe or point at the deleted engine
Where: `z-nile/README.html:473-474`; `z-nile/lib/fence.sh:183`; `z-nile/go/internal/cmd/board/render.go:22`.
Evidence: the illustrated guide says "`z-nile/engine/` The code behind `./zn`. Strict Luau on Lune." and "`z-nile/go/` The live layer daemon, in Go."; the fence comment says "Inline, not z-nile/lib/replace-file.pl"; `TemplatePath = "z-nile/engine/board.html"` is read first and always misses, before `CutoverTemplatePath`.
Critique: AC7's document list leaves the guide out, so nothing fails on it.
Consequences: none.
Recommendation: restate the two README.html rows, reword the comment to `./zn replace-file`, and make `z-nile/templates/board.html` the one template path.
Erred: zz-execute
Upstream: z-design

### F10 [low] A plain test failure in AC7 is reported as "stopped at the CPU limit"
Where: `z-nile/go/internal/cmd/run/run.go:195-199`; `.trackers/z-nile/issues/active/c0524/check.sh:49`.
Evidence: with F3's two tests failing, AC7's output ends `FAIL` and then `bounded: stopped at the CPU limit (--cpu 360 s, used 1464.8 s): bash`. The failing tests are F3's (the same two fail outside the wrapper), and the author's finish run passed AC7 through the same wrapper, so no limit stopped it: any exit 1 after 0.9 of the limit in summed CPU is classified this way.
Critique: the message sends the reader to the wrong cause; it cost me a run to see past it.
Consequences: none.
Recommendation: keep the CPU-limit verdict for an exit by `SIGXCPU`, and for exit 1 print the usage as a note beside the command's own exit code. The classification predates this raft; the ticket's check is what now trips it.
Erred: none
Upstream: none

## Checks applied
- Correctness: read the shim, the front door, `wrap`/`wrapper`, `assets`, `reachcheck`, `replacefile`, `settings`, the cache commands, the gate and its shell libraries, the runner and its helpers against the deleted Luau and the old 375-line launcher; every old launcher behaviour has a Go home. Defects: F2, F3, F5.
- Sequestration: F4.
- Weak tests: the 49 deleted wrapper cases map onto 20 Go tests plus `gate-and-hooks` case 2, with negative cases kept; F3 and F5 are the gaps.
- Design adherence: step 7's unsuspended full gate was not run (F1); G9 was exceeded (F6); other deviations are logged, without guesses (F8).
- Architecture rules: F5 (rule 7), F6 (rule 5); requires, doc comments and stdlib-only pass in the gate.
- Performance: nothing per call beyond the shim's one `find`.
- Judged criteria: none.
- Repository safety: every new or rewired spec I read works in `.cache` fixtures; the one new fence allowance is contained (F8); the diff adds no Go signal call outside `internal/proc`, sigguard passes, and the ported login and reap tests inject their signals. The three probes and the merge-base clone ran through `./zn run`, the clone under `$TMPDIR`.
- Everything in the first round: this is the full list.
- Lessons: F3 repeats `zz-execute/go-test-fixtures-isolate-git-and-the-session`. The harvest is suspended on main; `harvest.md` holds design-phase lines only.
- Ruling line (11a): the diff adds no `shipped:` or `Ruled (user` line; the rulings it relies on are F4.
- Bounded commands: `gobuild.sh` and `znbuild.sh` start nothing unbounded; the author's probes are recorded as run under `./zn run`.
- Overrides: all 138 changed promoted specs are named on the line; F1 lists the fifteen the diff turns red without naming.
- Mutants: `origin/main:z-nile/settings.toml` sets `mutants = "suspended"`, so no `mutants.md` is due.
- Goldfish and evidence: the log's gate and finish results are real but all under the suspension (F1). Simplification: F6, and the dead template path in F9.

## Design checks (no passing design review; sections 8 to 11 never reviewed, G12)
The rules table has a row for every section (R1 to R12). Scope matches the capture with its five dated scope decisions. The holes are the ones above: AC8 passes while untouched specs fail (F1), AC7 depends on the caller's environment (F3), R3 has no unreadable or symlinked case (F5), and the Overrides audit missed 11 specs before Q1 and 15 after. c0524 is already `risky` with a full design, so no `Level:` line.

## Judged criteria (final mode)
none

Verdict: changes
