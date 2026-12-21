#!/usr/bin/env bash
# Acceptance checks for c0649. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0649 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0649"

# Work outside `check` is limited to running a spec through `tests/run` (which AC_LIST=1 list mode refuses),
# `./zn members` and other cheap reads; everything else goes inside `check`.

# The 48 narrowed specs (39 promoted, 9 place), and the specs that read them or run tests/runtime/structure.luau in a
# built place (c0064/runtime, c0003/scripts, c0063/narrowed), from pickman's home.
SPECS=(
  tests/acceptance/c0002/place-rules.spec.luau
  tests/acceptance/c0041/graph-game.spec.luau
  tests/acceptance/c0041/place-game.spec.luau
  tests/acceptance/c0106/narrow-adapter.spec.luau
  tests/acceptance/c0150/narrowed.spec.luau
  tests/acceptance/c0159/narrowed.spec.luau
  tests/acceptance/d0105/adapter.spec.luau
  tests/acceptance/f0013/place.spec.luau
  tests/acceptance/f0014/place.spec.luau
  tests/acceptance/f0018/adapter.spec.luau
  tests/acceptance/f0019/place.spec.luau
  tests/acceptance/f0027/place.spec.luau
  tests/acceptance/f0028/place.spec.luau
  tests/acceptance/f0029/jump.spec.luau
  tests/acceptance/f0029/place.spec.luau
  tests/acceptance/f0030/place.spec.luau
  tests/acceptance/f0031/adapter.spec.luau
  tests/acceptance/f0031/place.spec.luau
  tests/acceptance/f0032/adapters.spec.luau
  tests/acceptance/f0033/adapters.spec.luau
  tests/acceptance/f0054/adapters.spec.luau
  tests/acceptance/f0100/place.spec.luau
  tests/acceptance/f0101/place.spec.luau
  tests/acceptance/f0102/place.spec.luau
  tests/acceptance/f0104/place.spec.luau
  tests/acceptance/f0109/place.spec.luau
  tests/acceptance/f0110/adapters.spec.luau
  tests/acceptance/f0126/adapters.spec.luau
  tests/acceptance/f0126/controls.spec.luau
  tests/acceptance/f0143/controls.spec.luau
  tests/acceptance/f0143/hud.spec.luau
  tests/acceptance/f0143/place.spec.luau
  tests/acceptance/f0146/controls.spec.luau
  tests/acceptance/f0146/flow.spec.luau
  tests/acceptance/f0146/place.spec.luau
  tests/acceptance/f0147/hud.spec.luau
  tests/acceptance/f0158/place.spec.luau
  tests/acceptance/f0186/gameover.spec.luau
  tests/acceptance/f0186/submit.spec.luau
  tests/place/bests-open.spec.luau
  tests/place/camera-pad.spec.luau
  tests/place/decline-during-revive.spec.luau
  tests/place/flow-rank-prompt.spec.luau
  tests/place/hud-shots.spec.luau
  tests/place/revives-view.spec.luau
  tests/place/sticks-pads.spec.luau
  tests/place/structure.spec.luau
  tests/place/touch-adapters.spec.luau
  tests/acceptance/c0064/runtime.spec.luau
  tests/acceptance/c0003/scripts.spec.luau
  tests/acceptance/c0063/narrowed.spec.luau
)

# AC4's proof (check.sh only, never promoted): the same specs on f0568's namespaced layout. It clones this checkout's
# HEAD outside the repository, applies f0568's prototype (origin/main's copy of its experiments/prototype.patch)
# unless the tree already has f0568's layout (pickman/src/server/init.luau, once f0568 has landed), and runs SPECS in
# the clone's pickman home. The clone is removed on every exit, and git names it only once it is checked to be its own
# top-level checkout.
namespaced() (
  set -euo pipefail
  head="$(git -C "$ZN_ROOT" rev-parse HEAD)"
  hold="$(mktemp -d "${TMPDIR:-/tmp}/c0649-namespaced.XXXXXX")"
  trap 'rm -rf "$hold"' EXIT
  clone="$hold/repo"
  git clone -q --no-checkout --shared "$ZN_ROOT" "$clone"
  if [[ "$(git -C "$clone" rev-parse --show-toplevel)" != "$(cd "$clone" && pwd -P)" ]]; then
    echo "c0649: $clone is not its own checkout" >&2
    exit 2
  fi
  git -C "$clone" checkout -q --detach "$head"
  if [[ ! -f "$clone/pickman/src/server/init.luau" ]]; then
    # f0568's prototype as origin/main has it, so a branch cannot change what this proves
    item="$(cd "$ZN_ROOT" && ./zn find f0568)"
    git -C "$ZN_ROOT" show "origin/main:$item/experiments/prototype.patch" >"$hold/prototype.patch"
    # c0648 updated pickman/skills/pickman-arch/SKILL.md on origin/main; exclude that doc file so the layout patch applies
    git -C "$clone" apply --exclude=pickman/skills/pickman-arch/SKILL.md "$hold/prototype.patch"
  fi
  # the tree must have f0568's layout, or this proves nothing
  if ! grep -q '"Pickman"' "$clone/pickman/default.project.json" || [[ ! -f "$clone/pickman/src/server/init.luau" ]]; then
    echo "c0649: the clone has no namespaced Pickman layout" >&2
    exit 2
  fi
  cd "$clone/pickman"
  lune run tests/run -- "${SPECS[@]}"
)

check "AC1: tests/lib/moved finds each Pickman path as written in today's layout or where f0568 moves it, refuses a half-moved place, and builds the stubs (with WaitForChild bound to the built place's layout)" lune run tests/run -- "$A/moved.spec.luau"
check "AC2: the 39 promoted specs, the 9 place specs, tests/runtime/structure.luau and tests/lib/moved.luau are exactly the reviewed narrowed texts" lune run tests/run -- "$A/narrowed.spec.luau"
check "AC3: every narrowed spec, and the specs that read them or run the runtime structure check, pass on today's layout" lune run tests/run -- "${SPECS[@]}"
check "AC4: the same specs pass on f0568's namespaced layout (a clone outside the repository with f0568's prototype)" namespaced
# AC5 matches the helpers sentence by its end, so c0650's own edit of the same skill (its layout paragraph, or a helper
# added to the list) does not turn it red
check "AC5: the pickman-test skill lists tests/lib/moved among pickman's helpers, tells a spec to find Pickman's paths through it, and says a half-moved place is an error" bash -c 'grep -qE "\`moved\`[^.]* are pickman.s helpers" "$1" && grep -qF "go through \`@tests/lib/moved\`" "$1" && grep -qF "half-moved, an error" "$1"' _ skills/pickman-test/SKILL.md

finish
