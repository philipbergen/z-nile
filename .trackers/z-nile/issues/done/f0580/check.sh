#!/usr/bin/env bash
# Acceptance checks for f0580. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0580 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0580"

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
S=6b83ca14ad9bf2768e467040f47b2a853b5f1d96e5ef093448c037559e40a6dd
P=8847d6993273ccfb0c822eaac2ec1bba4e6471aafe02a599d2b01685870a83ba
V=3e80a3f9113d26ec1ea7e0f10a99a388c5a929637caf72196635b474a4371b72
C=be7c0bb185fdb43c05671117eb0ca078c8968aa7922be3e5136613eb3bfb264b

check "AC1: SURFACES registers approvals.guesses, approvals.questions, approvals.rework and approvals.idea (f0482), approvals.explainer and approvals.staged (f0562), approvals.diff (f0565), approvals.rulings and ticket.triage (f0564), approvals.passkey (f0567), workers.claims and workers.spawn (f0566), stats.explorer (f0446) and ideas.attach (f0438) with their routes, each with one data-mock block unless live.js registers it; each shows on its routes, approvals.diff also in the item reader, in one mark labelled 'Mock · <owner>', the parts of the four owners with no design yet (f0565, f0564, f0567, f0438) marked provisional, from file:// and over http" \
  pinned "$S" "$A/surfaces.test.mjs" AC1
check "AC2: f0482's guess cards follow and set the guess on show, another option opens the send-back drawer on that guess, the drawer refuses an empty note and sends with a marked toast, the questions refuse what f0482 refuses and answer, New idea opens a dialog marked f0482 that cancels, refuses an empty title and queues, the ruling bar names the contract and the keys, and Approve and Send back move the guess on show to approved or sent back" \
  pinned "$P" "$A/approvals.test.mjs" AC2
check "AC3: the keys a, r, q and i do what their controls on Approvals do, and nothing while a field has focus, a dialog or popover is open, a modifier is held or another view is on show" \
  pinned "$P" "$A/approvals.test.mjs" AC3
check "AC4: f0562's explainer shows idea, before, changes, after and choices in that order, its diagrams labelled and its choices with pros and cons, and an invalid state naming ./zn explain; its staged banner's Approve & land lands the raft in f0562's words" \
  pinned "$P" "$A/approvals.test.mjs" AC4
check "AC5: the provisional diff shows only the changes or the whole contract in Approvals and in the item reader and says so for an unknown id; the provisional rulings refuse an empty ruling and record the chosen option or the owner's words as a Ruled line; the provisional passkey prompt signs or cancels and says which" \
  pinned "$P" "$A/approvals.test.mjs" AC5
check "AC6: the provisional triage on a ticket's page sets risk, tributary, depends_on and fixes, names what is not an id and refuses to save it, closes only with a one-line reason, never ticks, and says so for an unknown id" \
  pinned "$P" "$A/approvals.test.mjs" AC6
check "AC7: Workers shows f0566's ranked Next up with act, need, what it unblocks and Talk, and Waiting / Skipped; Release claim and Stop raft take their row away with a marked toast; Launch background worker says what it started and the queue shows it launching" \
  pinned "$V" "$A/views.test.mjs" AC7
check "AC8: Stats shows f0446's explorer with 29 measures, 11 divisors, 13 slices, 6 ranges and the time buckets, none of them a raft; each choice redraws the chart and table; a cost says list price; saved views refuse an empty name, save, load and delete" \
  pinned "$V" "$A/views.test.mjs" AC8
check "AC9: the Talk popover opened from a guess card or a Next up entry takes a note of at most 300 characters typed without losing focus, shows it, and hands it over with the item and POST /api/talk" \
  pinned "$V" "$A/views.test.mjs" AC9
check "AC10: an idea's attachment area takes a dropped or pasted PNG, JPEG, GIF or WebP picture, Markdown file or HTML mockup and previews it (Markdown escaped, the mockup in a sandbox that allows nothing), refuses any other type with f0438's message and a file over 2 MB, and ignores a drop elsewhere" \
  pinned "$V" "$A/views.test.mjs" AC10
check "AC11: every button of every new part still a mock does something when clicked, with no error" \
  pinned "$S" "$A/surfaces.test.mjs" AC11
check "AC12: over http Coverage lists under 'No ticket yet' exactly the surfaces with no owner, each by title, and still has one table row per surface" \
  pinned "$S" "$A/surfaces.test.mjs" AC12
check "AC13: the new blocks and the parts' CSS rules hold no colour literal, inline style, opacity, filter or purple, every colour they use is a token of both theme blocks and not purple, text is 4.5:1 and chart marks and outlines 3:1 on what they sit on, in both themes" \
  pinned "$C" "$A/colours.test.mjs" AC13
check "AC14: every new part draws on each of its routes in light and dark theme, from file:// and over http, with no console error, and stays after a live view repaints" \
  pinned "$C" "$A/colours.test.mjs" AC14
check "AC15: tests/tooling/app-surfaces.node.js passes on the app and refuses a copy where a new block touches the DOM, a new part has no registry row, or a new part's owner names no ticket" \
  pinned "$C" "$A/colours.test.mjs" AC15
check "AC16: every row f0578 and f0579 registered keeps its owner and route, the rail keeps its entries and holds no new part, and approvals.actions, workers.queue and talk keep every heading, button and act they had" \
  pinned "$S" "$A/surfaces.test.mjs" AC16

finish
