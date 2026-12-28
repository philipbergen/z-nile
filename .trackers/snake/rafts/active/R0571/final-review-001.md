# Review 001: R0571 (final mode)
Inputs: 8abeac5beb (HEAD, trace-001 skeleton) / 3af4a785c0 (c0826 implementation), `git diff origin/main...HEAD`, `.trackers/snake/rafts/active/R0571/R0571.md`, `.trackers/snake/issues/active/c0826/c0826.md`, `guesses.md`, `decisions.md`, `explainer.html`, `check.sh`, `acceptance/{arena-allowed,bogus-rejected}.spec.luau`, `snake/tests/acceptance/f0213/adapters.spec.luau`

### F1 [high] Stale explainer.html contract hash blocks `./zn approve c0826`
Where: `.trackers/snake/issues/active/c0826/explainer.html:5`
Evidence: Running `./zn explain c0826` exits 1 with `- .trackers/snake/issues/active/c0826/explainer.html: explains contract 4bcfefa1fa6f, not 55316dfbc5a4`. Running `./zn approve --check c0826` exits 1 with `c0826 has no approval; approving first needs the issue's explainer page (zn explain c0826).`
Critique: During build, the author recorded guess `G1` in `guesses.md` and adapted `acceptance/arena-allowed.spec.luau` and `acceptance/bogus-rejected.spec.luau` to pass `./zn promote-check R0571`. Those edits changed `c0826`'s contract hash from `4bcfefa1fa6f` to `55316dfbc5a4`, but `explainer.html` was not refreshed. Because `G1` and the acceptance adaptations require human approval before `R0571` can land, and `z-nile/go/internal/cmd/approve/page.go:108-115` fails closed when `explainer.Check` reports a contract mismatch, `./zn approve c0826` will refuse to record approval. The author might be tempted to update only `<meta name="zn-contract">` on line 5 while leaving the stale `4bcfefa1fa6f` text in the header pill (line 294) and footer (line 424).
Consequences: Updating `explainer.html` is permitted as a post-finish issue file (`guardutil.IsPostFinishPath`), so refreshing it does not invalidate the trace commit or touch any sequestered files. Updating both the meta tag and the visible hash references keeps the page consistent for the human during `./zn approve c0826`.
Recommendation: Update `.trackers/snake/issues/active/c0826/explainer.html` so `<meta name="zn-contract">` (line 5) carries the current contract hash `55316dfbc5a417795c5bc7f83f706d825d95919f0cb7d6136bc85132d6efdd84` and the visible contract references on lines 294 and 424 match `55316dfbc5a4`, then run `./zn explain c0826` and confirm exit 0.
Erred: zz-execute
Upstream: z-design

## Acceptance audit
Acceptance audit: c0826 pass — acceptance/arena-allowed.spec.luau: minimal 2-line fixture/typecheck adaptation (string-split `@self` require inside embedded stub and `(pcall :: any)` for `luau-lsp`); AC1 invariants and assertions unchanged.
Acceptance audit: c0826 pass — acceptance/bogus-rejected.spec.luau: minimal 2-line fixture/typecheck adaptation (string-split `@self` require inside embedded stub and `(pcall :: any)` for `luau-lsp`); AC2 invariants and assertions unchanged.

## Code checks summary
- **Correctness**: Verified `snake/tests/acceptance/f0213/adapters.spec.luau` diff removes only the `mode = "arena"` throw block (former lines 645-658) and updates line 623 (`bogus/arena modes` -> `bogus mode`), keeping the `mode = "bogus"` throw block and `#admitFns == 0` check intact (lines 630-642). Independently ran `./zn check c0826` (pass), `./zn promote-check R0571` (`12 passed, 0 failed, promote-check OK`), and `cd snake && lune run tests/run -- tests/acceptance/f0213/adapters.spec.luau ../.trackers/snake/issues/active/c0826/acceptance/arena-allowed.spec.luau ../.trackers/snake/issues/active/c0826/acceptance/bogus-rejected.spec.luau` (`8 passed, 0 failed`). Checked macOS kzone meter (`5,043,794`, above 5M warn threshold), so per `gate-runs-leak-kernel-memory.md` ran changed specs directly rather than an extra redundant full gate; builder's `c0826.md` Verification log records `./z-nile/check.sh --affected` exit 0 (68.3s).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD -- ...` lists `M acceptance/arena-allowed.spec.luau`, `M acceptance/bogus-rejected.spec.luau` (both covered by `G1` in `guesses.md` and audited as `pass` above), and `A acceptance/watch.txt` (tool-generated watch list excluded from sequestration checks in `plumbing.go:97`). `check.sh` and `Overrides:` are untouched.
- **Weak tests**: Both acceptance specs run the real `tests/acceptance/f0213/adapters.spec.luau` against synthetic `Server.start` stubs, assert unique `"server entry"` case discovery, and check positive (`mode="arena"` accepted) and negative (`mode="bogus"` throws with `"expected function to throw"`) behavior without wall-clock, randomness, or line-number pinning.
- **Design adherence**: Matches `c0826.md` Design line for line; the `G1` fixture adaptation is recorded in `guesses.md` and `c0826.md` Verification log.
- **Architecture rules**: Zero production files (`snake/src/`) changed; `snake/architecture.md` untouched; `promote-check` passed `tests/meta/architecture.spec.luau`.
- **Performance**: Test-only 15-line deletion; all 3 specs run in ~0.1s each.
- **Repository safety**: All specs are read-only (`fs.readFile` + `place.load()`); no writes outside `.cache`, no git/subprocess calls, no guard changes.
- **Everything in the first round**: Full diff, acceptance specs, `c0826.md` design (no prior `design-review-NNN.md`), and `explainer.html` audited; F1 is the only blocking issue.
- **Lessons**: Checked `./zn lessons --for R0571 --diff --mode final --when build --full`; no lesson repeated. `lessons_harvest` is `"suspended"` in `origin/main:z-nile/settings.toml`. `c0826` is a planned override chore for upcoming `f0212` (not a rework of a `f0213` defect).
- **Ruling line**: None added in diff.
- **Bounded commands**: Prep probe E1 ran under `./zn run --time 60` in a `./zn tmp new` directory; no unbounded commands in diff.
- **Regressions & Overrides**: `Overrides: snake/tests/acceptance/f0213/adapters.spec.luau (c0826)` matches `./zn affected` and the diff; `c0826` is itself a chore.
- **Mutants**: `[gate] mutants = "suspended"` in `origin/main:z-nile/settings.toml`; `c0826.md` still records R1-R3 behavioural rules and `Mutants: mutants.md`.
- **Comprehension goldfish / Evidence verification / Code simplification**: Diff satisfies the exact captured Problem (`./zn capture c0826`), Verification log claims are backed by observed command outputs, and the 1-line edit + 15-line deletion is minimal.
- **Avoid list / Taste**: No `## Avoid / Tried & rejected` entries apply; no `taste.md` violations.
- **Unreviewed design check (`c0826`, `risk: normal`)**: Design mode items 0-17 pass (scope fidelity, Producer/Consumer/Lifecycle Matrix, E1 stub-fixture sanity check, Overrides, black-box acceptance specs) except item 13 (`explainer.html`, raised as F1). `risk: normal` is appropriate; no level raise needed.
- **Trace**: Filled `/Users/philipbergen/code/pickman/.cache/dispatch/R0571/zz-review-final-R0571-1/trace.md` and verified `./zn trace R0571 --check --file ...` (`ok: R0571`).

## Judged criteria (final mode)
- None (`c0826.md` lists `None.` under `### Judged`).

Verdict: changes
