# Review 001: R0290 (final mode)
Inputs: HEAD 7ca7525fd (layer 7e9fb4fe92f55f6d7097574c9b723d6e75ec1fa5, base 480b38f1b); `git diff origin/main...HEAD`; c0485.md, guesses.md, check.sh, R0290.md; `z-nile/tests/tooling/path-zn.spec.luau`

Observed: `z-nile/check.sh --affected` passes and `zn check c0485` passes (AC1 1/1). `zn trace R0290 --check` is ok on the table I filled (`trace.md`, uncommitted). The table only satisfies the format: the cells for S1 and S2 do not prove those claims (F1, F2). The sequestration diff lists nothing. The diff adds no write to the real repository and no unbounded process. c0485 has no design review, so its short note is judged here too.

Other checks, with nothing to report beyond the findings below: architecture and performance (no runtime or per-frame code changed); repository safety; bounded commands; simplification; the ruling line (the added `shipped:` and `Ruled` text is existing text re-spelled, not a new ruling); mutants (none required at `easy`); lessons (there is no `harvest.md` yet). All 11 files on `Overrides:` are changed and no promoted spec outside that line is changed.

Level: risky

The ticket is not easy. It changes about 150 files, the text of the PreToolUse guard and 11 promoted specs, and its short note ("changes no command behavior") missed F3, F4, F5 and F6. It needs a design review.

### F1 [high] The captured outcome was narrowed by an agent's own guess: the engine and the hooks still say `./zn`
Where: c0485.md:28 (Solution, "Every command line the engine prints"); guesses.md G2; c0485.md Verification log; `z-nile/engine/` (for example `dispatch.luau:94`, `work.luau:796`); `scripts/hooks/session-end.sh:50-56`
Evidence: `git grep -c '\./zn' -- z-nile/engine` gives 527 lines in 112 files (comments included), and the engine's next-command and refusal lines are among them. G2 is a build guess that "narrows" the work and leaves the rest to a follow-up. No follow-up is filed, c0485.md has no `Scope decision` or `Decided with the user` line, and `## Open to the human` says `none`. The dispatch answer file is headed "ANSWERED by worker", and the Verification log calls it a "ruling". G2's ground (the design names only `boundcmd.luau` for the engine) is also wrong: the Short note's `Change:` line says "Update engine command line hints and refusals (including `z-nile/engine/boundcmd.luau` and `CTX.zn` default) to emit bare `zn`".
Critique: The result contradicts itself. AGENTS.md:7 now says `./zn` "is not the name to type anywhere else", while `zn work next`, `dispatch` and the refusals keep telling the session to type it, and in the main checkout that runs the stale checkout copy the Problem names. The tempting fix is to record G2 as accepted and file a ticket, which is the same cut.
Consequences: Sweeping the engine also touches matchers that parse these strings (`work.luau:796` `Run (%./zn approve %S+)`, `checkdesign.luau:422`, `goreach.luau:849`), the Go copies under `z-nile/go/` and the many specs that pin the printed lines. It also depends on F3.
Recommendation: escalate to the user: (a) finish the sweep in this raft: engine and Go prints, their matchers and their specs, accepting both `./zn` and `zn` where text is parsed (keeps the full scope; a large further diff); (b) a second layer or member in this raft for the engine sweep (same scope, easier to review); (c) the user records a `Scope decision` moving the engine prints to a named follow-up and keeping `./zn` in hook scripts (narrows the captured Solution). I recommend (b). Do not land on G2 alone.
Erred: zz-execute
Upstream: z-design

