#!/usr/bin/env bash
# The repo gate (c0114: z-nile's), one per project (c0120). See z-nile/skills/zz-test/SKILL.md.
#   z-nile/check.sh [--project <name>]... [--suite harness|game|all|changed] [--affected [--base REF] | --full | --slow | --static]
#   z-nile/check.sh [--project <name>]... [--suite harness|game|all|changed] --plan   # print what each stage reads, run nothing, write nothing
# --affected selects specs from the change and runs every one (the slow tier excluded).
# --full runs every fast-tier spec. --slow runs only z-nile's measured slow tier
# (z-nile alone unless --project names another set). --static runs no specs.
# A pass is this process's exit. Passing non-fixture specs may be reused from ~/.cache/zn/spec-pass/
# (set ZN_SPEC_CACHE=off to bypass); each home's .cache/spec-durations.tsv stays a packing hint (schedule.luau).
# ./zn publish runs --static here and does not re-run it if main moves during the push.
# ./zn done runs --affected. The merge trusts GitHub's check. The post-landing net runs
# --full and records the commit in z-nile/watch-passed, which is in git.
# With no --project an affected or full run starts from every project of z-nile/projects.toml.
# An affected run and `--static` then keep only the projects whose files changed.
# `./zn done` runs the affected gate; `./zn publish` runs `--static` (`./zn done`, `./zn publish`).
# Each --project adds one (pickman/check.sh is `--project pickman`). A project's specs run from its home, which ./zn roots gives
# (`--projects`): z-nile/ for z-nile, pickman/ for pickman (the root belongs to no project).
# Static stages run concurrently (z-nile/lib/par.sh); any failure fails the gate before the tests.
# While origin/main's z-nile/settings.toml has [gate] luau_specs = "suspended" (c0581), z-nile's suite specs report SKIP
# (the runner decides, tests/lib/suspend.luau); every stage before the specs, the Go ones included, runs and blocks (zz-test).
set -euo pipefail
# ./zn is the Go binary (c0524): a built <root>/.cache/bin/zn, ZN_GO_BIN or ZN_PREBUILT_ZN, else a usable Go to build one.
# Without any of them the gate fails here with one line naming SETUP.md, before it calls ./zn at all.
zn_usable() { # zn_usable <root>
  local f
  for f in "$1/.cache/bin/zn" "${ZN_GO_BIN:-}" "${ZN_PREBUILT_ZN:-}"; do
    [[ -n $f && -f $f && -x $f ]] && return 0
  done
  [[ -f "$1/z-nile/lib/goenv.sh" ]] || return 1
  # shellcheck source=/dev/null
  source "$1/z-nile/lib/goenv.sh"
  [[ -z $(go_status) ]]
}
plan_tmp=
# d0724: --plan must write nothing to <repo>/.cache or <scratch>/{tmp,go-build}.
zn_plan_isolate() { # zn_plan_isolate <root>
  local r=$1 need_zn= need_cache= bin="$1/.cache/bin/zn"
  if [[ -n ${ZN_GO_BIN:-} && -f $ZN_GO_BIN && -x $ZN_GO_BIN ]]; then
    need_zn=
  elif [[ -n ${ZN_PREBUILT_ZN:-} && -f $ZN_PREBUILT_ZN && -x $ZN_PREBUILT_ZN && ! -x $bin ]]; then
    need_zn=
  elif [[ -x $bin && -f $bin.id && -z $(find "$r/z-nile/go" \( -type d -o -name '*.go' -o -name go.mod \) ! -name '*_test.go' ! -path '*/internal/assets/embedded*' -newer "$bin.id" -print -quit 2>/dev/null) ]]; then
    need_zn=
  else
    need_zn=1
  fi
  if [[ -z ${GOCACHE:-} || -z ${GOTMPDIR:-} ]]; then
    need_cache=1
  fi
  if [[ -z $need_zn && -z $need_cache ]]; then
    return 0
  fi
  plan_tmp=$(mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX") || exit 1
  trap '[[ -n ${plan_tmp:-} ]] && rm -rf "$plan_tmp"' EXIT
  mkdir -p "$plan_tmp/go-build" "$plan_tmp/gotmp" || exit 1
  export GOCACHE="${GOCACHE:-$plan_tmp/go-build}"
  export GOTMPDIR="${GOTMPDIR:-$plan_tmp/gotmp}"
  if [[ -n $need_zn ]]; then
    if [[ -f "$r/z-nile/lib/goenv.sh" ]]; then
      # shellcheck source=/dev/null
      source "$r/z-nile/lib/goenv.sh"
    fi
    (cd "$r/z-nile/go" && go build -buildvcs=false -o "$plan_tmp/zn" ./cmd/zn) || exit 1
    export ZN_GO_BIN="$plan_tmp/zn"
  fi
}
# One measurement for the whole gate, appended to the checkout's cache. The inner run sees ZN_MEASURED and does
# not measure again. A row that cannot be written does not fail the gate, and nothing under a tracked path is written.
if [[ -z "${ZN_MEASURED:-}" ]]; then
  root="$(cd "$(dirname "$0")/.." && pwd -P)"
  if [[ -f "$root/z-nile/lib/gitpath.sh" ]]; then
    source "$root/z-nile/lib/gitpath.sh"
    zn_prefer_real_git_path
  fi
  mode=affected
  outer_plan=
  for a in "$@"; do
    case "$a" in
      --full|--slow|--static) mode="${a#--}" ;;
      --plan) mode=plan; outer_plan=1 ;;
    esac
  done
  if [[ -f "$root/z-nile/lib/scratch.sh" ]]; then
    source "$root/z-nile/lib/scratch.sh"
    _zn_raw_scratch="$(zn_resolve_scratch_dir)" || exit 2
    if [[ -n $_zn_raw_scratch ]]; then
      _zn_common=$(git -C "$root" rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)
      _zn_main=${_zn_common%/.git}
      zn_validate_scratch_dir "$_zn_raw_scratch" "$root" ${_zn_common:+"$_zn_common"} ${_zn_main:+"$_zn_main"} >/dev/null || exit 2
    fi
  elif [[ -n ${ZN_SCRATCH_DIR:-} ]]; then
    echo "check.sh: ZN_SCRATCH_DIR is set but z-nile/lib/scratch.sh is missing; refusing" >&2
    exit 2
  fi
  export ZN_TOP="$root"
  # ZN_RUN_ROW is the one row the bounded run below writes for the gate (c0524: ./zn run resets ZN_MEASURE_* itself)
  if [[ -n $outer_plan ]]; then
    unset ZN_MEASURE_BUFFER ZN_RUN_RECORD
    export ZN_RUN_ROW=-
  else
    export ZN_MEASURE_BUFFER=1
    export ZN_RUN_ROW=$'test\ttest\t'"$mode"
  fi
  export ZN_MEASURE_KIND=test
  export ZN_MEASURE_PHASE=test
  export ZN_MEASURE_SUBJECT="$mode"
  ZN_MEASURE_BRANCH="$(git -C "$root" rev-parse --abbrev-ref HEAD 2>/dev/null || true)"
  ZN_MEASURE_HEAD="$(git -C "$root" rev-parse HEAD 2>/dev/null || true)"
  if [[ "$ZN_MEASURE_BRANCH" == "HEAD" ]]; then ZN_MEASURE_BRANCH=""; fi
  export ZN_MEASURE_BRANCH ZN_MEASURE_HEAD
  zn_usable "$root" || {
    echo "check.sh: ./zn needs Go 1.24 or newer to build (SETUP.md), or a built .cache/bin/zn" >&2
    exit 1
  }
  if [[ -n $outer_plan ]]; then
    zn_plan_isolate "$root"
    set +e
    env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"
    code=$?
    set -e
    exit "$code"
  fi
  # d0426: spec runs leak kernel memory until a reboot; say so, or refuse, before starting (not for --plan, which runs nothing)
  if [[ "$mode" != plan ]]; then
    . "$root/z-nile/lib/kzone.sh"
    kzone_guard || exit 1
  fi
  set +e
  "$root/zn" run --time 3600 -- env -u ZN_VACUOUS_PARENT ZN_MEASURED=1 "$0" "$@"
  code=$?
  set -e
  exit "$code"
