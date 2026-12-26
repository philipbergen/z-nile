#!/usr/bin/env bash
# Acceptance checks for f0630. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0630 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0630"

# Digest check over acceptance test + harness + facts, masking tracker IDs so path rewrites never break the pin.
digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }
pinned() { # <sha256> <file> <ACn>
  local want=$1 file=$2 ac=$3 got
  got=$(digest "$file" "$A/page-harness.mjs" "$A/facts.mjs")
  if [[ $got != "$want" ]]; then
    echo "digest mismatch for $file (with page-harness.mjs and facts.mjs): got $got" >&2
    return 1
  fi
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$ac:" "$file"
}

G=6dfce6523fb35661b1dc8b04a5d6dfb865b0592af93a343c248d4496c41add5a
C=9c8233ee11ce52546f336e1dc6fb0ba25a84fd5b3e5720d264b83bb8a6442150

check "AC1: single-screen God View replaces 12-view left rail, SURFACES has zero owner: null entries, and live vs mock surfaces follow file:// and http: rules" \
  pinned "$G" "$A/godview.test.mjs" AC1
check "AC2: top filter bar filters by Project (color/symbol badges, no project silos), Tributary, and State (done/active/blocked/future) with multi-select and empty-state reset" \
  pinned "$G" "$A/godview.test.mjs" AC2
check "AC3: Done Timeline Picker shows/hides/prominent rules, filters all 10 presets + custom from-to dates, and real units.json producers emit since on done tickets and rafts" \
  pinned "$G" "$A/godview.test.mjs" AC3
check "AC4: merged multi-tributary river DAG places Done at top, flows downward via directed SVG edges (including future->blocked, loose-ticket->raft, cross-trib, cross-proj) and handles cycles safely without DOM measurement" \
  pinned "$G" "$A/godview.test.mjs" AC4
check "AC5: Running group aligns parallel-runnable items side by side with mocked Start/Stop/Pause/Resume controls (f0566) and mocked river raft-bundling controls (f0565)" \
  pinned "$G" "$A/godview.test.mjs" AC5
check "AC6: docked Approval Outbox groups live waiting items into Blocking vs Opportunistic queues, fails safe to Blocking when /api/units is absent, and mounts mocked action slots" \
  pinned "$G" "$A/godview.test.mjs" AC6
check "AC7: universal clickable links on project, tributary, raft, and ticket references toggle filters or focus node and open Item Sidepane with zero XSS, zero MD.safe cache poisoning, and zero nested interactive elements" \
  pinned "$G" "$A/godview.test.mjs" AC7
check "AC8: slide-in Item Sidepane renders live markdown summary sections, handles done/raft/unknown fallbacks, and mounts badged mocked tabs/openers/explainer/triage/run/talk slots" \
  pinned "$G" "$A/godview.test.mjs" AC8
check "AC9: slide-in On-Screen Stats Pane (f0446) recomputes synchronously on selection and filter/timeline changes, and + Idea opens f0563/f0438 modal" \
  pinned "$G" "$A/godview.test.mjs" AC9
check "AC10: Setup drawer enforces owner-token security, Coverage drawer lists every surface with zero owner: null, direct drawer routes mount God View underneath, and tab title + desktop notifications work" \
  pinned "$G" "$A/godview.test.mjs" AC10
check "AC11: God View tokens and CSS keep zero purple, WCAG 4.5:1 text and 3:1 UI/edge contrast in both themes, no literal colors or opacity dimming, and clean light/dark renders" \
  pinned "$C" "$A/colours.test.mjs" AC11
check "AC12: updated tooling node checks and app-md-real pass on z-nile/app, and all four editable tooling node scripts fail closed on targeted regressions" \
  pinned "$G" "$A/godview.test.mjs" AC12

finish
