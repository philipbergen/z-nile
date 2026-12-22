#!/usr/bin/env bash
# Acceptance checks for f0568. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0568 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0568"

check "AC1: Pickman builds namespaced in default.project.json and portal/games.project.json with no legacy roots, all requires resolving, lazy shared Mains, and lobby unchanged" bash -c 'lune run tests/run -- "$1/place.spec.luau" && { [[ ! -d "$2" ]] || { s=src; l=lobby; git diff --quiet "$(git merge-base origin/main HEAD)" -- "$l.project.json" "$s/$l"; }; }' _ "$A" "$HERE/acceptance"
check "AC2: Pickman server entry module runs nothing at load, start(context) returns promptly and is idempotent, and admission is enforced across Bests, Sessions, Continues and Returns" lune run tests/run -- "$A/server.spec.luau"
check "AC3: Pickman client entry module runs nothing at load, start() boots all 11 adapters in order on Pickman.Remotes, fires Ready once, and is idempotent" lune run tests/run -- "$A/client.spec.luau"
check "AC4: Pickman integrates end-to-end with f0550 Host and Dispatch and boots standalone via Bootstrap server and client scripts" lune run tests/run -- "$A/hosted.spec.luau"
check "AC5: pickman-arch Layout and pickman/architecture.md document Pickman's namespaced paths, bootstraps, sibling-project effect, and cross-project exception" lune run tests/run -- "$A/docs.spec.luau"
check "AC6: pickman and portal structural, home, and place library checks pass" bash -c 'lune run tests/run -- tests/meta/architecture.spec.luau tests/meta/home.spec.luau tests/place/library.spec.luau && (cd "$ZN_ROOT/portal" && lune run tests/run -- tests/meta/architecture.spec.luau tests/meta/home.spec.luau tests/place/library.spec.luau)'

finish
