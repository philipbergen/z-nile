#!/usr/bin/env bash
# Acceptance checks for f0874. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite: here before `zn done`, promoted to z-nile/tests/acceptance/f0874 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0874"

pin() {
  local want=$1 file=$2 got
  got=$(sed -E "s|[fdcR][0-9]{4}|ID|g" "$file" | shasum -a 256 | cut -d" " -f1)
  if [[ "$got" != "$want" ]]; then
    echo "digest mismatch for $file: got $got" >&2
    return 1
  fi
}

run_ac1() {
  pin "ae610ce72e95b6ad8f0f4e86be0955646f42e3ddc2c28678b092c55e59f8bffc" "$A/pdi_index_and_hygiene_test.go" &&
    (cd go && pickman_signal_jail -- go test -v -count=1 "$A/pdi_index_and_hygiene_test.go")
}

run_ac2() {
  pin "63a809bdcce064f75b5b7d8960112009285c9766541ed67da813e87439f822b4" "$A/pdi_owner_routes_test.go" &&
    (cd go && pickman_signal_jail -- go test -v -count=1 "$A/pdi_owner_routes_test.go")
}

run_ac3() {
  pin "148f04187c92ef0c3a9f1fe5204299a5fb41e97e4713003c2e09605f832b379b" "$A/outbox-ui.test.mjs" &&
    env ZN_APP_DIR="$PWD/app" node --test "$A/outbox-ui.test.mjs"
}

run_ac4() {
  ! find "$A" \( -name "*.spec.luau" -o -name "*.luau" \) | grep -q . &&
    (cd go && pickman_signal_jail -- go test -count=1 -run '^(TestRoutesAreTheReviewedSet|TestNoRouteOrMethodCanApprove)$' ./internal/web) &&
    (cd go && pickman_signal_jail -- go test -count=1 -run ^TestLiveSpecsWatchEveryGoSource$ ./cmd/znlive)
}

check "AC1: Go hygiene and trackerindex pre-encoded pre-gzipped GET /api/pdis indexing" run_ac1
check "AC2: Owner-token-guarded POST /api/pdis, /investigate, /promote, and /close lifecycle" run_ac2
check "AC3: #/outbox composer, live PDIs lane, Graduate & Close actions, maturing Ideas lane, and security/contrast" run_ac3
check "AC4: Zero .luau acceptance files, reviewed web route guards, and Go watch coverage" run_ac4

finish
