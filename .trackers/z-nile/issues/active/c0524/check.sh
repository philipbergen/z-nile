#!/usr/bin/env bash
# Acceptance checks for c0524. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0524 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0524"

check "AC1: zero legacy Luau/Perl/Lune-packaging/white-box-helper files remain and nativeGoCommands is complete" lune run tests/run -- "$A/cutover-tree.spec.luau"
check "AC2: root ./zn is a minimal Go-only launcher shim with fail-closed overrides and auto-build" lune run tests/run -- "$A/zn-shim.spec.luau"
check "AC3: permanent Go ./zn reach-check passes cleanly, fails closed on stray legacy files, and leaves done/ immutable" lune run tests/run -- "$A/reach-check.spec.luau"
check "AC4: native Go ./zn replace-file replaces symlinks atomically and refuses real directories" lune run tests/run -- "$A/replace-file.spec.luau"
check "AC5: Go-only znbuild.sh, native zn version, standalone zn app assets, and cutover Go unit tests pass" lune run tests/run -- "$A/native-build.spec.luau"
run_ac6() {
  lune run tests/run -- \
    "$A/gate-and-hooks.spec.luau" \
    tests/tooling/repo-fence.spec.luau \
    tests/tooling/fence-every-home.spec.luau \
    tests/tooling/own-acceptance-callers.spec.luau \
    tests/tooling/live-cli.spec.luau \
    tests/meta/scanning-loops.spec.luau \
    tests/acceptance/c0077/cache-paths.spec.luau \
    tests/acceptance/c0493/cachepaths-shared.spec.luau \
    tests/acceptance/c0049/spec-isolation.spec.luau \
    tests/acceptance/d0603/signal-jail.spec.luau \
    tests/acceptance/d0603/gate-wiring.spec.luau || return 1
  (cd "$ZN_ROOT/pickman" && lune run tests/run -- tests/meta/home.spec.luau) || return 1
  (cd "$ZN_ROOT/artillery" && lune run tests/run -- tests/meta/home.spec.luau)
}

run_ac7() {
  lune run tests/run -- "$A/docs-and-go.spec.luau" || return 1
  local d rc=0
  mkdir -p "$PWD/.cache"
  d=$(mktemp -d "$PWD/.cache/c0524-gotest.XXXXXX") || return 1
  # owner ruling Q5 (2026-12-16): the module's tests open z-nile files beside go/, so the copy carries them at the
  # same relative places (whole folders: porttest's fixtures copy lib/, bin/, vendor/ and tests/lib/), and the
  # isolated HOME holds a copy of the rokit toolchain (its tools only, never auth.toml), never the real HOME
  local z="$ZN_ROOT/z-nile" rk="$HOME/.rokit"
  cp -R "$z/go" "$d/go" && mkdir -p "$d/home/.rokit" "$d/gopath" "$d/go-build" "$d/tests" &&
    cp -R "$z/templates" "$z/lib" "$z/bin" "$z/vendor" "$z/check.sh" "$d/" &&
    cp -R "$z/tests/fixtures" "$z/tests/lib" "$d/tests/" &&
    cp -R "$rk/bin" "$rk/tool-storage" "$rk/rokit.toml" "$d/home/.rokit/" || { rm -rf "$d"; return 1; }
  (
    source "$ZN_ROOT/z-nile/lib/goenv.sh"
    cd "$d/go"
    PATH="$d/home/.rokit/bin:$PATH" HOME="$d/home" GOPATH="$d/gopath" GOCACHE="$d/go-build" GOTELEMETRY=off ZN_MEASURED=1 \
      "$ZN_ROOT/zn" run --time 360 -- bash -c \
      'source "$1" && go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./...' \
      _ "$ZN_ROOT/z-nile/lib/fence.sh"
  ) || rc=$?
  rm -rf "$d"
  return $rc
}

run_ac8() {
  lune run tests/run -- "$A/overrides-guard.spec.luau" || return 1
  if [[ -d $HERE/acceptance ]]; then
    local base
    base=$(git merge-base origin/main HEAD 2>/dev/null || true)
    if [[ -n $base ]]; then
      local specs=() f
      while IFS= read -r f; do
        [[ -n $f && $f == *.spec.luau && -f $f ]] || continue
        specs+=("$f")
      done < <(git diff --relative --name-only "$base" HEAD -- tests/acceptance/)
      if [[ ${#specs[@]} -gt 0 ]]; then
        lune run tests/run -- --exclude-slow "${specs[@]}" || return 1
      fi
    fi
  fi
}

check "AC6: gate, lib shims, spec runner, hostile helper, homespec, cachepaths, bin wrappers, tooling guards, and pre-bash hook invoke Go zn and pass" run_ac6
check "AC7: z-nile/go passes gofmt/vet/sigguard/stdlib/docs/signal-jailed tests, c0594 handoffs hold, and docs/skills restate the Go-only architecture" run_ac7
check "AC8: narrowed and Q3C-retired promoted acceptance specs stay within Overrides:, preserve unretired assertions, and pass" run_ac8

finish
