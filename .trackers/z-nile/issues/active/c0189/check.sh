#!/usr/bin/env bash
# Acceptance checks for c0189. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0189 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0189"

FENCE="$PWD/lib/fence.sh"
nostep() {
  local path
  path=$(tr ':' '\n' <<<"$PATH" | grep -v '/z-nile/bin/*$' | paste -sd: -)
  env -u ZN_PUBLISH_BROKER -u ZN_PUBLISH_TOKEN -u ZN_DISPATCH -u ZN_HEADLESS -u ZN_DISPATCHER_PID \
    -u ZN_DISPATCH_DIR -u ZN_DISPATCH_HOME -u ZN_REAL_GIT -u ZN_REAL_GH -u ZN_AGENT_GH_TOKEN PATH="$path" "$@"
}

go_cache() {
  source "$PWD/lib/goenv.sh" || return 1
  go_shared_cache "$ZN_ROOT/.cache/go-build"
}

run_ac() {
  local name="$1" file="$2" run_re="$3" cache t log rc=0 passed fmt clean_path
  fmt=$(gofmt -l "$A") || return 1
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    return 1
  fi
  if [[ -n $(find "$A" -name '*.luau') ]]; then
    echo "c0189 acceptance must hold no .luau files"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0189-${name}.XXXXXX") || return 1
  log="$t/go-test.log"
  clean_path=$(tr ':' '\n' <<<"$PATH" | grep -v '/z-nile/bin/*$' | paste -sd: -)
  (
    source "$FENCE" &&
      cd "$PWD/go" &&
      unset ZN_PUBLISH_BROKER ZN_PUBLISH_TOKEN ZN_DISPATCH ZN_HEADLESS \
        ZN_DISPATCHER_PID ZN_DISPATCH_DIR ZN_DISPATCH_HOME ZN_REAL_GIT ZN_REAL_GH \
        ZN_AGENT_GH_TOKEN &&
      PATH="$clean_path" GOCACHE="$cache" TMPDIR="$t" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run "$run_re" "$A/$file"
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

run_ac_plan() {
  local cache t log rc=0 passed fmt clean_path
  fmt=$(gofmt -l "$A") || return 1
  if [[ -n $fmt ]]; then
    echo "gofmt needed: $fmt"
    return 1
  fi
  if [[ ! -d "$PWD/go/internal/cmd/hooks" ]]; then
    echo "missing package z-nile/go/internal/cmd/hooks"
    return 1
  fi
  cache=$(go_cache) || return 1
  mkdir -p "$PWD/.cache"
  t=$(mktemp -d "$PWD/.cache/c0189-ac2.XXXXXX") || return 1
  log="$t/go-test.log"
  clean_path=$(tr ':' '\n' <<<"$PATH" | grep -v '/z-nile/bin/*$' | paste -sd: -)
  mkdir -p "$t/go" "$t/tmp"
  cp -R "$PWD/go/." "$t/go/"
  cp "$A/plan_test.go" "$t/go/internal/cmd/hooks/c0189_plan_test.go"
  (
    source "$FENCE" &&
      cd "$t/go" &&
      unset ZN_PUBLISH_BROKER ZN_PUBLISH_TOKEN ZN_DISPATCH ZN_HEADLESS \
        ZN_DISPATCHER_PID ZN_DISPATCH_DIR ZN_DISPATCH_HOME ZN_REAL_GIT ZN_REAL_GH \
        ZN_AGENT_GH_TOKEN &&
      PATH="$clean_path" GOCACHE="$cache" TMPDIR="$t/tmp" GOTOOLCHAIN=local GOTELEMETRY=off \
        ZN_ROOT="$ZN_ROOT" \
        pickman_signal_jail -- go test -count=1 -timeout 300s -v -run '^TestAC2_HooksPlan$' ./internal/cmd/hooks
  ) >"$log" 2>&1 || rc=$?
  passed="$(grep -c -- '^--- PASS: TestAC' "$log" || true)"
  if ((rc != 0)) || grep -q -- '^--- SKIP: TestAC' "$log" || ((passed < 1)); then
    cat "$log"
    echo "want 1 passing test matching ^TestAC2_HooksPlan$, got $passed (go test exit $rc)"
    rm -rf "$t"
    return 1
  fi
  rm -rf "$t"
  return 0
}

check "AC1: the repository hook refuses a ref update to a commit under a fixture identity and nothing else, and fixtures never run it" \
  run_ac ac1 hooks_test.go '^TestAC1_RepoHook$'
check "AC2: hooks.Plan decides from the reference hook text, what is installed and the git configuration, and names every problem, its fix and whose copy it compared with" \
  run_ac_plan
check "AC3: ./zn hooks installs origin/main's hook atomically (mode 0755) via fsx.ReplaceFile, never a checkout's unmerged edit and never over an unknown hook, and --check only reads" \
  run_ac ac3 hooks_test.go '^TestAC3_ZnHooksCommand$'
check "AC4: the gate checks the hook, setup.sh installs it, and the lists and rules that mention it agree (the prototype rule sends a scratch clone to .cache/.tmp/)" \
  run_ac ac4 hooks_test.go '^TestAC4_WiringAndDocs$'
check "AC5: the ref guard, the fence scan, setup.sh, replace-file and the docs that pin the texts this change touches still pass" \
  nostep lune run tests/run -- tests/tooling/repo-fence.spec.luau tests/acceptance/c0131/accept.spec.luau \
  tests/acceptance/c0131/refuse.spec.luau tests/acceptance/c0055/setup-run.spec.luau \
  tests/acceptance/c0116/docs.spec.luau tests/acceptance/c0172/merge.spec.luau \
  tests/acceptance/c0077/replace-file.spec.luau tests/acceptance/c0077/cache-paths.spec.luau

finish