### F2 [high] The boundcmd refusals a session really sees still name the checkout's own `zn`
Where: z-nile/guard-bash.luau:52; z-nile/engine/boundcmd.luau:1014; path-zn.spec.luau:110
Evidence: I ran the hook from this worktree on `lune run x.luau`. It refused with "Run it as `/Users/philipbergen/code/pickman/.worktree/R0290/zn run --time 60 -- lune run x.luau`". `guard-bash` always passes `zn = {checkout}/zn`, so the changed default `"zn"` is never used by the hook. The spec greps the source for `zn = "zn"` and passes anyway. The promoted spec `c0191/boundcmd.spec.luau:387` still pins "names the checkout's own zn".
Critique: The one engine change the design names does not do what S2 asks, and the printed command runs the worktree's unmerged copy, which is the Problem. Changing only the hook line is not enough: that promoted spec pins the old answer.
Consequences: With bare `zn` in the refusal, a host without an installed `zn` gets an unrunnable hint (F3). The `checkout` field must stay, because the tooling exemption uses it.
Recommendation: Have `guard-bash` stop passing `zn` (keep `checkout`), so refusals say `zn`. Update the c0191 AC2 case (the file is already on the Overrides line) and replace the source grep with a case that runs `guard-bash` with `ZN_CHECKOUT` set and asserts `zn run` with no path before it.
Erred: zz-execute
Upstream: z-design

### F3 [high] Every instruction now says `zn`, and there is no `zn` on this machine
Where: AGENTS.md:7; all swept skills and `z-nile/templates/prompt.md`; SETUP.md (unchanged); zz-rules "Approval monitor on wait"
Evidence: `bash -c 'command -v zn'` finds nothing, and neither `~/.local/bin/zn` nor `/usr/local/bin/zn` exists. `~/.local/bin` is on PATH. SETUP.md names `zn install` only for onboarding some other repository (SETUP.md:86), and f0480's auto-refresh rebuilds only a `zn` that is already installed. After landing, the first `zn list`, `cd "$(zn worktree R0010)"` or `zn finish` fails with "command not found". The approval monitor's `zn approve <id> --check` then fails on every poll, so an approval is never seen and the arm runs out.
Critique: This breaks every session on a host that has not run `./zn install`. The tempting fix is a one-off install on this Mac, which leaves new machines and the dispatcher's environment broken.
Consequences: The install has to be a documented and checked setup step (SETUP.md, `z-nile/setup.sh`, `zn doctor`). Installing into the user's home is the user's action on their machine. Dispatched steps and CI need `zn` on PATH as well.
Recommendation: escalate to the user: run `./zn install` on each worker machine before this lands, and add the install to SETUP.md and setup, with a `doctor` line that fails when `zn` is missing or stale (with a spec for the missing case). The alternative, a PATH shim that runs the checkout's `./zn`, keeps the Problem and is not recommended.
Erred: z-design
Upstream: none

### F4 [high] `check-design` rejects the command form the swept skills now teach
Where: z-nile/engine/checkdesign.luau:422-428; z-nile/go/internal/cmd/checkdesign/checkdesign.go:54-55,640; z-nile/skills/z-design/SKILL.md:30
Evidence: `checkdesign.commandPasses` returns false for `zn run --time 60 -- lune run x` and for `zn check c0001`, and true for `./zn run --time 60 -- lune run x` (probed). z-design now tells designers to run experiments through `zn run`, so an experiment recorded that way is refused with "(d) E1: run, but no backticked command that is bounded or exempt". z-design step 3 runs `check-design` before each review round.
Critique: A designer who follows the skill exactly is refused. The tempting fix is to put `./zn` back into z-design, which undoes S1.
Consequences: Both the Luau and the Go checker must accept both forms. `zn run` with no `--time` must still be refused in both forms.
Recommendation: Accept `zn` and `./zn` in both checkers, with cases for `zn run --time`, `zn run` with no time (refused) and `zn check`. Then search for every other parser of the command form (`goreach.luau:849`, `work.luau:796`) and give each a case or a stated reason it needs none.
Lesson: z-design/trace-each-outcome-through-its-consumers
Erred: z-design
Upstream: none

