# Trace: R0276

Commit: c59722717a81ec19800f3febccdf9956fa76ac7a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0582:P1: The promoted f0483 case in `z-nile/tests/acceptance/f0483/setup-ui.spec.luau` fails whenever `z-nile/app/index.html` differs from the f0425 mockup by more than its title and the live.js script line, which blocks f0578 from changing `index.html`. |  |  |  |
| c0582:S1: Delete `z-nile/tests/acceptance/f0483/setup-ui.spec.luau` whole, which stops the gate running `setup-ui.node.js` (live.js token capture, Setup view, escaping) until f0578 restores that run, and repoint the done f0483 check.sh AC6 line to run `setup-ui.node.js` directly while dropping the app-copy mockup pin from `z-nile/tests/acceptance/c0462/rewrite-list.txt`. |  |  |  |
| c0582:AC1: `z-nile/tests/acceptance/f0483/setup-ui.spec.luau` no longer exists, and `z-nile/tests/acceptance/f0483/setup-ui.node.js` is still there. |  |  |  |
| c0582:AC2: f0483's finished `check.sh` runs `node "$A/setup-ui.node.js" "$PWD/app"` at AC6, no longer names `setup-ui.spec`, and is otherwise unchanged (its SHA-256 with item ids masked is `75885c095e58c25ade31fc63b00cd66ddbb164c385181fb3e0dffc8664453548`). |  |  |  |
| c0582:AC3: `node tests/acceptance/f0483/setup-ui.node.js "$PWD/app"` exits 0 from the z-nile home. |  |  |  |
| c0582:AC4: `z-nile/tests/acceptance/c0462/rewrite-list.txt` no longer names `tests/tooling/app-copy.spec.luau`, and is otherwise unchanged (its SHA-256 with item ids masked is `94a3afe9f9e8377be83c11505dc7adbece1c6aa115f8c5fdedfc1959c94082fe`). |  |  |  |
| c0582:AC5: `tests/tooling/app-copy.spec.luau` passes. |  |  |  |
| c0582:AC6: JC1: The raft changes nothing outside `.trackers/` but the deletion of `z-nile/tests/acceptance/f0483/setup-ui.spec.luau` and the one-line deletion in `z-nile/tests/acceptance/c0462/rewrite-list.txt`; `setup-ui.node.js` and `tests/tooling/app-copy.spec.luau` are untouched (Non-goals). Rubric: pass when `git diff --name-status origin/main...HEAD -- . ':!.trackers'` lists exactly `D z-nile/tests/acceptance/f0483/setup-ui.spec.luau` and `M z-nile/tests/acceptance/c0462/rewrite-list.txt`, with the second's diff one deleted line; fail on any other path or hunk. It is judged, not checked, because that diff exists only before the merge: a `check.sh` line comparing against main would fail for ever after the landing (lesson z-design/exact-checks-compare-against-the-merge-base). |  |  |  |
| c0582:AC7: none |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/tests/acceptance/c0462/rewrite-list.txt |  |
