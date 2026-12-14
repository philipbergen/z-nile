#!/usr/bin/env bash
# Acceptance checks for f0588. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0588 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0588"

# The digest of files as prep wrote them, ids masked so `./zn ready` and `./zn done` path rewrites cannot change it.
digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }
same() { # <sha256> <files...>
  local want=$1 got
  shift
  got=$(digest "$@")
  [[ $got == "$want" ]] && return 0
  echo "digest mismatch for $* : got $got" >&2
  return 1
}
# Runs one AC's cases of the list's node test, on the app, after checking the test, the harness and the facts.
listed() { # <ACn>
  same "$L" "$A/list.test.mjs" "$A/page-harness.mjs" "$A/facts.mjs" || return 1
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^$1:" "$A/list.test.mjs"
}
# AC8: the units index the engine builds, on a git fixture under the home's .cache (the test makes and removes it).
units_index() {
  same "$U" "$A/units-index.test.mjs" || return 1
  node --test --test-name-pattern "^AC8:" "$A/units-index.test.mjs"
}
# AC9: the daemon's /api/units, from a copy of z-nile/go under the home's .cache with the sequestered Go test beside its own.
daemon_units() {
  same "$G" "$A/units_risk_test.go" || return 1
  local w="$PWD/.cache/f0588-go-$$" rc
  rm -rf "$w"
  mkdir -p "$w" && cp -R go/. "$w/" && cp "$A/units_risk_test.go" "$w/internal/web/f0588_units_risk_test.go" || return 1
  (cd "$w" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go test -count=1 ./internal/web)
  rc=$?
  rm -rf "$w"
  return "$rc"
}
# AC11: f0578's own checks of the registry, the marks and Coverage, wherever f0578's specs are (its folder, or promoted).
# `zn find` prints the folder relative to the current one (the home).
f0578_marks() {
  local d
  d="$("$ZN_ROOT/zn" find f0578)/acceptance"
  [[ -d $d ]] || d="$PWD/tests/acceptance/f0578"
  ZN_APP_DIR="$PWD/app" node --test --test-name-pattern "^AC(4|5|7):" "$d/live-table.test.mjs"
}
L=d7b2f450f5c1864ea212434399aff3e6005976ee577a7cf63b751ab01124e2b6
U=dc7d6866b805f27967daf15a47080ab0491736b6204746a7f3a8a999ba46676d
G=f1c3219a5968598b59b79da00822760914c2855bc4b630e9a01639b3cbd7f898

check "AC1: #/approvals shows one section per tributary that has a row, each waiting or on-its-way unit once and in its own tributary, a line naming the quiet tributaries, and no 'What is coming' card in the list or the walk" \
  listed AC1
check "AC2: in each tributary the rows above the break and below it go by the open tickets each unblocks, through any tickets and in every tributary, lower id first on a tie, and the tributaries by their top waiting row" \
  listed AC2
check "AC3: a tributary with something on its way has one dotted break, every waiting row that depends on nothing on its way above it and every other row below it; one with nothing waiting says so and starts with the break" \
  listed AC3
check "AC4: each row names the rows it waits on; same-tributary lines are computed lanes from a dot to a tick through every row and break between, every tick traces to a row it waits on, another tributary's is an 'after <id> in <tributary>' line, and live.js measures nothing" \
  listed AC4
check "AC5: every row shows unblocks, waited (ticking), risk chip, open guesses and holder, links to its walk or its ticket or raft page, and the details wrap under the title at 1100 px and below" \
  listed AC5
check "AC6: #/approvals keeps its address, reads the daemon's four answers, keeps its three parts' slots and the board refresh sentence, the walk stays at #/approvals/<id>, and no units index, an empty queue and the theme filter each show as the Design says" \
  listed AC6
check "AC7: every colour pair in LiveApp.AP_RULES meets 4.5:1 for text and 3:1 for a line in both themes from index.html's tokens, the css is made from them, and it has no literal colour, no purple and no opacity" \
  listed AC7
check "AC8: the units the board refresh builds carry risk (absent is normal, a bad value left out, a raft's by rounds.forMembers) and since (the open history spell's start, a raft's arrival in active/)" \
  units_index
check "AC9: GET /api/units passes risk and since through, leaves out and counts a risk that is no level and a time before 0, and z-nile/go's web tests pass" \
  daemon_units
check "AC10: the app's tooling node checks (app-live, app-links, app-md, f0483 setup-ui), its Luau suites (app-cli, app-links, app-md, app-copy, units-facts) and the promoted f0481 page spec pass" \
  bash -c 'node tests/tooling/app-live.node.js app && node tests/tooling/app-links.node.js app && node tests/tooling/app-md.node.js app && node tests/acceptance/f0483/setup-ui.node.js app && lune run tests/run -- tests/tooling/app-cli.spec.luau tests/tooling/app-links.spec.luau tests/tooling/app-md.spec.luau tests/tooling/app-copy.spec.luau tests/tooling/units-facts.spec.luau tests/acceptance/f0481/live-page-notify.spec.luau'
check "AC11: f0578's checks of the marks, the rail count and Coverage pass on the app with the list in place" \
  f0578_marks

finish
