#!/usr/bin/env bash
# Acceptance checks for d0856. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `zn done`, promoted to its project's tests/acceptance/d0856 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0856"

# The digest of files as prep wrote them, ids masked so `zn ready` and `zn done` path rewrites cannot change it.
digest() { cat "$@" | sed -E "s|[fdcR][0-9]{4}|ID|g" | shasum -a 256 | cut -d" " -f1; }
same() { # <sha256> <files...>
  local want=$1 got
  shift
  got=$(digest "$@")
  [[ $got == "$want" ]] && return 0
  echo "digest mismatch for $* : got $got" >&2
  return 1
}
# Runs one sequestered Go test file from a copy of z-nile/go under the home's .cache, beside the named package's own files,
# under pickman_signal_jail, after checking its digest, and fails unless the named TestD0856 case ran and passed.
gotest() { # <sha256> <test file> <package dir> <test name>
  same "$1" "$A/$2" || return 1
  local w="$PWD/.cache/d0856-go-$$-$RANDOM" rc
  rm -rf "$w"
  mkdir -p "$w/$3" && cp -R go/. "$w/" && cp "$A/$2" "$w/$3/d0856_$2"
  rc=$?
  if [[ $rc == 0 ]]; then
    (cd "$w" && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -v -run "^$4\$" "./$3") >"$w.out" 2>&1
    rc=$?
    cat "$w.out"
    # never a vacuous pass: the file's case ran
    if [[ $rc == 0 ]] && ! grep -q -- "--- PASS: $4" "$w.out"; then
      echo "no $4 case ran" >&2
      rc=1
    fi
    rm -f "$w.out"
  fi
  rm -rf "$w"
  return "$rc"
}

T1=cc2b9f3b404f2635f9413bc09357928c73bd5afa55a7c0a40e6f2213a2964fbe
T2=66fa5f293491eed9f2c5ad5ceb9fc7198cd589eec9191a1ae76507691a1cd4aa
T3=a8d46d78bfe7115b63c0857fed04137930ccf4f8048389d7e6bf14322ac0dfcd
T4=91cbbeccecac7237be9f0b20a4c9f95d4ba975db33c3d475b83b1b066302b2f5

check "AC1: trackerfmt.ApplyOpenRule and trackerfmt.ValidateOpenRuleEdit insert and strictly validate a single Ruled (user, YYYY-MM-DD): line inside an existing unruled bullet under ## Open to the human" \
  gotest "$T1" ac1_openrule_test.go internal/trackerfmt TestD0856AC1_OpenRuleFormat
check "AC2: publish.GuardOptions.ValidateOpenRule fails closed when nil, authorizes open backlog issue edits when handled, and refuses active/done/retired and closed issue paths" \
  gotest "$T2" ac2_guard_test.go internal/publish TestD0856AC2_ValidateOpenRuleGuard
check "AC3: zn rule is registered, sorted, dispatched, conflict-refused, documented in usage, blocked by boundcmd outside --help, and refuses ZN_DISPATCH, ZN_APPROVE_SESSION, agent markers, and non-TTY stdin" \
  gotest "$T3" ac3_wiring_test.go cmd/zn TestD0856AC3_RuleWiringAndHumanGuards
check "AC4: human-terminal zn rule publishes a single Ruled line onto origin/main without requiring prepared-* or editing status:/design:, leaves origin/main untouched on refusals, and unblocks zn status preparing" \
  gotest "$T4" ac4_e2e_test.go cmd/zn TestD0856AC4_RulePublishesAndUnblocksStatusPreparing

finish
