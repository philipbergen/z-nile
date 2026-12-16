# Review 002: f0619 (design mode)
Inputs: worktree prep-speculative-merge-train @ 70d3c90d7 + uncommitted draft (.trackers/z-nile/issues/f0619/{f0619.md,check.sh,guesses.md,harvest.md,acceptance/*_test.go}); design-review-001.md and design-refute-001.md; `./zn capture f0619` (capture b9e998a8b, no marker: a confirmed capture); z-nile/go at that commit; f0617.md and c0117's promoted specs as they are in this worktree.

Round 2: it checks the answers to review 001. The answer replaced the design (the owner of a slot pushes, the daemon only orders and replays) and all six specs, so the lines the fixes touched are nearly the whole document and every acceptance file. New findings below are defects in those lines, or follow from them.

Probes I ran, each through `./zn run`, in `.cache/f0619-review` (removed afterwards):
- The seven sequestered files in a scratch copy of the module: `go vet ./internal/f0619accept` exits 0 (they compile, as E4 says).
- A scratch case on the fixture's own unapproved-guess raft (`Guesses:` set, no `approval.md`, a claim with no `Lands:` trailer) with today's `zn done`: `code=0`, `committed: R0001: bind c0001`, `landed R0001`. A plain raft: 1.3 s, one gate run.
- A throwaway repository whose shared branch a second clone advanced: `git ls-remote` names 26c35c4f, `git cat-file -e 26c35c4f^{commit}` exits 128, and `git merge-tree --write-tree -z --name-only --no-messages --merge-base=<bind^1> 26c35c4f <bind>` exits 128 with `fatal: unable to read tree (26c35c4f…)`.

The answers, one by one:
- F1: accepted. The acceptance is black-box Go on fixtures and fails for a train that does nothing. What it still lets through is in F1, F2, F6, F7 and F9 below.
- F2: accepted (option (b), G6). The daemon holds no credential and no verdict; `TestAC5SocketOnlyEnqueueNeverLands` pins it.
- F3: re-raised as F2 below. The Design is fixed (§6: one guard list, `zn done --match-head`); no sequestered case runs the dispatcher's landing.
- F4: accepted. The fence-marker refusal round 1 also asked for is not needed now that the train never fetches or pushes, and Go fixtures live under the test's temporary folder, which that refusal would have turned away.
- F5: accepted. One builder of the bind, the table in §2, E2 redone on a real bind. The new rebuild path has no case: F7.
- F6: fixed in part. The owner writes the records and D1 finishes a bound raft; two endings are still wrong or unproven: F4 and F6.
- F7: accepted. `check.sh:81` compares the root `.models.toml` with the merge base, and no case reads the root file.
- F8: refutation accepted (G9). The sentence is true as written, the pin is not weakened, and I found no promoted spec the change turns red (search: `grep -rnE "always a human's|human's to merge|may merge only|only prep, raft|is a person's" z-nile/tests z-nile/go`; the two c0117 hits other than `docs.spec.luau` require `@znile/engine`, which this ticket does not change). One place that search found is left stating the old rule: F10.
- F9: accepted (G8). The daemon starts no gate, so the open questions are gone.
- F10: accepted. No wall-clock threshold; the order is what AC4 checks; the 81 ms is marked local.
- F11: accepted (G7). `depends_on` is `[c0613, f0617]`, and each interface names its source.
- F12: accepted. The replay copies identity and message; the after-landing steps have one owner.

Checked with no finding: the title, Problem and Solution are the captured ones; `./zn check-design f0619` exits 0; `harvest.md` adds no new lesson and the four it cites exist; the experiments record bounded commands.

### F1 [high] AC1 and AC5 fail a correct train once f0617 has landed: they forbid every ref write, fetch and push by the daemon, and f0617 gives a daemon with `--repo-root` a loop that does all three
Where: `acceptance/ac1_landing_test.go:76-88` and `:149-154` (`forbiddenForDaemon`), `acceptance/ac5_boundaries_test.go:149-153`; `acceptance/fixture_test.go:152-155` and `:481-498` (the daemon's environment); `f0619.md` Decisions "Who does what", R6, AC1, AC5; `.trackers/z-nile/issues/f0617/f0617.md:249-254`
Evidence: `startDaemon` starts `znlive serve --dir <named> --repo-root <fixture>` with a recording `git` first on `PATH`, and two cases fail on any recorded `push`, `fetch`, `update-ref`, `config` (and 26 more). f0617, a dependency, attaches `busSyncLoop` to exactly such a daemon (`f0617.md:251`: a named folder keeps `root = ""` "UNLESS `--repo-root <dir>` was explicitly supplied"), and each pass "writes local `refs/zn/state/{claims,heartbeats}` from `core.Snapshot()`, then runs `Bus.SyncChannel` for dirty channels (and fetches remote `refs/zn/state/*` when remote `origin` is configured)" (`:249`), with `gitx.UpdateRefEnv` and a `--force-with-lease` push. A `zn done` emits `landed` and releases its unit on that daemon (`done.go:682-683`), and f0617's loop wakes on such mutations and marks the channels dirty (`f0617.md:247`). The fixture's environment does not set `ZN_LIVE_BUS_SYNC`, and f0617's default of `off` under a fence is in `daemonEnv` (autostart), which a daemon the test starts itself never passes through. So on the tree the builder starts from, `TestAC1ThreeConcurrentRaftsLandAsChainedBinds` fails with "the daemon ran `git update-ref …`" whenever a bus pass falls inside the case (the default is every 5 s), in a file the builder may not edit. E4 ran on today's daemon, which runs no git at all and refuses `--repo-root`; E5 says "the acceptance tests drive only CLI behaviour and need no change", which these two cases contradict. The Design's own sentence ("The daemon never pushes, fetches … or writes a ref") is false of the daemon f0617 leaves.
Critique: The rule the ticket owns is about the train and about `main`, and the cases assert it about the whole process. The tempting fix is to set `ZN_LIVE_BUS_SYNC=off` in the fixture, which stops the fetch and the push but not the local `update-ref` of the claims and heartbeats refs.
Consequences: A list of forbidden commands has to tell the bus's refs from everything else, which ties this ticket's cases to f0617's ref names (`refs/zn/state/*`, `refs/zn/remote/*`); those are in f0617's ready design, so they may be quoted. A check of what changed is not tied to them: the fixture's `refs/heads/*`, `refs/remotes/*`, `HEAD`, index and configuration before and after. f0617 is not landed, so the author cannot run the cases on the merged tree now; the Phase 1 step has to, before any code.
Recommendation: Say in the Decisions, R6, AC1 and AC5 that the train (its `GitOps`) writes only objects and reads origin only with `ls-remote`, and that no part of the daemon touches `refs/heads/*`, `refs/remotes/*`, `HEAD`, an index, a working tree or the configuration. In the fixture start every daemon with `ZN_LIVE_BUS_SYNC=off`. In both cases judge a recorded command as forbidden unless every ref it names is under `refs/zn/state/` or `refs/zn/remote/`, and add the direct check: `git for-each-ref refs/heads refs/remotes` plus `git rev-parse HEAD` and `git status --porcelain` of the fixture's main checkout, and origin's `for-each-ref`, are the same before and after (apart from the landings the case expects, made by the owners). Change E5 to run `./zn check f0619` on the tree with c0613 and f0617 merged as the first step of Phase 1, with the stop named: a sequestered case red there for a reason that is f0617's goes to the user, it is not adapted.
Lesson: z-design/late-pins-run-on-the-merged-deps-tree
Erred: z-design
Upstream: none

### F2 [high] design-review-001 F3 re-raised: AC6 passes while the dispatcher still merges the run PR with `gh pr merge`
Where: `acceptance/ac6_dispatch_test.go` (all three cases); `f0619.md` §6, R8, AC6; `z-nile/go/internal/cmd/dispatch/chain.go:259-276`
Evidence: The three AC6 cases are `dispatch.Next` on hand-made `Facts`, `guardutil.Parse` on a text, and a `zn done --match-head` the test runs itself. Nothing runs `internal/cmd/dispatch`. Today `mergeGate` is `d.merge(st, action.PR, action.Head)` for every gate (`chain.go:260`), a pinned `gh pr merge`. A builder who changes `gate()`, `Gates` and adds `--match-head`, and leaves `mergeGate` as it is, passes AC6 and all of `check.sh`; with `"run"` in `auto_merge` the dispatcher then merges the run PR on GitHub: no binding commit, none of `zn done`'s guards, the items left in `active/`. That is the defect F3 named, and the refute's own words are that the added case is "pure `dispatch.Next`". Also unproven: the judgement "the raft's top layer on origin is that head", the stop with no `State.Worktree`, `ZN_DISPATCH` cleared, and that a refusal leaves `main` alone. Round 1 asked for these on `./zn dispatch` fixtures.
Critique: R8 is the rule that lets a machine land a run, and its only proof is of the function that decides, not of the one that acts. The tempting fix is to name a builder's test in AC7, which an empty function passes.
Consequences: A sequestered case in package `f0619accept` can't use the rig in `internal/cmd/dispatch/fixture_test.go` (package-private; `run_test.go:609` drives this very state with it), so §6 has to name the exported entry the case calls (the command's `Run`, with its `Deps`) and what the fixture needs: a fake `gh` that reports an open, green, mergeable PR with a given head, a `.models.toml` on the fixture's `origin/main`, and a run state that names the raft's worktree. The fake `gh` log then also proves the negative (no `pr merge`).
Recommendation: Add to `ac6_dispatch_test.go`, on the f0619 fixture, a case that runs the dispatch command for the raft with `auto_merge = ["prep", "raft", "run"]` and asserts: (a) clean raft: origin's main is the two-parent `R0001: bind` commit whose second parent is the head `gh` reported, the `delivered` row is there, the `gh` log holds no `pr merge`, and the chain ends done; (b) a raft whose `check.sh` fails: exit 4 with done's reason, main unchanged, no `pr merge`; (c) origin's top layer moved past the head `gh` reports: exit 4 naming the moved layer, main unchanged; (d) no worktree in the state: exit 4. Name the case in the Test plan under AC6, raise `accept '^TestAC6'` to 4, and name the exported entry in §6.
Erred: zz-test
Upstream: z-design

### F3 [high] The train has no rule for a main it has not got, and it reads origin's main only when the queue starts
Where: `f0619.md` §3 T2, T10, the `Ops` interface (`HasCommit`), §2 `Replay`; §5 D5.1
Evidence: T2: "`originMain` is read with `RemoteMain` when the queue goes from empty to not empty". The daemon never fetches, and `HasCommit` is declared and used by no rule. (a) `zn done` fetches once (`done.go:121`), then runs the raft's `check.sh` (`done.go:191`, minutes) and builds its bind on its local `origin/main`. A pull request merged on GitHub in that time (every prep and raft merge is one) makes origin's main a commit the local store does not hold. The daemon's `ls-remote` returns it, slot 0's base is that commit, and `Replay` runs `merge-tree` on it: exit 128 (my third probe). No rule says what a replay error does to a slot; T4 covers a conflict only. Today's `zn done` lands in this situation (push refused, fetch, retry). (b) While slots are queued on main M1 and main moves to M2 outside the train, a raft whose own fetch saw M2 joins behind them. T3 builds it on the slot ahead, which lacks M1..M2. If the raft uses what M2 brought (it was restacked on it), its gate fails on that tree, or its replay conflicts on a path M1..M2 changed and T4 blames the raft ahead: `zn done` exits 1 for a raft that is green on the real main. `TestAC2ExternalAdvanceRebuildsOnTheNewMain` covers only the third route, a refused push, after which the owner has fetched.
Critique: "Main moved by someone else" is the normal state of this repository, and the design handles it only at the moment of a push. The tempting fix is to let the daemon fetch, which undoes F2's boundary and F1's check.
Consequences: Only an owner can fetch. T5 already has an owner build its bind again on a base the train names; D5.4 can fetch first when it lacks that base, so no new line is needed. Reading origin on every enqueue is one `ls-remote` per `zn done`, off the landing path. A re-queue of the whole train on a newer main costs the queued owners a gate each, as T10 already does.
Recommendation: T2: read `RemoteMain` at every enqueue as well; when it differs from `originMain`, treat it as T10's moved main. Wherever `originMain` is set to a commit `HasCommit` denies, slot 0's owner gets `rebuild` with that base and D5.4 runs `git fetch --quiet origin` before it builds; the slots behind wait for its `rebuilt`. State what any other `Replay` error does (the slot fails with git's message, T7 behind it). T10 takes the new main from `RemoteMain()` and applies the same `HasCommit` rule. Cases: (a) a raft whose `check.sh` holds on a marker while the test advances origin from another clone, then goes on: it lands with the other commit as first parent, exit 0; (b) raft 1 held in its gate, origin advanced, then raft 2 queued: both land, chained on the other commit, and neither ends failed.
Erred: z-design
Upstream: none

### F4 [high] A raft that landed is rolled back and reported failed when origin's main is no longer exactly its commit, or its push took longer than `LandTimeout`
Where: `f0619.md` §3 T9, T11; §5 D5.5, D5.7; §6 ("A non-zero exit stops at exit 4 …, `main` unchanged")
Evidence: T9 counts a landing "only when … `RemoteMain()` says origin's main is that commit". Between the owner's push and the daemon's `ls-remote` anyone else may push on top (a merged pull request): the report is refused with `ErrNotLanded` "and nothing changes". D5.5 says what the owner does when its push fails, not when its `landed` report is refused. After `LandTimeout` T11 asks again: "anything else fails the slot (\"its owner never pushed\")", the owner's stream ends `failed`, and D5.7 has it "roll back as today and exit 1". The raft is on `main`; its `zn done` said it failed and did none of the after-landing steps, and under `auto_merge` the dispatcher stops at exit 4 saying main is unchanged. The same happens with no second writer when a push takes more than 60 s: the slot is failed first, and the owner's later `landed` is `ErrStale`.
Critique: This is round 1's F6 again from the other side: the one step that cannot be redone gets the wrong answer. D1 repairs it on the next `zn done`, which nobody is told to run. The tempting fix is a longer `LandTimeout`, which leaves the race.
Consequences: The owner knows its push succeeded; that is the fact, whatever the train thinks. The daemon can accept a landing that is an ancestor of origin's main only when it holds that commit, which F3's rule gives it (the owner fetches and reports again). Slots built on the landed commit then have a base that is no longer main's tip, so they re-queue onto the new main (T7).
Recommendation: D5.5: a push that succeeded is the landing. The owner reports `landed`; on a refusal it fetches and reports once more; whatever the answer, it goes on to D5.6 and exits 0. T9: accept when origin's main is the slot's `Spec`, or is a commit the store holds that has `Spec` as an ancestor (`merge-base --is-ancestor`, a read); then `originMain` is origin's main and the slots behind re-queue onto it. T11 uses the same test at its timeout. Correct §6's sentence. Case, deterministic with a hook in the fixture's bare origin that adds one commit on top of the first push of main: raft 1's `zn done` exits 0 with `landed R0001`, its slot ends `landed`, raft 2 lands on top of the hook's commit, and nothing is rewound. A builder's case with the recording `Ops` and fake clock for the slow push goes in AC7's list.
Lesson: z-design/results-land-on-every-path
Erred: z-design
Upstream: none

### F5 [medium] D4 adds an approval rule to one path only, with no guess recorded, and the dispatcher's landing can take the other path
Where: `f0619.md` §5 D3, D4; §6 `mergeGate`; `guesses.md` (G1 to G12); `acceptance/ac5_boundaries_test.go:29`
Evidence: D4: "On the train path one more: a member with any guess needs a holding approval … even when the claim does not carry `Lands: approved`". My second probe shows what it changes: today's `zn done` lands the fixture's unapproved-guess raft (`done.go:242-245`: no `approval.md` on main means none is required), so the first case of `TestAC5RefusalsComeBeforeTheTrain` passes only through this new rule. No guess records it. D3 sends `--direct`, `ZN_TRAIN=off` and `ZN_LIVE=off` down today's path, where the rule does not run, and §6 runs `zn done --match-head` "with the dispatcher's own environment": a dispatcher started with `ZN_LIVE=off` or `ZN_TRAIN=off` and `"run"` in `auto_merge` lands that raft, which is the first thing the captured Non-goal names.
Critique: A guard that depends on which path was taken is the "second list" F3 removed, one line long. The tempting fix is to put the rule on every path, which changes what `zn done --direct` lands today and may turn existing fixtures red.
Consequences: The rule belongs to a landing nobody is typing. Tying it to the train path and to `--match-head` covers the train and the dispatcher on either path and leaves a person's `--direct` as today; that difference is then a stated choice, and the refusal has to say how to clear it (`./zn approve <id>`).
Recommendation: Apply D4's rule on the train path and whenever `--match-head` is given, on either path. Record it with `./zn guess` (what was chosen, that `--direct` by hand stays as today, why). Add to `TestAC6MatchHeadPinsTheLanding` (or a new AC5 case): the unapproved-guess fixture with `--match-head <tip>` and `ZN_LIVE=off` is refused naming the member, main unchanged.
Erred: z-design
Upstream: none

### F6 [medium] The already-bound case starts from the layer branch, not from where a dead owner leaves the worktree
Where: `acceptance/ac5_boundaries_test.go:223-248`; `f0619.md` §5 D1; `z-nile/go/internal/cmd/done/done.go:83-93`, `:121`
Evidence: The case lands the raft, then runs `git switch -q <layer>` "as if the process had died right after its push", and only then the second `zn done`. A process that dies after its push leaves the worktree detached at the landed commit (D5.3, D5.6), where the raft's folder is under `done/`. `runDone` reads the raft from the working tree and refuses "must be an active raft" (`done.go:91-93`) before it fetches (`:121`). D1 says it runs "After its fetch and before \"must be an active raft\"", which needs those two swapped; the case passes with D1 placed after the active check, and then the state D1 exists for (T11's "its next `zn done`") is refused for ever.
Critique: The case proves the easy half. The tempting fix is to leave the test and trust the sentence.
Consequences: From the detached state D1 also runs before the clean-tree and layer-tip checks, which hold there, and it leaves the worktree where it is; say so.
Recommendation: Run the second `zn done` twice in the case: once with the worktree as the landing left it (detached at the bind, no `switch`), once back on the layer; both print `landed R0001 (already bound …)`, exit 0, and origin has one bind. State in D1 that it comes before the raft is read from the working tree.
Erred: zz-test
Upstream: z-design

### F7 [medium] The rebuild rule the F5 fix brought in has no case anywhere
Where: `f0619.md` §2 step 3, T5, D5.4, R2; Test plan; AC2; AC7's list
Evidence: R2 ends "a watch file changed on main with a rename or delete in the bind asks for a rebuild", and D5.4 is a whole path in `zn done` (roll back, build again on a named base, carry the spend rows, report `rebuilt`). No fixture raft writes a watch file, no sequestered case expects a `rebuild` line, and none of AC7's six names covers it. Every bind renames (the moves to `done/`), so the rule fires whenever a slot ahead or main touched any `watch.txt`. A train without step 3 passes `check.sh` and lands binds whose watch files were rewritten for another base.
Critique: This is the only place where the replay is known not to equal what `zn done` would build, which is why the rule exists. The tempting fix is to leave it to `mutants.md`.
Consequences: The case needs a watch file `watchmap.Upkeep` accepts in the fixture, and a way to see the rebuild from outside: the landed commit of the raft behind is its own (second) bind, so its slot ends with `spec == bind` although a slot was ahead of it.
Recommendation: Add `TestAC2WatchFileAheadRebuildsTheBindBehind`: raft 1 adds a watch file, raft 2 is queued behind it; both land, raft 2 on raft 1's bind, raft 2's slot ends `landed` with `spec == bind` and a bind other than the first one it queued, and its message still carries its spend trailer. Name rebuild in AC2 and raise `accept '^TestAC2'` to 6.
Erred: zz-test
Upstream: z-design

### F8 [low] Sequestered cases match words, a stream and a unit the Design does not name
Where: `acceptance/ac2_requeue_test.go:178-180`, `:183`, `:154`; `acceptance/ac5_boundaries_test.go:122`; `f0619.md` §4
Evidence: `TestAC2QueueBoundsAndOneSlotPerRaft` wants `already` on the stdout of a refused `train-enqueue`; §4 names that refusal `queued` and T1 says only "naming the slot and its state". `--train-land-timeout 1` is read as one second; §4 gives the three `--train-*` flags no unit. The raw enqueue passes the fixture's unresolved path as `--repo-root` and must not get `ErrRoot`; `Config.Root` is "physical path" and nothing says the request's root is resolved before it is compared.
Critique: A builder finds each of these by reading a failing sequestered test instead of the Design.
Consequences: none
Recommendation: In §4 give the refusal texts the cases match (`already queued`, `full`, `canceled`) and that a refusal prints on stdout; give the unit of the `--train-*` flags (seconds, as `--idle-exit`); say in T1 that both roots are resolved (`EvalSymlinks`) before they are compared.
Lesson: zz-test/source-pins-name-what-the-design-names
Erred: z-design
Upstream: none

### F9 [low] The last check of `TestAC5ADaemonServesOnlyItsOwnRepository` cannot fail
Where: `acceptance/ac5_boundaries_test.go:190-194`
Evidence: It fails when a recorded line starts with `fb.base`. A line starts with the recording script's `$PWD`. A daemon that runs `git -C <root>` from `/` (it changes to `/`, `serve.go:79`) logs `/`, and one that sets the command's folder logs the resolved path (`/private/var/…` on macOS), while `fb.base` is the unresolved `/var/…`. In both the loop finds nothing whatever the daemon did.
Critique: The rule is held by `noSlot` and the direct landing, so this is a check that reads as proof and is not.
Consequences: none
Recommendation: Compare the whole line (folder and arguments) with `filepath.EvalSymlinks(fb.base)` as well as `fb.base`.
Lesson: zz-test/no-vacuous-pass
Erred: zz-test
Upstream: z-design

### F10 [low] Two sentences stay false after the change
Where: `.models.toml:11`; `check.sh:81`; `f0619.md` Scalability, second bullet
Evidence: The root `.models.toml` says above `auto_merge`: "the run's PR is always a human's." The search under F8's answer above does not reach it (it is outside `z-nile/`); `grep -n "human" .models.toml` does. AC9 forbids any change to that file, the comment included. Scalability says that between a slot turning green and its push "nothing is fetched, rebuilt, verified or asked of GitHub", and that a green slot behind "lands on the next line"; T9 puts one `git ls-remote origin` between the landing ahead and that line.
Critique: The comment is what the owner reads on the day they decide to add `"run"`.
Consequences: Letting the raft correct the comment means AC9's check compares the `auto_merge` value, not the whole file, with the merge base.
Recommendation: Correct the comment to the chain sentence's wording and make `check.sh` compare only the `auto_merge` line with the merge base; or keep the file untouched and say in Usability that its comment is the owner's to change with the opt-in. Add the `ls-remote` to the Scalability bullet.
Erred: z-design
Upstream: none

Verdict: changes
