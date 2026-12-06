# Review NNN: R0206 (final mode)
Inputs: HEAD 2009fd161 (top layer finished at 8d69f844c, `R0206/1/f0207`), `git diff origin/main...HEAD` after `./zn sync --fetch`, `R0206.md`, `f0207.md`, `f0207/check.sh`, `f0207/acceptance/{timer,server,client}.spec.luau`, `f0207/guesses.md`, `design-review-001.md`/`002.md`, `./zn capture f0207`, `trace.md`.

Model: claude-opus-5-5 (`./zn model final-review --for R0206`: the builder's model is a guess, claude-sonnet-5-5, so same-model is not reported).

## Trace
`trace.md` was filled by the earlier attempt and committed in 2009fd161. I checked every row against the code at 8d69f844c (the source files are unchanged since then). The cited lines are right: `Card.countdown` :71, `remaining` :82, `at` :101, `due` :113, `badge` :134, `states` :166, `parse` :186, `answer` :212; `Cards.luau` `send` :50 and `read` :68; `CarouselView.luau` state :31-34, `Timer` :135, `drawBadge` :152, `RenderStepped` :251. Each test cell names a case title that sits whole on the cited line. The rows that are not claims (P3, the "What should happen:" lead-in, and AC5, Judged "None.") and the Observed row (AC6/OC1) say in words that they are vacuous or a proxy not yet run (lessons zz-review/trace-cells-say-when-vacuous and trace-cells-cite-their-own-proof). I tried pointing P3's and AC5's cells at the doc lines alone (`f0207.md:24`, `:238`). `./zn trace --check` refuses that ("is not a spec or check.sh of ticket f0207", "was not changed by this stack"), so the labelled citations are the only form it accepts, and I left them. `./zn trace R0206 --check`: `ok: R0206`. Nothing in the diff is unaccounted for: the three source files are in `## Source files`, and the rest is tracker bookkeeping (results, spend, the `./zn finish`-generated `watch.txt`, verification log).

## Code checks
- **Correctness**: I ran `./zn check f0207` (AC1–AC4 PASS, 4/4) and `z-nile/check.sh --affected` (GATE PASSED, portal 133 passed / 0 failed across the f0205 promoted specs and the Card and Carousel units). The affected selector does not pick f0208's promoted specs, which consume the same `Remotes.Cards` payload, so I ran them by hand with `tests/meta/architecture.spec.luau`: 155 passed, 0 failed. I also traced the edge cases by hand:
  - **The re-ask at expiry**: the server sends `wait = nextFree - os.time()` with whole-second `os.time()`, so the client reaches 0 no earlier than `nextFree + latency` in real time. The server's `send` then evaluates `Card.due` at `os.time() >= nextFree` and answers `free = true` at once. The "1 s short" path (anchor reset, `refreshed` reset, one more re-ask) is therefore reachable only through clock drift, it is bounded, and `client.spec` :380 covers it.
  - **Many games expiring on the same frame**: they are coalesced into one `FireServer`, and `refreshed` stops a repeat ask on every later frame.
  - **Scroll or resize mid-countdown**: `draw` evaluates at `os.clock()` through `drawBadge`, so the countdown neither reverts nor un-flips (M17, `client.spec` :416).
  - **Store down or busy**: a first busy keeps `nextFree`. A second busy or a down read clears it, giving the sale with no timer (G2).
  - **Unpublished games**: never read (`read` returns early), and `states` and `parse` strip `wait`.
  - **A malformed `wait`**: `parse` drops that one title.
  - **`PaidPlay.status`**: it gives `nextFree = r.free + FREE_SECONDS` exactly when `free == false` with a real `os.time()`, so `Card.answer`'s `whole(nextFree)` holds.
  - **Server authority**: the server is unchanged. `Plays.luau` still decides on its own `Wallet.read` and `PaidPlay.status`, and the client's flip is cosmetic.

  I found no defect.
- **Sequestration**: the three-dot name-status diff lists only `A .trackers/portal/issues/active/f0207/acceptance/watch.txt`. That is the watch map `./zn finish` writes (zz-test, Capture; lesson zz-review/finish-watch-is-generated), not a spec or `check.sh` change. No `check.sh` or spec under `acceptance/` changed. No check here judges sequestered files against a prep commit, so no `Prep reference:` is recorded.
- **Weak tests**: the unit spec (`portal/tests/unit/Card/card.spec.luau`, 8 cases) asserts on public results with negative cases (non-finite and non-positive countdowns, clock anomalies, `nil` and unpublished states, `wait = 0` dropped by `parse`). It needs no wall clock or randomness. The acceptance specs drive a fake `os.clock`/`os.time` and assert the visible text, the label sizes and the count of `FireServer` calls. A stub cannot pass them, and prep killed 17/17 mutants on them.
- **Design adherence**: the code follows the Design's signatures, its server flow (steps 1–2) and its client flow (steps 1–7) line for line. That includes `words.nextFree or DEFAULT_NEXT_FREE`, `BADGE_SPLIT` resizing in `drawBadge`, `lastShown` primed on each answer, and the coalesced re-ask. The Verification log records "Deviations: none", which holds. No outcome of the Problem is dropped or shrunk.
- **Architecture rules**: `Logic/Card` stays a leaf with no requires and no engine references (`architecture.spec` passes), and both adapters only translate. `DEFAULT_NEXT_FREE` is built as `"Next free " .. string.lower("GAME") .. " in"` so the raw-text engine scan does not see the lowercase word. The design chose this (E3), the design review accepted it, it does not weaken the guard, and a comment explains it. That makes it a taste call, not a bent rule, and I raise no finding.
- **Performance**: per `RenderStepped`, the new work is one pass over the 4 titles with `Card.remaining` (pure arithmetic, no allocation). `drawBadge` (one small table from `Card.at`, plus GUI writes) runs at most once per displayed second per ticking card. The server sends no per-second remote events, and each payload gains one integer per waiting title.
- **Repository safety**: the diff adds no script or `check.sh` and touches no guard (`tests/lib/fence.luau`, `z-nile/lib/fence.sh`, `git-hooks/`, `ac.sh`, `repo-fence.spec`). The specs it runs use stub engines in memory. Prep's `experiments/mutants.py` (not part of this diff) clones into a `tempfile` directory, never the repository. I checked the "Caught only by review" list and nothing in the stack writes outside a fixture.
- **Everything in the first round**: I judged the whole diff. Nothing is held back.
- **Lessons**: I searched with `./zn lessons` (final review, trace, countdown, os.clock, badge, architecture.spec, watch). The stack repeats no lesson's defect. Lesson pickman-test/readable-text-has-a-number is met by `timer.spec` :199, and pickman-arch/timers-read-live-state is met because `RenderStepped` reads the live `states`. The harvest's three design-review lessons are existing lesson ids, not restated findings.
- **Ruling line**: the diff adds no `shipped:` and no `Ruled (user, …)` line.
- **Bounded commands**: no script, spec or step in the diff starts an unbounded process. The only bare `lune run` in the diff is the spec runner, quoted in the Verification log. Prep's mutation run is recorded under `./zn run --time 240`.
- **Overrides**: `Overrides: none` holds. The diff changes no promoted spec, and every promoted spec at risk is green on this head: f0205 (card, carousel, client, games, place, server), f0208 (client, invites, pairing, place, play, server) and `tests/meta/architecture.spec.luau`.
- **Mutants**: f0207 carries a `### Rules and mutants` table, not `Mutants: mutants.md`. All 17 rows are `run` (17/17 killed in prep, recorded in Unknowns & experiments), every behavioural rule of the Design has a row, and the delivered code matches the prototype's rules. I found no plausible missing mutant. Dropping `status.nextFree` in `read`, or using `r.free` instead of `Card.due` in `send`, both fail `server.spec` :223.

## Designs nobody reviewed
None. f0207 is `risk: normal` with a passing `design-review-002.md` (approve). Its scope matches `./zn capture f0207`: Problem and Non-goals are verbatim, and the one outcome ("counts down … flips to FREE GAME READY") has AC1–AC3 and OC1. It needs no higher level.

## Judged criteria (final mode)
- None: f0207's Judged list is "None.". OC1 (the Studio playtest) is Observed, and a person has not yet run it. The `client.spec`/`server.spec` cases in the trace are proxies for it, not the run itself.

## Findings
None.

Verdict: approve
