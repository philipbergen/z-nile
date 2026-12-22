#!/usr/bin/env bash
# Acceptance checks for f0727. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0727 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0727"
FENCE="$PWD/lib/fence.sh"

gotest() {
  local ac=$1 file=$2 want=$3 log rc unformatted tmpbin="" znbin="${F0727_ZN:-}"
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0727 acceptance must hold no .luau files"; return 1; }
  if [[ -z $znbin ]] && ((ac != 4)); then
    tmpbin=$(mktemp "${TMPDIR:-/tmp}/f0727-zn.XXXXXX") || return 1
    (cd "$PWD/go" && GOTELEMETRY=off go build -buildvcs=false -o "$tmpbin" ./cmd/zn) || { rm -f "$tmpbin"; return 1; }
    znbin="$tmpbin"
  fi
  log=$(mktemp "${TMPDIR:-/tmp}/f0727-ac${ac}.XXXXXX") || { [[ -z $tmpbin ]] || rm -f "$tmpbin"; return 1; }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off F0727_TOP="$ZN_ROOT" F0727_ZN="$znbin" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  [[ -z $tmpbin ]] || rm -f "$tmpbin"
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/cmd/work ./internal/modtest ./internal/goaffected ./internal/handoff) || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0692_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -timeout 300s "$ZN_ROOT/z-nile/tests/acceptance/c0692/docs_test.go")
}

check "AC1: zn work fanout --dry-run --json fans out unblocked unclaimed idea/design issues obeying concurrency and model routing" gotest 1 fanout_test.go '^TestF0727AC1_'
check "AC2: zn work fanout plans and runs disjoint ready rafts concurrently while excluding overlapping, mixed-convention, unknown-path, and unapproved-upstream rafts" gotest 2 fanout_test.go '^TestF0727AC2_'
check "AC3: per-item stops (questions.md, pending approval, failing check.sh) isolate the item and transitive dependents while unrelated items complete" gotest 3 fanout_test.go '^TestF0727AC3_'
check "AC4: z-work (and embedded copy), zz-rules, and AGENTS.md defer to the zn work pull-loop (c0253, ./zn work fanout) as the single orchestration contract" gotest 4 fanout_test.go '^TestF0727AC4_'
check "AC5: Go hygiene (gofmt, go vet, sigguard, work/modtest/goaffected/handoff) and promoted c0692 doc test pass" ac5

finish
