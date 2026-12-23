#!/usr/bin/env bash
# Acceptance checks for f0742. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/f0742 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0742"

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$PWD/.cache/go-build"
}

# Runs one sequestered Go test file overlaid into its package inside the signal jail.
gotest() { # <package dir under go/internal> <test file> <pattern> <want cases>
  local pkg=$1 file=$2 pattern=$3 want=$4 w="$PWD/.cache/f0742-go-$$-$RANDOM" cache rc n
  cache=$(go_cache) || return 1
  rm -rf "$w"
  mkdir -p "$w" || return 1
  printf '{"Replace":{"%s":"%s"}}\n' "$PWD/go/internal/$pkg/f0742_$file" "$A/$file" >"$w/overlay.json"
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -v -timeout 600s -overlay "$w/overlay.json" -run "$pattern" "./internal/$pkg") >"$w/out" 2>&1
  rc=$?
  cat "$w/out"
  n=$(grep -c -- '^--- PASS: TestF0742' "$w/out")
  if ((rc != 0)) || [[ $n != "$want" ]] || grep -q -- '--- SKIP:' "$w/out"; then
    echo "$n TestF0742 cases passed (want $want), exit $rc" >&2
    rc=1
  fi
  rm -rf "$w"
  return "$rc"
}

ac7() {
  local doc=claude-56-posture.md s
  [[ -f $doc ]] || { echo "missing $doc" >&2; return 1; }
  for s in "opus_56_posture:" "128000" "16000 / 64000" "older-claude" "cross-cli" "both" "neither"; do
    grep -qF -- "$s" "$doc" || { echo "$doc lacks: $s" >&2; return 1; }
  done
  # One-time f0742 exact delivery assertions (kept in check.sh per zz-test "Pin rules, not today's set").
  local models="$ZN_ROOT/.models.toml"
  grep -qF -- 'model = "claude-sonnet-5-6"' "$models" || { echo "$models lacks claude-sonnet-5-6" >&2; return 1; }
  grep -qF -- 'light = { model = "claude-sonnet-5-6", effort = "medium" }' "$models" || { echo "$models lacks [clis.claude].light = claude-sonnet-5-6" >&2; return 1; }
  for s in "max_tokens = 300000" "max_tokens = 500000" "max_tokens = 2000000" "max_tokens = 3000000" "max_tokens = 12000000"; do
    grep -qF -- "$s" "$models" || { echo "$models lost kill cap: $s" >&2; return 1; }
  done
  grep -qF -- '"claude-sonnet-5-6"' go/internal/setup/models.go || { echo "setup/models.go lacks claude-sonnet-5-6" >&2; return 1; }
  grep -qF -- 'Claude Sonnet 5.6' go/internal/setup/models.go || { echo "setup/models.go lacks Claude Sonnet 5.6 label" >&2; return 1; }
  [[ -z "$(gofmt -l "$PWD/go" "$A")" ]] || { gofmt -l "$PWD/go" "$A"; return 1; }
  go -C "$PWD/go" vet ./... || return 1
  go -C "$PWD/go" run ./cmd/sigguard . || return 1
  local cache
  cache=$(go_cache) || return 1
  (source "$PWD/lib/fence.sh" && cd "$PWD/go" &&
    GOCACHE="$cache" GOTOOLCHAIN=local GOTELEMETRY=off GOFLAGS=-buildvcs=false \
    pickman_signal_jail -- go test -count=1 -timeout 600s ./internal/modelstep ./internal/setup ./internal/cmd/dispatch ./internal/cmd/idea) || return 1
  # Stub claude under $ZN_ROOT/.cache/ so doctor.OutsideCache allows --dry-run inside ac.sh's check fence.
  local eval_tmp="$ZN_ROOT/.cache/f0742-eval-$$-$RANDOM" eval_out eval_rc
  mkdir -p "$eval_tmp/bin" || return 1
  printf '#!/bin/sh\nexit 0\n' >"$eval_tmp/bin/claude" || { rm -rf "$eval_tmp"; return 1; }
  chmod +x "$eval_tmp/bin/claude" || { rm -rf "$eval_tmp"; return 1; }
  eval_out=$(PATH="$eval_tmp/bin:$PATH" "$ZN_ROOT/zn" eval zz-review --model light --cli claude --dry-run 2>&1)
  eval_rc=$?
  rm -rf "$eval_tmp"
  printf '%s\n' "$eval_out"
  ((eval_rc == 0)) || return "$eval_rc"
  printf '%s\n' "$eval_out" | grep -qF -- "claude-sonnet-5-6-medium" || { echo "eval --dry-run did not resolve claude-sonnet-5-6-medium" >&2; return 1; }
}

check "AC1: root .models.toml (parsed via internal/tomlx) moves Sonnet off 5-5, keeps caps > 128000 and non-Claude valid, gates Opus on posture, and ParsePostureRecord fails closed" gotest modelstep ac1_pins_and_posture_test.go '^TestF0742AC1_' 1
check "AC2: setup seed moves Sonnet off 5-5 and keeps Opus on 5-5 while blocked" gotest setup ac2_setup_seed_test.go '^TestF0742AC2_' 1
check "AC3: modelstep strips deprecated thinking.type from CLAUDE_CODE_EXTRA_BODY on claude-cli only and Argv emits no deprecated flags" gotest modelstep ac3_thinking_sanitize_test.go '^TestF0742AC3_' 1
check "AC4: modelstep classifies stop_reason refusal as refusal (never ok or quota), preserves detail, and FinalAnswer returns empty" gotest modelstep ac4_refusal_classification_test.go '^TestF0742AC4_' 1
check "AC5: modelstep classifies schema_enforcement_failed and Bedrock 400 equivalents end-to-end, FinalAnswer returns empty, and Drive retries at most once" gotest modelstep ac5_schema_failure_retry_test.go '^TestF0742AC5_' 1
check "AC6: dispatch retries schema_enforcement_failed at most once on primary or fallback CLI and never falls back cross-CLI on refusal or schema failure" gotest cmd/dispatch ac6_dispatch_no_refusal_fallback_test.go '^TestF0742AC6_' 1
check "AC7: exact f0742 delivery pins, posture record, Go hygiene, package tests, and fenced eval dry-run (asserting claude-sonnet-5-6-medium) pass" ac7

finish
