# Review 001: R0559 (final mode)
Inputs: commit ac5adeef81c2b58448e1220588ff753a301f2851 (HEAD f670bb526c with trace skeleton), `git diff origin/main...HEAD`, `.trackers/z-nile/rafts/active/R0559/R0559.md`, `.trackers/z-nile/issues/active/f0562/{f0562.md,guesses.md,check.sh,explainer.html,acceptance/*}`, `taste.md`, `z-nile/settings.toml`.

### F1 [high] `f0562`'s own `explainer.html` is stale (`ab589f3468ab`, not `80a032f98ad8`)
Where: `.trackers/z-nile/issues/active/f0562/explainer.html`
Evidence: Running `./zn explain f0562` on `ac5adeef81` fails with:
`- .trackers/z-nile/issues/active/f0562/explainer.html: explains contract ab589f3468ab, not 80a032f98ad8`.
Adding build guesses `G7`–`G16` to `.trackers/z-nile/issues/active/f0562/guesses.md` and adapting `acceptance/app-explainer-staged.test.mjs` and `acceptance/web_approve_explainer_autoland_test.go` changed `f0562`'s contract hash to `80a032f98ad813dc578fe9eb62bad982379e370cebcfc74fcac6cd85150fe8b4`, leaving `explainer.html` pinned to the pre-build hash `ab589f3468ab`.
Critique: Both CLI `./zn approve f0562` and web `POST /api/approve` fail closed with exit `3` / HTTP `409` on a stale `explainer.html`, so the owner cannot approve `f0562` or land `R0559` as built. A tempted fix is to only bump `<meta name="zn-contract">` without first correcting `G16` (F4) and verifying the page still accurately reflects the final contract.
Consequences: Updating `guesses.md` (F4) changes the contract hash again, so `guesses.md` must be finalized first; updating `explainer.html` itself does not change the contract hash.
Recommendation: After fixing `G16` in `guesses.md` (F4), update `.trackers/z-nile/issues/active/f0562/explainer.html` so `<meta name="zn-contract">` matches the final contract hash and verify `./zn explain f0562` exits `0` with zero problems.
Erred: zz-execute
Upstream: none

### F2 [medium] `trackerindex.evalWorktreeStaged` hardcodes `GateAffected` and checks only `git status --porcelain`, diverging from `deliveryutil.ReadStagedStatus` and `approve --owner-apply`
Where: `z-nile/go/internal/trackerindex/index.go:2384-2412`
Evidence: `evalWorktreeStaged` calls `stageproof.EvaluateStatus(string(rawBytes), true, raftID, curTree, mainSHA, stageproof.GateAffected, clean, notReadyWhy)` where `clean` is only `git status --porcelain == ""`. By contrast, `deliveryutil.ReadStagedStatus` (`z-nile/go/internal/cmd/deliveryutil/staged.go:84-87`) and `approve.c.here` (`z-nile/go/internal/cmd/approve/approve.go:354-357`) use `deliveryutil.EffectiveDoneGate(e.Environ, prof)` and all 9 non-approval preconditions in `nonApprovalReadyOf(CollectLandFact(...))` (`Active`, `!HasOpenRework`, `!StackHeld`, `CleanTree`, `OnTopLayer`, `ReviewOK`, `TraceOK`, `LayersFinished`, `!OnUnlanded`). On a clean active raft worktree with a valid `staged.md` that has open rework, an unresolved final review, unfinished layers, is not on the top layer, or runs under a work profile requiring `gate: full`, warm unscoped `GET /api/approvals` (served via `h.Index.ApprovalsJSON` at `z-nile/go/internal/web/approvals.go:315`) returns `staged: { state: "staged", ready: true }`, causing God View to render `"Staged · auto-lands on final approval"` and `"Approve & land"` even though `POST /api/approve` will refuse to auto-land (`landed: false`).
Critique: Warm `GET /api/approvals` is the primary path for God View, so reporting `ready: true` when non-approval `done` preconditions or the required gate mode do not hold violates behavioural rules R2 and R5. A tempted fix is importing `znile/internal/cmd/deliveryutil` or `znile/internal/cmd/approve` from `trackerindex`, which violates AC1's architectural boundary (`trackerindex` must never import `znile/internal/cmd/*`).
Consequences: Checking effective gate mode and non-approval preconditions in `trackerindex` must use only pure packages (`internal/stageproof`, `internal/workprofile`, `internal/trackerfmt`, `internal/gitx`) and snapshot state already loaded by `trackerindex`, keeping warm `/api/approvals` fast and `internal/cmd`-free.
Recommendation: In `evalWorktreeStaged` (`z-nile/go/internal/trackerindex/index.go`), compute the required gate mode from `idx.cfg.Env` / `workprofile.FromEnv` (matching `EffectiveDoneGate`) instead of hardcoding `stageproof.GateAffected`, and evaluate non-approval readiness (open rework on raft members, resolved final review, top-layer branch match, clean tree) rather than `clean` alone; add unit tests in `z-nile/go/internal/trackerindex` covering (a) a staged worktree with open rework or unresolved review returning `state: "staged", ready: false`, and (b) a `gate: affected` proof under a `full` gate profile returning `state: "stale", ready: false`.
Erred: zz-execute
Upstream: z-design

