#!/usr/bin/env bash
# Acceptance checks for c0702. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0702 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0702"
FENCE="$PWD/lib/fence.sh"

# run_probe <n>: copy z-nile/go to a throwaway dir under TMPDIR (outside the repo), inject c0702_test.go into internal/cmd/stagegate,
# and run TestC0702AC<n>_ inside the signal jail.
run_probe() (
  local n=$1 work="" log rc
  trap '[[ -n $work ]] && rm -rf -- "${work:?}"' EXIT
  work=$(mktemp -d "${TMPDIR:-/tmp}/c0702-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$work/go" || return 1
  cp "$A/c0702_test.go" "$work/go/internal/cmd/stagegate/c0702_test.go" || return 1
  log="$work/ac$n.log"
  (source "$FENCE" && cd "$work/go" && GOTELEMETRY=off C0702_TOP="$ZN_ROOT" \
    pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^TestC0702AC${n}_" ./internal/cmd/stagegate) >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -q -- "--- PASS: TestC0702AC${n}_" "$log" || grep -qE -- "--- (FAIL|SKIP): " "$log"; then
    tail -n 80 "$log"
    return 1
  fi
  grep -E 'stagegate\.Audit real repo:' "$log" || true
)

ac4() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && \
    pickman_signal_jail -- go test -count=1 ./internal/gitx ./internal/cmd/audit ./internal/cmd/stagegate ./internal/cmd/land ./internal/cmd/dispatch ./internal/modtest)
}

check "AC1: stagegate.Audit invokes no git archive, git init, git add, or tar and creates no temp directory in home" run_probe 1
check "AC2: stagegate.Audit matches exported audit.RunAudit and audit.Membership across error, clean, special-path, tree-SHA, and fail-closed cases" run_probe 2
check "AC3: stagegate.Audit on the real repository HEAD~1..HEAD completes in under 5 seconds with zero timeout failures" run_probe 3
check "AC4: z-nile/go is gofmt-, vet-, and sigguard-clean and gitx, audit, stagegate, land, dispatch, and modtest suites pass" ac4

finish
