#!/usr/bin/env bash
# Acceptance checks for f0808. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered acceptance suite (Go): here before `./zn done`, promoted to z-nile/tests/acceptance/f0808 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/f0808"
FENCE="$PWD/lib/fence.sh"

run_ac_test() {
  local name=$1 log rc unformatted tmpbase
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0808 acceptance must hold no .luau files"; return 1; }
  "$ZN_ROOT/zn" version >/dev/null || return 1
  tmpbase="${TMPDIR:-$PWD/.cache/.tmp}"
  mkdir -p "$tmpbase" || return 1
  log=$(mktemp "$tmpbase/f0808-ac.XXXXXX") || return 1
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off GOTOOLCHAIN=local F0808_TOP="$ZN_ROOT" &&
      pickman_signal_jail -- go test -count=1 -v -timeout 180s -run "^${name}$" "$A/scratch_init_test.go"
  ) >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${name} \(" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

ac5() {
  local unformatted
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "f0808 acceptance must hold no .luau files"; return 1; }
  stylua --check tests/lib/scratch.luau tests/lib/fence.luau || return 1
  selene --quiet tests/lib/scratch.luau tests/lib/fence.luau || return 1
  unformatted=$(cd "$PWD/go" && gofmt -l ./internal/scratch ./internal/setup ./internal/livecmd ./cmd/zn) || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      export GOTELEMETRY=off GOTOOLCHAIN=local &&
      go vet ./internal/scratch ./internal/setup ./internal/livecmd ./cmd/zn &&
      go run ./cmd/sigguard . &&
      pickman_signal_jail -- go test -count=1 -timeout 240s ./internal/scratch ./internal/setup ./internal/livecmd ./cmd/zn
  )
}

check "AC1: zn init --scratch verifies macOS APFS scratch volume, writes only unprivileged state and XDG config.toml, prints privileged commands without executing them, and rejects invalid flags/symlinks" run_ac_test TestF0808AC1_InitScratchWorkflow
check "AC2: machine-local config enforces strict [scratch]/dir TOML parsing, symlink safety, and ZN_SCRATCH_DIR > config > unset precedence across shell and Luau readers" run_ac_test TestF0808AC2_ConfigParserAndPrecedence
check "AC3: z-nile/check.sh and z-nile/lib/gobuild.sh read machine-local config on every invocation when ZN_SCRATCH_DIR is unset and fail closed on malformed config" run_ac_test TestF0808AC3_CheckAndGobuildConfigFallback
check "AC4: z-nile/tests/lib/fence.luau and zn live pool-exec read machine-local config when ZN_SCRATCH_DIR is unset while isolating jailed specs and failing closed on malformed config" run_ac_test TestF0808AC4_FenceAndPoolConfigFallback
check "AC5: modified Go packages and Luau helpers pass gofmt, go vet, sigguard, go test, stylua, and selene under pickman_signal_jail with no Luau in acceptance/" ac5

finish
