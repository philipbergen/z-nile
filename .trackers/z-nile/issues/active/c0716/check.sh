#!/usr/bin/env bash
# Acceptance checks for c0716. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0716 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0716"

goenv() { env GOCACHE="$ZN_ROOT/.cache/go-build" GOTOOLCHAIN=local GOTELEMETRY=off "$@"; }

check_port_golden() {
  local bad work="$ZN_ROOT/.cache/c0716-port-$$" rc
  cmp tests/acceptance/c0594/port_golden_test.go go/internal/porttest/port_golden_test.go || return 1
  cmp tests/acceptance/c0594/golden-idea__draft-and-challenge.txt go/internal/porttest/testdata/port/golden-idea__draft-and-challenge.txt || return 1
  bad="$(gofmt -l tests/acceptance/c0594/port_golden_test.go go/internal/porttest/port_golden_test.go)" || return 1
  [[ -z $bad ]] || {
    echo "not gofmt-clean: $bad" >&2
    return 1
  }
  (cd go && goenv go vet ./internal/porttest) || return 1
  mkdir -p "$work" || return 1
  trap 'rm -rf "$work"' RETURN
  (cd go && goenv go build -buildvcs=false -o "$work/zn" ./cmd/zn) || return 1
  (cd go && ZN_PORT_BIN="$work/zn" ZN_PORT_GOLDEN= ZN_PORT_CAPTURE= ZN_PORT_AGAIN= \
    goenv go test -count=1 -timeout 300s -v -run '^TestPortGolden$/^(idea/draft-and-challenge|every_command_has_a_case_and_every_golden_a_case)$' ./internal/porttest) >"$work/log" 2>&1
  rc=$?
  ((rc == 0)) || grep -E -e '--- FAIL|differs|first difference|golden:|now: |panic|timed out|\.go:[0-9]+:' "$work/log" | head -40 >&2
  return "$rc"
}

check "AC1: the six edited promoted files match merge-base plus exact c0716 hunks and kill comment-join and deleted-assertion mutants, the four unmodified files keep their anchors, c0594/port_golden_test.go matches its Go twin, and no undeclared promoted spec, skill, doc, or runtime Go file changed" \
  lune run tests/run -- "$A/narrowed.spec.luau"
check "AC2: the narrowed and preserved Luau acceptance specs plus c0049/spec-isolation.spec.luau pass with ZN_LUAU_SPECS=run" \
  env ZN_LUAU_SPECS=run lune run tests/run -- \
  tests/acceptance/f0464/docs.spec.luau \
  tests/acceptance/c0116/docs.spec.luau \
  tests/acceptance/c0116/plan-cli.spec.luau \
  tests/acceptance/c0546/cli-and-basic-cmds.spec.luau \
  tests/acceptance/c0546/cli-parity.spec.luau \
  tests/acceptance/c0266/docs.spec.luau \
  tests/acceptance/c0636/narrowed.spec.luau \
  tests/acceptance/c0638/narrowed.spec.luau \
  tests/acceptance/c0049/spec-isolation.spec.luau
check "AC3: c0594/port_golden_test.go and its Go twin match byte-for-byte with golden-idea__draft-and-challenge.txt untouched, pass gofmt and go vet, and pass TestPortGolden/idea/draft-and-challenge" \
  check_port_golden

finish
