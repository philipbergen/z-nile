# Review 001: R0322 (final mode)
Inputs: HEAD 94421df7b (trace skeleton) over the finished layer d022c9a01 (c0611); the stack's own diff `git diff 094cfba5a..HEAD` (094cfba5a is the top of R0319, which R0322 is readied on, `--on R0319`); `git diff origin/main...HEAD` after `./zn sync --fetch` (origin/main a50a10fcf: it also carries R0319's c0524 cutover, which is R0319's to review); R0322.md, c0611.md, `./zn capture c0611` (b9e998a8b), c0611/guesses.md, c0611/check.sh, c0611/acceptance/*.spec.luau, R0322/check.sh.

Commands run for this review (observed, not recalled):
- `ZN_PROOF_CACHE=off ./zn check R0322`: `---- 3/3 criteria passed` (RC0 affected gate, c0611 check.sh 4/4, promote-check). The first, cached run printed only `proof-cache: hit item-check`, so I ran it again uncached.
- `./zn trace R0322 --check` on the filled trace: `ok: R0322`.
- `ZN_LUAU_SPECS=run lune run tests/run --` on c0005/worktree, c0077/cache-paths, c0191/hooks, c0191/docs, c0493/cachepaths-shared, c0560/hook, c0547/{audit-skills-doctor,cmd-dispatch,parity-cmds}, c0557/meta-decoupled, f0526/skills-and-hooks, tooling/agy-progress, tooling/live-cli, meta/bound-every-probe: 74 passed, 0 failed. (`f0475/agy-hooks.spec.luau`, which the Design's Chore checklist names, does not exist.)
- `ZN_LUAU_SPECS=run lune run tests/run -- ../.trackers/z-nile/issues/active/c0524/acceptance/gate-and-hooks.spec.luau`: FAIL at line 104 (`expected true, got false`) (F1).
- A throwaway Go test in a copy of `z-nile/go` under `.cache/` (F4), the hook wrappers run against a failing `zn` stand-in (F5), and `zn list` timed on this checkout (F3). Every probe ran through `./zn run`.

Code checks, in order:
- **Correctness**: F1, F3, F4, F5, F6 below. The hook parsers match the Perl they replace field by field: the conversation-id patterns, Agy file-key order, `cwd` join, unit-id word boundaries, 480-byte rune clipping, `fullyIdle` falsy values and the resume skip. The Agy lint queue keeps its `Lstat` and `O_NOFOLLOW` checks. `pre-bash` now runs in the caller's folder instead of the checkout's, which is harmless because `guardbash.Run` reads only `ZN_CHECKOUT` (guardbash.go:38), never the cwd.
- **Sequestration**: the stack's diff lists only `A .trackers/z-nile/issues/active/c0611/acceptance/watch.txt` besides the R100 move renames. That file is the ticket watch `./zn finish` writes (zz-test, "Capture"), so it is no edit by hand. No `check.sh` or sequestered spec changed. No prep-reference check applies.
- **Weak tests**: F2, F8, F9. Also, the narrowed c0191 case "session-end.sh asks for a session-end reap with a log" no longer checks a log: F2's Recommendation covers it.
- **Design adherence**: F3 (the captured budget is not met on the real tree), F6 (no git fallback on anomalies), F7 (a second frontmatter parser), F10 (an undeclared change to `gitCommonDir`). The two test edits (`wave_b_test.go` template walk; the gostatus count going from 84 to 85) are recorded in the Verification log.
- **Architecture rules**: F7 (zz-arch Rule 5). The goroutines in `ScanItems` and `loadScannedDocs` each have one owner and a `wg.Wait()`. `go.mod` is stdlib-only and every exported identifier is documented (AC4's spec ran green in the uncached check).
- **Performance**: F5 (each hook now goes through the shim's rebuild check). F3 (`zn list` takes about 21 ms warm on this checkout).
- **Judged criteria**: none (c0611 has `### Judged none`).
- **Repository safety**: F2 (a spec runs the real reaper). The fixtures sit under `z-nile/.cache/c0611-*` and commit as `c0611@example.invalid`. `go test` in the specs runs on a copy of `z-nile/go` under `.cache`. No new `syscall.Kill` was added (`sigguard` is green in the gate). The new `exec.CommandContext` calls (stylua and selene at 25 s, znlive at 2 s) are bounded.
- **Everything in the first round**: all of the c0611 diff is judged here.
- **Lessons**: each finding that repeats a lesson names it on its `Lesson:` line. c0611 has no `harvest.md` yet, so no new lessons were judged.
- **Ruling line**: the diff adds no `shipped:` line and no `Ruled (user, …)` line.
- **Bounded commands**: the scripts and specs start no `nohup`, `setsid` or alarm wrapper. E1–E3 record `./zn run --time` probes.
- **Regressions and the Overrides check**: F1 (`c0524/gate-and-hooks.spec.luau`, named on `Overrides:`, is not narrowed, and the stack turns it red). The c0191 narrowing stays within its `Overrides:` text, apart from the dropped log pin noted under Weak tests.
- **Mutants**: skipped by rule. `origin/main:z-nile/settings.toml` line 7 has `mutants = "suspended"` and `./zn settings --gate mutants` prints `suspended`, so no `mutants.md` is owed. The Design names its rules as sentences (R1–R6).
- **Comprehension goldfish**: two commitments were dropped without a record. G5 promised to "verify < 15 ms on the real repo" and the build measured 20.79–22.03 ms (F3). R3 promised `post-steps` "always prints `{}` with exit 0", which the shell wrapper breaks (F5).
- **Evidence verification**: the Verification log cites real runs, and I re-ran its gate and its specs (above). It reports the 20.79–22.03 ms on the live checkout, but calls the budget met on the strength of the 250-item fixture (F3).
- **Code simplification**: F7, F9, F10.

The design nobody reviewed: c0611 is `risk: normal` with no `design-review-NNN.md` (its folder has only `idea-review-001.md`). Judged with design mode's checks:
- Its sequestered specs run the real reaper (F2) and depend on wall-clock time (F8).
- Its AC4 check passes vacuously while c0524's spec is unpromoted (F1).
- G4 put a filesystem proof in front of an f0428 guard without a case for the refusal it skips (F4).
- The wrappers make three hooks depend on a fresh `zn` build (F5).

The ticket rewrites the front door's f0428 refusals and the bounded-command, lint and reaper hook entry points. Those are guards, and these findings can only be closed in its sequestered specs, so it needs a design review: Level: risky.

### F1 [high] The `Overrides:` spec `c0524/gate-and-hooks.spec.luau` is not narrowed: the stack turns it red, and AC4's check of it passes vacuously
Where: .trackers/z-nile/issues/active/c0611/c0611.md:247 (Overrides), :304 (Verification log); .trackers/z-nile/issues/active/c0611/acceptance/go-and-docs.spec.luau:159-166; .trackers/z-nile/issues/active/c0524/acceptance/gate-and-hooks.spec.luau:104,142,143
Evidence: Running c0524's spec on HEAD gives `FAIL ... gate-and-hooks.spec:104: expected true, got false`. That line expects `guard-bash` in `scripts/hooks/pre-bash.sh`. Lines 142–143 expect `perl` in `post-edit.sh` and `session-end.sh`, which c0611 removed. `c0524/acceptance/watch.txt` line 2 names `scripts/hooks/pre-bash.sh`. Once R0319 lands, the promoted copy at `z-nile/tests/acceptance/c0524/gate-and-hooks.spec.luau` is selected by any change to that hook and is red on this stack. AC4 is meant to pin the narrowing, but its spec wraps the c0524 check in `if fs.isFile(c0524GatePath)`, so today it passes having checked nothing. The Verification log records the narrowing as not done ("does not exist yet ... so it is not narrowed here") and leaves `## Open to the human` at `none`.
Critique: AC4 ("narrowed `Overrides:` specs ... `c0524/gate-and-hooks.spec.luau` ... reflect the changes") is unmet, and only a vacuous pass makes it look green. The author may be tempted to land once R0319 lands and let the gate find the failure. That leaves the narrowing to whoever restacks, with no record of the exact lines.
Consequences: The narrowing can only be done after R0319's `done` promotes c0524's specs. R0322 therefore has to be restacked onto that main first, and the merge-time `--full` gate and AC4's `renamed.id("c0524")` path both depend on that promotion. If compaction renumbers c0524, the promoted path changes, and `renamed.id` already follows that.
Recommendation: Keep R0322 unlanded until R0319 is done. Then restack R0322 onto that main and, on c0611's layer, narrow the promoted `z-nile/tests/acceptance/c0524/gate-and-hooks.spec.luau` exactly as `Overrides:` says. Line 104 changes from `guard-bash` to `hook pre-bash`. Lines 142–143 change to assert no `perl` and the presence of `hook post-edit` and `hook session-end` in those wrappers. Line 141 (`fence.sh` keeps `perl`) and every other c0524 pin stay unchanged. Then re-run `./zn finish c0611`, so AC4's c0524 branch runs with the file present and `results.txt` records it, and refill this trace's AC4 row. Round 2 checks that diff. If R0319 cannot land first, escalate to the user (zz-execute stop conditions) rather than ship around it.
Lesson: z-design/run-the-other-rafts-specs (AC4's `if fs.isFile` also repeats zz-test/no-vacuous-pass)
Erred: z-design
Upstream: none

### F2 [high] A sequestered acceptance spec runs the real reaper, with real signals, from inside the spec run, and the narrowed c0191 spec now runs the real `zn` on the session-end path
Where: .trackers/z-nile/issues/active/c0611/acceptance/hooks-routing.spec.luau:429-445 (Agy `Stop`, `fullyIdle = true`, `ZN_CHECKOUT = TOP`, real compiled `zn hook session-end`); z-nile/go/internal/cmd/hook/sessionend.go:79-88; z-nile/go/internal/cmd/reap/cmd.go:650-653,405-409,432; z-nile/tests/acceptance/c0191/hooks.spec.luau:83-97
Evidence: That payload is not skipped. `runSessionEnd` calls `cmdreap.Run` in-process with a `Runner` that has no `Signal`, so `signalFn = proc.SignalPID` (cmd.go:650-653). The arguments are `--session-end --conversation conv-c0611-nonexistent --min-age 60`. With `--session-end`, `SessionRoot(procs, self)` walks the spec's own ancestry up to the session CLI that started the run (the dispatching `claude`), and `resolveMainDir` scopes the reap to the real main checkout, because `ZN_CHECKOUT` is `TOP`. The `--auto` guard (`defaultGuarded`) does not apply to this path. On macOS only the spec jail's `(deny signal)` rule keeps these signals inside the sandbox. zz-test's "Caught only by review" list says specs run unjailed on Linux and inside an outer sandbox, and that there "nothing refuses a spec's signal". Separately, the narrowed c0191 "resume" case (hooks.spec.luau:83-97) replaced the stand-in with the real `zn` (`ZN_PREBUILT_ZN` or `{root}/zn`). A regression in `ParseSessionEnd`'s skip would therefore send a promoted gate spec into the same real reap. The c0191 case named "asks for a session-end reap with a log" no longer pins the log path or the `<XDG_STATE_HOME>/z-nile` folder, and no Go test pins how `runSessionEndWith` derives them: `TestParseSessionEndAndBuildReapArgs` passes `/tmp/reaped.log` in.
Critique: A spec must never fire real kills. The kill guard exists because a real-signal mutant ended the owner's login session. The author may be tempted to add `PICKMAN_TEST_JAIL` to the spec's env or a check for it in the hook. That only trusts the jail's own markers, which zz-test lists as something the guards cannot verify.
Consequences: Moving the reap behind a seam keeps the production path unchanged, but the seam needs its own case: an injected recording reap must be called with the exact arguments and log path.
Recommendation: Escalate (zz-execute stop conditions). Only the sequestered spec can change this, so the ticket goes back to design (see the Level line). In the redesign, `hooks-routing.spec.luau` drives `session-end` through a stand-in `zn` or uses only skip payloads, never a payload that reaches `cmdreap.Run`. The Agy-stop and Claude paths are pinned in Go with the injected `reapRunnerFunc`. Those cases assert the exact arguments for Claude, for Agy with a conversation and for Agy without one; `logFile == <XDG_STATE_HOME>/z-nile/reaped.log`; that the folder is created; `repoDir` precedence (`ZN_CHECKOUT`, then `ZN_LAUNCHER_TOP`, then cwd); and, for resume and `fullyIdle:false`, that the reaper is not called and no folder is made. In this layer, which the author may change, restore the c0191 stand-in for the resume case so a promoted spec never starts the real `zn` on a session-end path, and add the Go cases above to `hook_test.go`.
Lesson: zz-test/specs-set-host-markers-explicitly
Erred: z-design
Upstream: none

### F3 [high] The captured outcome "`zn list` finishes in under 15 ms" is not met on the real repository, and the AC was narrowed to a 250-item fixture without a scope decision
Where: capture b9e998a8b Solution bullet 2; .trackers/z-nile/issues/active/c0611/c0611.md:31,264,299; guesses.md G5 ("plus verify < 15 ms on the real repo")
Evidence: On this checkout (778 listed lines), the compiled binary (`time .cache/bin/zn list`, 9 warm runs) took 26, 20, 21, 23, 31, 28, 20, 20 and 21 ms: about 21 ms median. Through the shim people actually run (`./zn list`) it took 51, 40 and 44 ms. The Verification log records "20.79–22.03 ms across ~900 items", then calls the budget met because the 250-item fixture passes. E2 had measured 8.9 ms for the scan and frontmatter reads alone. The rest (process start, registry and front door) was never measured against the 15 ms goal. No `Scope decision` or `Decided with the user` line moves the budget onto a fixture.
Critique: An outcome was shrunk during the build and logged as a pass. The tempting fix is to point at AC2 being green. AC2 tests a smaller tree than the one the capture names.
Consequences: Meeting 15 ms on the real tree means profiling the whole `zn list` path, not only `query`: `Locate`, `CheckHost`, the registry and tributaries loads, and the binary's start. The checkout grows with every ticket, so the budget needs a stated tree size or a scaling rule. A fixture-only budget is a narrowing that only the owner can accept.
Recommendation: Escalate to the user (zz-execute stop conditions) with these options. (a) Keep the full scope: profile `.cache/bin/zn list` on the real checkout (`go test -cpuprofile` on a `RunList` benchmark, plus a front-door timing), bring the warm median under 15 ms there, and record that run in the Verification log. This costs one more build round and may touch `host` and `projects` loading. (b) The owner records a `Scope decision (user, …)` that the budget means the 250-item fixture, or names a higher real-tree figure. Until one is chosen, the trace's S2 and AC2 rows stand on the fixture only.
Erred: zz-execute
Upstream: z-design

### F4 [high] `isInRepoTracker` now runs its filesystem proof before the index check, so the f0428 refusal for a host that tracks `.trackers` is lost
Where: z-nile/go/internal/host/front.go:236-243 (new fast path before the `ls-files --stage` 120000 check); c0611.md:162 (G4 prescribes "checks the pure-filesystem in-repo proof first"); AC3 ("preserving every f0428 security refusal")
Evidence: A throwaway Go test in a copy of `z-nile/go` built a repo whose HEAD and index hold `.trackers` as a symlink (mode 120000), whose working tree has a real `.trackers/` with `next`, and which has `z-nile/projects.toml`. On this stack, `isInRepoTracker = true` and `Locate = <nil>, <nil>`. On the pre-c0611 `front.go` (094cfba5a) the same fixture gives `isInRepoTracker = false` and `Locate` refuses: "tracker: the host already tracks ".trackers": zn keeps .trackers, .worktree and .cache out of the host, so it cannot work here." The function's doc comment (front.go:225-229) still promises "Fails closed on every check: .trackers must be ... not indexed as 120000". No test covers the indexed-symlink case: front_test.go only tests symlinks on disk.
Critique: AC3 requires every f0428 refusal to hold, and this one now passes silently. Moving the git check back in front is the tempting fix, but it restores a git spawn on every in-repo call, which shrinks S3 and AC3's "zero git subprocess spawns".
Consequences: Deciding the index type without git needs a reader of `.git/index`. That is a new binary-format reader, and under Rule 5 it must be the only one. It must handle index versions 2, 3 and 4 (v4 compresses path prefixes), split-index, and a missing index (unborn HEAD). Anything it cannot read has to fall back to the git check, failing closed.
Recommendation: Keep zero spawns by deciding the 120000 question from the index in Go. Read `.git/index` (for a worktree, its gitdir's `index`), find the `.trackers` entry, and refuse on mode 120000. On any version, extension or parse condition the reader does not fully handle, fall back to today's `git ls-files --stage -- .trackers`. Put the filesystem proof after that check, and keep the doc comment true. Add Go cases: (1) the indexed-symlink fixture above refuses with the "already tracks" reason; (2) a v4 or split index falls back to git, so a recording git stub sees exactly one `ls-files` call; (3) the existing `TestLocateNoGitSpawn` stays at zero spawns. If a pure-Go index reader is not acceptable, escalate to the user, choosing between keeping the refusal at one git spawn per in-repo call and keeping zero spawns.
Lesson: zz-arch/guards-decide-from-the-tools-resolution
Erred: z-design
Upstream: none

### F5 [medium] Three hooks now depend on a fresh `zn` build: a Go edit triggers a rebuild inside the hook, and a failed build breaks `post-steps`' `{}` contract and turns off `.luau` lint
Where: scripts/hooks/post-steps.sh:5, scripts/hooks/post-edit.sh:5, scripts/hooks/pre-bash.sh:8, scripts/hooks/session-end.sh:8; zn:14-16 (the shim rebuilds when any non-test `.go` is newer than `.cache/bin/zn.id`); z-nile/lib/gobuild.sh:85-89 (a failed build exits 1)
Evidence: I ran the new `post-steps.sh` and `post-edit.sh` against a `zn` stand-in that fails the way the shim does when a build fails (it prints a compiler error and exits 1). `post-steps` printed nothing and exited 1, though R3 and the old wrapper both promise `{}` and exit 0 "whatever happens". `post-edit` exited 1 for a `.luau` file, so no stylua or selene ran and the agent got no lint result. Before c0611, `post-edit` and `post-steps` never ran `zn`. In a session whose hooks live in a worktree where Go is being edited, every PostToolUse now waits for a full `go build` of `zn` the first time after each Go edit. During any window when that checkout does not compile, Luau lint is off. The capture lists "Relaxing any ... `post-edit` lint check" as a Non-goal.
Critique: The scalability section says each hook spawns 0 lune, 0 perl and 0 git rev-parse, but the build the shim may start is missing from that count. The tempting fix is `|| true`, which hides the lint gap instead of closing it.
Consequences: Running the last built binary means a hook may run the previous build's hook logic until the next `./zn` command rebuilds. That is acceptable for hooks, and it is what keeps them working while a tree does not compile. When no binary exists at all, the wrappers need a defined failure mode.
Recommendation: In the wrappers, run `$top/.cache/bin/zn hook <name>` directly when it is an executable regular file, and use the shim only when it is not (with `ZN_LAUNCHER_TOP` set as the shim sets it). `post-steps.sh` prints `{}` and exits 0 if that call fails. `post-edit.sh` writes one stderr line (`zn hook unavailable: …`) and exits 1 when no `zn` can run, so the person sees that lint did not run. Add cases with a failing `zn` stand-in and no `.cache/bin/zn`: `post-steps` prints `{}` and exits 0; `post-edit` names the failure. Add another with a prebuilt binary and a newer `.go` file: the hook does not start `gobuild.sh`. Restate this in the c0611 Design's wrapper bullets.
Erred: z-design
Upstream: none

### F6 [medium] `post-edit` and `post-steps` treat every `LocalGitPlaces` anomaly as "outside any repository", without the git fallback G4 and R5 promise
Where: z-nile/go/internal/cmd/hook/postedit.go:162-168; z-nile/go/internal/cmd/hook/poststeps.go:241-244; c0611.md:92 ("If `!ok` (file outside any repository)") against :142-154 and R5 ("falling back fail-closed to `git rev-parse` on anomalies")
Evidence: `LocalGitPlacesWithEnv` returns `ok=false` for a symlinked `.git`, a `core.worktree` or `core.bare` config, a relative or empty `GIT_CEILING_DIRECTORIES` entry, and a stat error (gitplaces.go:32-35,53-55,57-61). For a `.luau` file in such a repository, `post-edit` exits 0 silently (Claude) or prints `{}` (Agy), so stylua and selene never run. The old wrapper ran `git -C "$(dirname "$file")" rev-parse --show-toplevel`, which resolves all of these, and linted. `host.Locate` and `gitRepoTop` fall back to git, but the two hooks do not.
Critique: This is a silent lint gap: the "post-edit lint check" Non-goal again. The tempting fix is to always call git, which gives up AC1's zero spawns on the common path.
Consequences: Falling back only when the walk finds a `.git` it could not judge keeps zero spawns for normal repositories and for files outside any repository. It costs one `git rev-parse` in the rare anomaly cases, and AC1's "zero `git` spawns in post-edit" would then hold for normal repositories only. The Design should say so.
Recommendation: When `LocalGitPlacesWithEnv` returns `!ok` and some ancestor of the file's folder holds a `.git` entry (reuse `hasTrackerOrGitAncestor` or an exported form of it), resolve the top with a bounded `git -C <dir> rev-parse --show-toplevel` and lint there. Do the same for `post-steps`' main-checkout lookup with `--git-common-dir`. Add Go cases with an injected git runner: a symlinked-`.git` repository is still linted; a file outside any repository spawns nothing.
Lesson: zz-test/pin-fail-safes-where-they-act
Erred: z-design
Upstream: none

### F7 [medium] `zn list` adds a second frontmatter parser (`parseListFront`) beside `cli.LenientFront`, and its prefix check disagrees with both parsers
Where: z-nile/go/internal/cmd/query/list.go:201-302 (`hasCompleteFrontmatter`, `parseListFront`); z-nile/go/internal/cmd/cli/status.go:54 (`LenientFront`)
Evidence: `parseListFront` is a line-for-line copy of `LenientFront`'s delimiter search and key/value split, limited to eight keys and without `lenientKeyRe`. `hasCompleteFrontmatter` accepts `\n---\r` as a closing delimiter (list.go:220), which neither parser accepts. A document whose frontmatter closes with `---\r` inside the first 2 KB therefore stops the read at the prefix. The parser then searches only that prefix, while `LenientFront` on the whole file could find a later `\n---\n`. zz-arch Rule 5 calls for one reader per format, and the Design (G5) only asks to parse the prefix, not to fork the parser.
Critique: Two readers of one format drift: the next change to `LenientFront` (a key rule, CRLF handling) will not reach `zn list`. The tempting fix is to delete the `\r` branch. That aligns one edge case but leaves the duplicate.
Consequences: Making `LenientFront` the only parser adds a map per item. That is small next to the file read, but it should be measured against F3's budget.
Recommendation: Parse the prefix (or the full read) with `cli.LenientFront(string(raw))`, or move a `[]byte` core into `cli` that both call, and derive the "is the frontmatter complete in this prefix" test from that same core. Add a Go table test over CRLF documents, a `----` body line, frontmatter that crosses 2048 bytes and empty frontmatter, asserting that the list fields equal `LenientFront`'s.
Erred: zz-execute
Upstream: none

### F8 [medium] The AC2 timing case is a wall-clock check that will be promoted into the gate, and the specs cold-build `zn` several times per run
Where: .trackers/z-nile/issues/active/c0611/acceptance/fast-list.spec.luau:187-222 (median of 5 `datetime.now()` samples < 15 ms), :23-46 (`buildZn` with a fresh `GOCACHE` per case), :49-51 (`initInRepoFixture` never clears an existing repo); hooks-routing.spec.luau (three more `buildZn` calls)
Evidence: After `done`, the case moves to `z-nile/tests/acceptance/c0611/` and its watch names `list.go`, so every later change to `list.go` runs it under the gate's parallel load (up to 8 jobs). On this machine a warm `zn list` on the 778-line checkout varied from 20 to 31 ms between back-to-back runs, which is more spread than the case's margin on a 250-item tree. Each case builds `zn` from source into an empty `GOCACHE`. The Verification log also records a red `finish` caused by a `repo1` folder left from an earlier run (`error duplicate ... c0001`), because `initInRepoFixture` writes into whatever is already there.
Critique: A flake in a promoted gate spec costs every later raft that touches `list.go`. The tempting fix is to loosen the threshold, which keeps the flake and weakens the proof.
Consequences: A one-time performance proof stops guarding future regressions. Keeping some guard needs a deterministic proxy, for example counting reads or spawns instead of timing.
Recommendation: Escalate (sequestered spec), as part of F2's redesign. Move the timing proof to a `check.sh`-only proof that is not promoted. Keep the deterministic pins in the promoted spec: zero git spawns, zero `audit.RunAudit`, and, if wanted, a cap on documents read in full, counted rather than timed. Build `zn` once per spec file using the shared Go cache (`go_shared_cache`), and have `initInRepoFixture` remove its folder before seeding.
Lesson: zz-test/timing-margins-above-jitter
Erred: z-design
Upstream: none

### F9 [low] Dead assignment in the new list test
Where: z-nile/go/internal/cmd/query/list_test.go:159
Evidence: `id := "c" + strings.Repeat("0", 4-len(string(rune('0'+i/10))+string(rune('0'+i%10))))` is overwritten on both branches of the `if` that follows.
Critique: Noise that looks like logic.
Consequences: none
Recommendation: Use `id := fmt.Sprintf("c%04d", i)` and drop the branches.
Erred: zz-execute
Upstream: none

### F10 [low] `gitCommonDir` was moved onto `LocalGitPlacesWithEnv` without a design line or a test
Where: z-nile/go/cmd/zn/main.go:492-496
Evidence: The Design names only `gitRepoTop` (c0611.md:163-164). `gitCommonDir`, used by `sameRepoWorktree`, now takes the filesystem path too. No deviation is recorded and no case pins it: `TestLocateNoGitSpawn` covers `host.Locate`, not `cmd/zn`.
Critique: An undeclared behaviour change in the front door's worktree check.
Consequences: none beyond adding a case and a Design line.
Recommendation: Add the line to the Design's section 3 and a `cmd/zn` case: from a linked worktree, `gitCommonDir` returns the main `.git` without a git spawn (recording stub on `PATH`), and from a symlinked-`.git` repository it falls back to git.
Erred: zz-execute
Upstream: none

## Judged criteria (final mode)
- none: c0611 has no Judged criteria.

Level: risky
Verdict: changes
