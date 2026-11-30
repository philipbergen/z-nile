# Review 001: R0202 (final mode)
Inputs: `git diff origin/main...HEAD` at 0da31377c over origin/main 6179c5bb1 (layer commit 5f191d54f); f0475.md, its capture (28f03c0a6), guesses.md, idea review and refute, R0202.md, trace.md, the six sequestered specs, check.sh; the agy 1.5.20 documentation installed on this host (`~/.gemini/antigravity-cli/builtin/skills/agy-customizations/docs/hooks.md`, `json_configs.md`), the agy binary's tool schema strings, and the `run_command` argument names (names and the `WaitMsBeforeAsync` / `IsDaemon` values only) in this host's 257 agy transcripts.

Level: risky

The ticket was designed at `normal` with no design review. It adds a permission decision to a command guard (F1) and points a process killer at a new event (F2). Both are design mistakes, and the specs pin the first, so the builder cannot fix it. That needs a design review.

Run by me:
- `./zn trace R0202 --check`: ok. `trace.md` arrived filled: an earlier reviewer run (agy, stopped on quota, no review left) filled it, and 0da31377c committed it. I checked its citations against the source lines and left the file as it was. The AC7 and AC8 rows are no claims, and they say so.
- `./zn check f0475`: 6/6. `z-nile/check.sh --affected`: GATE PASSED (188 s).
- Sequestration: the diff lists one path, `A .../f0475/acceptance/watch.txt`. `./zn finish` is the only writer of that file (zz-test skill, Capture), so it is not a finding. No spec or `check.sh` changed.
- Scope: the document's Problem, Non-goals and Solution equal the capture.
- Overrides: `none` is right. The diff changes no promoted acceptance spec, only `tests/tooling/tracker-guarded.spec.luau`, which the design names.
- Repository safety: fixtures are under `.cache/`, commit as `@example.invalid`, and no guard file of the list is touched. No finding.
- Bounded commands: no `nohup`, `setsid` or bare `lune run` is added. No `shipped:` or ruling line is added.

### F1 [high] The agy hook answers `allow`, which auto-approves every command the guard does not refuse
Where: z-nile/engine/boundcmd.luau:1236 (`formatHookResponse`), z-nile/guard-bash.luau:29, f0475.md section 2, acceptance/agy-hooks.spec.luau:157
Evidence: hooks.md, PreToolUse output: `"allow"`: "Automatically allow the tool execution"; `"ask"`: "Prompt the user for permission (respects "Always Allow" cache)". I piped `{"hookEventName":"PreToolUse",...,"CommandLine":"rm -rf ~/important && git push --force origin main"}` into `scripts/hooks/pre-bash.sh` (the hook only reads it; nothing ran). It printed `{"decision":"allow"}`, rc 0. Claude's silent exit 0 leaves the CLI's own permission rules in charge. The agy answer replaces them. In this host's transcripts `run_command` carries `BypassSandbox` 468 times, so the same answer is given to calls that ask to leave the sandbox, which are the calls the verifier's `commandExecutionPolicy: sandbox` must stop.
Critique: merging this turns off the interactive approval of `run_command` in every agy session in this repository. The guard only judges whether a command is bounded and says nothing about whether it is safe. Dispatched agy already runs with `--dangerously-skip-permissions`, so a person's own session is the one harmed. The author will be tempted to answer `ask` everywhere, which could stop a headless run on a prompt.
Consequences: the neutral answer must be found by experiment. The binary's changelog text says empty decision strings from pre-tool hooks are handled "safely", so `{}` or `{"decision":""}` may mean "no opinion", but I did not run agy to see. The outcomes to test are: interactive with no prior approval, with an "Always Allow" entry, headless with `--dangerously-skip-permissions`, and the verifier with `BypassSandbox: true`. AC2 and two spec cases pin `allow`, so the sequestered spec changes too.
Recommendation: escalate to the user, because the fix edits sequestered specs: the author may not. Redesign in prep: emit the no-opinion answer on every pass and fail-open path, and `deny` on a refusal. Run the four experiments above, record them, and pin that no pass ever prints `allow`. The options for the user are (a) that redesign, at the cost of a re-prep of section 2 and AC2, or (b) keeping `allow` as a recorded `Decided with the user` line, at the cost of no prompts for agy commands in this repository.
Erred: z-design
Upstream: none

