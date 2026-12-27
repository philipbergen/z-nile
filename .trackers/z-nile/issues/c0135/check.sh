#!/usr/bin/env bash
# Acceptance checks for c0135. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0135 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0135"

cli_test() { # <run pattern>
  local unformatted t bin rc=0
  unformatted=$(gofmt -l "$A/slugs_cli_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt needed: $unformatted" >&2; return 1; }
  "$ZN_ROOT/zn" --help >/dev/null || return 1
  bin="${ZN_GO_BIN:-$ZN_ROOT/.cache/bin/zn}"
  [[ -x $bin ]] || { echo "compiled zn binary missing: $bin" >&2; return 1; }
  t="$PWD/.cache/c0135-cli-$$-$RANDOM"
  rm -rf "$t" && mkdir -p "$t"
  TMPDIR="$t" ZN_ROOT="$ZN_ROOT" ZN_BIN="$bin" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
    pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$1" "$A/slugs_cli_test.go" >"$t.out" 2>&1 || rc=$?
  cat "$t.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestC0135AC' "$t.out"; then
    echo "no TestC0135AC case ran" >&2
    rc=1
  fi
  rm -rf "$t" "$t.out"
  return "$rc"
}

watchvet_test() { # <run pattern>
  local unformatted w rc=0
  unformatted=$(gofmt -l "$A/watchvet_slugs_test.go") || return 1
  [[ -z $unformatted ]] || { echo "gofmt needed: $unformatted" >&2; return 1; }
  w="$PWD/.cache/c0135-go-$$-$RANDOM"
  rm -rf "$w" "$w.tmp"
  mkdir -p "$w" "$w.tmp" && cp -R go/. "$w/" && cp "$A/watchvet_slugs_test.go" "$w/internal/trackerstate/c0135_watchvet_slugs_test.go" || return 1
  (
    cd "$w" && TMPDIR="$w.tmp" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off \
      pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$1" ./internal/trackerstate
  ) >"$w.out" 2>&1 || rc=$?
  cat "$w.out"
  if [[ $rc == 0 ]] && ! grep -q -- '--- PASS: TestC0135AC5' "$w.out"; then
    echo "no TestC0135AC5 case ran" >&2
    rc=1
  fi
  rm -rf "$w" "$w.tmp" "$w.out"
  return "$rc"
}

audit_real_clean() {
  local out
  out=$("$ZN_ROOT/zn" audit 2>&1 || true)
  printf '%s\n' "$out"
  printf '%s\n' "$out" | grep -q 'audit:' || { echo "zn audit produced no summary line" >&2; return 1; }
  if printf '%s\n' "$out" | grep -q 'slug-duplicate'; then
    echo "real tracker still has slug-duplicate errors" >&2
    return 1
  fi
  lune run tests/run -- tests/acceptance/c0082/cli.spec.luau
}

tidy() {
  local p=(internal/trackerfmt internal/trackerstate internal/cmd/audit internal/cmd/newcmd internal/cmd/stateutil internal/cmd/ready internal/cmd/query internal/cmd/work internal/cmd/watchcmd internal/cmd/remap)
  local bad imports
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0135's acceptance holds Luau: z-nile work is Go only" >&2; return 1; }
  imports=$(cd go && GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go list -f '{{range .Imports}}{{println .}}{{end}}' ./internal/trackerfmt) || return 1
  if printf '%s\n' "$imports" | grep -qE '^(znile/internal/cmd/|os/exec$)'; then
    echo "internal/trackerfmt must stay pure (no internal/cmd/ or os/exec), found:" >&2
    printf '%s\n' "$imports" | grep -E '^(znile/internal/cmd/|os/exec$)' >&2
    return 1
  fi
  bad=$(cd go && gofmt -l "${p[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad" >&2; return 1; }
  local t="$PWD/.cache/c0135-tidy-$$-$RANDOM" rc=0
  mkdir -p "$t"
  (
    cd go &&
      GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${p[@]/#/./}" &&
      TMPDIR="$t" GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off pickman_signal_jail -- go test -count=1 -timeout 600s "${p[@]/#/./}" ./internal/modtest
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check "AC1: new issue refuses a used issue slug in any root or state (origin or local, emergent included) with no offline hint and allows raft-only slugs" \
  cli_test '^TestC0135AC1$'
check "AC2: new raft refuses a used raft slug (live or retired, origin or local), raft-plan and zn ready allocate free suffixed slugs" \
  cli_test '^TestC0135AC2$'
check "AC3: zn audit reports distinct-id duplicate slugs once with kind-specific hints, list keeps working, and compact refuses" \
  cli_test '^TestC0135AC3$'
check "AC4: watch-net allocates free suffixed slugs for slow-tier-red, suite-red, and watch-map-miss and deduplicates open suffixed items" \
  cli_test '^TestC0135AC4$'
check "AC5: trackerstate.VetWatchNetCommit accepts bare or base-<n> (n >= 2) and rejects invalid suffixes for all three watch-net slugs" \
  watchvet_test '^TestC0135AC5$'
check "AC6: zz-rules documents the slug rule and z-idea documents what to do when new issue refuses a taken slug" \
  cli_test '^TestC0135AC6$'
check "AC7: real tracker audits with zero slug-duplicate errors and overridden c0082/cli.spec.luau passes" \
  audit_real_clean
check "AC8: acceptance holds no Luau, internal/trackerfmt stays pure, and touched Go packages plus modtest pass gofmt, go vet, and go test under pickman_signal_jail" \
  tidy

finish
