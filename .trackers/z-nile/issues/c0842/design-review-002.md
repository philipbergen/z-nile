# Review 002: c0842 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0842` (`base_sha` `c9e84448fcd4f8593abd2c30005deab10a0e251f`, `origin/main` `a13e5d08f91a`, `design-review-001.md`, `design-refute-001.md`, `c0842.md`, `check.sh`, `acceptance/remove_god_wording_test.go`, `decisions.md`, `guesses.md`, `harvest.md`, `explainer.html`), `z-nile/app/{index.html,live.js}`, `.trackers/z-nile/tributaries.toml`, `z-nile/tests/tooling/app-page-harness.js`, `z-nile/tests/acceptance/f0563/godview-ideas.test.mjs`, active `f0432`/`f0446` acceptance folders

Round 1 disposition (delta-only check):
- `design-review-001` F1: accepted (`f0432`/`f0446` three promoted specs added to `Overrides:`, `Touched modules`, and `explainer.html`; `f0563` dropped from `depends_on` and `f0563/godview-ideas.test.mjs` confirmed compatible via `#/god` redirect; unsupported `done/f0578/check.sh` removed; `c0780/godview_narrow_test.go` `wantC` added to step 4; `f0843`/`d0426` `#/god` mounts documented; all 29 `Overrides:` and 36 `Touched modules` match 1:1).
- `design-review-001` F2: design redirect/token-guard/clearDrawerRoute fixes accepted, **except** the newly added `hTok` `fetch` stub in `acceptance/remove_god_wording_test.go` crashes against real `z-nile/app/live.js` (raised as F1 below).
- `design-review-001` F3: accepted (recomputed staged `trackerfmt.HashContract` is `8577faeffac12358ba0dc265161b53392c22561ec7927e42670f6a5b5274afe0`, exact match with `explainer.html` meta/hero/footer, all 36 `Touched modules` present, zero `zn-fill` tags outside HTML comments; note `explainer.html` must be re-hashed after fixing F2 below).
- `design-review-001` F4: accepted (`.trackers/z-nile/tributaries.toml:30` added to `Design`, `Touched modules`, `Implementation steps`, `explainer.html`, and `TestAC1_NoGodWordingExceptSingleRouterAlias`).
- `design-review-001` F5: `guesses.md` (`G1`–`G3`) and `decisions.md` (`Ref: G1`–`G3`) and `R1`–`R4` cleanup accepted, **except** the newly added `elk.bundled.js` diff check in `check.sh` compares directly against `origin/main` instead of the branch's merge-base (raised as F2 below). `harvest.md` matches `design-review-001.md` step lines cleanly.

