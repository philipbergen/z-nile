#!/usr/bin/env bash
# Acceptance checks for c0726. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0726 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0726"

SPECS=(
  tests/acceptance/c0228/walls.spec.luau
  tests/acceptance/f0234/camera.spec.luau
  tests/acceptance/f0234/place.spec.luau
  tests/acceptance/f0235/camera.spec.luau
  tests/acceptance/f0235/pellets.spec.luau
  tests/acceptance/f0235/place.spec.luau
  tests/acceptance/f0236/glow.spec.luau
  tests/acceptance/f0236/pellets.spec.luau
  tests/acceptance/f0236/place.spec.luau
)

# AC3 proof (check.sh only, never promoted): run the 9 narrowed specs on f0568's namespaced layout in a throwaway
# clone of HEAD outside the repository. Before f0568 lands, apply origin/main's f0568 prototype.patch (excluding
# pickman/skills/pickman-arch/SKILL.md, which c0648 updated) and wrap HEAD's Main.client.luau into src/client/init.luau
# so the landed c0228/f0234/f0235 Main lines are preserved (f0568's prototype.patch predates them). Once f0568 lands
# (pickman/src/server/init.luau exists at HEAD), the clone runs on the real landed layout untouched.
namespaced() (
  set -euo pipefail
  head="$(git -C "$ZN_ROOT" rev-parse HEAD)"
  hold="$(mktemp -d "${TMPDIR:-/tmp}/c0726-namespaced.XXXXXX")"
  trap 'rm -rf "$hold"' EXIT
  clone="$hold/repo"
  git clone -q --no-checkout --shared "$ZN_ROOT" "$clone"
  if [[ "$(git -C "$clone" rev-parse --show-toplevel)" != "$(cd "$clone" && pwd -P)" ]]; then
    echo "c0726: $clone is not its own checkout" >&2
    exit 2
  fi
  git -C "$clone" checkout -q --detach "$head"
  if [[ ! -f "$clone/pickman/src/server/init.luau" ]]; then
    item="$(cd "$ZN_ROOT" && ./zn find f0568)"
    git -C "$ZN_ROOT" show "origin/main:$item/experiments/prototype.patch" >"$hold/prototype.patch"
    git -C "$clone" apply --exclude=pickman/skills/pickman-arch/SKILL.md "$hold/prototype.patch"
    git -C "$clone" show "$head:pickman/src/client/Main.client.luau" >"$hold/Main.client.luau"
    python3 - "$hold/Main.client.luau" "$clone/pickman/src/client/init.luau" <<'PY'
import pathlib, sys
src = pathlib.Path(sys.argv[1]).read_text(encoding="utf-8")
lines = src.splitlines()
i = 0
while i < len(lines) and (lines[i].startswith("--") or lines[i].strip() == ""):
    i += 1
body = "\n".join(lines[i:])
body = body.replace('require("./', 'require("@self/')
body = body.replace("@game/ReplicatedStorage/Shared/Logic/", "@game/ReplicatedStorage/Pickman/Logic/")
body = body.replace(
    'ReplicatedStorage:WaitForChild("Remotes")',
    'ReplicatedStorage:WaitForChild("Pickman"):WaitForChild("Remotes")',
)
indented = "\n".join(("\t" + ln if ln.strip() else "") for ln in body.splitlines())
out = (
    "--!strict\n"
    "local Client = {}\n"
    "local started = false\n"
    "function Client.start()\n"
    "\tif started then\n"
    "\t\treturn\n"
    "\tend\n"
    "\tstarted = true\n"
    f"{indented}\n"
    "end\n"
    "return Client\n"
)
pathlib.Path(sys.argv[2]).write_text(out, encoding="utf-8")
PY
  fi
  if ! grep -q '"Pickman"' "$clone/pickman/default.project.json" \
    || [[ ! -f "$clone/pickman/src/server/init.luau" ]] \
    || [[ ! -f "$clone/pickman/src/client/init.luau" ]]; then
    echo "c0726: the clone has no namespaced Pickman layout" >&2
    exit 2
  fi
  cd "$clone/pickman"
  lune run tests/run -- "${SPECS[@]}"
)

check "AC1: the 9 promoted specs are exactly the reviewed narrowed texts (masked SHA-256), with no assertion, case or count dropped" lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: all 9 narrowed specs pass on today's layout" lune run tests/run -- "${SPECS[@]}"
check "AC3: all 9 narrowed specs pass on f0568's namespaced layout (with HEAD's client Main preserved in init.luau until f0568 lands)" namespaced

finish
