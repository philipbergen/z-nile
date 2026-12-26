#!/usr/bin/env bash
# Acceptance checks for c0188. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0188 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0188"

check "AC1: lobby place files are deleted while game place and Best remain intact" lune run tests/run -- "$A/files.spec.luau"
check "AC2: Flow owns TravelPhase, REVIVES and revivesText with no Lobby dependency" lune run tests/run -- "$A/flow.spec.luau"
check "AC3: architecture.md drops Lobby and Flow -> Lobby, and pickman meta checks pass" bash -c 'lune run tests/run -- "$1/arch.spec.luau" tests/meta/architecture.spec.luau tests/meta/home.spec.luau tests/meta/place-watches.spec.luau' _ "$A"
check "AC4: portal/experience.json drops builds.lobby and rollback.spec.luau is removed; portal manifest, layout and f0209 specs pass" bash -c '
  set -euo pipefail
  manifest="$ZN_ROOT/portal/experience.json"
  rollback="$ZN_ROOT/portal/tests/acceptance/f0209/rollback.spec.luau"
  [[ ! -e "$rollback" ]] || { echo "rollback.spec.luau still exists"; exit 1; }
  python3 -c '\''import json, sys; doc = json.load(open(sys.argv[1])); assert "lobby" not in doc["builds"], "builds.lobby still present"; assert "games" in doc["builds"] and "portal" in doc["builds"], "games/portal build missing"; outputs = {p["name"]: p["output"] for p in doc["places"]}; assert outputs == {"Games": "version", "Portal": "lobby_version"}, outputs'\'' "$manifest"
  (cd "$ZN_ROOT/portal" && lune run tests/run -- tests/acceptance/c0210/manifest.spec.luau tests/acceptance/c0210/layout.spec.luau tests/acceptance/f0209/start.spec.luau tests/acceptance/f0209/deploy.spec.luau tests/acceptance/f0209/runtime.spec.luau tests/acceptance/f0209/docs.spec.luau)
'
check "AC5: z-nile graph fallback and inputs.tsv drop lobby.project.json while Go root guards remain, and c0185/c0557 specs pass" bash -c '
  ! grep -qF '\''home .. "lobby.project.json"'\'' "$ZN_ROOT/z-nile/tests/lib/graph.luau" &&
  ! grep -qF "pickman/lobby.project.json" "$ZN_ROOT/z-nile/tests/inputs.tsv" &&
  grep -qF "\"lobby.project.json\"" "$ZN_ROOT/z-nile/go/internal/watchmap/select.go" &&
  grep -qF "\"lobby.project.json\"" "$ZN_ROOT/z-nile/go/internal/cmd/deliveryutil/checkpaths.go" &&
  (cd "$ZN_ROOT/z-nile" && ZN_LUAU_SPECS=run lune run tests/run -- tests/acceptance/c0185/graph.spec.luau tests/acceptance/c0557/overrides-pinned.spec.luau)
'
check "AC6: pickman helpers, place-watches, inputs.tsv, skills and SETUP.md drop dead lobby references" bash -c '
  lune run tests/run -- "$1/hygiene.spec.luau" &&
  ! grep -qF "rojo serve lobby.project.json" "$ZN_ROOT/SETUP.md" &&
  ! grep -qF "**Rolling the start place back**" "$ZN_ROOT/SETUP.md" &&
  ! grep -qF '\''`GamePlaceId` on the lobby'\'' "$ZN_ROOT/SETUP.md" &&
  ! grep -qF "pickman/lobby.project.json" "$ZN_ROOT/SETUP.md" &&
  ! grep -qF "pickman/tests/runtime/lobby" "$ZN_ROOT/SETUP.md"
' _ "$A"
check "AC7: watch-check passes and affected game-place specs, doc pins and hash-pin specs pass" bash -c '"$ZN_ROOT/zn" watch-check && lune run tests/run -- tests/unit/Flow/flow.spec.luau tests/unit/Flow/rank.spec.luau tests/place/fakeengine-paths.spec.luau tests/acceptance/c0064/docs.spec.luau tests/acceptance/c0064/project.spec.luau tests/acceptance/c0128/golden.spec.luau tests/acceptance/c0128/titles.spec.luau tests/acceptance/c0128/guards.spec.luau tests/acceptance/c0164/walls.spec.luau tests/acceptance/c0198/adapters.spec.luau tests/acceptance/c0198/narrowed.spec.luau tests/acceptance/c0198/place.spec.luau tests/acceptance/c0200/adapters.spec.luau tests/acceptance/c0200/logic.spec.luau tests/acceptance/c0200/narrowed.spec.luau tests/acceptance/c0200/place.spec.luau tests/acceptance/c0202/clients.spec.luau tests/acceptance/c0202/place.spec.luau tests/acceptance/c0202/records.spec.luau tests/acceptance/c0380/narrowed.spec.luau tests/acceptance/c0649/narrowed.spec.luau tests/acceptance/c0650/helpers.spec.luau tests/acceptance/c0650/pinned.spec.luau tests/acceptance/c0737/narrowed.spec.luau tests/acceptance/d0124/adapters.spec.luau tests/acceptance/f0024/store.spec.luau tests/acceptance/f0026/adapters.spec.luau tests/acceptance/f0026/endtoend.spec.luau tests/acceptance/f0126/views.spec.luau tests/acceptance/f0145/lives.spec.luau tests/acceptance/f0145/place.spec.luau tests/acceptance/f0145/top.spec.luau tests/acceptance/f0145/views.spec.luau tests/acceptance/f0146/place.spec.luau tests/acceptance/f0148/adapters.spec.luau tests/acceptance/f0186/docs.spec.luau tests/acceptance/f0186/gameover.spec.luau tests/acceptance/f0568/place.spec.luau'

finish
