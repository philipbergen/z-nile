#!/usr/bin/env bash
# Acceptance checks for d0603. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/d0603 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/d0603"

check "AC1: pickman_signal_jail CLI contract, outer-sandbox probe, non-macOS --require refusal and fallback, and tests/run delegation guards" \
  lune run tests/run -- "$A/signal-jail.spec.luau"

check "AC2: live macOS signal confinement blocks outside signals (including -1), allows in-jail signalling, setugid bits, and tests/run delegation, and refuses file-only outer sandbox" \
  bash -c '
    set -euo pipefail
    source lib/fence.sh
    d="$PWD/.cache/d0603-ac2"
    rm -rf "$d"
    mkdir -p "$d"
    out_pid=
    cleanup() {
      if [[ -n ${out_pid:-} ]]; then
        kill "$out_pid" 2>/dev/null || true
        wait "$out_pid" 2>/dev/null || true
      fi
      rm -rf "$d"
    }
    trap cleanup EXIT

    if [[ $(uname -s) != Darwin ]]; then
      if pickman_signal_jail --require -- /bin/sh -c "touch \"$d/ran\""; then
        echo "non-macOS --require unexpectedly succeeded" >&2
        exit 1
      fi
      [[ ! -e "$d/ran" ]] || { echo "non-macOS --require ran command" >&2; exit 1; }
      got=$(pickman_signal_jail -- /bin/sh -c '\''printf "%s" "$PICKMAN_SIGNAL_JAIL"'\'')
      [[ "$got" == none ]] || { echo "non-macOS fallback PICKMAN_SIGNAL_JAIL=$got, want none" >&2; exit 1; }
      exit 0
    fi

    # 1. Outside trap process; live signal confinement inside fresh signal jail
    bash -c '\''trap "echo HIT > \"$1/hit\"" URG; echo $$ > "$1/pid"; sleep 20'\'' _ "$d" &
    out_pid=$!
    for _ in $(seq 1 100); do [[ -s "$d/pid" ]] && break; sleep 0.02; done
    target=$(cat "$d/pid")
    [[ -n "$target" ]] || { echo "outside trap did not start" >&2; exit 1; }

    pickman_signal_jail --require -- bash -c '\''
      set -euo pipefail
      d=$1 target=$2
      case "${PICKMAN_SIGNAL_JAIL:-}" in
        sandbox-*) ;;
        *) echo "expected fresh macOS signal jail (not outer sandbox), got PICKMAN_SIGNAL_JAIL=${PICKMAN_SIGNAL_JAIL:-}" >&2; exit 1 ;;
      esac
      if kill -0 "$target" 2>"$d/err0"; then
        echo "kill -0 outside process succeeded" >&2; exit 1
      fi
      grep -qF "Operation not permitted" "$d/err0" || { echo "expected Operation not permitted for kill -0, got: $(cat "$d/err0")" >&2; exit 1; }
      if kill -URG "$target" 2>"$d/errU"; then
        echo "kill -URG outside process succeeded" >&2; exit 1
      fi
      grep -qF "Operation not permitted" "$d/errU" || { echo "expected Operation not permitted for kill -URG, got: $(cat "$d/errU")" >&2; exit 1; }
      kill -URG -1 2>/dev/null || true
      /bin/sleep 10 &
      child=$!
      kill -0 "$child"
      kill -KILL "$child"
      wait "$child" 2>/dev/null || true
      touch "$d/suid"
      chmod 4700 "$d/suid"
      [[ -u "$d/suid" ]] || { echo "setuid bit not preserved in signal jail" >&2; exit 1; }
      chmod 2700 "$d/suid"
      [[ -g "$d/suid" ]] || { echo "setgid bit not preserved in signal jail" >&2; exit 1; }
    '\'' _ "$d" "$target"
    sleep 0.1
    [[ ! -e "$d/hit" ]] || { echo "signal escaped to outside process" >&2; exit 1; }

    # 2. Live unjailed lune run tests/run delegation (sets tests-run-sandbox and does not fail non-nesting)
    mkdir -p "$d/stub-bin"
    cat >"$d/stub-bin/lune" <<EOF
