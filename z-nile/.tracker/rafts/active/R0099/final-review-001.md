# Review 001: R0099 (final mode)
Inputs: branch R0099/4/c0282 at 45fcf89a4 (top layer 231db6549; layers a55e3256d c0263, 31721fb60 c0280, bd76936cc c0284, 231db6549 c0282; then a316e0364, f61b9c529, 45fcf89a4), stacked on origin/main 6179c5bb1 (fetched 2026-11-30). `git diff origin/main...HEAD` (41 files), the four tickets' documents, `check.sh`, acceptance specs, `approval.md`, guesses and design reviews, the raft document, its `check.sh`, `harvest.md` and design reviews 001 to 004, zz-review, zz-arch, zz-test, AGENTS.md, `./zn lessons`. Reviewer: claude-opus-5-5 (final-review, level normal; the builder's model is not recorded, so same-model is not known).

Checks run: `./zn trace R0099 --check` (ok after I filled the table); the sequestration command; RC1 and RC2 of the raft's `check.sh` by hand; `./zn board -O` on the real tree, then the board's provenance compared with `./zn who` for 24 items (0 differences); `./zn who` on c0474 and f0459; `./zn check` for each member (results under "Correctness"). I did not run `z-nile/check.sh --affected` or the full gate (the brief forbids the full gate; the affected gate was left to the worker's record, see "Not checked").

### F1 [high] The raft's own exit criteria RC1 and RC2 fail on the finished stack: they still require c0283, which was unfolded
Where: z-nile/.tracker/rafts/active/R0099/check.sh:18-19; R0099.md Theme (line 19, "Five chores"), Whole-raft design (lines 42-47, 61, 69), E1 and E1c (lines 113, 118), Exit criteria RC1 and RC2 (lines 138-139), Risks (line 148), Executor overrides (line 87, the c0283 layer).
Evidence: `./zn members R0099` prints four folders (c0263, c0280, c0282, c0284). RC1's command, run from `z-nile/` with `ZN_ROOT` set, prints `missing member c0283` and exits 1. RC2's command exits 1: `z-nile/engine/provenance.luau:90` is `provenance.AGENT_MARKERS = { "CLAUDECODE", ... }` and there is no `provenance.AGENT_VARS` anywhere in the engine (`grep -n AGENT_VARS z-nile/engine/*.luau` finds nothing), while RC2 requires exactly one `^provenance.AGENT_VARS = {` and `^provenance.AGENT_MARKERS = provenance.AGENT_VARS`. The raft's `check.sh` was last changed by `3db585b6e tracker: ready R0099` and never after c0283 was unfolded (`9ab89a057 tracker: unfold c0283 from R0099 (#676)`, 2026-11-26); design review 004 (raft mode, after that unfold) found nothing. `./zn done` requires the raft's `check.sh` to pass (zz-rules, the `done` row), so this stack cannot land as it stands, whatever else is fixed.
Critique: the unfold moved one member out and left every raft-level claim about it in place: the Theme and Whole-raft design still describe five layers and c0283 defining `AGENT_VARS`, and two exit criteria pin the five-member shape. The tempting fixes are both wrong: adding `provenance.AGENT_VARS` and an alias in code satisfies RC2 with code no member's design asks for (it was c0283's), and RC1 still fails because it names c0283 as a member; editing the raft's `check.sh` is forbidden (sequestered).
Consequences: re-recording the raft changes its `grouped:` record (a new raft review, per zz-review Raft mode); c0283, re-prepped later on top of this raft, then meets `AGENT_MARKERS` as the defined list, so its own sequestered `approval.spec` (which reads `AGENT_VARS`) must alias the other way round (`provenance.AGENT_VARS = provenance.AGENT_MARKERS`), which its re-prep has to state. R0061 waits on this raft (R0099.md:107) and is delayed by the same stop.
Recommendation: escalate to the user (zz-execute stop conditions): the raft's exit criteria must be re-recorded by z-raft for the four-member raft before `done`. Options: (a) recommended: a raft re-design PR on main that rewrites RC1 for the four members, restates RC2 as what the stack builds (one list, `provenance.AGENT_MARKERS`, with `provenance.ENV_VARS` holding each; the `AGENT_VARS` alias moved to c0283's re-prep), sweeps Theme, Whole-raft design, E1/E1c, Risks and the Executor overrides of the c0283 layer, and gets its raft review; then restack onto it; (b) fold c0283 back (it was unfolded to be re-prepped on c0369, so this needs its re-prep first and costs the wait). Either way, record in c0283's backlog document that it now aliases onto `AGENT_MARKERS`.
Lesson: z-raft/rc-pins-the-claims-it-makes
Erred: z-raft
Upstream: zz-review

