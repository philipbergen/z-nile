#!/usr/bin/env bash
# Acceptance checks for d0426. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0426 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0426"
FENCE="$PWD/lib/fence.sh"

# gotest <ac> <args...>: run matching TestD0426AC<ac>_ cases in the signal jail, requiring >=1 PASS and zero FAIL/SKIP.
gotest() {
  local n=$1 log rc tmpdir
  shift
  tmpdir="${TMPDIR:-$PWD/.cache/.tmp}"
  mkdir -p "$tmpdir" || return 1
  log=$(mktemp "$tmpdir/d0426-ac$n.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && ZN_ROOT="$ZN_ROOT" GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -timeout 300s "$@") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestD0426AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac7_hygiene() {
  local pkgs=(./internal/kzone ./internal/cmd/kzone ./internal/host ./internal/cmd/work ./internal/cmd/board ./internal/web ./internal/livecmd ./cmd/zn ./internal/modtest)
  local unfmt
  gotest 7 -run "^TestD0426AC7_" "$A/d0426_acceptance_test.go" &&
    (
      source "$FENCE" && cd "$PWD/go" && export GOTELEMETRY=off ZN_TEST_POOL=off &&
        unfmt="$(gofmt -l "${pkgs[@]}" "$A/d0426_acceptance_test.go")" &&
        { [[ -z $unfmt ]] || { echo "gofmt: $unfmt"; return 1; }; } &&
        go vet "${pkgs[@]}" &&
        pickman_signal_jail -- go run ./cmd/sigguard . &&
        pickman_signal_jail -- go test -count=1 "${pkgs[@]}"
    )
}

check "AC1: internal/kzone parses data.kalloc.1024, resolves defaults/TOML/env thresholds, handles malformed settings and unavailable zprint cleanly" gotest 1 -run "^TestD0426AC1_" "$A/d0426_acceptance_test.go"
check "AC2: ./zn kzone prints count and both levels, supports --json and --guard, and works inside host/plain git repos and outside any repo" gotest 2 -run "^TestD0426AC2_" "$A/d0426_acceptance_test.go"
check "AC3: z-nile/tests/run.luau runs zn kzone --guard (refuse/warn/ok) before zn run --time 3600 and z-nile/lib/kzone.sh delegates to match [kzone]" gotest 3 -run "^TestD0426AC3_" "$A/d0426_acceptance_test.go"
check "AC4: ./zn work next appends the kzone line to Stops messages when readable and omits it when unavailable" gotest 4 -run "^TestD0426AC4_" "$A/d0426_acceptance_test.go"
check "AC5: static board and live app expose and render the same three kzone numbers with zero purple, survive renderTop, stay hidden when unavailable, and add no route" gotest 5 -run "^TestD0426AC5_" "$A/d0426_acceptance_test.go"
check "AC6: z-nile/scripts/kzone-leak-check.sh runs 3 gate passes, waits (300s default), prints readings/diff/limit (1000 default), and enforces boundary/failure/unreadable exits" gotest 6 -run "^TestD0426AC6_" "$A/d0426_acceptance_test.go"
check "AC7: zz-execute and zz-review add single-gate guidance, acceptance/ has zero .luau files, and Go hygiene/tests pass" ac7_hygiene

finish
