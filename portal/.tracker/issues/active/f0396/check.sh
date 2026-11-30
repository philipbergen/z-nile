#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0396"

check "AC1: Logic/StartLevel rules, keys, layout and text sizing" lune run tests/run -- "$A/start-level.spec.luau"
check "AC2: PickmanBests and Plays server authority and DataStore hand-off" lune run tests/run -- "$A/server.spec.luau"
check "AC3: LevelPicker and PlayButtons client UI, inputs and other cards unchanged" lune run tests/run -- "$A/client.spec.luau"
check "AC4: built portal place wiring and architecture map" lune run tests/run -- "$A/place.spec.luau"
check "AC5: portal architecture rules stay green" lune run tests/run -- tests/meta/architecture.spec.luau
finish
