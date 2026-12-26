#!/usr/bin/env bash
# Acceptance checks for c0433. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0433 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0433"
FENCE="$PWD/lib/fence.sh"

_c0433_bin_dir=""
_c0433_zn_bin=""
cleanup_c0433() {
  [[ -n $_c0433_bin_dir ]] && rm -rf -- "${_c0433_bin_dir:?}"
}
trap cleanup_c0433 EXIT

ensure_zn_bin() {
  if [[ -n ${_c0433_zn_bin:-} && -x $_c0433_zn_bin ]]; then
    return 0
  fi
  if [[ -n ${ZN_PREBUILT_ZN:-} && -x $ZN_PREBUILT_ZN ]]; then
    _c0433_zn_bin="$ZN_PREBUILT_ZN"
    return 0
  fi
  _c0433_bin_dir=$(mktemp -d "${TMPDIR:-/tmp}/c0433-zn.XXXXXX") || return 1
  _c0433_zn_bin="$_c0433_bin_dir/zn"
  (cd "$ZN_ROOT/z-nile/go" && GOTELEMETRY=off go build -o "$_c0433_zn_bin" ./cmd/zn) || return 1
}

if [[ -z ${AC_LIST:-} ]]; then
  ensure_zn_bin || exit 1
fi

run_ac() (
  local n=$1 work="" log rc
  trap '[[ -n $work ]] && rm -rf -- "${work:?}"' EXIT
  work=$(mktemp -d "${TMPDIR:-/tmp}/c0433-ac.XXXXXX") || return 1
  if [[ -n $(gofmt -l "$A/c0433_test.go") ]]; then
    echo "gofmt: $A/c0433_test.go is not formatted"
    return 1
  fi
  cp "$A/c0433_test.go" "$work/c0433_test.go" || return 1
  printf 'module c0433accept\n\ngo 1.24\n' >"$work/go.mod" || return 1
  log="$work/ac$n.log"
  (source "$FENCE" && cd "$work" && GOTELEMETRY=off C0433_TOP="$ZN_ROOT" C0433_GO_DIR="$ZN_ROOT/z-nile/go" C0433_ZN_BIN="$_c0433_zn_bin" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestC0433AC${n}_" .) >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestC0433AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    return 1
  fi
)

check "AC1: unknown or whitespace-only ZN_WORK_PROFILE makes every zn command exit non-zero listing known profiles" run_ac 1
check "AC2: unset ZN_WORK_PROFILE preserves existing behavior and writes no profile name" run_ac 2
check "AC3: real z-nile/work-profiles.toml validates, is read from origin/main, and malformed configs are refused" run_ac 3
check "AC4: zn work prints Work profile: <name> and enforces review_rounds, raft_required, merge, gate, and unapproved_guesses safely" run_ac 4
check "AC5: provenance rows, refs/zn/state/spend, and spend.d TSV rows carry the active profile while commit messages carry none" run_ac 5
check "AC6: review skills and filed reviews carry Profile:, and gh pr create/edit bodies preserve Profile: <name>" run_ac 6
check "AC7: zn metrics counts profiled and unprofiled spend and rework rows separately with exact percentages" run_ac 7
check "AC8: zn board output is invariant across profiles and strips profile= from provenance details" run_ac 8

finish