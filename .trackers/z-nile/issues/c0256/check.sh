#!/usr/bin/env bash
# Acceptance checks for c0256. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to the project's tests/acceptance/c0256 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0256"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" run_re="$2" cache t log rc=0 passed
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0256-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off go build -o "$t/zn" ./cmd/zn &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" ZN_TEST_BIN="$t/zn" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/dispatch_exchange_test.go"
  ) >"$log" 2>&1 || rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log" || true)"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < 1)); then
    cat "$log"
    echo "want 1 passing test matching $run_re, got $passed (go test exit $rc)"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
  return 0
}

has() { grep -qF -- "$2" "$1" || { echo "$1 does not say: $2"; return 1; }; }
docs_stand() {
  local rc=0
  has go/cmd/zn/main.go '--answer "<text>" | --answer-file <path>' || rc=1
  has go/internal/cmd/stateutil/render.go '--answer "<text>" | --answer-file <path>' || rc=1
  has skills/zz-rules/SKILL.md '**Questions and answers** (c0256).' || rc=1
  has skills/zz-rules/SKILL.md 'A capture that stops with questions is retried as `retry new`, and its exchange moves to the issue it made.' || rc=1
  has skills/zz-rules/SKILL.md 'Under the dispatcher a capture asks before `./zn new`:' || rc=1
  has skills/z-idea/SKILL.md 'Under `./zn dispatch`, ask every question before this step:' || rc=1
  has README.md '`./zn dispatch retry <id> --answer <text>`' || rc=1
  return $rc
}

go_tidy() {
  local cache t rc=0
  local pkgs=(./internal/dispatch ./internal/cmd/dispatch ./internal/cmd/guardutil ./internal/porttest ./cmd/zn)
  local dirs=(internal/dispatch internal/cmd/dispatch internal/cmd/guardutil internal/porttest cmd/zn)
  cache=$(go_cache) || return 1
  bad=$(cd go && gofmt -l "${dirs[@]}") || return 1
  [[ -z $bad ]] || { echo "not gofmt-clean: $bad"; return 1; }
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0256-tidy.XXXXXX") || return 1
  (
    cd "$PWD/go" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off go vet "${pkgs[@]}" &&
      GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        pickman_signal_jail -- go test -count=1 -timeout 600s "${pkgs[@]}"
  ) || rc=$?
  rm -rf "$t"
  return "$rc"
}

check_ac10() {
  local bad
  bad=$(find "$A" -name '*.luau')
  [[ -z $bad ]] || { echo "acceptance/ holds Luau: $bad"; return 1; }
  bad=$(gofmt -l "$A") || return 1
  [[ -z $bad ]] || { echo "gofmt needed: $bad"; return 1; }
  return 0
}

check "AC1: the exchange names, renders, parses and orders messages; a loose date, a stray name, a gap, a repeat, a broken alternation, the 999 cap, seal tampering, and blank/oversized/NUL answers are refused" run_ac ac1 '^TestAC1_ExchangeFormatAndIntegrity$'
check "AC2: a re-run's prompt names the exchange folder and files in order for ask-only, asker re-run, no-reply and other-step forms, and a first run with no exchange is unchanged" run_ac ac2 '^TestAC2_PromptExchangeForms$'
check "AC3: retry --answer/--answer-file (including relative outside checkout) and edited questions.md store the answer, move questions.md aside, refuse unsafe inputs before moving, support --forget-exchange, recover answering half-state, and withdraw deleted questions" run_ac ac3 '^TestAC3_RetryAnswersAndSafety$'
check "AC4: a by-hand step while a question waits starts nothing, and a nested review step stopping with questions tells the author to ask and reads its parent exchange read-only" run_ac ac4 '^TestAC4_AnyStepAndNestedStop$'
check "AC5: dispatch new dry-run records nothing, keeps words dated, stops as needs the user naming retry new, rejects overwrite, clears legacy captures, and adopts pushed issues joining existing exchanges" run_ac ac5 '^TestAC5_CaptureLifecycleAndAdoption$'
check "AC6: a second round appends, earlier messages stay byte for byte, and the third run's prompt names all files in order" run_ac ac6 '^TestAC6_MultiRoundExchangeAppends$'
check "AC7: the usage help lines, zz-rules Dispatch section, z-idea step 2 and README name the answer input and the ask-before-creating rule" docs_stand
check "AC8: on verified quota, an attempt that already pushed or left questions.md ends the step's tries without invoking a fallback CLI" run_ac ac8 '^TestAC8_QuotaFallbackStopsAfterAction$'
check "AC9: touched Go packages are gofmt-clean, vet-clean, and their tests pass (including updated c0594 porttest goldens)" go_tidy
check "AC10: c0256/acceptance holds Go tests only (no .luau) and is gofmt-clean" check_ac10

finish