### F2 [high] An agy Stop inside a Claude session stops that live session's other background shells
Where: .agents/hooks.json:30 (`session-reap`), scripts/hooks/session-end.sh:37, z-nile/engine/reap.luau:273 (`sessionRoot`), reap.luau:422
Evidence: `session-end.sh` runs `./zn reap --session-end` unchanged for agy. `sessionRoot` takes the nearest ancestor named `claude` as the ending session, and agy is never named `claude`. I ran `reap.sessionRoot` and `reap.decide` on a table: claude(100) with tool shells 200 (`./zn dispatch z-code R1 --cli agy` -> lune 210 -> `agy -p` 220 -> hook 230) and 300 (`./zn check f1`). Result: `sessionRoot 100`, `KILL 300 started by the session that is ending`. Only shell 200 survives, because it is the reaper's ancestor. The dispatch state shows agy steps being run; the two dispatches live during this review hang under an agy session, so I did not see this happen, and I know of no rule that keeps a Claude session from starting `./zn dispatch --cli agy`. d0439 is the same defect for a nested `claude -p` (tests/tooling/nested-session-name.spec.luau, header). For a plain agy session `sessionRoot` is nil, so the hook stops none of agy's own processes: "what this session left running" is not what it reaps.
Critique: agy's Stop fires when the execution loop terminates, not at a session's end (hooks.md), so this can recur at every turn. `fullyIdle` speaks about agy's background tasks and cannot see the outer session's. The spec replaces `zn` with a stub that logs its arguments, so it pins the wrong call. The author will be tempted to drop `--session-end` for agy, which removes the harm but leaves agy's leftovers to the orphan rule only.
Consequences: the reaper needs the harness it runs for, and a rule for agy's own tool shells (which have no `/shell-snapshots/` marker). A nested CLI must stop the climb in both directions: a claude under agy and an agy under claude. The spec pins the argument string exactly, so it changes with the fix.
Recommendation: the spec pins `reap --session-end --min-age 60 --log ...` for agy, so the author must escalate. In prep, choose how agy's session is named: either the nearest ancestor that is any known session CLI (`claude` or `agy`), with the claude shell rule applied only when that is `claude`, or a separate reap option for agy. Add cases over a process table: agy under claude keeps shell 300; claude under agy stops only its own shells; plain agy with a leftover of its own. Say which processes of agy's own it stops, and confirm it on a real process listing.
Erred: z-design
Upstream: none

### F3 [medium] agy's normal way to background a command is not recognised
Where: z-nile/engine/boundcmd.luau:1206-1213
Evidence: agy's tool schema says of the required `WaitMsBeforeAsync`: "Milliseconds to wait for the command to finish before backgrounding it (500 to 10000) ... set to 500 for commands intended to run in the background". In this host's transcripts all 7910 `run_command` calls carry it, 83 with 500, against 8 with `IsDaemon`. `{"CommandLine":"make build","WaitMsBeforeAsync":500}` piped to the hook is allowed, and the same command with `IsDaemon: true` is denied. The design reads `RunPersistent`, `runPersistent`, `isDaemon` and `runInBackground`, none of which appears on a real `run_command` in those transcripts.
Critique: P1 asks that agy sessions run the bounded-command guard. Its background rule misses nearly every agy background call. The tempting fix, treating any value as background, refuses every normal call, since the value is always present.
Consequences: a threshold is a rule: 500 is the documented background value, but a 10000 call that runs longer also goes to the background. Refusing that would need a judgement on duration, which Claude's rule does not make either.
Recommendation: treat `WaitMsBeforeAsync <= 500` as background. Cases: 500 with `make build` denied, 500 with `./zn run --time 60 -- make build` allowed, 10000 with `make build` allowed. State in the document that a longer wait is foreground, and record the choice as a guess.
Erred: z-design
Upstream: none