#!/bin/sh
printf "%s" "\$PICKMAN_SIGNAL_JAIL" > "$d/delegated-jail"
exit 0
EOF
    chmod +x "$d/stub-bin/lune"
    PATH="$d/stub-bin:$PATH" pickman_signal_jail --require -- lune run tests/run -- tests/meta/architecture.spec.luau
    [[ "$(cat "$d/delegated-jail")" == "tests-run-sandbox" ]] || { echo "delegated PICKMAN_SIGNAL_JAIL=$(cat "$d/delegated-jail"), want tests-run-sandbox" >&2; exit 1; }
    pickman_signal_jail --require -- env ZN_LUAU_SPECS=run lune run tests/run -- tests/meta/architecture.spec.luau

    # 3. Real file-only outer sandbox refusal proven by Go test with output proof marker
    proof="$d/file-only-proof"
    out=$(GOCACHE="$PWD/.cache/d0603-ac2-go" ZN_SIGNAL_JAIL_REQUIRE_LIVE=1 ZN_SIGNAL_JAIL_PROOF_OUT="$proof" go -C go test -count=1 -v -run "^TestSignalJailRefusesFileOnlyOuterSandbox$" ./internal/proc 2>&1) || { printf "%s\n" "$out"; exit 1; }
    printf "%s\n" "$out"
    printf "%s\n" "$out" | grep -qF -- "--- PASS: TestSignalJailRefusesFileOnlyOuterSandbox" || { echo "missing --- PASS: TestSignalJailRefusesFileOnlyOuterSandbox" >&2; exit 1; }
    [[ -f "$proof" ]] && grep -qxF "refused:file-only-outer-sandbox" "$proof" || { echo "missing file-only outer sandbox refusal proof at $proof" >&2; exit 1; }
  '

check "AC3: canonical internal/proc signal guard, kernel Inspect, ParseLinuxProcStat, and guarded shell lifelines" \
  lune run tests/run -- "$A/proc-guard.spec.luau"

check "AC4: static go/ast sigguard check passes on z-nile/go and blocks unguarded kills, shell group-kills, and <=1 targets without injected SignalFunc" \
  lune run tests/run -- "$A/sigguard-ast.spec.luau"

check "AC5: z-nile/check.sh wires sigguard before signal-jailed go test, lists both in --plan, and suspend.GUARDS includes signal-jail.spec.luau" \
  lune run tests/run -- "$A/gate-wiring.spec.luau"

check "AC6: gofmt, native and cross-OS go vet, cmd/sigguard, and signal-jailed go test ./... pass across all of z-nile/go" \
  bash -c '
    set -euo pipefail
    source lib/fence.sh
    bad=$(cd go && gofmt -l .)
    [[ -z $bad ]] || { printf "gofmt needed:\n%s\n" "$bad" >&2; exit 1; }
    GOCACHE="$PWD/.cache/d0603-ac6-go" go -C go vet ./...
    GOCACHE="$PWD/.cache/d0603-ac6-go" GOOS=linux GOARCH=amd64 go -C go vet ./internal/proc ./internal/host ./internal/lunepin ./internal/where ./internal/sigguard ./cmd/sigguard
    GOCACHE="$PWD/.cache/d0603-ac6-go" GOOS=freebsd GOARCH=amd64 go -C go vet ./internal/proc ./internal/host ./internal/lunepin ./internal/where ./internal/sigguard ./cmd/sigguard
    GOCACHE="$PWD/.cache/d0603-ac6-go" go -C go run ./cmd/sigguard .
    GOCACHE="$PWD/.cache/d0603-ac6-go" pickman_signal_jail -- go -C go test -count=1 -timeout 300s ./...
  '

check "AC7: zz-execute, zz-review, zz-test, and children-need-a-lifeline updated and lessons --check passes" \
  lune run tests/run -- "$A/docs-and-lesson.spec.luau"

finish
