#!/usr/bin/env bash
# Acceptance checks for c0554. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0554 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0554"

run_cmd_dispatch() {
  local cmds_go="$ZN_ROOT/z-nile/go/cmd/zn/commands.go"
  local reach="$ZN_ROOT/z-nile/reach-check.luau"
  if [[ -d $HERE/acceptance ]]; then
    [[ -f $cmds_go ]] || {
      echo "missing $cmds_go (requires c0447)" >&2
      return 1
    }
    local name
    for name in renumber compact remap migrate board; do
      [[ -f "$ZN_ROOT/z-nile/engine/cmd/${name}.luau" ]] || {
        echo "missing legacy engine cmd: $name" >&2
        return 1
      }
      if grep -qF "\"$name\"" "$cmds_go"; then
        echo "commands.go must not list $name before Wave 5 (c0524)" >&2
        return 1
      fi
    done
    [[ -f $reach ]] || {
      echo "missing $reach (requires c0447)" >&2
      return 1
    }
    (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/reach-check") || return 1
  fi
  lune run tests/run -- "$A/cmd-dispatch.spec.luau"
}

run_parity_cmds() {
  local parity="$ZN_ROOT/z-nile/go-parity.luau"
  if [[ -f $parity ]]; then
    mkdir -p "$ZN_ROOT/.cache"
    local tmp
    tmp="$(mktemp -d "$ZN_ROOT/.cache/c0554-bin.XXXXXX")"
    trap 'rm -rf "$tmp"' RETURN
    mkdir -p "$tmp/home" "$tmp/tmp"
    (
      cd "$ZN_ROOT/z-nile/go" &&
        HOME="$tmp/home" TMPDIR="$tmp/tmp" GOTMPDIR="$tmp/tmp" \
        GOCACHE="$tmp/go-build" GOPATH="$tmp/gopath" \
        CGO_ENABLED=0 GOTOOLCHAIN=local GOTELEMETRY=off \
        go build -buildvcs=false -o "$tmp/zn" ./cmd/zn
    ) || return 1
    (cd "$ZN_ROOT" && lune run "$ZN_ROOT/z-nile/go-parity" -- --go-bin "$tmp/zn" "$A/parity-cmds.spec.luau")
  elif [[ -d $HERE/acceptance ]]; then
    echo "missing $parity (requires c0447)" >&2
    return 1
  else
    lune run tests/run -- "$A/parity-cmds.spec.luau"
  fi
}

check "AC1: Go idutil, renumber, and migrate pass unit tests and black-box ID-rewriting, KeepRecords, renumber, and legacy-migration checks" \
  lune run tests/run -- "$A/idutil-renumber-migrate.spec.luau"
check "AC2: Go compact and remap pass unit tests and black-box compaction, remap, scratch-worktree safety, and provenance-settlement checks" \
  lune run tests/run -- "$A/compact-remap.spec.luau"
check "AC3: Go board package passes unit tests and black-box depgraph, stats, chart, history, provenance, themes/units, JSON-encoding, and board CLI checks" \
  lune run tests/run -- "$A/board-pkg.spec.luau"
check "AC4: cmd/zn dispatches all 5 Wave B4 commands natively, enforces GuardRepoRoot and host refusal, and preserves Luau and commands.go" \
  run_cmd_dispatch
check "AC5: c0447 go-parity harness passes across all 5 Wave B4 commands" \
  run_parity_cmds
check "AC6: Wave B4 Go packages pass gofmt, go vet, stdlib-only/no-CGO, doc-comments, and live-spec watch checks" \
  lune run tests/run -- "$A/go-hygiene.spec.luau"

finish