### F4 [medium] Nothing shows that agy's model ever receives a lint failure
Where: scripts/hooks/post-edit.sh:51-52, f0475.md E1
Evidence: hooks.md's PostToolUse contract is: "Expects an empty JSON object `{}`". It defines no exit code and no feedback field. On a lint error the hook prints nothing on stdout and exits 2, which is Claude's contract. This host's agy log records a non-zero hook as `post-tool hook ... failed: command failed: ...` (cli log, 2026-11-29 23:12:36); that line came from a missing folder, not a lint error. E1 read documents and ran no hook in agy.
Critique: if a failed hook is only logged, agy gets formatting and no lint feedback, and P1's "linter hooks" is half met with AC2 green. The tempting fix, printing a JSON reason, uses a field the contract does not define.
Consequences: needs one experiment on the installed CLI. If feedback is impossible at PostToolUse, another event (PreInvocation `injectSteps`) is a design of its own.
Recommendation: run a bounded experiment: an agy edit of a `.luau` file with an unused variable in a fixture repository, then read whether the model sees the selene text. Record the result in Unknowns & experiments, and change the output only to what is seen to work. If nothing works, escalate to the user with the PreInvocation option and its cost.
Erred: z-design
Upstream: none

### F5 [medium] The hooks check reports ok for hooks that can never run
Where: z-nile/engine/doctor.luau:191-205, 254-308
Evidence: I ran `checkHooksParity` with a Claude PreToolUse matcher `NeverMatches` and command `true # pre-bash.sh`, a PostToolUse command `post-edit.sh.bak`, `echo session-end.sh`, and an agy matcher `not_run_command_x` with `/gone/post-edit.sh.bak`. It returned 0 problems. Matchers and commands are substring tests, and Claude's matchers are not read at all. No spec case has a wrong matcher or a wrong path.
Critique: P2 and S4 ask the diagnostic to verify parity, so a false ok is the one answer it must not give.
Consequences: an exact rule needs to accept the real forms (`"$CLAUDE_PROJECT_DIR"/scripts/hooks/x.sh`, `../scripts/hooks/x.sh`) and a matcher list split on `|`.
Recommendation: compare the command, quotes removed, with the two exact forms. Split matchers on `|` and require the named tools (`Bash` and `Monitor`; the edit tools; `run_command`). Add a `tests/tooling` case per wrong matcher, wrong path and wrong event. Those are new specs, so no sequestered file changes.
Erred: zz-execute
Upstream: z-design