### F5 [high] 91 spec cases that pass on main fail on this branch, and the gate hides them
Where: z-nile/tests/acceptance/ (43 files, 76 cases) and z-nile/tests/tooling and tests/meta (9 files); c0485.md:57 (`Overrides:` names 11)
Evidence: I ran the z-nile specs that name skills, AGENTS.md, the prompt template, boundcmd or settings with `ZN_LUAU_SPECS=run`: 871 passed, 94 failed. The 53 failing files, run on a clone at the base 480b38f1b, give 3 failures. 91 case failures are new, in 52 files. Examples: `tooling/models-skills.spec` "AGENTS.md lacks: ... `./zn model <activity> --for <id>`"; `tooling/headless-autonomy.spec` (4 cases); `acceptance/f0464/docs.spec` (7); `acceptance/c0467/slim-skills.spec` (6); `acceptance/c0585/monitor.spec` "expected 0, got 124" (the canonical arm now calls `zn`, not the fixture's `./zn`); `acceptance/c0560/poll-fixture.spec`. The affected gate passes only because `luau_specs = "suspended"` skips unchanged z-nile specs. This selection is not the whole suite, so there may be more.
Critique: The Regression guard is wrong by dozens of files. None of these promoted specs is named on `Overrides:`, and each turns red the next time it is changed or the suspension is lifted. The tempting fix is to loosen each pin to accept either spelling, which also lets the sweep regress unnoticed.
Consequences: Editing promoted specs needs each one named on `Overrides:`, which is a design change. Behaviour specs (monitor, poll fixture) need their stand-in to be found as `zn` on PATH, not only renamed.
Recommendation: escalate to the user (zz-execute stop conditions: these are promoted specs the design does not list): extend `Overrides:` to every red file, pin the new `zn` spelling exactly, and put a `zn` stand-in on PATH in the behaviour fixtures. Show the run with `ZN_LUAU_SPECS=run` in the Verification log, with only the 3 failures main already has.
Lesson: z-design/skill-edits-meet-the-docs-pins
Erred: z-design
Upstream: none

### F6 [high] The new spec is now selected by skill edits, which promoted selector specs forbid
Where: z-nile/tests/tooling/path-zn.spec.luau:19-52; path-zn.watch.txt; acceptance/c0120/graph-homes.spec.luau:150-167; acceptance/c0185/selector.spec.luau
Evidence: `lune run z-nile/affected -- z-nile/skills/zz-rules/SKILL.md` lists `tests/tooling/path-zn.spec.luau`. `c0120/graph-homes.spec` fails with `expected "|", got "|tests/tooling/path-zn.spec.luau"` for `zz-test/SKILL.md`, and the c0185 selector case "a skill, a lesson and a tracker document select nothing" is red too. Both pass on main.
Critique: Two promoted rules about what a skill edit selects are broken by the file added here. Dropping the watch file instead would leave the spec unselected when the text it guards changes.
Consequences: The two rules conflict (a spec that reads skills must be selected by them; a skill selects no spec), so whichever gives way has to be said on `Overrides:`.
Recommendation: Decide it in the design: either name c0120 `graph-homes` and c0185 `selector` on `Overrides:` and change their expectation for swept skills, or move the skill-text assertion to a gate stage that already runs on skill edits and keep the spec to code and settings. Both keep the check. Include the case that shows a skill edit which adds `./zn` is caught.
Erred: zz-execute
Upstream: z-design

### F7 [medium] AC1 can pass with the kept `./zn` entries removed and most of S2 and S4 missing
Where: z-nile/tests/tooling/path-zn.spec.luau:78-113; acceptance/c0191/boundcmd.spec.luau (the allow-list case)
Evidence: The settings case only asks that each remaining `./zn` entry has a `zn` twin, plus that `./zn list` exists. Deleting every other `./zn` entry, which the Non-goals forbid, passes. The c0191 edit replaced `./zn run` allowed and `./zn reap` not allowed with the `zn` forms, so `Bash(./zn reap:*)` could now be added unnoticed. S4 asks for the note in z-nile's skills and AGENTS.md, but only AGENTS.md is checked, for the single word "unmerged". No case runs a refusal or a hint.
Critique: The acceptance spec does not prove the claims the trace cites it for.
Consequences: Exact lists need one edit whenever an allow entry is added, which is intended for a permission list.
Recommendation: Pin the eight subcommands in both forms; restore the `./zn run` allowed and `./zn reap` refused assertions beside the new ones; check the zz-rules note; and test the hook's real message (F2).
Erred: zz-execute
Upstream: z-design

## Judged criteria (final mode)
None: c0485 has no Judged criterion.

Verdict: changes
