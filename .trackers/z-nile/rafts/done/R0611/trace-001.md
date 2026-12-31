# Trace: R0611

Commit: db35e5487dfa00e0c3d4543114258ba1c69ab259

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0853:P1: Hide the raw Trail log section in the Grand Plan side pane | .trackers/z-nile/issues/active/f0853/f0853.md:43 | .trackers/z-nile/issues/active/f0853/check.sh:12 | z-nile/app/live.js:7321 |
| f0853:AC1: `z-nile/tests/tooling/app-live.node.js` verifies `.gv-trail-panel` in `god.sidepane-run` renders as a `<details>` element without the `open` attribute by default. | .trackers/z-nile/issues/active/f0853/f0853.md:54 | .trackers/z-nile/issues/active/f0853/check.sh:12 | z-nile/app/live.js:7321 |

## Source files

| file | claims |
|---|---|
| z-nile/app/live.js | f0853:P1, f0853:AC1 |
| z-nile/tests/tooling/app-live.node.js | f0853:P1, f0853:AC1 |
