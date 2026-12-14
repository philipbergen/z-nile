#!/usr/bin/env bash
# Acceptance checks for f0579. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0579 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0579"

# Runs one AC's cases of a node test file, after checking that the file, the harness and the facts are the ones prep wrote
# (ids are masked so `./zn ready` and `./zn done` path rewrites cannot change the digest). Usage: pinned <sha256> <file> <ACn>
pinned() {
  local want=$1 file=$2 ac=$3 got
  got=$(cat "$file" "$A/page-harness.mjs" "$A/facts.mjs" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1)
  if [[ $got != "$want" ]]; then
    echo "digest mismatch for $file (with page-harness.mjs and facts.mjs): got $got" >&2
    return 1
  fi
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$ac:" "$file"
}
V=eb8c0e071e0b4c6cc88a895bca4359323df57ab8d582c72efabc8e1cb2fdfbf6
F=e592cc26fa20573b2b6f44b9bbb1727595413720390b92e65219e33723b027a2
C=b77672646a1289a089a3869f78f631e650128bd71cb84bfc7e1bb94a05934e8b

check "AC1: SURFACES registers ideas, flow, designs, raftlist and reader with their routes and owners (f0563 for Ideas, f0565 for the rest), each with one data-mock block; each new route shows its surface's block in a mark naming its owner, from file:// and over http, and #/rafts and #/tickets still show Tickets" \
  pinned "$V" "$A/views.test.mjs" AC1
check "AC2: the rail holds one entry each for Ideas, Flow, Designs and Rafts, each once, each routing to its view and showing as the current page, and the rail's count is out of every surface" \
  pinned "$V" "$A/views.test.mjs" AC2
check "AC3: Ideas lists the nine mock ideas, its project, tributary, type and state filters narrow the list and its count, and exactly the ideas whose data names a worker show 'Maturing now · <worker>'" \
  pinned "$V" "$A/views.test.mjs" AC3
check "AC4: an idea's detail shows Problem, Solution, Non-goals, open findings and review history; New idea, Edit idea and Re-challenge each open a dialog marked f0563 that cancels, refuses what f0563 refuses and on submit acts in the mock with a marked toast; an idea in design offers neither Edit nor Re-challenge; an unknown id says so" \
  pinned "$V" "$A/views.test.mjs" AC4
check "AC5: Flow draws one river per tributary, columns Landed, In flight, Workable now and After N steps left to right, every ticket once in its column and river with its type's class and glyph, state chip and title, a hull per raft holding its members in layer order, and a bare card per unrafted ticket" \
  pinned "$F" "$A/flow.test.mjs" AC5
check "AC6: cards, hulls and lines name the chains they are in and lines join blocker to dependent; the block's CSS lights and dims each chain on hover; a click lights a ticket's or raft's upstream and downstream and dims the rest; the inspector lists what a ticket waits on and unblocks; the lines control shows key lines, all or only on hover" \
  pinned "$F" "$A/flow.test.mjs" AC6
check "AC7: Shift-click picks open unrafted tickets and Bundle makes a raft; a card dragged onto a card makes a raft and onto a raft folds in as the last layer; mixed projects, tributaries or types and a drop on an active raft are refused with the reason; Designs, Rafts and the reader show the new raft" \
  pinned "$F" "$A/flow.test.mjs" AC7
check "AC8: a bundled raft's inspector unfolds a member and unbundles the raft, and Rafts and the reader follow; an active raft offers neither and its block refuses both" \
  pinned "$F" "$A/flow.test.mjs" AC8
check "AC9: every card, raft header, river and the inspector has a time bar with its active, on-you and queued parts in order, each present only with time, at least 6% and within 7 points of its share, filling 100%; a raft's is its members' sum and a river's its tickets' sum" \
  pinned "$F" "$A/flow.test.mjs" AC9
check "AC10: the Time, Cost and Rework lenses set every card's footer and every river's rollups from the mock data; a picked river shows its rollups; each type chip hides and shows its cards and lines; zoom steps by 10% between 50% and 150%; every control and filter of every new view does something" \
  pinned "$F" "$A/flow.test.mjs" AC10
check "AC11: Designs lists every ticket Flow draws and Rafts every raft with its members in Flow's layer order, and each row opens the item reader on that ticket or raft" \
  pinned "$V" "$A/views.test.mjs" AC11
check "AC12: the item reader shows a mock ticket's nine sections whole (nothing elided, no CSS rule or inline style clips) and a raft's document and its members in layer order, each linking to its reader; an unknown id says so" \
  pinned "$V" "$A/views.test.mjs" AC12
check "AC13: the eight view tokens are six-digit hex in both theme blocks, 4.5:1 on --bg, --surface, --surface-2 and --tint, not purple and apart in hue where they must be told apart; --line-ui is 3:1 on those surfaces; each mark's CSS uses its token" \
  pinned "$C" "$A/colours.test.mjs" AC13
check "AC14: the new blocks, the views' CSS rules and every new view's rendered styles hold no colour literal, no purple and no opacity" \
  pinned "$C" "$A/colours.test.mjs" AC14
check "AC15: every new view renders in light and dark theme, from file:// and over http, with no console error" \
  pinned "$V" "$A/views.test.mjs" AC15
check "AC16: tests/tooling/app-surfaces.node.js passes on the app and refuses a copy whose flow block touches the DOM, whose ideas block has no registry row, or whose view token is missing, faint or purple" \
  pinned "$C" "$A/colours.test.mjs" AC16
check "AC17: every existing mock block, registry row, rail entry, route, CSS line, kit line and live.js are as on the branch's merge base with origin/main" \
  pinned "$V" "$A/views.test.mjs" AC17

finish
