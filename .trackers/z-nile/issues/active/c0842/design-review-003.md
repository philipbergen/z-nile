# Review 003: c0842 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/c0842` (`base_sha` `c9e84448fcd4f8593abd2c30005deab10a0e251f`, `origin/main` `280fba52d51a`, `design-review-002.md`, `design-refute-002.md`, `c0842.md`, `check.sh`, `acceptance/remove_god_wording_test.go`, `decisions.md`, `guesses.md`, `harvest.md`, `explainer.html`), `z-nile/app/{index.html,live.js}`, `z-nile/tests/tooling/app-page-harness.js`

Round 2 disposition (delta-only check):
- `design-review-002` F1: accepted. `acceptance/remove_god_wording_test.go:199-214` now returns `{ workers: [], claims: [] }` for `/api/state` (and `{}` otherwise) along with `headers: { get: () => null }`, `text: async () => JSON.stringify(body)`, and `json: async () => body`. Probed all three variants (`#/god#t=`, `#/god&t=`, `#/god/#t=`) directly against real `z-nile/app/{index.html,live.js}`: zero uncaught errors, token stripped from `location.hash`, `[data-gv-act="open-setup"]` present (`1`), and `X-Zn-Token` sent on click (`sawToken: true`). `gofmt -l` is clean and `TestAC3_AppNodeChecksPass` compiles and passes (`2.37s`).
- `design-review-002` F2: accepted. `check.sh:44-57` (`run_ac3`) now resolves `base=$(git merge-base origin/main HEAD)` (failing closed if unresolved) and runs `git diff --quiet "$base" -- app/elk.bundled.js`; `bash -n check.sh` passes and the merge-base diff exits 0 from `z-nile/`. `c0842.md:107` matches. `explainer.html` contract hash (`96701cb76c4eebcd51b56da2863b4978f5d4099e9e1e75c3d0f77f75011a4300`) matches `<meta name="zn-contract">`, hero pill, and footer, verified via `zn explain c0842` in a clean fixture (`rc=0`, `ok`).
- `harvest.md`: records `design-review-002 F1 (erred z-design)` and `design-review-002 F2 (erred z-design): z-design/exact-checks-compare-against-the-merge-base`, matching `design-review-002.md`'s step lines cleanly.
- `acceptance/` diff against `origin/main`: no pre-existing sequestered `acceptance/` files exist on `origin/main` for `c0842` (design prep; `acceptance/remove_god_wording_test.go` is new in prep, so zero build-time adapted files require `Acceptance audit:` lines).

No new findings introduced in the Round 2 fixes.

Verdict: approve
Design record: d23c8f8a42f2
