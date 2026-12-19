#!/usr/bin/env bash
# Acceptance checks for c0705. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0705 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0705"

run_stacked_ac5() (
  set -euo pipefail
  local tmp="$PWD/.cache/c0705-stacked-$$"
  local rc=0
  rm -rf "$tmp"
  mkdir -p "$tmp"
  cp -R "$PWD/app" "$tmp/app"
  node -e '
    const fs = require("node:fs");
    const p = process.argv[1];
    const orig = fs.readFileSync(p, "utf8");
    const needle = "return \x27<article class=\"gv-node\" data-node-id=\"\x27 + esc(n.id)";
    if (!orig.includes(needle)) {
      console.error("missing renderNode needle in live.js");
      process.exit(1);
    }
    const patch = "if (n.id === \"f0021\" || n.id === \"f0020\") { n = Object.assign({}, n, { x: 120, y: n.id === \"f0020\" ? 200 : 320 }); }\n      ";
    fs.writeFileSync(p, orig.replace(needle, patch + needle));
  ' "$tmp/app/live.js"
  ZN_APP_DIR="$tmp/app" ZN_ROOT="$ZN_ROOT" node --test --test-name-pattern "^AC5:" "$PWD/tests/acceptance/f0630/godview.test.mjs" || rc=$?
  rm -rf "$tmp"
  return "$rc"
)

run_f0630_godview_and_digest() (
  set -euo pipefail
  local fdir check_file want got
  fdir="$(cd "$ZN_ROOT" && "$ZN_ROOT/zn" find f0630)"
  check_file="$ZN_ROOT/$fdir/check.sh"
  want="$(sed -nE 's/^G=([0-9a-f]{64})$/\1/p' "$check_file")"
  if [[ -z $want ]]; then
    echo "missing G= digest in $check_file" >&2
    return 1
  fi
  local gdir="$PWD/tests/acceptance/f0630"
  got="$(cat "$gdir/godview.test.mjs" "$gdir/page-harness.mjs" "$gdir/facts.mjs" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1)"
  if [[ $got != "$want" ]]; then
    echo "digest mismatch for f0630 godview.test.mjs: got $got, want $want (in $check_file)" >&2
    return 1
  fi
  ZN_APP_DIR="$PWD/app" ZN_ROOT="$ZN_ROOT" node --test "$gdir/godview.test.mjs"
)

check "AC1: godview.test.mjs removes only the two AC5 data-y/data-x assertions under whole-file @tests/lib/pin checks, done/f0630/check.sh updates only G=, and no undeclared promoted spec or z-nile/app file changes" \
  lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: f0630/godview.test.mjs AC5 passes when f0020 and f0021 are stacked vertically (same data-x, distinct data-y) while keeping active state, [data-parallel-count] >= 2, and mock slot checks" \
  run_stacked_ac5
check "AC3: done/f0630/check.sh G= digest matches the narrowed godview.test.mjs and all f0630 godview.test.mjs checks pass on z-nile/app" \
  run_f0630_godview_and_digest

finish
