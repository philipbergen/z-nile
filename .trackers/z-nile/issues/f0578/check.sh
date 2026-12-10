#!/usr/bin/env bash
# Acceptance checks for f0578. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0578 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0578"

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
S=47b46c0840c0308b49dd12101844b3c8681d6b602c61a25b1cf3ca5663c08b88
L=5dc5d039fc3090320a9579f9b8f96f8c6db7aed69090ecc81d1109c01bb8e444
G=6517d101241d6233f65dc7bd5617733caf429badd9a763e64160bb0fe71383bb

check "AC1: index.html declares the registry SURFACES with exactly the design's 22 surfaces, each id, title, where, route and owner; surfaceOf and parseRoute name the surface on screen" \
  pinned "$S" "$A/surfaces.test.mjs" AC1
check "AC2: the kit, one data-mock block per mock surface and the shell; each block makes its own world and, run alone in a bare context with only its frozen context, renders, ticks, acts and fills as in the page; an act on one block changes no other; the kit holds no state and two worlds share nothing; each block alone renders as among all" \
  pinned "$S" "$A/surfaces.test.mjs" AC2
check "AC3: live.js registers exactly the 8 live surfaces, the badge decides by the table alone, and register() makes a view, a list route, a detail kind, a body part and a top part live; refresh is called for the surface on screen only; a later registration wins" \
  pinned "$L" "$A/live-table.test.mjs" AC3
check "AC4: mock surfaces render inside marks naming their owner, live views are painted and carry marks only in part slots, a mock act's dialog and toast are marked with their owner, no walkthrough shows under live Approvals, and the mockup tag shows only on mock views" \
  pinned "$L" "$A/live-table.test.mjs" AC4
check "AC5: a direct load shows 8/22, the rail holds NAV's entries each once, and Coverage lists every surface with its owner link, the owner's status and live or mock, and the statuses follow the facts at the next refresh" \
  pinned "$L" "$A/live-table.test.mjs" AC5
check "AC6: a live ticket, raft or tributary page is unchanged after 40 simulation ticks" \
  pinned "$L" "$A/live-table.test.mjs" AC6
check "AC7: from file:// nothing is fetched, live surfaces show '<owner> not live yet', mock parts stay marked and the rail reads 0/22" \
  pinned "$L" "$A/live-table.test.mjs" AC7
check "AC8: tests/tooling/app-surfaces.node.js passes on the app (owners in the backlog, active or done) and fails naming the rule and surface on each broken copy, a kit part nothing uses and a kit that holds state among them; app-copy.spec.luau runs it and its watch file names the app" \
  pinned "$G" "$A/gate-checks.test.mjs" AC8
check "AC9: zz-arch SKILL.md holds the sentence on UI tickets, the in-app mock and their mock blocks" \
  pinned "$G" "$A/gate-checks.test.mjs" AC9
check "AC10: node runs the app's checks and node tests, and the app's tooling suites and the promoted f0481 page spec pass" \
  bash -c 'node tests/tooling/app-surfaces.node.js app .. && node tests/tooling/app-live.node.js app && node tests/tooling/app-links.node.js app && node tests/tooling/app-md.node.js app && node tests/acceptance/f0483/setup-ui.node.js app && lune run tests/run -- tests/tooling/app-cli.spec.luau tests/tooling/app-links.spec.luau tests/tooling/app-md.spec.luau tests/tooling/app-copy.spec.luau tests/acceptance/f0481/live-page-notify.spec.luau'
check "AC11: each mock block keeps on screen what today's page shows in its region, moves when today's did, answers an unknown id as today, and each control makes today's kinds of change and its links reach today's pages, across ticks too; Pause and speed act on every block; links stay valid after approve, takeover and send-back; charts fill their width; typing keeps the field; Talk and the terminal open marked; reset" \
  pinned "$S" "$A/surfaces.test.mjs" AC11
check "AC12: the mark's colour tokens are in both theme blocks, at least 4.5:1 on every surface colour and under the text, and not purple" \
  pinned "$G" "$A/gate-checks.test.mjs" AC12
check "AC13: z-nile/check.sh runs the app's node checks in an 'app page (node)' stage whenever z-nile is picked, which fails when any run fails or any of its files is missing (run as par.sh runs it), and --plan lists it" \
  pinned "$G" "$A/gate-checks.test.mjs" AC13

finish