### F6 [medium] After landing, a change to `.agents/` runs none of the specs that guard it
Where: z-nile/.tracker/issues/active/f0475/acceptance/watch.txt, z-nile/lib/watch.luau:92 (`forSuite`)
Evidence: the watch lists eight paths and none under `.agents/`. `forSuite` keeps only `z-nile`, `scripts` and `.github/` for a tooling spec, so the writer drops `.agents/hooks.json` and `.agents/skills.json`. `verifier.md` is dropped as Markdown. `lune run z-nile/affected -- .agents/hooks.json` selects nothing. The gate runs `./zn skills --check`, which covers `skills.json` only, and never `doctor`.
Critique: adding `write_to_file` to the verifier, or deleting the guard hook, passes every affected gate. AC2 and AC3 read exactly these files. A hand edit of `watch.txt` is not the fix: `finish` is its only writer.
Consequences: letting `forSuite` keep `.agents/` changes the watch rule for every tooling spec, and Markdown stays out. A gate step would cover all three, but fixtures without `.agents/` (c0115's) must not turn red.
Recommendation: add the hooks and verifier parity to the gate as a read-only step over the real checkout, using doctor's pure functions, and add `.agents/` to `forSuite`. Cases: a verifier with a write tool and a hooks file with no guard each fail the step. The gate is outside the Touched modules, so the prep must name it.
Lesson: zz-test/specs-read-sources-through-the-selector
Erred: z-design
Upstream: none

### F7 [medium] A failed doctor now ends default setup before the gate
Where: z-nile/setup.sh:102-105
Evidence: the script is `set -euo pipefail`, and `./zn doctor` is a bare command before `z-nile/check.sh --full`. A host that has the tools but no AI CLI gets `FAIL models:aliases`, exit 1, and the script ends: no gate, and no `SETUP FAILED:` line. The same follows for a host with only Grok (doctor-eval.spec pins that as a failure), which SETUP.md lists as supported. No case covers this branch: c0055's fixture has no `./zn`.
Critique: before this change that host ran the full gate. The design says doctor runs there and does not say what its failure does. The tempting fix, `|| true`, hides the result.
Consequences: whether an incomplete AI setup fails setup is a rule, and it must be stated.
Recommendation: run doctor, remember a failure, run the gate, then end with `SETUP FAILED: doctor ...` and exit 1 if doctor failed. Add a `tests/tooling` case with a stub `zn` whose doctor fails: the gate stub ran and the exit is 1.
Erred: z-design
Upstream: none

### F8 [medium] doctor carries second copies of two readers
Where: z-nile/engine/doctor.luau:51-55 and 445-451; doctor.luau:607-635 beside z-nile/engine/main.luau:5856-5875
Evidence: `ONE_SETTING_ACTIVITIES` repeats `models.ONE_SETTING` (models.luau:97), and the level list repeats `levelsOf` (models.luau:1318). The skills check is written twice and already differs: `cmd.skills --check` does not read the manifest behind a linked parent, while `doctor.collect` does.
Critique: an activity added to `ONE_SETTING` gets three wrong rows in doctor, and the two skills answers drift.
Consequences: a small public function on `models`, and one on `skills` that returns the problem list for a root.
Recommendation: export the levels of an activity from `models` and use it. Move the problem collection to `skills.problems(root)` and call it from both. Case: a linked `.agents` gives the same lines from both commands.
Lesson: zz-arch/one-reader-per-format
Erred: zz-execute
Upstream: z-design

### F9 [medium] Two promoted specs will fail on machine load
Where: acceptance/doctor-cli.spec.luau:161, acceptance/setup-doctor.spec.luau:156 and 178
Evidence: each asserts one wall-clock sample below 1.0 s. Three `./zn run -- ./zn doctor` calls took 0.48, 0.53 and 0.54 s of wall time (0.28 to 0.30 s of CPU) with other dispatches running. The affected gate used 619% CPU. Their watch names `z-nile/engine/main.luau`, so after promotion most z-nile layers run them beside the rest of the suite.
Critique: the headroom is about two times, on a figure load can double. A red here says nothing about the code. Dropping the bound would leave the one-second outcome unchecked.
Consequences: a better measure needs a rule: the best of several samples, or CPU seconds of the child, which load barely moves.
Recommendation: the specs are sequestered, so the author must escalate. In the re-prep, keep the one-second bound and take the best of three samples.
Erred: z-design
Upstream: none

### F10 [medium] The decisions that went wrong have no recorded guess
Where: f0475/guesses.md
Evidence: it holds G1 (the risk level) only. Answering `allow` on every pass, mapping Stop to the session reaper, reading `IsDaemon` as background, and failing setup when doctor fails are judgement calls with no guess, and E1's "PASS" cites documents, not a run.
Critique: the human approves from the guesses, so none of F1 to F4 or F7 would have been put to them.
Consequences: none
Recommendation: in the re-prep write one guess per call, with its evidence and the option refused.
Erred: z-design
Upstream: none

### F11 [low] Smaller points
Where: z-nile/engine/doctor.luau:143-157, z-nile/setup.sh:33-36, z-nile/skills/zz-test/SKILL.md:154
Evidence: (a) `checkVerifier` accepts a document with no `mainAgent` and one with an unknown key (`mcpServers: [write]` returned no problem), while AC3 says `mainAgent: false`. (b) the `doctor: ok (fallback)` branch cannot run: the fallback starts only when `lune` or `./zn` is missing, and each sets `missing=1`. (c) zz-test's "Hooks (Claude Code only)" section still says nothing of agy; the heading is pinned, the body is not.
Critique: each is small, but (a) is a fail-closed guard that accepts what it does not know.
Consequences: (a) an allow-list of frontmatter keys has to hold every key agy documents.
Recommendation: require `mainAgent: false` and refuse keys outside the documented ones, with a `tests/tooling` case each; delete the dead branch; add one line on agy under the pinned heading.
Erred: zz-execute
Upstream: z-design

## Judged criteria (final mode)
None: f0475 has no Judged criterion.

## The design nobody reviewed
Judged with design mode's checks. Rules and mutants: every row is `reasoned`, no prototype was run, and F5's rule has no case that can fail. Unknowns: E1 is documents only, which is how F1, F3 and F4 passed. Edge cases: a nested CLI (F2) and a failing doctor in default setup (F7) are missing. The trace names a design, test and code line for every claim, but for P1 and S2 the cited specs prove the payload shapes and not the behaviour in agy. Lessons: the raft adds no `harvest.md` yet, so none to judge.

Verdict: changes
