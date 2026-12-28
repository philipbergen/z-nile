# Design refute 002

- F1: fixed: Updated `hTok`'s `fetch` stub in `acceptance/remove_god_wording_test.go` to return `{ workers: [], claims: [] }` for `/api/state` (and `{}` otherwise) with `headers: { get: () => null }`, `text: async () => JSON.stringify(body)`, and `json: async () => body`; probed against real `z-nile/app` with zero uncaught errors and verified `open-setup` sends `X-Zn-Token`; consequences: none (recomputed `explainer.html` contract hash).
- F2: fixed: Updated `check.sh` `run_ac3()` to resolve `base=$(git merge-base origin/main HEAD)` (failing closed if unresolved) and run `git diff --quiet "$base" -- app/elk.bundled.js`, and aligned the Design prose in `c0842.md`; consequences: none (recomputed `explainer.html` contract hash).
