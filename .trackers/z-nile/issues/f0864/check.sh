#!/usr/bin/env bash
# Acceptance checks for f0864. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0864 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0864"
FENCE="$PWD/lib/fence.sh"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

gotest() {
  local ac=$1 want=$2 cache tmp log rc=0 unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0864 acceptance must hold no .luau files"; return 1; }
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  tmp=$(mktemp -d "$PWD/.cache/f0864-${ac}.XXXXXX") || return 1
  log="$tmp/test.log"
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$tmp" GOTOOLCHAIN=local GOTELEMETRY=off F0864_TOP="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 120s -v -run "$want" "$A/visual_browser_test.go"
  ) >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || [[ $(grep -cE -- "^--- PASS: ${want#^}" "$log") -ne 1 ]] || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    cat "$log"
    rc=1
  fi
  rm -rf "$tmp"
  return "$rc"
}

ac1() {
  gotest ac1 '^TestF0864AC1_' || return 1
  local tmp stubbin shot gui_log rc=0
  mkdir -p "$ZN_ROOT/.cache/.tmp"
  tmp=$(mktemp -d "$ZN_ROOT/.cache/.tmp/f0864-ac1.XXXXXX") || return 1
  stubbin="$tmp/bin"
  gui_log="$tmp/gui.log"
  shot="$tmp/plan.png"
  mkdir -p "$stubbin"
  printf '#!/usr/bin/env bash\necho "open $*" >> "%s"\nexit 0\n' "$gui_log" >"$stubbin/open"
  printf '#!/usr/bin/env bash\necho "xdg-open $*" >> "%s"\nexit 0\n' "$gui_log" >"$stubbin/xdg-open"
  chmod +x "$stubbin/open" "$stubbin/xdg-open"
  PATH="$stubbin:$PATH" node "$PWD/tests/tooling/app-visual.node.js" "$PWD/app" --screenshot "$shot" || rc=1
  if ((rc == 0)); then
    [[ -s $shot ]] || { echo "missing screenshot $shot"; rc=1; }
    [[ ! -s $gui_log ]] || { echo "GUI browser opener was invoked:"; cat "$gui_log"; rc=1; }
    node -e 'const fs=require("fs");const b=fs.readFileSync(process.argv[1]);if(b.length<64||b[0]!==0x89||b[1]!==0x50||b[2]!==0x4e||b[3]!==0x47){console.error("not a PNG");process.exit(1);}' "$shot" || rc=1
  fi
  rm -rf "$tmp"
  return "$rc"
}

ac2() {
  gotest ac2 '^TestF0864AC2_' || return 1
  local tmp appdir out rc=0
  mkdir -p "$ZN_ROOT/.cache/.tmp"
  tmp=$(mktemp -d "$ZN_ROOT/.cache/.tmp/f0864-ac2.XXXXXX") || return 1
  appdir="$tmp/bad-app"
  mkdir -p "$appdir"
  cat >"$appdir/index.html" <<'HTML'
<!doctype html><html><head><style>
body{margin:0}
.gv-river{height:80px;width:2200px}
</style></head><body><div class="gv-river"></div><script>console.error("f0864-broken-page");</script></body></html>
HTML
  printf '// empty\n' >"$appdir/live.js"
  printf '// empty\n' >"$appdir/elk.bundled.js"
  set +e
  out=$(node "$PWD/tests/tooling/app-visual.node.js" "$appdir" 2>&1)
  rc=$?
  set -e
  rm -rf "$tmp"
  if ((rc == 0)); then
    echo "expected non-zero exit on broken HTML fixture, got 0:"
    echo "$out"
    return 1
  fi
  grep -q 'FAIL console-error:' <<<"$out" || { echo "missing FAIL console-error in output:"; echo "$out"; return 1; }
  grep -q 'FAIL river-height:' <<<"$out" || { echo "missing FAIL river-height in output:"; echo "$out"; return 1; }
  grep -q 'FAIL viewport-occlusion:' <<<"$out" || { echo "missing FAIL viewport-occlusion in output:"; echo "$out"; return 1; }
}

check "AC1: Zero-npm-dep headless browser helper app-visual.node.js renders z-nile/app cleanly, writes PNG screenshots only under .cache/.tmp/ with zero GUI popups, and fails closed when browser is missing" ac1
check "AC2: app-visual.node.js exits non-zero with FAIL diagnostics on console errors, viewport occlusion, crushed .gv-river height, open .gv-sidepane overlapping .gp-grid, and dangling #gp-overlay-svg endpoints" ac2
check "AC3: z-nile/check.sh wires the app visual (browser) stage for --full and UI-touching --affected/--static runs without altering APP_NODE or app_page_wanted" gotest ac3 '^TestF0864AC3_'
check "AC4: z-design, zz-execute, zz-review, and zz-test skills require real-browser visual checks and screenshot inspection for z-nile/app UI tickets, document interactive and dispatched agy visual inspection, and clarify zz-test No browsers guard" gotest ac4 '^TestF0864AC4_'

finish