### F3 [low] Dead `<!--` comment branch and attribute entity double-escaping in `LiveApp.sanitizeSvg`
Where: `z-nile/app/live.js:3158,3182-3187,3238`
Evidence: Line 3158 returns `""` whenever `s.includes("<!") || s.includes("<?")`, making the comment-skipping block `if (s.startsWith("<!--", lt))` at lines 3182–3187 unreachable dead code. At line 3238, `svgEsc(aVal)` escapes `&` in attribute values that Go's `explainer.SanitizeSVG` already XML-escaped (e.g. `aria-label="A &amp; B"` is re-serialized as `aria-label="A &amp;amp; B"`).
Critique: Neither causes an XSS bypass (both fail safe), but unreachable dead code and double-escaped `&amp;` in SVG attributes reduce clarity and corrupt text in `aria-label` attributes.
Consequences: Removing the dead `<!--` branch keeps the fail-closed check explicit; avoiding double-escaping of standard XML entities (`&amp;`, `&lt;`, `&gt;`, `&quot;`) in `svgEsc` preserves entity-smuggling protection because `aVal` is already validated against `SVG_BAD_SCHEME_RE` and `SVG_URL_CALL_RE`.
Recommendation: Remove the unreachable `if (s.startsWith("<!--", lt))` block in `LiveApp.sanitizeSvg` and prevent double-escaping already-escaped `&amp;` entities in attribute values.
Erred: zz-execute
Upstream: none

### F4 [low] `G16` in `guesses.md` does not match the committed adaptation in `acceptance/web_approve_explainer_autoland_test.go`
Where: `.trackers/z-nile/issues/active/f0562/guesses.md:17` vs `.trackers/z-nile/issues/active/f0562/acceptance/web_approve_explainer_autoland_test.go:116-117,127,552-553`
Evidence: `G16` states `Chose: Strip HOME and set HOME=tmp (and owner_home=tmp) in fxEnvAC2/dialReqAC2`, whereas `handoff.md` notes that `HOME=tmp` timed out and was replaced with `PICKMAN_TEST_FENCE=tmp`, which is what the diff actually sets alongside raising `runCmdAC2`'s timeout from `60s` to `120s`.
Critique: The owner reviews and approves `guesses.md`; recording a reverted attempt instead of the actual committed fixture adaptation misrepresents the adaptation.
Consequences: Editing `guesses.md` updates `f0562`'s contract hash, so it must be done before updating `explainer.html` for F1.
Recommendation: Update `G16` in `.trackers/z-nile/issues/active/f0562/guesses.md` to record `PICKMAN_TEST_FENCE=tmp` and the `120s` `runCmdAC2` timeout accurately, then update `explainer.html` (F1) to match the resulting contract hash.
Erred: zz-execute
Upstream: none

