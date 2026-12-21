#!/usr/bin/env bash
# Acceptance checks for c0359. SEQUESTERED: never edit during execution.
# One `check "ACn: ..."` per Checked acceptance criterion, in the same order as the issue doc.
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)" # physical: tests/run strips the physical cwd
source "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh" # cds to the item's project home (z-nile/)
# sequestered specs: here before `./zn done`, promoted to its project's tests/acceptance/c0359 after it
A="$HERE/acceptance"
[[ -d $A ]] || A="$PWD/tests/acceptance/c0359"
FENCE="$PWD/lib/fence.sh"

WORK=""
trap '[[ -n $WORK ]] && rm -rf -- "${WORK:?}"' EXIT

copy_go() {
  [[ -n $WORK && -d $WORK/go ]] && return 0
  mkdir -p "$PWD/.cache" || return 1
  WORK=$(mktemp -d "$PWD/.cache/c0359-go.XXXXXX") || return 1
  cp -R "$PWD/go" "$WORK/go" || return 1
  cp "$A/ac2_stagegate_checkluau_test.go" "$WORK/go/internal/cmd/stagegate/c0359_ac2_test.go" || return 1
  cp "$A/ac3_dispatch_judgepr_test.go" "$WORK/go/internal/cmd/dispatch/c0359_ac3_test.go" || return 1
}

check_fmt() {
  local unformatted
  unformatted=$(gofmt -l "$A") || return 1
  [[ -z $unformatted ]] || { echo "gofmt: $unformatted"; return 1; }
  [[ -z $(find "$A" -name '*.luau') ]] || { echo "c0359 acceptance must hold no .luau files"; return 1; }
}

gotest_file() {
  local ac=$1 file=$2 want=$3 log rc
  check_fmt || return 1
  log=$(mktemp "${TMPDIR:-/tmp}/c0359-ac${ac}.XXXXXX") || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off C0359_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "$A/$file") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    rm -f "$log"
    return 1
  fi
  rm -f "$log"
}

gotest_pkg() {
  local ac=$1 pkg=$2 want=$3 log rc
  check_fmt || return 1
  copy_go || return 1
  log="$WORK/ac${ac}.log"
  (source "$FENCE" && cd "$WORK/go" && GOTELEMETRY=off C0359_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s -run "$want" "./$pkg") >"$log" 2>&1
  rc=$?
  if ((rc != 0)) || ! grep -qE -- "^--- PASS: ${want#^}" "$log" || grep -qE -- '--- (FAIL|SKIP):' "$log"; then
    tail -n 80 "$log"
    return 1
  fi
}

pin_deploy_spec() {
  python3 -B - "$ZN_ROOT" "$PWD" <<'PY'
import pathlib, subprocess, sys
top = pathlib.Path(sys.argv[1])
home = pathlib.Path(sys.argv[2])
rel = "tests/acceptance/c0172/deploy.spec.luau"
repo_rel = f"{home.name}/{rel}"
cur = (home / rel).read_text(encoding="utf-8")
mb = subprocess.check_output(["git", "-C", str(top), "merge-base", "origin/main", "HEAD"], text=True).strip()
base = subprocess.check_output(["git", "-C", str(top), "show", f"{mb}:{repo_rel}"], text=True)
old = '\t\tt.expect(names).toEqual({ "deploy.yml" })\n'
new = '\t\t-- c0359 override: static.yml runs stylua --check and selene on pull requests\n\t\tt.expect(names).toEqual({ "deploy.yml", "static.yml" })\n'
if old in base:
    if base.count(old) != 1:
        sys.exit(f"{repo_rel}: expected old hunk once in merge-base {mb}")
    want = base.replace(old, new, 1)
    if cur != want:
        sys.exit(f"{repo_rel}: differs from merge-base + reviewed c0359 single-hunk override")
else:
    if new not in cur:
        sys.exit(f"{repo_rel}: missing reviewed c0359 override hunk")
    for title in [
        'it("the only workflow file is deploy.yml"',
        'it("the gate workflow, the board workflow and ci-verify are absent"',
        'it("one job, deploy, with no needs and no gate"',
        'it("no step runs the gate, the runtime tests or a raft\'s acceptance specs"',
        'it("the publish step carries the four Roblox settings"',
        'it("a draft or a fork does not deploy, and neither does a push or a dispatch"',
        'it("the version comment runs only for a pull request"',
        'it("one publish at a time, and a running one is not cancelled"',
    ]:
        if title not in cur:
            sys.exit(f"{repo_rel}: missing sibling case {title}")
PY
}

ac5() {
  pin_deploy_spec || return 1
  local unformatted
  unformatted=$(cd "$PWD/go" && gofmt -l .) && [[ -z $unformatted ]] || {
    echo "gofmt: $unformatted"
    return 1
  }
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off go vet ./... && GOTELEMETRY=off go run ./cmd/sigguard . && pickman_signal_jail -- go test -count=1 -timeout 300s ./internal/cmd/stagegate ./internal/cmd/dispatch) || return 1
  (source "$FENCE" && cd "$PWD/go" && GOTELEMETRY=off D0696_TOP="$ZN_ROOT" pickman_signal_jail -- go test -count=1 -v -timeout 300s "$PWD/../tests/acceptance/d0696/ac4_hygiene_test.go") || return 1
  ZN_LUAU_SPECS=run lune run tests/run -- \
    tests/acceptance/c0172/deploy.spec.luau \
    tests/acceptance/c0172/merge.spec.luau || return 1
  (cd "$ZN_ROOT" && ./zn lessons --check)
}

check "AC1: .github/workflows/static.yml is valid YAML and runs stylua --check and selene --quiet over changed .luau files without touching deploy.yml" gotest_file 1 ac1_static_workflow_test.go '^TestC0359AC1_'
check "AC2: stagegate.CheckLuau enforces stylua --check and selene --quiet (warnings included), fails closed, and Gate.static delegates to it" gotest_pkg 2 internal/cmd/stagegate '^TestC0359AC2_'
check "AC3: dispatcher.judgePR enforces stagegate.CheckLuau on GatePrep and GateRaft PRs, fails closed, and reaches backstop" gotest_pkg 3 internal/cmd/dispatch '^TestC0359AC3_'
check "AC4: zz-rules/SKILL.md records under Landing a change that CI green is not the gate and cites 2026-11-15 and c0292 E3" gotest_file 4 ac4_docs_test.go '^TestC0359AC4_'
check "AC5: pinned overridden c0172/deploy.spec.luau, c0172/merge.spec.luau, d0696 hygiene, Go checks, and lessons --check pass" ac5

finish
