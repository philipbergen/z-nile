# Review 003: R0310 (final mode)
Inputs: `origin/main` `2781b5bb1` (also the merge-base), branch `R0310/1/c0613` HEAD `927966735`, finish commit `01a58a5dc` (the `Commit:` of `trace.md`); `final-review-002.md`, `final-refute-002.md`; the change between the head round 2 reviewed (`18e69a466`) and this one (37 files, +639/-147; `origin/main` did not move in between); `c0613.md`, `guesses.md`, `harvest.md`. Reviewer model `claude-fable-5-2` (`./zn model final-review --for R0310`; the builder's model is recorded only as a guess, `claude-opus-5-5`, so same-model is not reported). Round 3 of 3 (risky), the settling round: it checks the answers to round 2 and the lines they changed.

## What was run
All on 2026-12-16, in the worktree. Probes ran through `./zn run`, from a folder under `.cache` that is removed. The worktree is unchanged (`git status` empty, HEAD `927966735`).

| Check | Result |
|---|---|
| `ZN_PROOF_CACHE=off z-nile/check.sh --affected` | `GATE PASSED (affected)`, 294.1 s: every static stage, the Go suite (`internal/slowtier`, `internal/proofcache`, `cmd/specs`, `cmd/finish`, `cmd/done`, `cmd/deliveryutil` all `ok`), 76 cases in 12 executed spec files, among them `d0605/repo-fence-hooks` 5/5, `c0122/wording` 4/4, `proof-cache` 11/11, `light-path` 27/27, `repo-fence` 10/10, `gate-proof-tracker` 1/1, `architecture` 2/2 |
| `ZN_PROOF_CACHE=off ./zn check c0613` | 5/5 criteria passed |
| `ZN_PROOF_CACHE=off ./zn promote-check R0310` | `promote-check OK` (7 cases, 2 spec files) |
| `./zn trace R0310 --check` | `ok: R0310` |
| `./zn check-design c0613` | exit 0, with the new `Overrides:` line |
| `z-nile/check.sh --affected --plan` | `proof-cache: HIT a5a2193516e9`, the key the Verification log names: the receipt finish wrote covers HEAD |
| Specs that read the graph or the fence spec (`ZN_LUAU_SPECS=run ZN_SPEC_CACHE=off`) | PASS `c0185/graph` 10/10, `c0120/graph-homes` 10/10, `c0184/homes` 5/5, `c0441/real-watches` 3/3, `affected` 10/10, `root-project` 13/13, `watch-map` 16/16; pickman's `tests/meta/architecture` 12/12 |
| Probe (002 F2): the gate's selection against the committed `results.txt` | 600 selected, slow tier 104 rows; missing without the tier 101, with it 0 |
| Probe (002 F4): `graph.requiresOf` on round 2's rows and six more | a backtick, interpolated, `[[ ]]` and `[==[ ]==]` argument are dynamic again; a require written inside a `"`, `[[ ]]` or backtick string is not; `require("./graph")` and `require('./graph')` are one edge each, not dynamic |
| Probe (002 F3): the new pin's two patterns on the spec as it is on `origin/main`, at HEAD, and on seven spellings | `origin/main`'s text trips four times, HEAD's none; a typed table of its own and `table.insert` trip nothing (F1) |
| `lune run z-nile/affected -- z-nile/tests/lib/fencerules.luau` | six specs, neither `d0605/repo-fence-hooks` nor `c0122/wording` (check 12 below) |
| Sequestration diff | one line, `A .../c0613/acceptance/watch.txt` (finish's capture); no spec and no `check.sh` edited |

## The answers to final-review-002
- **002 F1 (two promoted specs red, `Overrides: none`)**: accepted. Both are green with the suite on (gate table above), both are on c0613's `Overrides:` line, and c0613 is a chore that changes them in its own raft. `d0605`'s fixture copies the helpers folder, so the next helper the fence spec requires needs no edit; neither spec asserts less than it did (the four lines of `c0122`'s AC3 and `d0605`'s `renamed.id` pin are read where the allow list now lives).
- **002 F2 (finish never earns a gate receipt)**: accepted. The comparison leaves out z-nile's slow tier through the gate's own readers in both languages, a missing tree is an empty tier (the stricter answer) and an unreadable manifest writes no receipt. On the real tree nothing is missing any more, and the receipt finish wrote covers HEAD. The sentence in refute 001 is corrected.
- **002 F3 (the fence's rules in an unprotected file)**: accepted for what was high: `tests/lib/fencerules.luau` is in both protected lists, `light-path.spec` names it in both must-lists, and both skills name it as a guard. The pin on the old caller is weaker than the refute says (F1, low).
- **002 F4 (a backtick or long-bracket require no longer dynamic)**: accepted. The five rows of round 2 answer as before round 1, and the round-1 fix (a require written in a string is not one) still holds.
- **002 F5 (the stage loop pinned by a name search)**: accepted. The unused base is gone in both languages (the branch is entered only under `curSurface == forkSurface`, where `doneNeedsBase` is false), and the four pins read code with comments removed and strings blanked and include the action on a failure. What `done` does on a red stage of a real merged tree is left to the net, as the case says.

No answer is a refutation, and no high finding is left open: nothing from this review goes under `## Open to the human`.

### F1 [low] The pin on the old caller passes a typed table of its own, and zz-test still sends an allow-list entry to the spec
Where: `z-nile/tests/tooling/proof-cache.spec.luau:671-699` (the two patterns at `:684` and `:688`); `z-nile/skills/zz-test/SKILL.md:157` ("gets an entry in the spec's `ALLOWED` table"); `final-refute-002.md:6`.
Evidence: The case's two patterns, run on the comment-stripped, string-blanked text as the case does:

| text in `repo-fence.spec.luau` | trips |
|---|---|
| the file as it is on `origin/main` | `NAMES` defines, `ALLOWED` adds, `EXEMPT` adds, `EXEMPT_DIRS` defines |
| the file at HEAD | nothing |
| `local ALLOWED: { [string]: { [string]: string } } = { ["x"] = { ... } }` | nothing |
| `local EXEMPT: { [string]: boolean } = { ["x"] = true }` | nothing |
| `local NAMES: { string } = { "x" }` | nothing |
| `table.insert(NAMES, "x")` | nothing |
| `local ALLOWED = fencerules.ALLOWED` then `ALLOWED["x"] = { ... }` | `ALLOWED` adds |

The first pattern wants the name, then `=`, then `{`, so a type between the name and the `=` hides the table. That is how `origin/main` declares `ALLOWED` (line 89) and `EXEMPT` (line 270): the old file trips the pin only through its later `ALLOWED[...] =` and `EXEMPT[...] =` lines and its two untyped tables (`NAMES`, `EXEMPT_DIRS`).
Critique: The refute says the case "fails if it defines `NAMES`, `ALLOWED`, `EXEMPT` or `EXEMPT_DIRS` itself or adds an entry to one". It does for the untyped spelling and for an indexed assignment, and not for the spelling a `--!strict` file uses, nor for an entry added by a call. The spec is a protected file and a guard the final review reads, so a second copy still has to pass a full review; this is the third line of defence, not the first, which is why it is low. The skill makes the gap easier to hit: its paragraph now says the rules are in `tests/lib/fencerules.luau`, and two sentences later still tells the reader that a file with a real need "gets an entry in the spec's `ALLOWED` table". The tempting fix is one more pattern for the typed form, which leaves the next spelling open.
Consequences: Pinning what is allowed instead of what is forbidden closes it: each of the four names may be bound in the spec only from `fencerules.` (with or without a type), and never indexed-assigned or passed to `table.insert`. That refuses a helper table under another name merged in later no better than today, and the comment should say that is left to the review of a protected file. The rule needs its own proof, since the file it reads is clean: the predicate has to be a function the case also calls on sample texts.
Recommendation: In the case at `proof-cache.spec.luau:671`, make the check a local function over the blanked text: every `local <NAME>` line for the four names has a right side that starts `fencerules.` (an annotation allowed), no `<NAME>[...] =`, no `table.insert(<NAME>`. Call it on the real file (passes) and on samples built in the spec: an untyped table, a typed table, an indexed assignment, a `table.insert`, each refused, and `local ALLOWED: T = fencerules.ALLOWED`, accepted. Use placeholder entries in the samples, not banned names. In zz-test's Gate spec paragraph, change "the spec's `ALLOWED` table" to the table in `tests/lib/fencerules.luau`.
Lesson: zz-test/moved-rules-pin-the-old-caller
Erred: zz-test
Upstream: none

## Code mode checks (the lines the answers changed)
1. **Correctness**: nothing found. `specsMissingFromResults` skips a slow-tier spec before it looks at the home, the same in both languages; every caller of the changed signatures is updated (`finish.luau:92`, `finish.go:577`, the two cases). `graph.stripComments` keeps `""`, `''`, a backtick pair and `[[]]`. One residue of round 1's blanking stays and is not raised: a require inside an interpolation's braces, in a backtick string, is dropped with the string's contents; no file holds one, and the scan never was a fence against a determined author (an alias of `require` passes it too).
2. **Sequestration**: unchanged from rounds 1 and 2; `acceptance/watch.txt` is finish's capture and gained the three Go files this round touched.
3. **Weak tests**: F1. The Go protected list's new entry has no case of its own, like every entry of that list but the two AC5 pins; the Luau list, which `light-path.spec` proves, is the one a case holds. Not raised.
4. **Design adherence**: the "Changed by final-review-001" note in `c0613.md` now records round 2's changes and the corrected receipt rule. The Go comment above `gateReceiptEarned` (`finish.go:563-566`) still says "every spec the gate would select"; the code and the Luau comment are right.
5. **Architecture rules**: `finish.luau` requires `../../tests/lib/slow` inside the function that needs it, the first engine module to require a test helper; it is the gate's one reader of the tier (rule 5), relative (rule 3), and `z-nile/specs.luau` and `z-nile/proof-cache.luau` already do the same. Go's reader moved to `internal/slowtier` so `cmd/finish` imports no command; `cmd/specs` calls it and the copy is gone.
6. **Performance**: finish reads one small file more. Nothing else.
7. **Judged criteria**: none (below).
8. **Repository safety**: this round strengthens a guard (the rules file is protected) and weakens none. `d0605`'s fixture copies more files into its own folder under `.cache`; the new cases only read files; `slowtier_test.go` writes under `t.TempDir()`; no signal call and no process start was added.
9. **Everything in the first round**: F1 is a defect in a case this round added.
10. **Lessons**: F1 repeats `zz-test/moved-rules-pin-the-old-caller` (its note that a pin refuses every spelling). `harvest.md` gained five lines for round 2, each with the review's `Erred:` and `Upstream:`: two `one-off` and three that name existing lessons. No new lesson to judge.
11. **Ruling line**: the diff adds no `shipped:` or `Ruled (user ...)` line.
12. **Bounded commands**: the diff starts no loop and no background job.
13. **Overrides**: the stack changes two promoted specs, `d0605/repo-fence-hooks` and `c0122/wording`, and both are on c0613's `Overrides:` line; both pass. A change to `tests/lib/fencerules.luau` alone still does not select either (their watches are `engine/watchcmd.luau` and `lib/fence.sh`), exactly as a change to `repo-fence.spec.luau` did not before this raft: the gap is main's, the full gate and the net cover it, and it is not raised.
14. **Mutants**: suspended on `origin/main`; no `mutants.md` is owed.
15. **Comprehension**: nothing an earlier round required was dropped: 001 F1 to F9 still hold (the check is 5/5 uncached, the gate's hit path and `done` run the tracker stages, the one-reader rules stand), and G5 to G7 are unchanged for the owner at approval.
16. **Evidence verification**: every number in `final-refute-002.md` and the 02:19 Verification log line that I re-ran matched (5/5, the gate's 76 cases in 12 files, the receipt key `a5a2193516e9`, 27/27, 11/11, 5/5, 4/4, 12/12, 10/10, 10/10). One sentence does not hold as written: what the old-caller pin refuses (F1).
17. **Code simplification**: nothing. The Go reader's move removed a copy rather than adding one.

## Trace verification (`trace.md`)
`./zn trace R0310 --check` passes against `01a58a5dc`. The cells this round added cite what they say: `finish.luau:64` (`slowTier`), `proofcache.luau:171` (`specsMissingFromResults`), `finish.go:572` and `specs.go:169` (`slowtier.Load`), `light.luau:64` and `readycheck.go:74` (the protected entry), `graph.luau:509` and `:568`, `done.luau:502` and `done.go:661` (the stage loop). The three source files this round added or newly touched (`slowtier.go`, `slowtier_test.go`, `cmd/specs/specs.go`) each have a row under AC4. No stale line.

## Judged criteria (final mode)
- none: `c0613.md` lists `none` under `### Judged`, and the raft's `check.sh` holds no judged criterion.

Verdict: approve