## Code checks summary
- **Correctness**: Pure `internal/explainer/extract.go` and `internal/stageproof/status.go`, `deliveryutil/staged.go`, `approve/{owner,approve,plumbing,gather,land,walk}.go`, `livefacts/approvalfacts.go`, `web/{approvals,actions}.go`, `livecmd/engine.go`, and `z-nile/app/{index.html,live.js}` pass Go unit tests (all 8 packages), AC3 Node test, and `TestLiveSpecsWatchEveryGoSource`; two defects found: stale `f0562/explainer.html` (F1) and `trackerindex.evalWorktreeStaged` readiness/gate divergence (F2).
- **Sequestration**: `git diff --find-renames=100% --name-status origin/main...HEAD` on sequestered paths shows `M` on `acceptance/app-explainer-staged.test.mjs`, `M` on `acceptance/web_approve_explainer_autoland_test.go`, and `A` on `acceptance/watch.txt` (generated by `zn finish`, exempt per `approve/plumbing.go:86`). `check.sh` and `Overrides:` are untouched.
Acceptance audit: f0562 pass — acceptance/app-explainer-staged.test.mjs: minimal HTML5 text-node escaping adaptation (`escText`) for DOM harness serialization; zero acceptance invariants weakened (`G7`).
Acceptance audit: f0562 pass — acceptance/web_approve_explainer_autoland_test.go: minimal fixture/environment adaptations (`--repo-root` flag, `stateDir/socket` pointer, `risk: easy` for `zn ready`, `PICKMAN_PREFLIGHT=0`/`PICKMAN_TEST_FENCE`/`PICKMAN_FENCE_SPECS=1` for throwaway fixture, `AC2`/`AC3` `none` trace rows, `120s` timeout); zero acceptance invariants weakened (`G8`–`G16`; `G16` wording noted in F4).
- **Weak tests**: Unit tests in `internal/explainer/extract_test.go` and `internal/stageproof/stageproof_test.go` cover positive and hostile/negative cases; `internal/trackerindex` lacks unit coverage for non-approval readiness and non-default gate modes in `evalWorktreeStaged` (F2).
- **Design adherence**: Matches `f0562.md` Design and 2026-12-15 Scope decision except for F1 and F2.
- **Architecture rules**: `z-nile/go` stays stdlib-only, `internal/explainer` and `internal/stageproof` stay pure (zero `os`/`os/exec`/`internal/cmd`), `trackerindex`/`web`/`livecmd` import zero `internal/cmd/*`, `z-nile/app/index.html` deletes both mock blocks paired with install-time live registration in `z-nile/app/live.js`.
- **Performance**: O(waiting tickets) explainer reads and O(waiting active rafts) staged reads; 64 KiB SVG cap enforced in Go and JS.
- **Repository safety**: Zero writes outside `.cache` fixtures, zero weakened guards, zero signal/kill calls, zero `os.Chdir`.
- **Lessons / Mutants**: `[gate] mutants = "suspended"` and `lessons_harvest = "suspended"` on `origin/main:z-nile/settings.toml`.
- **Ruling line / Bounded commands / Overrides / Avoid list / Taste**: No ruling lines added; no unbounded commands; zero promoted acceptance specs edited (`Overrides: z-nile/tests/acceptance/f0630/godview.test.mjs (c0780)` already in `done/`); no avoided approaches; honors `taste.md` (Go stdlib only, single God View, zero purple).
- **Design check (no prior design-review-NNN.md)**: Scope matches `./zn capture f0562` plus the 2026-12-15 Scope decision; `risk: normal` is appropriate (no `Level:` raise needed).

## Judged criteria (final mode)
- none (f0562 defines Checked AC1–AC4 and Observed OC1; `### Judged` is `none`).

Verdict: changes
