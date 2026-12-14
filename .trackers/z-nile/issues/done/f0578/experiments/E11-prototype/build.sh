#!/usr/bin/env bash
# Builds E11's round-3 prototype in <proto dir> (which must hold a copy of z-nile/ with its tests and lib): the page from today's
# z-nile/app/index.html (transplant.mjs writes kit.js and blocks.js, assemble.py the page), live.js (E4-live-table.py, then
# E11-live.py, on today's), the gate's tool and its CommonJS harness, and the gate stage. Needs node and acorn (transplant.mjs).
# Usage: bash build.sh <worktree> <proto dir>
set -e
W=$1 S=$2 E=$(cd "$(dirname "$0")" && pwd -P)
cp "$E/adapters.js" "$E/kit-tail.js" "$E/shell.js" "$S/"
cd "$S"
node "$E/transplant.mjs" "$W/z-nile/app/index.html" .
python3 -I "$E/assemble.py" "$W/z-nile/app/index.html" .
cp "$W/z-nile/app/live.js" "$S/z-nile/app/live.js" && python3 -I "$E/../E4-live-table.py" "$S/z-nile/app/live.js" && python3 -I "$E/../E11-live.py" "$S/z-nile/app/live.js"
cp "$E/app-surfaces.node.js" "$S/z-nile/tests/tooling/"
python3 -I "$E/harness-cjs.py" "$W/.trackers/z-nile/issues/f0578/acceptance/page-harness.mjs" "$S/z-nile/tests/tooling/app-page-harness.js"
cp "$W/z-nile/check.sh" "$S/z-nile/check.sh" && python3 -I "$E/gate-edit.py" "$S/z-nile/check.sh"
wc -l "$S/z-nile/app/index.html"