fi
cd "$(dirname "$0")/.."
export PATH="$HOME/.rokit/bin:$PATH"
if [[ -f z-nile/lib/gitpath.sh ]]; then
  source z-nile/lib/gitpath.sh
  zn_prefer_real_git_path
fi

mode=affected
plan=
base_args=()
wanted=()
saw_project=
suite=
while [[ $# -gt 0 ]]; do
  case "$1" in
    --full) mode=full ;;
    --static) mode=static ;;
    --slow) mode=slow ;;
    --plan) plan=1 ;;
    --affected) mode=affected ;;
    --base)
      [[ $# -ge 2 ]] || { echo "check.sh: --base requires a value" >&2; exit 2; }
      base_args=(--base "$2"); shift ;;
    --project)
      [[ $# -ge 2 ]] || { echo "check.sh: --project requires a value" >&2; exit 2; }
      saw_project=1; wanted+=("$2"); shift ;;
    --suite)
      [[ $# -ge 2 ]] || { echo "check.sh: --suite requires a value" >&2; exit 2; }
      suite=$2; shift ;;
    *) echo "unknown arg: $1" >&2; exit 2 ;;
  esac
  shift
done
if [[ -n $suite ]]; then
  case "$suite" in
    harness|game|all|changed) ;;
    *) echo "check.sh: unknown --suite $suite (want harness, game, all, or changed)" >&2; exit 2 ;;
  esac
  if [[ -n $saw_project ]]; then
    echo "check.sh: --suite cannot be combined with --project" >&2
    exit 2
  fi
  if [[ $mode == slow ]]; then
    echo "check.sh: --suite cannot be combined with --slow" >&2
    exit 2
  fi
  if [[ $suite == all ]]; then
    suite=
  fi
fi
if [[ $mode == slow && ${#wanted[@]} -eq 0 ]]; then wanted=(z-nile); fi

if [[ -f z-nile/lib/scratch.sh ]]; then
  source z-nile/lib/scratch.sh
elif [[ -n ${ZN_SCRATCH_DIR:-} ]]; then
  echo "check.sh: ZN_SCRATCH_DIR is set but z-nile/lib/scratch.sh is missing; refusing" >&2
  exit 2
else
  zn_resolve_scratch_dir() { return 0; }
  zn_stamp_no_index() { return 0; }
  zn_sweep_cache_fixtures() { return 0; }
  zn_sweep_tmpdir() { return 0; }
fi
scratch_phys=
_zn_raw_scratch=$(zn_resolve_scratch_dir) || exit 2
if [[ -n $_zn_raw_scratch ]]; then
  _zn_here=$(pwd -P)
  _zn_common=$(git rev-parse --path-format=absolute --git-common-dir 2>/dev/null || true)
  _zn_main=${_zn_common%/.git}
  scratch_phys=$(zn_validate_scratch_dir "$_zn_raw_scratch" "$_zn_here" ${_zn_common:+"$_zn_common"} ${_zn_main:+"$_zn_main"}) || exit 2
fi
[[ -z $plan ]] || zn_plan_isolate "$(pwd -P)"

# The projects: name, home and root, one per line, from the registry's reader for the shell (./zn roots, c0114). A
# tree without the registry predates c0114: its one project lives at the root, with its places there.
if [[ -f z-nile/projects.toml ]]; then
  registry=$(./zn roots --projects) ||
    { echo "check.sh: z-nile/projects.toml does not parse (./zn roots)" >&2; exit 1; }
else
  registry=$'pickman\t.\ttracker'
fi
names=() homes=() roots=()
while IFS=$'\t' read -r n h r; do
  [[ -n $n ]] || continue
  names+=("$n") homes+=("$h") roots+=("$r")
done < <(printf '%s\n' "$registry") # not a here-string: bash writes one to a temp file, which a jail may refuse
if [[ ${#wanted[@]} -gt 0 ]]; then
  for w in "${wanted[@]}"; do
    found=
    for n in "${names[@]}"; do [[ $n == "$w" ]] && found=1; done
    [[ -n $found ]] || { echo "check.sh: no project $w in z-nile/projects.toml" >&2; exit 2; }
  done
fi
narrow= # set: an empty wanted list means no project, not every project
spec_narrow= # set: an empty spec_wanted list means no project's specs run
spec_wanted=()
if [[ $suite == harness || $suite == game ]]; then
  suite_out=$(./zn affected --suite "$suite") || {
    echo "check.sh: could not read projects for --suite $suite" >&2
    exit 1
  }
  narrow=1
  spec_narrow=1
  wanted=()
  spec_wanted=()
  while IFS= read -r line; do
    [[ -n $line ]] && wanted+=("$line") && spec_wanted+=("$line")
  done < <(printf '%s\n' "$suite_out")
elif [[ $suite == changed && $mode == full ]]; then
  suite_out=$(./zn affected --suite changed ${base_args[@]+"${base_args[@]}"}) || {
    echo "check.sh: could not read changed suites" >&2
    exit 1
  }
  spec_narrow=1
  spec_wanted=()
  while IFS= read -r line; do
    [[ -n $line ]] && spec_wanted+=("$line")
  done < <(printf '%s\n' "$suite_out")
  static_out=$(./zn affected --static ${base_args[@]+"${base_args[@]}"}) || {
    echo "check.sh: could not read which projects changed" >&2
    exit 1
  }
  if [[ "$static_out" != ALL ]]; then
    narrow=1
    wanted=()
    while IFS= read -r line; do
      [[ -n $line ]] && wanted+=("$line")
    done < <(printf '%s\n' "$static_out")
    for sw in ${spec_wanted[@]+"${spec_wanted[@]}"}; do
      found=
      for w in ${wanted[@]+"${wanted[@]}"}; do [[ $w == "$sw" ]] && found=1; done
      [[ -n $found ]] || wanted+=("$sw")
    done
  fi
# An affected or static run with no --project keeps the projects whose files changed. A path that forces every
# project (zn, scripts/, the root configs) keeps them all. --full and an explicit --project are not narrowed.
elif [[ $mode == affected || $mode == static ]] && [[ ${#wanted[@]} -eq 0 ]]; then
  static_out=$(./zn affected --static ${base_args[@]+"${base_args[@]}"}) || {
    echo "check.sh: could not read which projects changed" >&2
    exit 1
  }
  if [[ "$static_out" != ALL ]]; then
    narrow=1
    wanted=()
    while IFS= read -r line; do
      [[ -n $line ]] && wanted+=("$line")
    done < <(printf '%s\n' "$static_out")
  fi
fi
picked() { # picked <name>: is the project in this run?
  [[ -n $narrow && ${#wanted[@]} -eq 0 ]] && return 1
  [[ ${#wanted[@]} -eq 0 ]] && return 0
  local w
  for w in "${wanted[@]}"; do [[ $w == "$1" ]] && return 0; done
  return 1
}
spec_picked() { # spec_picked <name>: is the project in this run's spec stage?
  [[ -n $spec_narrow && ${#spec_wanted[@]} -eq 0 ]] && return 1
  [[ ${#spec_wanted[@]} -eq 0 ]] && return 0
  local w
  for w in "${spec_wanted[@]}"; do [[ $w == "$1" ]] && return 0; done
  return 1
}
znile_suite_check() {
  if [[ $mode == full ]]; then
    [[ -z $spec_narrow ]] || spec_picked z-nile
  else
    picked z-nile
  fi
}

[[ -n $plan ]] || ./zn reap --auto || true
source z-nile/lib/par.sh
source z-nile/lib/tmp.sh
[[ -n $plan ]] || pickman_tmp_sweep "$(pwd -P)"
# f0578: the app page's node checks, a stage of their own, so they hold whatever the Luau specs do (c0581 can suspend those).
# Each reads z-nile/app and writes nothing. The stage is wanted when the home has the app and any of the five files: a fixture
# copy of the tooling copies none of them, so a fixture gate has no such stage; a home with the app and only some of them fails,
# naming each missing file. Every run's failure fails the stage (par_start runs it inside an if, where set -e does not hold).
APP_NODE=(z-nile/tests/tooling/app-surfaces.node.js z-nile/tests/tooling/app-live.node.js z-nile/tests/tooling/app-links.node.js z-nile/tests/tooling/app-md.node.js z-nile/tests/acceptance/f0483/setup-ui.node.js)
app_page() {
  local f rc=0
  for f in "${APP_NODE[@]}"; do [[ -f $f ]] || { echo "missing $f: the app page's node checks need all five"; rc=1; }; done
  ((rc == 0)) || return 1
  node z-nile/tests/tooling/app-surfaces.node.js z-nile/app . || rc=1
  node z-nile/tests/tooling/app-live.node.js z-nile/app || rc=1
  node z-nile/tests/tooling/app-links.node.js z-nile/app || rc=1
  node z-nile/tests/tooling/app-md.node.js z-nile/app || rc=1
  node z-nile/tests/acceptance/f0483/setup-ui.node.js z-nile/app || rc=1
  return "$rc"
}
app_page_wanted() {
  local f found=
  [[ -f z-nile/app/index.html ]] || return 1
  for f in "${APP_NODE[@]}"; do [[ -f $f ]] && { found=1; break; }; done
  [[ -n $found ]] || return 1
  [[ ${mode:-affected} == full ]] && return 0
  local touched
  touched=$(./zn affected --touches z-nile/app \
    --touches z-nile/tests/tooling/app-page-harness.js \
    --touches z-nile/tests/tooling/app-surfaces.node.js \
    --touches z-nile/tests/tooling/app-live.node.js \
    --touches z-nile/tests/tooling/app-links.node.js \
    --touches z-nile/tests/tooling/app-md.node.js \
    --touches z-nile/tests/acceptance/f0483/setup-ui.node.js \
    ${base_args[@]+"${base_args[@]}"}) || return 0
  [[ $touched == yes ]]
}
# f0864: headless browser visual check for z-nile/app/, decoupled from f0578's APP_NODE / app_page_wanted.
app_visual() {
  local rc=0
  if [[ -f z-nile/tests/tooling/app-visual-unit.node.js ]]; then
    node z-nile/tests/tooling/app-visual-unit.node.js || rc=1
  fi
  node z-nile/tests/tooling/app-visual.node.js z-nile/app || rc=1
  return "$rc"
}
app_visual_wanted() {
  [[ -f z-nile/app/index.html && -f z-nile/tests/tooling/app-visual.node.js ]] || return 1
  [[ ${mode:-affected} == full ]] && return 0
  local touched
  touched=$(./zn affected --touches z-nile/app \
    --touches z-nile/tests/tooling/app-visual.node.js \
    --touches z-nile/tests/tooling/app-visual-unit.node.js \
    ${base_args[@]+"${base_args[@]}"}) || return 0
  [[ $touched == yes ]]
}
gate_start=$(par_now)

stage() { printf '\n== %s\n' "$1"; }
prefix() { [[ $1 == . ]] && echo "" || echo "$1/"; }

# What each picked project's stages read, by its home (prefix p: "" at the root, "pickman/" for pickman):
#   format and lint: a game's p/src p/tests p/scripts, the tooling's whole home (z-nile/) with the root's scripts/
#                    (c0114's shims, no project's), and the project's root (z-nile/roots --luau-dirs; stylua skips
#                    hidden folders, so each .tracker/ is named itself)
#   Roblox types:    p/src, with p/sourcemap.json from p/default.project.json
#   Lune types:      a game's p/tests p/scripts, the tooling's whole home and the root's scripts/; never a .tracker/
#   builds:          every p/*.project.json, into p/.cache/check.rbxl (default) or p/.cache/check-<stem>.rbxl
LUAU_DIRS=()
LUNE_DIRS=()
lune_homes=()
lune_home_dirs=()
add_lune_home() {
  local lh=$1 existing
  for existing in ${lune_homes[@]+"${lune_homes[@]}"}; do
    [[ $existing == "$lh" ]] && return 0
  done
  lune_homes+=("$lh")
}
add_lune_dir() {
  local lh=$1 d=$2 existing
  add_lune_home "$lh"
  for existing in ${LUNE_DIRS[@]+"${LUNE_DIRS[@]}"}; do
    [[ $existing == "$d" ]] && return 0
  done
  LUNE_DIRS+=("$d")
  lune_home_dirs+=("$lh|$d")
}
places=() # "<home>|<project file>"
srcs=()   # "<home>"
for i in "${!names[@]}"; do
  picked "${names[$i]}" || continue
  h=${homes[$i]} p=$(prefix "${homes[$i]}")
  if [[ $h == . || -d ${p}src ]]; then
    for d in "${p}tests" "${p}scripts"; do [[ -d $d ]] && add_lune_dir "$h" "$d"; done
  else
    add_lune_dir "$h" "$h"
  fi
  if [[ $h == . && ${roots[$i]} == tracker && -d ${names[$i]} ]]; then add_lune_dir "$h" "${names[$i]}"; fi
  if [[ ${names[$i]} == z-nile && -d scripts ]]; then add_lune_dir "$h" scripts; fi
  if [[ -d ${p}src && ( $h != . || -f default.project.json ) ]]; then
    srcs+=("$h")
  elif [[ $h == . && -d src ]]; then
    add_lune_dir "$h" src
  fi
  for f in "${p}"*.project.json; do [[ -f $f ]] && places+=("$h|$f"); done
done

if [[ -f z-nile/projects.toml ]]; then
  # shellcheck disable=SC2207
  LUAU_DIRS=($(./zn roots --luau-dirs ${wanted[@]+"${wanted[@]}"})) || exit 1
else
  for d in src tests scripts tracker; do [[ -d $d ]] && LUAU_DIRS+=("$d"); done
fi

in_git_repo=
git rev-parse --is-inside-work-tree >/dev/null 2>&1 && in_git_repo=1

STYLUA_TARGETS=(${LUAU_DIRS[@]+"${LUAU_DIRS[@]}"})
SELENE_TARGETS=(${LUAU_DIRS[@]+"${LUAU_DIRS[@]}"})
if [[ -n $in_git_repo && ${#LUAU_DIRS[@]} -gt 0 && -x ./zn && ( $mode == affected || $mode == static ) ]]; then
  if luau_plan_out=$(./zn static-cache luau-targets --mode "$mode" ${base_args[@]+"${base_args[@]}"} --dirs "${LUAU_DIRS[@]}" 2>/dev/null) && [[ -n $luau_plan_out ]]; then
    STYLUA_TARGETS=()
    SELENE_TARGETS=()
    while IFS=$'\t' read -r sc_tool sc_kind sc_target; do
      [[ -n $sc_tool ]] || continue
      if [[ ( $sc_kind == full || $sc_kind == files ) && -n $sc_target ]]; then
        if [[ $sc_tool == stylua ]]; then
          STYLUA_TARGETS+=("$sc_target")
        elif [[ $sc_tool == selene ]]; then
          SELENE_TARGETS+=("$sc_target")
        fi
      fi
    done < <(printf '%s\n' "$luau_plan_out")
  fi
fi

static_cache_active() {
  [[ -n $in_git_repo && -x ./zn && ( $mode == affected || $mode == static ) && ${ZN_STATIC_CACHE:-} != off ]]
}
static_cache_query() {
  local kind=$1 home=$2 proj=${3:-} defs_p=${4:-}
  local cmd=(./zn static-cache check --kind "$kind" --home "$home")
  [[ -n $proj ]] && cmd+=(--project-file "$proj")
  [[ -n $defs_p ]] && cmd+=(--defs "$defs_p")
  "${cmd[@]}" 2>/dev/null || echo MISS
}

source z-nile/lib/fence.sh
# The root's .cache and every home's get the fence's refusals before anything here writes there (the builds write
# each home's check*.rbxl), and before --plan (they only read): a symlinked or bad .cache, which an unjailed spec could
# leave, refuses (code review 004 F3, 005 F3). The set is fence.sh's (pickman_fence_all, code review 005 F2).
pickman_fence_all "$(pwd -P)" refusals || exit 1
# Nothing changed, so nothing is checked. The fence above still ran: a symlinked .cache refuses even a no-op plan.
if [[ -n $narrow && ${#wanted[@]} -eq 0 ]] && [[ -z $spec_narrow || ${#spec_wanted[@]} -eq 0 ]]; then
  echo "no project changed"
  [[ -n $plan ]] && exit 0
  printf '\nGATE PASSED (%s)\n' "$mode"
  exit 0
fi
# The live layer's Go stages (f0424): gofmt, vet and test of z-nile/go, and the build of its one binary. The first
# three run in a full gate, and in an affected or static gate when the change touches z-nile/go (the selector's list of
# changed paths: `affected --touches`). The build runs whenever z-nile is picked, so a live spec finds a fresh binary.
# A slow run has none. Without a usable Go (absent, or older than 1.24, never downloading another: GOTOOLCHAIN=local)
# a gate that needs the first three fails with one line naming SETUP.md; any other gate skips the stages with one line
# and passes, and the live layer is unavailable on this machine.
# f0615: in an affected or static gate the Go stages test only the packages the change affects, as cmd/goaffected
# selects them (the reverse closure of the changed packages through go list -deps, the packages whose tests read a
# changed file outside the module, and the always-run internal/modtest); nothing when it prints nothing. When Go, the
# selector or its module is missing, or the selector fails (said once on stderr), the rule above stands: the whole
# module when the change touches z-nile/go. A full gate (and so watch-net) always tests ./... .
go_checks= go_build= go_note= go_fail=
go_test_pkgs=(./...)
root_dir=$(pwd -P)
go_in() { (cd z-nile/go && GOCACHE=$(go_shared_cache "$root_dir/.cache/go-build") "$@"); }
if [[ -d z-nile/go && $mode != slow ]] && picked z-nile; then
  source z-nile/lib/goenv.sh
  go_build=1
  go_why=$(go_status) || true
  go_sel_ok=
  if [[ $mode != full && -z $go_why && -f z-nile/go/go.mod && -x ./zn ]]; then
    go_sel_err=$(mktemp "${TMPDIR:-/tmp}/zn-goaffected.XXXXXX")
    if go_sel=$(go_in "$root_dir/zn" affected --go --repo-root "$root_dir" ${base_args[@]+"${base_args[@]}"} 2>"$go_sel_err"); then
      go_sel_ok=1
    else
      echo "check.sh: goaffected failed ($(grep -m1 . "$go_sel_err")): testing ./... when z-nile/go changed" >&2
    fi
    rm -f "$go_sel_err"
  fi
  if [[ $mode == full ]]; then
    if [[ -z $spec_narrow ]] || spec_picked z-nile; then
      go_checks=1
    fi
  elif [[ -n $go_sel_ok ]]; then
    if [[ -n $go_sel ]]; then
      go_checks=1
      go_test_pkgs=()
      while IFS= read -r go_pkg; do
        [[ -n $go_pkg ]] && go_test_pkgs+=("$go_pkg")
      done < <(printf '%s\n' "$go_sel")
    fi
  else
    touched=$(./zn affected --touches z-nile/go ${base_args[@]+"${base_args[@]}"}) || {
      echo "check.sh: could not read whether z-nile/go changed" >&2
      exit 1
    }
    [[ $touched == yes ]] && go_checks=1
  fi
  if [[ -n $go_why ]]; then
    if [[ -n $go_checks ]]; then
      if [[ $go_why == absent ]]; then
        go_fail="go not found: the gate cannot skip the Go stages for this change (install Go 1.24 or newer: SETUP.md)"
      else
        go_fail="Go 1.24 or newer is needed (SETUP.md)"
      fi
    elif [[ $go_why == absent ]]; then
      go_note="go not found: the Go stages are skipped; the live layer is unavailable on this machine"
    else
      go_note="Go 1.24 or newer is needed (SETUP.md): the Go stages are skipped; the live layer is unavailable on this machine"
    fi
    go_checks= go_build=
  fi
fi
defs=.cache/globalTypes.d.luau
picked_names=()
for i in "${!names[@]}"; do
  picked "${names[$i]}" && picked_names+=("${names[$i]}")
done
picked_csv=$(IFS=,; printf '%s' "${picked_names[*]-}")
proof_cache_active() {
  [[ -n $in_git_repo && -x ./zn && $mode == affected && -z $spec_narrow && ${ZN_PROOF_CACHE:-} != off && -n $picked_csv ]]
}
proof_cache_query() {
  local gc=0 ap=0
  [[ -n ${go_checks:-} ]] && gc=1
  if znile_suite_check && app_page_wanted; then ap=1; fi
  ./zn proof-cache check-gate --projects "$picked_csv" \
    ${base_args[@]+"${base_args[@]}"} --defs "$defs" --go-checks "$gc" --app-page "$ap" 2>/dev/null || echo SKIP
}
if [[ -n $plan ]]; then
  printf 'format: %s\n' "${STYLUA_TARGETS[*]-}"
  printf 'lint: %s\n' "${SELENE_TARGETS[*]-}"
  for h in ${srcs[@]+"${srcs[@]}"}; do
    if static_cache_active && [[ -s $defs && ! -L $defs ]] && [[ $(static_cache_query roblox "$h" "" "$defs") == HIT\ * ]]; then
      printf 'types (Roblox): %ssrc, from %s (cached)\n' "$(prefix "$h")" "$h"
    else
      printf 'types (Roblox): %ssrc, from %s\n' "$(prefix "$h")" "$h"
    fi
  done
  lune_all_cached=
  if [[ ${#lune_homes[@]} -gt 0 ]] && static_cache_active; then
    lune_all_cached=1
    for lh in "${lune_homes[@]}"; do
      if [[ $(static_cache_query lune "$lh") != HIT\ * ]]; then
        lune_all_cached=
        break
      fi
    done
  fi
  if [[ -n $lune_all_cached ]]; then
    printf 'types (Lune): %s (cached)\n' "${LUNE_DIRS[*]-}"
  else
    printf 'types (Lune): %s\n' "${LUNE_DIRS[*]-}"
  fi
  for e in ${places[@]+"${places[@]}"}; do
    h=${e%%|*} f=${e#*|}
    if static_cache_active && [[ $(static_cache_query build "$h" "$f") == HIT\ * ]]; then
      printf 'build: %s (cached)\n' "$f"
    else
      printf 'build: %s\n' "$f"
    fi
  done
  znile_suite_check && [[ -d z-nile/skills ]] && printf 'skills: %s\n' .claude/skills
  znile_suite_check && [[ -f z-nile/lesson-areas.md ]] && printf 'lessons: stale sources (%s)\n' z-nile/lesson-areas.md
  [[ -f z-nile/lib/repo-hooks/reference-transaction ]] && printf 'hooks: reference-transaction in the git directory (./zn hooks --check)\n'
  znile_suite_check && [[ -d .agents ]] && printf 'agents parity: %s\n' .agents
  znile_suite_check && app_page_wanted && printf 'app page (node): %s\n' z-nile/app
  znile_suite_check && app_visual_wanted && printf 'app visual (browser): %s\n' z-nile/app
  [[ -n $go_note ]] && printf '%s\n' "$go_note"
  [[ -n $go_fail ]] && printf '%s\n' "$go_fail"
  if [[ -n $go_checks ]]; then
    printf 'go format: gofmt -l z-nile/go\ngo vet: go vet ./... in z-nile/go\ngo signal-guard: go run ./cmd/sigguard . in z-nile/go\n'
    printf 'go test: pickman_signal_jail -- go test %s in z-nile/go\n' "${go_test_pkgs[*]-}"
  fi
  [[ -n $go_build ]] && printf 'go build: znlive\n'
  [[ -n $go_build && -d z-nile/go/cmd/zn ]] && printf 'go build: zn\n'
  for i in "${!names[@]}"; do
    if [[ -n $spec_narrow ]]; then
      spec_picked "${names[$i]}" || continue
    else
      picked "${names[$i]}" || continue
    fi
    [[ -d $(prefix "${homes[$i]}")tests ]] && printf 'specs: %s, from %s\n' "${names[$i]}" "${homes[$i]}"
  done
  if [[ -n $scratch_phys ]]; then
    if zn_scratch_has_no_log "$scratch_phys"; then
      printf 'scratch: %s (no_log: yes)\n' "$scratch_phys"
    else
      printf 'scratch: %s (no_log: no)\n' "$scratch_phys"
    fi
  fi
  if proof_cache_active; then
    pc_plan=$(proof_cache_query)
    read -r pc_plan_tag pc_plan_key _ < <(printf '%s\n' "$pc_plan")
    if [[ $pc_plan_tag == HIT && -n $pc_plan_key ]]; then
      printf 'proof-cache: HIT %s\n' "${pc_plan_key:0:12}"
    fi
  fi
  [[ -z $go_fail ]] || exit 1 # the gate itself would fail here
  exit 0
fi

if [[ -n $scratch_phys ]]; then
  mkdir -p "$scratch_phys/tmp" "$scratch_phys/go-build"
  zn_stamp_no_index "$scratch_phys/tmp" || exit 1
  zn_stamp_no_index "$scratch_phys/go-build" || exit 1
  export GOCACHE="$scratch_phys/go-build"
  export GOTMPDIR="$scratch_phys/tmp"
  export TMPDIR="$scratch_phys/tmp"
fi

if [[ -n $go_fail ]]; then
  echo "$go_fail" >&2
  exit 1
fi
# prerequisites the static stages read: serial and fast
for i in "${!names[@]}"; do
  picked "${names[$i]}" || continue
  c="$(prefix "${homes[$i]}").cache"
  mkdir -p "$c"
  # A spec may have swapped a symlink in at the top of .cache (the jail can't refuse a swap, c0077 E1): unlink every
  # one, never following it, before anything here writes there. Writes under .cache then go through ./zn replace-file,
  # which renames a fresh file into place, so a link swapped in later is replaced instead of written through.
  find "$c" -mindepth 1 -maxdepth 1 -type l -exec rm -f {} +
  zn_stamp_no_index "$c" || exit 1
done
# the root's .cache is no project's home (c0120) but holds the board and the gate's downloads; it and every home's
# get the fence's sentinel, so git finds no repository there (design review 005 F2)
mkdir -p .cache
find .cache -mindepth 1 -maxdepth 1 -type l -exec rm -f {} +
zn_stamp_no_index .cache || exit 1
pickman_fence_all "$(pwd -P)" strict || exit 1
if [[ ${#srcs[@]} -gt 0 && ( ! -s $defs || -L $defs ) ]]; then
  tdir=$(pickman_tmp_new globaltypes) || exit 1
  t="$tdir/globalTypes.d.luau"
  curl -fsSL -o "$t" https://raw.githubusercontent.com/JohnnyMorganz/luau-lsp/main/scripts/globalTypes.None.d.luau ||
    { rm -rf "$tdir"; echo "check.sh: could not download the Luau global types (globalTypes.d.luau)" >&2; exit 1; }
  ./zn replace-file "$defs" "$t" || { rm -rf "$tdir"; exit 1; }
  rm -rf "$tdir"
fi
# The gate's tracker stages, between its static stages and its specs: watch-check (every watch file names a path and
# parses) and reach-check (no legacy engine Luau, lib Perl or Lune packaging came back, c0524). watch-check reads
# tracker files no proof key covers, so both run on a receipt hit too. This is the one list: finish and done run the same
# stages from proofcache.TrackerStages, and TestProofCacheTrackerStages holds the two to each other (R0310 F7).
gate_tracker_stages() { # gate_tracker_stages [--base REF]
  if ! ./zn watch-check; then
    echo "watch-check failed" >&2
    return 1
  fi
  if ! ./zn reach-check "$@"; then
    echo "reach-check failed" >&2
    return 1
  fi
}
proof_record_key= proof_record_head= proof_record_blast=
if proof_cache_active; then
  pc_res=$(proof_cache_query)
  read -r pc_tag pc_key pc_head pc_blast < <(printf '%s\n' "$pc_res")
  if [[ $pc_tag == HIT && -n $pc_key ]]; then
    printf 'proof-cache: hit gate-affected (%s)\n' "${pc_key:0:12}"
    # the key leaves out the tracker's non-Luau files, which the tracker stages read: a hit still runs them (R0310 F2)
    gate_tracker_stages ${base_args[@]+"${base_args[@]}"} || exit 1
    printf '\ngate wall time: %ss\n' "$(par_elapsed "$gate_start" "$(par_now)")"
    printf '\nGATE PASSED (%s)\n' "$mode"
    exit 0
  elif [[ $pc_tag == MISS && -n $pc_key && -n $pc_head && -n $pc_blast ]]; then
    proof_record_key=$pc_key
    proof_record_head=$pc_head
    proof_record_blast=$pc_blast
  fi
fi

# The static report is a temp file. Every selected spec runs (or hits ~/.cache/zn/spec-pass/ unless ZN_SPEC_CACHE=off).
report=
trap '[[ -n ${report:-} ]] && rm -f "$report"; zn_sweep_tmpdir "${TMPDIR:-/tmp}"' EXIT

build_place() { # $1 the output file, then the build command. rojo writes through a symlink at its output path,
  # so it builds in a fresh folder outside and the result is renamed in (./zn replace-file); the folder always goes
  local out=$1 d rc
  shift
  d=$(pickman_tmp_new check-build) || return 1
  "$@" -o "$d/$(basename "$out")" && ./zn replace-file "$out" "$d/$(basename "$out")"
  rc=$?
  rm -rf "$d"
  return $rc
}
run_srcs=()
run_places=()
pending_cache_records=()
if static_cache_active; then
  for h in ${srcs[@]+"${srcs[@]}"}; do
    sc_res=$(static_cache_query roblox "$h" "" "$defs")
    if [[ $sc_res == HIT\ * ]]; then
      :
    elif [[ $sc_res == MISS\ * ]]; then
      run_srcs+=("$h")
      pending_cache_records+=("roblox|$h||${sc_res#MISS }")
    else
      run_srcs+=("$h")
    fi
  done
  run_lune_dirs=()
  lune_cached_homes=()
  for lh in ${lune_homes[@]+"${lune_homes[@]}"}; do
    sc_res=$(static_cache_query lune "$lh")
    if [[ $sc_res == HIT\ * ]]; then
      lune_cached_homes+=("$lh")
    elif [[ $sc_res == MISS\ * ]]; then
      pending_cache_records+=("lune|$lh||${sc_res#MISS }")
    fi
  done
  for entry in ${lune_home_dirs[@]+"${lune_home_dirs[@]}"}; do
    lh=${entry%%|*} ld=${entry#*|}
    is_cached=
    for ch in ${lune_cached_homes[@]+"${lune_cached_homes[@]}"}; do
      [[ $ch == "$lh" ]] && { is_cached=1; break; }
    done
    [[ -n $is_cached ]] || run_lune_dirs+=("$ld")
  done
  LUNE_DIRS=(${run_lune_dirs[@]+"${run_lune_dirs[@]}"})
  for e in ${places[@]+"${places[@]}"}; do
    h=${e%%|*} f=${e#*|}
    sc_res=$(static_cache_query build "$h" "$f")
    if [[ $sc_res == HIT\ * ]]; then
      :
    elif [[ $sc_res == MISS\ * ]]; then
      run_places+=("$e")
      pending_cache_records+=("build|$h|$f|${sc_res#MISS }")
    else
      run_places+=("$e")
    fi
  done
else
  run_srcs=(${srcs[@]+"${srcs[@]}"})
  run_places=(${places[@]+"${places[@]}"})
fi

# a sourcemap's paths are relative to its project file, so a home's src types are read from that home
for h in ${run_srcs[@]+"${run_srcs[@]}"}; do
  (cd "$h" && rojo sourcemap default.project.json -o sourcemap.json)
done
roblox_types() { # roblox_types <home>: src with the Roblox definitions, from the home; a src/ folder only another place maps, against that place's sourcemap (c0648)
  local h=$1 up
  up=$(cd "$h" && pwd -P)
  up=${up#"$(pwd -P)"}
  up=${up//[^\/]/}
  up=${up//\//../}
  local listed=
  [[ -f z-nile/projects.toml ]] && { listed=$(./zn roots --place-dirs "$h") || {
    echo "z-nile/roots: the places of $h cannot be read"
    return 1
  }; }
  (
    cd "$h" || exit 1
    local rc=0 file dir f sm sm_dir= ignores=() files=() dirs=()
    while IFS=$'\t' read -r file dir; do
      [[ -n $file ]] || continue
      [[ " ${files[*]-} " == *" $file "* ]] || files+=("$file")
    done < <(printf '%s\n' "$listed") # not a here-string: bash writes one to a temp file, which a jail may refuse
    if [[ ${#files[@]} -gt 0 ]]; then
      sm_dir=$(mktemp -d "${TMPDIR:-/tmp}/zn-sourcemap.XXXXXX") || exit 1
      trap 'rm -rf "$sm_dir"' EXIT
      for file in "${files[@]}"; do
        dirs=()
        while IFS=$'\t' read -r f dir; do
          [[ $f == "$file" ]] && dirs+=("$dir")
        done < <(printf '%s\n' "$listed")
        sm="$sm_dir/sourcemap-${file%.project.json}.json"
        rojo sourcemap "$file" -o "$sm" || exit 1
        luau-lsp analyze --definitions="${up}$defs" --sourcemap="$sm" --base-luaurc="${up}.luaurc" \
          --ignore='**/_Index/**' "${dirs[@]}" || rc=1
        for dir in "${dirs[@]}"; do ignores+=("--ignore=$dir/**"); done
      done
    fi
    luau-lsp analyze --definitions="${up}$defs" --sourcemap=sourcemap.json --base-luaurc="${up}.luaurc" \
      --ignore='**/_Index/**' ${ignores[@]+"${ignores[@]}"} src || rc=1
    exit $rc
  )
}
lune_version=$(lune --version | awk '{print $2}')
[[ -d "$HOME/.lune/.typedefs/$lune_version" ]] || lune setup >/dev/null

# the static stages run concurrently; each is reported (timed) whether or not it passes
# .tracker/**/acceptance specs are not type-checked here: they target code that may not exist yet. They are checked
# once `./zn done` promotes them into their project's tests/acceptance/.
if [[ ${#STYLUA_TARGETS[@]} -gt 0 ]]; then
  par_start "format (stylua --check)" stylua --check "${STYLUA_TARGETS[@]}"
fi
if [[ ${#SELENE_TARGETS[@]} -gt 0 ]]; then
  par_start "lint (selene)" selene --quiet "${SELENE_TARGETS[@]}"
fi
for h in ${run_srcs[@]+"${run_srcs[@]}"}; do
  par_start "types (luau-lsp analyze, $(prefix "$h")src with Roblox definitions)" roblox_types "$h"
done
if [[ ${#LUNE_DIRS[@]} -gt 0 ]]; then
  par_start "types (luau-lsp analyze, ${LUNE_DIRS[*]} with Lune definitions)" \
    luau-lsp analyze --base-luaurc=.luaurc --platform=standard --ignore='**/.tracker/**' --ignore='**/.trackers/**' --ignore='**/.cache/**' "${LUNE_DIRS[@]}"
fi
for e in ${run_places[@]+"${run_places[@]}"}; do
  h=${e%%|*} f=${e#*|}
  stem=$(basename "$f" .project.json)
  out="$(prefix "$h").cache/check.rbxl"
  [[ $stem == default ]] || out="$(prefix "$h").cache/check-$stem.rbxl"
  par_start "build (rojo $f)" build_place "$out" rojo build "$f"
done
# the skill links (c0115): one committed relative link in .claude/skills per skill folder. A full run checks them;
# an affected or static run checks them when z-nile's files changed (a game-only change does not).
if [[ -d z-nile/skills ]] && znile_suite_check; then
  par_start "skills (./zn skills --check)" ./zn skills --check
fi
if [[ -f z-nile/lesson-areas.md ]] && znile_suite_check; then
  par_start "lessons: stale sources" ./zn lessons --stale
fi
# the repository hook (c0189): refuses a commit under a fixture identity; a missing one is fixed by ./zn hooks
[[ -f z-nile/lib/repo-hooks/reference-transaction ]] && par_start "hooks (./zn hooks --check)" ./zn hooks --check
if [[ -d .agents ]] && znile_suite_check; then
  par_start "agents parity (./zn doctor --parity)" ./zn doctor --parity
fi
if znile_suite_check && app_page_wanted; then
  par_start "app page (node)" app_page
fi
if znile_suite_check && app_visual_wanted; then
  par_start "app visual (browser)" app_visual
fi
# the live layer's Go stages, concurrent with the rest; Go's build cache is shared outside jailed specs (c0609)
[[ -z $go_note ]] || echo "$go_note"
go_format() {
  local bad
  bad=$(cd z-nile/go && gofmt -l .) || return 1
  [[ -z $bad ]] || { printf 'gofmt: these files need formatting (gofmt -w):\n%s\n' "$bad"; return 1; }
}
go_test_flags() {
  local cache_flag="-count=1"
  if [[ ${mode:-affected} != full && -z ${ZN_GO_TEST_CACHE:-} ]]; then
    if [[ $(./zn settings --gate go_test_cache 2>/dev/null) == on ]]; then
      cache_flag=""
    fi
  fi
  # the packages to test follow the flags: the ones given, or the whole module
  if [[ -n $cache_flag ]]; then
    printf '%s\n' "$cache_flag" "-timeout" "300s" "${@:-./...}"
  else
    printf '%s\n' "-timeout" "300s" "${@:-./...}"
  fi
}
go_test_guarded() {
  local flags=() flag has_count=0
  while IFS= read -r flag; do
    [[ -n $flag ]] || continue
    flags+=("$flag")
    [[ $flag == -count=1 ]] && has_count=1
  done < <(go_test_flags "${go_test_pkgs[@]}")
  go_in go run ./cmd/sigguard . || return 1
  if ((has_count == 1)); then
    (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; go_in pickman_signal_jail -- go test "${flags[@]}")
    return $?
  fi
  local test_flags=(-count=1) pkg_args=() i=0
  while ((i < ${#flags[@]})); do
    flag=${flags[$i]}
    if [[ $flag == -timeout && $((i + 1)) -lt ${#flags[@]} ]]; then
      test_flags+=("$flag" "${flags[$((i + 1))]}")
      i=$((i + 2))
    elif [[ $flag == -* ]]; then
      test_flags+=("$flag")
      i=$((i + 1))
    else
      pkg_args+=("$flag")
      i=$((i + 1))
    fi
  done
  [[ ${#pkg_args[@]} -gt 0 ]] || pkg_args=(./...)
  local zn_bin="${ZN_BIN:-${root_dir:-$PWD}/zn}"
  local plan_out="" plan_ok=0
  if [[ -x $zn_bin ]]; then
    if plan_out=$(unset ZN_BIND_MEMBERS ZN_BIND_EARLY; go_in "$zn_bin" gocache test-plan --repo-root "${root_dir:-$PWD}" --flags "${test_flags[*]}" -- "${pkg_args[@]}" 2>/dev/null); then
      [[ -n $plan_out ]] && plan_ok=1
    fi
  fi
  if ((plan_ok == 0)); then
    (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; go_in pickman_signal_jail -- go test "${test_flags[@]}" "${pkg_args[@]}")
    return $?
  fi
  local miss_pkgs=() record_lines=() st pat imp key bad_plan=0
  while IFS=$'\t' read -r st pat imp key; do
    [[ -n $st ]] || continue
    if [[ $st == HIT && -n $imp ]]; then
      printf 'ok  \t%s\t(cached)\n' "$imp"
    elif [[ $st == MISS && -n $pat ]]; then
      miss_pkgs+=("$pat")
      if [[ -n $imp && -n $key ]]; then
        record_lines+=("${imp}"$'\t'"${key}")
      fi
    else
      bad_plan=1
      break
    fi
  done < <(printf '%s\n' "$plan_out")
  if ((bad_plan == 1)); then
    (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; go_in pickman_signal_jail -- go test "${test_flags[@]}" "${pkg_args[@]}")
    return $?
  fi
  if [[ ${#miss_pkgs[@]} -eq 0 ]]; then
    return 0
  fi
  (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; go_in pickman_signal_jail -- go test "${test_flags[@]}" "${miss_pkgs[@]}") || return $?
  if [[ ${#record_lines[@]} -gt 0 ]]; then
    printf '%s\n' "${record_lines[@]}" | (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; go_in "$zn_bin" gocache test-record) || true
  fi
}
if [[ -n $go_checks ]]; then
  par_start "go format (gofmt -l z-nile/go)" go_format
  par_start "go vet (z-nile/go)" go_in go vet ./...
  # The limit is per package and only bounds a hang. 120s failed two full gates in a row on 2026-11-23 with nothing wrong:
  # internal/host takes 100 to 140 s on a loaded machine (several gates queued, Spotlight indexing the worktrees).
  par_start "go test (z-nile/go)" go_test_guarded
fi
if [[ -n $go_build ]]; then
  par_start "go build (znlive)" bash z-nile/lib/gobuild.sh "$root_dir" "$root_dir/.cache/bin/znlive"
fi
if [[ -n $go_build && -d z-nile/go/cmd/zn ]]; then
  par_start "go build (zn)" bash z-nile/lib/gobuild.sh "$root_dir" "$root_dir/.cache/bin/zn" --cmd zn
fi
report=$(mktemp "${TMPDIR:-/tmp}/gate-report.XXXXXX")
par_wait >"$report" || { cat "$report"; exit 1; }
cat "$report"
if static_cache_active && [[ ${#pending_cache_records[@]} -gt 0 ]]; then
  for rec in "${pending_cache_records[@]}"; do
    IFS='|' read -r rc_kind rc_home rc_proj rc_key < <(printf '%s\n' "$rec")
    rc_args=(./zn static-cache record --kind "$rc_kind" --home "$rc_home" --key "$rc_key")
    [[ -n $rc_proj ]] && rc_args+=(--project-file "$rc_proj")
    "${rc_args[@]}" >/dev/null 2>&1 || true
  done
fi
# A capture (`./zn publish`) checks the static stages of the projects it touched and stops. It does not run specs.
if [[ $mode == static ]]; then
  printf '\ngate wall time: %ss\n' "$(par_elapsed "$gate_start" "$(par_now)")"
  printf '\nGATE PASSED (static)\n'
  exit 0
fi
[[ $mode == affected ]] || rm -f "$report"

# A watch file that names a missing path, or that does not parse, fails the gate in every mode that runs specs.
gate_tracker_stages ${base_args[@]+"${base_args[@]}"} || exit 1

# The specs: each project's from its home (its runner, its .cache, its lock), so one project's never see another's.
# Affected mode runs every spec the map lists, in whichever project it lives. Project narrowing stays on the
# static stages above.
run_specs() { # run_specs <home> [spec paths relative to the home]
  local h=$1 runner=tests/run
  shift
  if [[ $h == . ]]; then
    [[ -f tests/run.luau ]] || runner=z-nile/tests/run
    env -u GOTMPDIR lune run "$runner" -- "$@"
  else
    (cd "$h" && env -u GOTMPDIR lune run tests/run -- "$@")
  fi
}
for i in "${!names[@]}"; do
  if [[ -n $spec_narrow ]]; then
    spec_picked "${names[$i]}" || continue
  elif [[ $mode != affected ]]; then
    picked "${names[$i]}" || continue
  fi
  n=${names[$i]} h=${homes[$i]}
  [[ -d $(prefix "$h")tests ]] || { stage "tests ($mode): $n has no tests/"; continue; }
  stage "tests ($mode): $n"
  if [[ $mode == full ]]; then
    run_specs "$h"
  elif [[ $mode == slow ]]; then
    run_specs "$h" --slow
  else
    selection=$(./zn affected --project "$n" ${base_args[@]+"${base_args[@]}"})
    if [[ $selection == ALL ]]; then
      echo "check.sh: affected printed ALL; a change never falls back to every spec" >&2
      exit 1
    fi
    if [[ -z $selection ]]; then
      echo "no specs affected"
    else
      echo "$selection"
      # shellcheck disable=SC2086
      run_specs "$h" --exclude-slow $selection
    fi
  fi
done

for i in "${!names[@]}"; do
  if [[ -n $spec_narrow ]]; then
    spec_picked "${names[$i]}" || continue
  elif [[ $mode != affected ]]; then
    picked "${names[$i]}" || continue
  fi
  c="$(prefix "${homes[$i]}").cache"
  [[ -d $c ]] && zn_sweep_cache_fixtures "$c"
done

if [[ -n ${proof_record_key:-} && -n ${proof_record_head:-} && -n ${proof_record_blast:-} ]] && proof_cache_active; then
  ./zn proof-cache record-gate --key "$proof_record_key" --head "$proof_record_head" --blast-sha "$proof_record_blast" >/dev/null 2>&1 || true
fi

printf '\ngate wall time: %ss\n' "$(par_elapsed "$gate_start" "$(par_now)")"
printf '\nGATE PASSED (%s)\n' "$mode"
