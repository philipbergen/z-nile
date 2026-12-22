#!/usr/bin/env bash
# Acceptance checks for c0737. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0737 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0737"

SPECS=(
  tests/acceptance/c0064/runtime.spec.luau
  tests/acceptance/c0198/narrowed.spec.luau
  tests/acceptance/c0200/adapters.spec.luau
  tests/acceptance/c0200/narrowed.spec.luau
  tests/acceptance/c0202/arrival.spec.luau
  tests/acceptance/c0202/status.spec.luau
  tests/acceptance/c0380/narrowed.spec.luau
  tests/acceptance/c0649/narrowed.spec.luau
  tests/acceptance/c0650/pinned.spec.luau
  tests/acceptance/d0124/adapters.spec.luau
  tests/acceptance/f0065/client.spec.luau
  tests/acceptance/f0065/place.spec.luau
  tests/acceptance/f0065/results.spec.luau
  tests/acceptance/f0065/returns.spec.luau
  tests/acceptance/f0065/run.spec.luau
  tests/acceptance/f0065/sessions.spec.luau
  tests/acceptance/f0100/place.spec.luau
  tests/acceptance/f0145/place.spec.luau
  tests/acceptance/f0146/flow.spec.luau
  tests/acceptance/f0568/hosted.spec.luau
  tests/acceptance/f0568/server.spec.luau
)

# AC3 proof (check.sh only, never promoted): run the 21 specs on f0187's Portal* rename layout in a throwaway clone
# of HEAD outside the repository. While default.project.json still carries LobbyPlaceId, apply f0187's 5-file rename
# onto the clone; once f0187 lands, the clone runs on the real landed layout untouched.
portal_layout() (
  set -euo pipefail
  head="$(git -C "$ZN_ROOT" rev-parse HEAD)"
  hold="$(mktemp -d "${TMPDIR:-/tmp}/c0737-portal.XXXXXX")"
  trap 'rm -rf "$hold"' EXIT
  clone="$hold/repo"
  git clone -q --no-checkout --shared "$ZN_ROOT" "$clone"
  if [[ "$(git -C "$clone" rev-parse --show-toplevel)" != "$(cd "$clone" && pwd -P)" ]]; then
    echo "c0737: $clone is not its own checkout" >&2
    exit 2
  fi
  git -C "$clone" checkout -q --detach "$head"
  local rel
  for rel in \
    tests/runtime/structure.luau \
    tests/acceptance/d0124/adapters.spec.luau \
    tests/acceptance/c0200/adapters.spec.luau \
    tests/acceptance/c0202/arrival.spec.luau \
    tests/acceptance/c0202/status.spec.luau \
    tests/acceptance/f0065/client.spec.luau \
    tests/acceptance/f0065/place.spec.luau \
    tests/acceptance/f0065/results.spec.luau \
    tests/acceptance/f0065/returns.spec.luau \
    tests/acceptance/f0065/run.spec.luau \
    tests/acceptance/f0065/sessions.spec.luau \
    tests/acceptance/f0100/place.spec.luau \
    tests/acceptance/f0145/place.spec.luau \
    tests/acceptance/f0146/flow.spec.luau \
    tests/acceptance/f0568/hosted.spec.luau \
    tests/acceptance/f0568/server.spec.luau \
    tests/acceptance/c0380/narrowed.spec.luau \
    tests/acceptance/c0200/narrowed.spec.luau \
    tests/acceptance/c0649/narrowed.spec.luau \
    tests/acceptance/c0650/pinned.spec.luau \
    tests/acceptance/c0198/narrowed.spec.luau; do
    cp "$PWD/$rel" "$clone/pickman/$rel"
  done
  if grep -q '"LobbyPlaceId"' "$clone/pickman/default.project.json"; then
    (
      cd "$clone/pickman"
      python3 - <<'PY'
from pathlib import Path

def replace_exact(rel, pairs):
    p = Path(rel)
    s = p.read_text()
    for old, new in pairs:
        assert old in s, f"missing {old!r} in {rel}"
        s = s.replace(old, new)
    p.write_text(s)

replace_exact("default.project.json", [
    ('"ToLobby"', '"ToPortal"'),
    ('"LobbyStatus"', '"PortalStatus"'),
    ('"LobbyPlaceId"', '"PortalPlaceId"'),
])
replace_exact("src/shared/Logic/Flow/init.luau", [
    ("TAP TO RETURN TO THE LOBBY", "TAP TO RETURN TO THE PORTAL"),
    ("RETURNING TO THE LOBBY...", "RETURNING TO THE PORTAL..."),
    ("The lobby is not set up yet.", "The portal is not set up yet."),
])
replace_exact("src/server/Returns.luau", [
    ('WaitForChild("ToLobby")', 'WaitForChild("ToPortal")'),
    ('WaitForChild("LobbyStatus")', 'WaitForChild("PortalStatus")'),
    ('GetAttribute("LobbyPlaceId")', 'GetAttribute("PortalPlaceId")'),
])
replace_exact("src/client/FlowView.luau", [
    ('WaitForChild("ToLobby")', 'WaitForChild("ToPortal")'),
    ('WaitForChild("LobbyStatus")', 'WaitForChild("PortalStatus")'),
])
replace_exact("src/server/Continues.luau", [
    ("Start a game from the lobby.", "Start a game from the portal."),
    ('GetAttribute("LobbyPlaceId")', 'GetAttribute("PortalPlaceId")'),
])
PY
    )
  fi
  if ! grep -q '"PortalPlaceId"' "$clone/pickman/default.project.json"; then
    echo "c0737: the clone has no PortalPlaceId layout" >&2
    exit 2
  fi
  cd "$clone/pickman"
  lune run tests/run -- "${SPECS[@]}"
)

check "AC1: the 21 narrowed files are exactly the reviewed texts (masked SHA-256), with no assertion, case, or digest pin dropped" \
  lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: all 21 specs (including c0064/runtime and all 5 chained digest pins) pass on today's Lobby* layout" \
  lune run tests/run -- "${SPECS[@]}"
check "AC3: all 21 specs pass on f0187's Portal* rename layout (applied in a throwaway clone while LobbyPlaceId remains)" \
  portal_layout

finish