### F2 [high] Two sequestered acceptance specs were edited in the stack, so both members' approval contracts no longer match and the edits hide two contract conflicts with main
Where: z-nile/.tracker/issues/active/c0263/acceptance/restack.spec.luau:104-106, :187, :209 (first made in `dc7700351 c0263: ... restack.spec d0434 alignment`, 2026-11-26, now inside layer a55e3256d); z-nile/.tracker/issues/active/c0282/acceptance/dispatch.spec.luau:119-125 (inside layer 231db6549).
Evidence: `git diff --find-renames=100% --name-status origin/main...HEAD -- '*/.tracker/**/acceptance/**' ...` lists `M .../c0263/acceptance/restack.spec.luau` and `M .../c0282/acceptance/dispatch.spec.luau` (the four `A .../watch.txt` are `./zn finish`'s generated maps, lesson zz-review/finish-watch-is-generated, and are fine). Neither path changed on origin/main since `ready`. `shasum -a 256` of the stack's files gives `2ecaa6ac…` and `a3985165…`; c0263's `approval.md` records `restack.spec.luau=59e469dd…` (which origin/main's file still has) and c0282's records `dispatch.spec.luau=c05a911c…`. zz-rules (the `done` row): `done` "Refuses a member whose approval no longer matches the contract (the design sections, the acceptance specs and check.sh)". No Verification log or "Addressed during execution" line mentions either edit; c0263's restack entry says "Restacked clean, no conflict ... Deviations: none".
What the edits paper over: (1) restack.spec now runs `zn(wt, { "restack", "R0010", "--abort" })` before the assertions that the layer, its origin ref and the tree are "as it was", because main's d0434 restack leaves a stopped rebase in progress (zz-rules SKILL.md:78, "a conflict is left in progress for the worker: `--continue` or `--abort`"; restackcmd.luau:319-322 keeps it, `if rebaseOn() then stopOnConflict(...)`). c0263's Behaviour 5 and AC6 (c0263.md:75, :230) say the restack "aborts the rebase and stops ... with the branch, the origin ref and the tree as they were": the code no longer does that, and the spec that pinned it was changed to agree with the code. The setup's `merge` was also replaced by `reset --hard origin/main` and a `--force-with-lease` push. (2) dispatch.spec's case for AC4 now expects the first dispatch to fail and runs a second with `--cli grok`, because main's f0421 stops on a quota instead of falling through; c0282's AC4 (c0282.md:191) still promises "a fallthrough's second attempt its own".
Critique: `./zn check c0263` and `./zn check c0282` passing proves the edited specs, not the approved contract. The tempting fixes are to re-run `./zn approve` on the edited files, or to revert the edits: the first leaves Behaviour 5 and AC4 describing behaviour main no longer has; the second turns both specs red on main's code.
Consequences: whichever is ruled, c0263's AC6 text, its Rules-and-mutants rows for restack (`restack: ...` mutants, c0263.md:218) and the zz-rules restack sentence (F6) must say the same thing; c0282's AC4 must name the per-attempt actor on a `--cli` retry rather than a fallthrough.
Recommendation: escalate to the user (zz-execute stop conditions; an executor never edits a member's sequestered spec). Options: (a) recommended: a re-prep of c0263 and c0282 on main that states main's behaviour (c0263: a restack stop on a conflict that is not only records, or a record that cannot be united, is left in progress for `--continue`/`--abort` as d0434 rules, and `--abort` restores the layer; c0282: each attempt's `ZN_ACTOR` is its own spec, the second attempt being the `--cli` retry f0421 asks for), carries the spec edits as the re-prep's own, and is approved again by the user, then this stack restacks onto it; (b) the user rules the edits acceptable as written, recorded as `Decided with the user (date)` lines in both documents with a fresh approval; (c) revert d0434/f0421 on main (not sensible; listed for completeness). Each member's Verification log records the outcome.
Erred: zz-execute
Upstream: none

### F3 [high] `./zn who` and the board never show the worker of a delivered item whose spend rows are measured (in `spend.d/`), which is every item delivered under main's measured spend
Where: z-nile/engine/main.luau:8569-8579 (`cmd.who` reads `spend.md` only, through `ledger.parse`); z-nile/engine/board.luau:1555-1561 (the board's items take `spendRows(spendPath(...))`, `spend.md` only); c0280.md:56, :59 (the design names `spend.md`).
Evidence: main's one reader of an issue's spend rows is `spend.rowsIn(dir)` (z-nile/engine/spend.luau:245-262: "spend.md plus every spend.d file. Measured rows are appended to one TSV per writer"). Items delivered since measured spend have no `spend.md`: `z-nile/.tracker/issues/done/f0459/` and `done/c0474/` hold only `spend.d/`. c0474's `spend.d/m5-max.local-5d308521.tsv` has `2026-11-30 04:26  R0164: bind c0474  deliver  gemini-4-neon-medium`, yet `./zn who c0474` prints `2026-11-30 04:26  delivered  human:Philip Bergen (from git)  (git)` with no `worker=`. The captured outcome (c0280's Problem, and c0263's "which worker (host, CLI, model) delivered each layer") is "the worker of each delivered layer read from the ticket's spend rows". c0280 was rebased onto ca1dd5b3, which already carried measured spend (#288 to #297, c0263.md:171), so the design read a file main had stopped writing. The specs pass because their fixtures write `spend.md`.
Critique: the feature works only for items whose spend predates measured spend, so on new work it is silently absent, on both views. The tempting fix is to read `spend.d/*.tsv` next to `spend.md` in `cmd.who` and again in the board: two more readers of one format (zz-arch rule 5).
Consequences: `spend.rowsIn` raises on a `spend.md` that does not parse; `who` must keep refusing naming the file (c0280 AC5) and the board must name it once in `problems` (c0284 AC4). Rows from several writer files come in file-name order, not time order, so `provenance.workerRow` ("the newest deliver row") must choose by `when`, not position. What `costrow.readMeasured` does with a malformed TSV line has to be decided and stated (refuse like `spend.md`, or skip).
Recommendation: one function, e.g. `who.spendOf(dir)` = `who.spend(spend.rowsIn(dir))`, called by `cmd.who` and by `board.collect` for each issue (a raft still has none); `workerRow` picks the newest by `when`. New specs under `z-nile/tests/` (not the sequestered ones): an issue whose only rows are a `spend.d` deliver row with a model shows `worker=<model>` on `delivered` in `who` and on the board, identically; two writer files whose order differs from time order; a bad `spend.md` beside a good `spend.d` still refuses (who) and is named once (board).
Lesson: zz-arch/one-reader-per-format
Erred: z-design
Upstream: zz-review

### F4 [high] The board and `./zn who` cut an item's life by two different rules, so "the two views cannot disagree" fails after any compaction that edits a document it does not rename
Where: z-nile/engine/trail.luau:441-455 (`trail.cut`, used by `lifeOf` and so by the board: `since` cuts at `c.doc and cuts[c.sha] ~= nil`, every compaction commit); z-nile/engine/trail.luau:509-531 (`trail.read`, used by `who`: cuts at `c.doc and cutsId(c.sha)`, only a compaction that `trail.resets` this id, c0138's rule); z-nile/engine/boardprov.luau:69-74 (passes the unnarrowed `trail.cuts(head, dir)`); c0280.md:71 ("once c0138 is in, `read` and the board narrow `trail.cuts(head)` through c0138's `resets`/`renames` before calling `lifeOf`, which keeps one definition of a life").
Evidence: a compaction commit that rewrites a reference in an item it does not renumber (say `depends_on: [c0960]` to `[c0060]` in c0123, whose own id the map does not touch) changes c0123's document in a commit that changed the compaction map. `trail.read` keeps c0123's whole life (no reset for c0123), so `./zn who c0123` prints its idea, statuses and rafter; `lifeOf` cuts the life there, so the board shows `idea ... (from git, first add)` with `history before <sha> not followed`, and none of the earlier statuses or the rafter. Today the one compaction on the mainline (a38f91f) modifies 49 documents and every one of them is renamed by its map (checked: none of its `M`/`A` item documents has an id outside the map), and my comparison of the real board with `./zn who` for 24 items, the compaction's c0005, c0010, c0040, c0001, f0020, c0060, R0001, R0006 among them, found no difference: the defect is latent and the next compaction is the likely trigger. c0280's executor log (c0280.md:228) records why `read` did not call `lifeOf` ("Passing a narrowed cut map into lifeOf dropped that note") but not that the board then keeps the old rule; c0284's Problem quotes the user: "one shared reader of the history, so the two views cannot disagree".
Critique: a deviation that shrinks a captured outcome. The tempting fix is to narrow the map before `lifeOf`, which is exactly what lost `read`'s note (the note names a map the start commit changed even when it does not reset the id).
Consequences: one cut function with two inputs, the cut map (for the note) and a per-id reset test (for `since`), used by `read` and `lifeOf` alike. The board then needs `trail.renames(sha)` for each compaction commit: one map read per compaction commit for the whole build, which is extra git processes in c0284's AC3 trace table (board.spec:397) unless the map blobs ride the one `cat-file --batch` or the spec's matcher ignores them; that must be checked before the fix is called done, since the sequestered spec cannot change.
Recommendation: `trail.cut(commits, cuts, resets)` (or `lifeOf(commits, id, cuts, want, resets)`) where `since` uses `resets(sha)` and the note uses `cuts`; `read` passes its `cutsId`, the board builds the same predicate from `trail.renames` read once per compaction commit (through the existing batch where AC3 needs it); `read` and the board then share the code, not a copy. New spec under `z-nile/tests/`: a fixture whose compaction commit edits an unrenamed item's document, where the board's lines equal `./zn who`'s, and the renamed item is still cut with its note; run c0138's `kept`, `renamed` and `docs` specs and c0284's board.spec on the result.
Erred: zz-execute
Upstream: z-design

### F5 [medium] `cmd.who` keeps its own mapping of spend rows instead of `who.spend`, so the board and `who` read the worker through two copies
Where: z-nile/engine/main.luau:8574-8578 (the loop `table.insert(spendRows, { phase = r.phase, model = r.model })`); z-nile/engine/who.luau:173-181 (`who.spend`, "c0254 adds host and CLI here, once, for `who` and the board"); c0284.md:53, :189-190 (Implementation steps 1 and 2: "`cmd.who` calls `whoLib.spend`", the layer's one `main.luau` line).
Evidence: the c0284 layer commit (bd76936cc) does not touch `main.luau` (`git show --stat bd76936cc`), so the step was not done; nothing records it as a deviation. When c0254 adds host and CLI in `who.spend`, the board's `worker=` gains them and `who`'s does not: the disagreement c0284 exists to prevent.
Critique: small now, a guaranteed drift later. It is also the place F3's single reader goes.
Consequences: none beyond F3's.
Recommendation: `cmd.who` calls the same function the board calls (F3's `who.spendOf(dir)`, or at least `whoLib.spend(parsed.rows)`); a spec that compares the board's and `who`'s `worker=` on an item with a spend row covers both.
Lesson: zz-arch/one-reader-per-format
Erred: zz-execute
Upstream: none

### F6 [medium] zz-rules' Provenance section now holds the whole Merging paragraph twice, and its restack sentence contradicts what restack does
Where: z-nile/skills/zz-rules/SKILL.md:137.
Evidence: line 137 contains `**Merging.**` twice and the sentence "`./zn restack` rebases the layers instead of merging and stops on any conflict, a record included: resolve that one by hand in the layer, and let it unite the record, wherever the item's folder moved ..." twice. Per layer: one copy at a55e3256d, 31721fb60 and bd76936cc, two at 231db6549 (the c0282 layer's restack resolution of the same paragraph). The sentence itself is wrong from the c0263 layer on: the user's ruling R1 (c0263.md:161, "Restack unites records") and the code (restackcmd.luau:303-318: `settleRebaseStop` settles a stop that is only records and continues) make restack unite records, not stop on them; the clause "let it unite the record ... it settles every record either side changed, by the item's id" describes `sync`. The docs specs pin fragments, so they pass on a paragraph that says both.
Critique: the paragraph is the documented way through a stopped merge; a worker following it resolves a record by hand that the engine would have united. The repeated text is the defect lesson z-raft/merged-text-read-against-captures names.
Consequences: the wording of the restack stop depends on F2's ruling (left in progress per d0434, or aborted).
Recommendation: remove the second copy, keeping the Lifecycle rows text; rewrite the restack sentence: restack settles records by item id and continues; a conflict in another file, or a record it cannot unite, stops it (as F2 is ruled). Run every member's docs case and `c0115/docs`, `c0116/docs`, `c0117/docs`, `c0120/docs` on the result, and read the paragraph whole against each member's captured outcome.
Lesson: z-raft/merged-text-read-against-captures
Erred: zz-execute
Upstream: none

### F7 [medium] A non-member's spend file rides this stack: 179 rows of test time attributed to c0283, committed with an `Issue: c0283` trailer
Where: z-nile/.tracker/issues/c0283/spend.d/m5-max.local-5d308148.tsv (added by f61b9c529 "R0099: final verification log and addressed during execution", trailer `Issue: c0283 +0/-0 0.0m deliver`).
Evidence: the file has 179 rows, every one phase `test` ("1 spec" x113, "2 specs" x23, up to "224 specs"), 6,375 s of wall time, written 2026-11-26 23:12 to 2026-11-30, all after c0283 was unfolded (#676, 2026-11-26 15:05 PST). The writer `m5-max.local-5d308148` is this worktree's (the same writer as the members' spend files). c0283 is a backlog ticket outside the raft (`./zn members R0099`); origin/main already holds three spend files of other writers for it. `./zn done` would publish the file into c0283's backlog folder with the raft's binding commit.
Critique: the rows are runs made in R0099's worktree, so R0099's cost is understated and c0283's overstated by about 1.8 hours in `./zn metrics`, and the raft PR writes into an item it does not deliver. The tempting fix is to leave it ("it is only spend").
Consequences: deleting the file drops the measurement; moving it to a member changes that member's cost. Whichever is kept, the cause (why this checkout's buffer attributed spec runs to c0283 after the unfold, and why `./zn commit` folded them with an `Issue: c0283` trailer) should be found, or the next raft repeats it.
Recommendation: remove the file from the stack in a commit of its own; record the 6,375 s as R0099's (a `note` row or the members' ledger, as zz-rules allows) or drop it with a line in "Addressed during execution"; find which command named c0283 in the buffer and capture the cause as a lesson.
Erred: zz-execute
Upstream: none

### F8 [low] README labels for c0280, c0282 and c0284 still say *designed*, and one c0263 sentence marked *exists* describes writers that do not exist
Where: z-nile/README.md:150, :151, :154 (sentences), :185, :186, :188 (Roadmap rows), :149.
Evidence: R0099.md:79 makes the relabel this raft's: "each layer's executor changes its own member's sentence and Roadmap row from `*designed*` to `*exists*` in the layer that delivers it". Only c0263's were changed. README:149, now `*exists* (c0263)`, says "c0260 writes the first row and c0249 the second, through the record's small API": neither writes a row yet (c0260 is prepared elsewhere; no caller is added here, R0099.md:78).
Recommendation: flip c0280's, c0282's and c0284's sentence and Roadmap row in place (one row per id); reword README:149 so the *exists* part is the API ("the record takes `confirmed` and `ranked` rows through `./zn provenance record`") and the c0260/c0249 writers stay *designed*. Run `c0264/roadmap-unique` and `intent` directly.
Lesson: zz-execute/repick-flips-the-readme-roadmap-row
Erred: zz-execute
Upstream: none

### F9 [low] `who.fronts` never reads its child's exit status, and `who.sideTrailers` ignores a failed log: a git failure silently empties the statuses and the merge actor
Where: z-nile/engine/who.luau:67-96 (`process.create` with no `child:status()`), :116-124 (`if r.ok then r.stdout else ""`).
Evidence: if `git cat-file --batch` fails (a missing object, a bad `cwd`), the loop reads nothing and `fronts` is `{}`: `select` then derives no status change and no rafter, and `who` prints a shorter history with exit 0; the board shows it too. The other `process.create` callers in the engine (livecall.luau:156, runner.luau:293) read `child:status()`.
Recommendation: after the read, `child:status()`; on a failure `who` refuses naming the command and the board names it in `problems`; the same for `sideTrailers`. A case where the batch fails (a fixture with a pruned object) shows the refusal.
Lesson: zz-arch/child-exit-status-counts
Erred: zz-execute
Upstream: none

### F10 [low] Comments that say the opposite of the code
Where: z-nile/engine/boardprov.luau:5-7 ("one `git log -1` per distinct merge commit ... E9: 5.2 s when each item was read alone": the second parents are one batched `git log --no-walk --stdin`), :88-89 ("nil (no git, a shallow clone: the board's `history` is false)": a shallow clone is read, board.luau:1566 `history.atTop`); z-nile/engine/main.luau:462-465 (the comment for `lifecycle.append` sits above `lifecycle.check`); z-nile/engine/provenance.luau:41 ("what `./zn record` may publish": the command is `./zn provenance record`, `./zn record` is measured cost).
Recommendation: correct the four comments.
Erred: zz-execute
Upstream: none

### F11 [low] Layer hygiene: the bottom layer is not format-clean on its own, two layers have no build log, and the restack logs say "no conflict" where a sequestered spec changed
Where: c0263.md:262 and R0099.md:159 (an over-long `main.luau` line of the c0263 layer formatted on the c0282 layer); c0284.md:195-200 and c0282.md:210-223 (no executor entry for the layer's build, only the restack); c0263.md:262 ("Restacked clean, no conflict", "Deviations: none") against F2.
Evidence: by the worker's own account `stylua --check` fails on layers 1 to 3 as committed; each layer is its own pull request (zz-rules, one layer per ticket), so layers 1 to 3 are red on the static gate as they stand.
Recommendation: on the restack F1 and F2 force anyway, format the line in the layer that introduced it; add each layer's build log (commands, results, deviations, including the sequestered edits of F2 until they are ruled).
Erred: zz-execute
Upstream: none

## Correctness
`./zn check` per member, run one after another in this worktree on 2026-11-30: c0263 8/8, c0280 8/8, c0284 6/6, c0282 7/7, all PASS (as the worker recorded). With F2 that proves the edited specs, not the approved ones, and with F3 and F4 it proves fixtures that hold neither measured spend nor a non-resetting compaction. Code read against edge cases, beyond the findings: `mergeRef` (refusals first, a hand merge finished, `--no-commit`, settle by id, writes through the index, abort in `pcall`) matches c0263 Behaviour 5; `settleRebaseStop` returns false when nothing is unmerged, so restack's settle loop cannot spin; `setStatus` builds the `unblocked` row inside the publish builder, so any refusal it returns publishes no row (the contract with the heartbeat raft holds); `done` reads the actor and checks every member's record before anything moves and rolls back a failed append; the rafting gate reads records untrimmed; the moved `require("./reap")` covers every use of `reapLib` (all inside `reapRun`, main.luau:9216-9425); `store.frontOf` (guess G1) is byte-for-byte the reader c0280 needed, and no spec names `parseFront`.

## Sequestration
Fails: F2. The four added `acceptance/watch.txt` files are `./zn finish`'s output.

## Weak tests
The pure cases are strong (mutation-tested in prep). The gaps the findings name: no case with measured spend rows (F3), no case of a compaction that edits an unrenamed document (F4), no case of a failed history read (F9). c0263's restack cases now assert "as it was" only after `--abort` (F2).

## Design adherence
F2, F3, F4, F5; G1 (`store.frontOf`) is a sound, recorded build guess.

## Architecture rules
One reader per format: F3, F5. Pure over texts: `provenance.luau` and `boardprov.bucket` are pure; adapters are thin. New loops are listed in `tests/lib/loops.luau`. `main.luau` adds one top-level local (`lifecycle`) and frees one (`reapLib`).

## Performance
The board adds five git processes per build (measured in prep: +0.7 s on the real tree); `who.fronts` streams stdin, so the 128 KB `process.exec` deadlock (lesson zz-arch/process-exec-stdin-over-128k-deadlocks) is avoided; `who.sideTrailers` still uses `process.exec` stdin, one 41-byte key per merge, so it reaches that limit at about 3,000 merges on the mainline, as the raft document says. No per-frame or per-item process.

## Repository safety
No spec, `check.sh` or script in the diff writes outside a `.cache` fixture: the raft's RC4/RC5 write `$ZN_ROOT/.cache/r0099-rc4|rc5`, the members' checks run `tests/run` and read-only `./zn audit`/`lessons --check`; no fence, hook or guard file changed; the engine's new git writes (`mergeRef`, `settleRebaseStop`, `settleRemapRecords`) are command behaviour in the user's own worktree and are exercised by specs in fixtures only.

## Ruling line
The diff adds no `shipped:` or `Ruled (user, …), shipped: no` line (the matches are test-case names inside `results.txt`).

## Bounded commands
No `nohup`, `setsid` or bare `lune run` in any `check.sh`; the restack loop ends when the rebase ends or a stop is not only records; the `cat-file` child ends when its stdin closes. My own probes ran through `./zn run --time`.

## Overrides
c0282's `Overrides:` names `c0053/commands-prep.spec`, the one promoted spec the diff changes, by the one hunk its design gives (three files, the record named). c0263, c0280 and c0284 say `Overrides: none` and change no promoted spec.

## Designs without a passing design review
Every member's last design review says `Verdict: changes`, answered once under the one-round rule of the time (c0263 after thirteen rounds and the user's "Round 6 with the fixes"). I judged each design with Design mode's checks against the diff: the holes are F3 (c0280 read a file main had stopped writing) and F4 (c0280/c0284 left the c0138 narrowing unrun, E9); c0263's restack contract went stale on main after its prep (F2). None of the four is a short note, and none needs more than the review it had once F1 and F2 send c0263 and c0282 back through a re-prep, so I raise no level.

## Not checked
- `z-nile/check.sh --affected` (the gate) and RC0, RC3 and RC5 of the raft's `check.sh` (RC4's board build ran: it built, with `"provenance"` keys); the full gate (forbidden by the brief).
- The cause of F7's attribution (which command put c0283 in the measure buffer).
- `./zn trace R0099 --check` printed `ok: R0099` against origin/main 6179c5bb1. While the member checks ran, origin/main moved three tracker commits (to e9f05d123, "tracker: f0475 preparing"), and the same command now reports the table stale ("R0099/1/c0263 is not stacked on the layer below") and every check.sh cell "did not run green for this stack". That is the stack falling behind main, not a gap in the table; the restack that F1 and F2 force anyway re-stamps it.

## Judged criteria (final mode)
- JC1: pass. No member has a Judged criterion (c0263, c0280, c0284 and c0282 each say "none" under Judged and Observed); there is nothing to rule on.

Verdict: changes