### F1 [high] Newly added `TestAC2_PlanRouteAndGodRedirect` `hTok` `fetch` stub crashes real `z-nile/app/live.js` with an uncaught `TypeError`
Where: `.trackers/z-nile/issues/c0842/acceptance/remove_god_wording_test.go:199-209` (added in Round 1's fix for F2)
Evidence:
- Lines 203–206 stub `fetch` for `hTok` as:
  ```js
  fetch: (url, opts) => {
    if (opts && opts.headers) seenHeaders.push(opts.headers);
    return Promise.resolve({ ok: true, status: 200, json: async () => ({}) });
  },
  ```
- Running this exact `H.loadPage` setup against the real `z-nile/app/index.html` + `z-nile/app/live.js` crashes Node 22 with exit code 1 before any assertion in the `hTok` loop runs:
  ```
  live.js:4694
        const n = LIVE.state.workers.filter(w => w.state === "working").length;
                                     ^
  TypeError: Cannot read properties of undefined (reading 'filter')
      at g.liveText (live.js:4694:36)
      at updateLive (index.html#script10:38:85)
      at live.js:7850:9
  ```
- `live.js:7839` (`refresh()`) fetches `/api/state`, assigns the `{}` stub body to `LIVE.state` (`workers === undefined`), and then `live.js:7850` (in the `.then()` after `.catch()`) calls `updateLive()` -> `g.liveText()` at `live.js:4694`, causing an uncaught rejection. In addition, `live.js:5861-5862` and `live.js:5932-5933` call `r.headers.get("ETag")` and `r.text()` on `/api/themes`, `/api/units`, `/api/approvals`, and `/api/queue`, both of which are missing from the stub response.
- `E2` did not catch this because it ran only against a synthetic stub in `.cache/.tmp/c0842-stub2` rather than the real `live.js`.
- Probed against real `z-nile/app`: returning `{ workers: [], claims: [] }` for `/api/state` (and `{}` otherwise) with `headers: { get: () => null }`, `text: async () => JSON.stringify(body)`, and `json: async () => body` completes with `errors: []`, finds `[data-gv-act="open-setup"]` (`1`), and records `{"X-Zn-Token": SECRET}` on `/api/setup`.
Critique: Because `acceptance/remove_god_wording_test.go` is sequestered once prepped, this bug makes `TestAC2_PlanRouteAndGodRedirect` fail during execution even on a 100% correct implementation of `c0842`, forcing an avoidable build-time escalation. Simply adding `workers: []` without `text()` and `headers` would still leave `/api/themes`, `/api/units`, `/api/approvals`, and `/api/queue` rejecting on `r.text is not a function`.
Consequences:
- Supplying `{ workers: [], claims: [] }` for `/api/state` plus `headers: { get: () => null }`, `text: async () => JSON.stringify(body)`, and `json: async () => body` satisfies both the real `live.js` refresh path and any synthetic stub cleanly without altering any assertion or weakening coverage.
Recommendation: Update `hTok`'s `fetch` stub in `acceptance/remove_god_wording_test.go:203-206` to:
```js
fetch: (url, opts) => {
  if (opts && opts.headers) seenHeaders.push(opts.headers);
  const body = url === "/api/state" ? { workers: [], claims: [] } : {};
  return Promise.resolve({
    ok: true,
    status: 200,
    headers: { get: () => null },
    text: async () => JSON.stringify(body),
    json: async () => body,
  });
},
```
Re-run `E2` and verify that the `hTok` probe runs against real `z-nile/app` without any `TypeError` (failing only on the expected pre-implementation `location.hash === "#/plan"` assertion).
Erred: z-design
Upstream: none

### F2 [medium] Newly added sequestered `elk.bundled.js` check in `check.sh` diffs directly against `origin/main` instead of the branch merge-base
Where: `.trackers/z-nile/issues/c0842/check.sh:48-56` (added in Round 1's fix for F5)
Evidence:
- `check.sh:49-54` runs:
  ```bash
  if ((SEQ == 1)); then
    git diff --quiet origin/main -- app/elk.bundled.js || {
      echo "app/elk.bundled.js must remain unchanged (Non-goal)"
      return 1
    }
  fi
  ```
- Comparing directly against `origin/main` instead of `git merge-base origin/main HEAD` judges unrelated later commits on `origin/main`: if `origin/main` updates `z-nile/app/elk.bundled.js` while `c0842`'s branch is in flight or during final review (where a reviewer may not merge `origin/main`), `check.sh` turns red even though `c0842` never modified `app/elk.bundled.js`.
Critique: This repeats `z-design/exact-checks-compare-against-the-merge-base`. A tempted quick fix (`git diff --quiet origin/main...HEAD -- app/elk.bundled.js`) would miss uncommitted working-tree edits during iterative `zn check c0842` runs; diffing against `base=$(git merge-base origin/main HEAD)` catches both committed and uncommitted branch changes while staying immune to unrelated `origin/main` updates.
Consequences:
- Editing `check.sh` changes the `check.sh` contract part, which changes `c0842`'s 64-hex `zn-contract` hash; `explainer.html` (`<meta name="zn-contract">`, hero pill, footer) must be recomputed and updated after editing `check.sh` so `explainer.Check` stays clean.
- Failing closed when `git merge-base origin/main HEAD` fails prevents a missing `origin/main` ref from passing vacuously.
Recommendation: Replace `check.sh:50-53` with:
```bash
local base
base=$(git merge-base origin/main HEAD) || {
  echo "cannot resolve merge-base with origin/main"
  return 1
}
git diff --quiet "$base" -- app/elk.bundled.js || {
  echo "app/elk.bundled.js must remain unchanged (Non-goal)"
  return 1
}
```
Then recompute the staged `zn-contract` hash and update `explainer.html` (`<meta name="zn-contract">`, hero pill, and footer), verifying `explainer.Check` returns zero problems.
Lesson: z-design/exact-checks-compare-against-the-merge-base
Erred: z-design
Upstream: none

Verdict: changes
Design record: 19e06c8228ab
