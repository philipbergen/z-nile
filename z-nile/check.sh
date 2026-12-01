#!/usr/bin/env bash
# The repo gate (c0114: z-nile's), one per project (c0120). See z-nile/skills/zz-test/SKILL.md.
#   z-nile/check.sh [--project <name>]... [--affected [--base REF] | --full | --slow | --static]
#   z-nile/check.sh --suite harness|game|all|changed [--affected [--base REF] | --full | --static]   # c0083
#   z-nile/check.sh [--project <name>]... --plan   # print what each stage reads, run nothing, write nothing
# --suite runs one suite's projects: harness is the tooling's (z-nile), game is every game project's, all is no
# narrowing at all (the bare gate, in every mode), and changed is the suite or suites whose files the change touches by
# location (a game home's files the game's, every other path the harness's, a tracker document none). `harness` and
# `game` narrow the static stages and the specs; `changed` narrows the specs of a --full run (the static stages keep
# today's narrowing, so a root config still reruns every project's), and an --affected or --static run is the bare gate,
# which already selects specs by the watch map. `--full --suite changed` is every spec of each suite the change touches.
# --suite is refused beside --project and --slow, and with any other value, before any tool runs.
# --affected selects specs from the change and runs every one (the slow tier excluded).
# --full runs every fast-tier spec. --slow runs only z-nile's measured slow tier
# (z-nile alone unless --project names another set). --static runs no specs.
# A pass is this process's exit. Nothing is remembered between runs except each home's
# .cache/spec-durations.tsv, a packing hint (schedule.luau); deleting it changes the order only.
# ./zn land runs --static here and does not re-run it if main moves during the push.
# ./zn done runs --affected. The merge trusts GitHub's check. The post-landing net runs
# --full and records the commit in z-nile/watch-passed, which is in git.
# With no --project an affected or full run starts from every project of z-nile/projects.toml.
# An affected run and `--static` then keep only the projects whose files changed.
# `./zn done` runs the affected gate; `./zn land` runs `--static` (`./zn done`, `./zn land`).
# Each --project adds one (pickman/check.sh is `--project pickman`). A project's specs run from its home, which z-nile/roots gives
# (`--projects`): z-nile/ for z-nile, pickman/ for pickman (the root belongs to no project).
# Static stages run concurrently (z-nile/lib/par.sh); any failure fails the gate before the tests.
set -euo pipefail
# One measurement for the whole gate, appended to the checkout's cache. The inner run sees ZN_MEASURED and does
# not measure again. A row that cannot be written does not fail the gate, and nothing under a tracked path is written.
if [[ -z "${ZN_MEASURED:-}" ]]; then
  root="$(cd "$(dirname "$0")/.." && pwd -P)"
  mode=affected
  for a in "$@"; do
    case "$a" in
      --full|--slow|--static|--plan) mode="${a#--}" ;;
    esac
  done
  export ZN_TOP="$root"
  export ZN_MEASURE_BUFFER=1
  export ZN_MEASURE_KIND=test
  export ZN_MEASURE_PHASE=test
  export ZN_MEASURE_SUBJECT="$mode"
  ZN_MEASURE_BRANCH="$(git -C "$root" rev-parse --abbrev-ref HEAD 2>/dev/null || true)"
  ZN_MEASURE_HEAD="$(git -C "$root" rev-parse HEAD 2>/dev/null || true)"
  if [[ "$ZN_MEASURE_BRANCH" == "HEAD" ]]; then ZN_MEASURE_BRANCH=""; fi
  export ZN_MEASURE_BRANCH ZN_MEASURE_HEAD
  # d0426: spec runs leak kernel memory until a reboot; say so, or refuse, before starting (not for --plan, which runs nothing)
  if [[ "$mode" != plan ]]; then
    . "$root/z-nile/lib/kzone.sh"
    kzone_guard || exit 1
  fi
  set +e
  # d0426: one gate at a time on the machine: wait for the others (--plan runs nothing and takes no lock)
  . "$root/z-nile/lib/gatequeue.sh"
  gatequeue_run "$mode" "$root" perl "$root/z-nile/lib/bounded.pl" --time 3600 -- env ZN_MEASURED=1 "$0" "$@"
  code=$?
  set -e
  exit "$code"
fi
cd "$(dirname "$0")/.."
export PATH="$HOME/.rokit/bin:$PATH"

mode=affected
plan=
base_args=()
wanted=()
suite=
spec_wanted=()
spec_narrow=
while [[ $# -gt 0 ]]; do
  case "$1" in
    --full) mode=full ;;
    --static) mode=static ;;
    --slow) mode=slow ;;
    --plan) plan=1 ;;
    --affected) mode=affected ;;
    --base) base_args=(--base "$2"); shift ;;
    --project) wanted+=("$2"); shift ;;
    --suite)
      case "${2:-}" in
        harness | game | changed) suite=$2 ;;
        all) suite= ;; # no narrowing: the bare gate in every mode
        *) echo "check.sh: --suite takes harness, game, all or changed" >&2; exit 2 ;;
      esac
      shift ;;
    *) echo "unknown arg: $1" >&2; exit 2 ;;
  esac
  shift
done
if [[ -n $suite && ${#wanted[@]} -gt 0 ]]; then
  echo "check.sh: --suite and --project cannot be combined" >&2
  exit 2
fi
if [[ -n $suite && $mode == slow ]]; then
  echo "check.sh: --suite and --slow cannot be combined" >&2
  exit 2
fi
if [[ $mode == slow && ${#wanted[@]} -eq 0 ]]; then wanted=(z-nile); fi

# The projects: name, home and root, one per line, from the registry's reader for the shell (z-nile/roots, c0114). A
# tree without it predates c0114: its one project lives at the root, with its places there.
if [[ -f z-nile/roots.luau ]]; then
  registry=$(lune run z-nile/roots -- --projects) ||
    { echo "check.sh: z-nile/projects.toml does not parse (lune run z-nile/roots)" >&2; exit 1; }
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
# --suite names the projects itself (z-nile/affected --suite, c0083). harness and game are the suite's projects for the
# static stages and the specs; changed is the touched suites' projects for the specs of a --full run only.
if [[ -n $suite ]]; then
  suite_out=$(lune run z-nile/affected -- --suite "$suite" ${base_args[@]+"${base_args[@]}"}) || {
    echo "check.sh: could not read the suite's projects" >&2
    exit 1
  }
  while IFS= read -r line; do
    [[ -n $line ]] && spec_wanted+=("$line")
  done < <(printf '%s\n' "$suite_out")
  if [[ $suite != changed || $mode == full ]]; then spec_narrow=1; fi
  if [[ $suite != changed ]]; then
    narrow=1
    wanted=(${spec_wanted[@]+"${spec_wanted[@]}"})
  fi
fi
# An affected or static run with no --project keeps the projects whose files changed. A path that forces every
# project (zn, scripts/, the root configs) keeps them all. --full and an explicit --project are not narrowed.
if [[ $mode == affected || $mode == static || ( $mode == full && $suite == changed ) ]] && [[ ${#wanted[@]} -eq 0 ]] && { [[ -z $suite ]] || [[ $suite == changed ]]; }; then
  static_out=$(lune run z-nile/affected -- --static ${base_args[@]+"${base_args[@]}"}) || {
    echo "check.sh: could not read which projects changed" >&2
    exit 1
  }
  if [[ "$static_out" != ALL ]]; then
    narrow=1
    wanted=()
    while IFS= read -r line; do
      [[ -n $line ]] && wanted+=("$line")
    done < <(printf '%s\n' "$static_out")
    # a --full --suite changed run also checks the static stages of the projects whose specs it runs
    if [[ $suite == changed && $mode == full ]]; then
      for s in ${spec_wanted[@]+"${spec_wanted[@]}"}; do
        found=
        for w in ${wanted[@]+"${wanted[@]}"}; do [[ $w == "$s" ]] && found=1; done
        [[ -n $found ]] || wanted+=("$s")
      done
    fi
  fi
fi
picked() { # picked <name>: is the project in this run?
  [[ -n $narrow && ${#wanted[@]} -eq 0 ]] && return 1
  [[ ${#wanted[@]} -eq 0 ]] && return 0
  local w
  for w in "${wanted[@]}"; do [[ $w == "$1" ]] && return 0; done
  return 1
}

spec_picked() { # spec_picked <name>: does the spec stage run this project's specs? (--suite narrows it, c0083)
  [[ -z $spec_narrow ]] && return 0
  local w
  for w in ${spec_wanted[@]+"${spec_wanted[@]}"}; do [[ $w == "$1" ]] && return 0; done
  return 1
}

[[ -n $plan ]] || ./zn reap --auto || true
source z-nile/lib/par.sh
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
places=() # "<home>|<project file>"
srcs=()   # "<home>"
for i in "${!names[@]}"; do
  picked "${names[$i]}" || continue
  h=${homes[$i]} p=$(prefix "${homes[$i]}")
  if [[ $h == . || -d ${p}src ]]; then
    for d in "${p}tests" "${p}scripts"; do [[ -d $d ]] && LUNE_DIRS+=("$d"); done
  else
    LUNE_DIRS+=("$h")
  fi
  if [[ $h == . && -d ${names[$i]} ]]; then LUNE_DIRS+=("${names[$i]}"); fi
  if [[ ${names[$i]} == z-nile && -d scripts ]]; then LUNE_DIRS+=(scripts); fi
  [[ -d ${p}src ]] && srcs+=("$h")
  for f in "${p}"*.project.json; do [[ -f $f ]] && places+=("$h|$f"); done
done

if [[ -f z-nile/roots.luau ]]; then
  # shellcheck disable=SC2207
  LUAU_DIRS=($(lune run z-nile/roots -- --luau-dirs ${wanted[@]+"${wanted[@]}"})) || exit 1
else
  for d in src tests scripts tracker; do [[ -d $d ]] && LUAU_DIRS+=("$d"); done
fi

source z-nile/lib/fence.sh
# The root's .cache and every home's get the fence's refusals before anything here writes there (the builds write
# each home's check*.rbxl), and before --plan (they only read): a symlinked or bad .cache, which an unjailed spec could
# leave, refuses (code review 004 F3, 005 F3). The set is fence.sh's (pickman_fence_all, code review 005 F2).
pickman_fence_all "$(pwd -P)" refusals || exit 1
# Nothing changed, so nothing is checked. The fence above still ran: a symlinked .cache refuses even a no-op plan.
if [[ -n $narrow && ${#wanted[@]} -eq 0 ]]; then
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
go_checks= go_build= go_note= go_fail=
if [[ -d z-nile/go && $mode != slow ]] && picked z-nile; then
  source z-nile/lib/goenv.sh
  go_build=1
  if [[ $mode == full ]]; then
    go_checks=1
  else
    touched=$(lune run z-nile/affected -- --touches z-nile/go ${base_args[@]+"${base_args[@]}"}) || {
      echo "check.sh: could not read whether z-nile/go changed" >&2
      exit 1
    }
    [[ $touched == yes ]] && go_checks=1
  fi
  go_why=$(go_status) || true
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
if [[ -n $plan ]]; then
  printf 'format: %s\n' "${LUAU_DIRS[*]-}"
  printf 'lint: %s\n' "${LUAU_DIRS[*]-}"
  for h in ${srcs[@]+"${srcs[@]}"}; do printf 'types (Roblox): %ssrc, from %s\n' "$(prefix "$h")" "$h"; done
  printf 'types (Lune): %s\n' "${LUNE_DIRS[*]-}"
  for e in ${places[@]+"${places[@]}"}; do printf 'build: %s\n' "${e#*|}"; done
  { [[ $mode == full ]] || picked z-nile; } && [[ -d z-nile/skills ]] && printf 'skills: %s\n' .claude/skills
  { [[ $mode == full ]] || picked z-nile; } && [[ -d .agents ]] && printf 'agents parity: %s\n' .agents
  [[ -n $go_note ]] && printf '%s\n' "$go_note"
  [[ -n $go_fail ]] && printf '%s\n' "$go_fail"
  if [[ -n $go_checks ]]; then
    printf 'go format: gofmt -l z-nile/go\ngo vet: go vet ./... in z-nile/go\ngo test: go test ./... in z-nile/go\n'
  fi
  [[ -n $go_build ]] && printf 'go build: znlive\n'
  for i in "${!names[@]}"; do
    picked "${names[$i]}" || continue
    spec_picked "${names[$i]}" || continue
    [[ -d $(prefix "${homes[$i]}")tests ]] && printf 'specs: %s, from %s\n' "${names[$i]}" "${homes[$i]}"
  done
  [[ -z $go_fail ]] || exit 1 # the gate itself would fail here
  exit 0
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
  # one, never following it, before anything here writes there. Writes under .cache then go through replace-file.pl,
  # which renames a fresh file into place, so a link swapped in later is replaced instead of written through.
  find "$c" -mindepth 1 -maxdepth 1 -type l -exec rm -f {} +
done
# the root's .cache is no project's home (c0120) but holds the board and the gate's downloads; it and every home's
# get the fence's sentinel, so git finds no repository there (design review 005 F2)
mkdir -p .cache
find .cache -mindepth 1 -maxdepth 1 -type l -exec rm -f {} +
pickman_fence_all "$(pwd -P)" strict || exit 1
defs=.cache/globalTypes.d.luau
if [[ ! -s $defs || -L $defs ]]; then
  t=$(mktemp "${TMPDIR:-/tmp}/globalTypes.XXXXXX")
  curl -fsSL -o "$t" https://raw.githubusercontent.com/JohnnyMorganz/luau-lsp/main/scripts/globalTypes.None.d.luau ||
    { rm -f "$t"; echo "check.sh: could not download the Luau global types (globalTypes.d.luau)" >&2; exit 1; }
  perl z-nile/lib/replace-file.pl "$defs" "$t" || { rm -f "$t"; exit 1; }
  rm -f "$t"
fi

# The static report is a temp file. Every selected spec runs; a stored pass never skips the gate.
report=
trap '[[ -n ${report:-} ]] && rm -f "$report"' EXIT

build_place() { # $1 the output file, then the build command. rojo writes through a symlink at its output path,
  # so it builds in a fresh folder outside and the result is renamed in (replace-file.pl); the folder always goes
  local out=$1 d rc
  shift
  d=$(mktemp -d "${TMPDIR:-/tmp}/check-build.XXXXXX") || return 1
  "$@" -o "$d/$(basename "$out")" && perl z-nile/lib/replace-file.pl "$out" "$d/$(basename "$out")"
  rc=$?
  rm -rf "$d"
  return $rc
}
# a sourcemap's paths are relative to its project file, so a home's src types are read from that home
for h in ${srcs[@]+"${srcs[@]}"}; do
  (cd "$h" && rojo sourcemap default.project.json -o sourcemap.json)
done
roblox_types() { # roblox_types <home>: src with the Roblox definitions, from the home
  local h=$1 up
  up=$(cd "$h" && pwd -P)
  up=${up#"$(pwd -P)"}
  up=${up//[^\/]/}
  up=${up//\//../}
  (cd "$h" && luau-lsp analyze --definitions="${up}$defs" --sourcemap=sourcemap.json --base-luaurc="${up}.luaurc" \
    --ignore='**/_Index/**' src)
}
lune_version=$(lune --version | awk '{print $2}')
[[ -d "$HOME/.lune/.typedefs/$lune_version" ]] || lune setup >/dev/null

# the static stages run concurrently; each is reported (timed) whether or not it passes
# .tracker/**/acceptance specs are not type-checked here: they target code that may not exist yet. They are checked
# once `./zn done` promotes them into their project's tests/acceptance/.
if [[ ${#LUAU_DIRS[@]} -gt 0 ]]; then
  par_start "format (stylua --check)" stylua --check "${LUAU_DIRS[@]}"
  par_start "lint (selene)" selene --quiet "${LUAU_DIRS[@]}"
fi
for h in ${srcs[@]+"${srcs[@]}"}; do
  par_start "types (luau-lsp analyze, $(prefix "$h")src with Roblox definitions)" roblox_types "$h"
done
if [[ ${#LUNE_DIRS[@]} -gt 0 ]]; then
  par_start "types (luau-lsp analyze, ${LUNE_DIRS[*]} with Lune definitions)" \
    luau-lsp analyze --base-luaurc=.luaurc --platform=standard --ignore='**/.tracker/**' --ignore='**/.cache/**' "${LUNE_DIRS[@]}"
fi
for e in ${places[@]+"${places[@]}"}; do
  h=${e%%|*} f=${e#*|}
  stem=$(basename "$f" .project.json)
  out="$(prefix "$h").cache/check.rbxl"
  [[ $stem == default ]] || out="$(prefix "$h").cache/check-$stem.rbxl"
  par_start "build (rojo $f)" build_place "$out" rojo build "$f"
done
# the skill links (c0115): one committed relative link in .claude/skills per skill folder. A full run checks them;
# an affected or static run checks them when z-nile's files changed (a game-only change does not).
if [[ -d z-nile/skills ]] && { [[ $mode == full ]] || picked z-nile; }; then
  par_start "skills (./zn skills --check)" ./zn skills --check
fi
if [[ -d .agents ]] && { [[ $mode == full ]] || picked z-nile; }; then
  par_start "agents parity (./zn doctor --parity)" ./zn doctor --parity
fi
# the live layer's Go stages, concurrent with the rest; Go's build cache is this checkout's .cache/go-build
[[ -z $go_note ]] || echo "$go_note"
go_in() { (cd z-nile/go && GOCACHE="$root_dir/.cache/go-build" "$@"); }
go_format() {
  local bad
  bad=$(cd z-nile/go && gofmt -l .) || return 1
  [[ -z $bad ]] || { printf 'gofmt: these files need formatting (gofmt -w):\n%s\n' "$bad"; return 1; }
}
root_dir=$(pwd -P)
if [[ -n $go_checks ]]; then
  par_start "go format (gofmt -l z-nile/go)" go_format
  par_start "go vet (z-nile/go)" go_in go vet ./...
  # The limit is per package and only bounds a hang. 120s failed two full gates in a row on 2026-11-23 with nothing wrong:
  # internal/host takes 100 to 140 s on a loaded machine (several gates queued, Spotlight indexing the worktrees).
  par_start "go test (z-nile/go)" go_in go test -count=1 -timeout 300s ./...
fi
if [[ -n $go_build ]]; then
  par_start "go build (znlive)" bash z-nile/lib/gobuild.sh "$root_dir" "$root_dir/.cache/bin/znlive"
fi
report=$(mktemp "${TMPDIR:-/tmp}/gate-report.XXXXXX")
par_wait >"$report" || { cat "$report"; exit 1; }
cat "$report"
# A capture (`./zn land`) checks the static stages of the projects it touched and stops. It does not run specs.
if [[ $mode == static ]]; then
  printf '\ngate wall time: %ss\n' "$(par_elapsed "$gate_start" "$(par_now)")"
  printf '\nGATE PASSED (static)\n'
  exit 0
fi
[[ $mode == affected ]] || rm -f "$report"

# A watch file that names a missing path, or that does not parse, fails the gate in every mode that runs specs.
if ! lune run z-nile/watch-check; then
  echo "watch-check failed" >&2
  exit 1
fi

# The specs: each project's from its home (its runner, its .cache, its lock), so one project's never see another's.
# Affected mode runs every spec the map lists, in whichever project it lives. Project narrowing stays on the
# static stages above.
run_specs() { # run_specs <home> [spec paths relative to the home]
  local h=$1
  shift
  if [[ $h == . ]]; then
    lune run tests/run -- "$@"
  else
    (cd "$h" && lune run tests/run -- "$@")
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
    selection=$(lune run z-nile/affected -- --project "$n" ${base_args[@]+"${base_args[@]}"})
    if [[ -z $selection ]]; then
      echo "no specs affected"
    elif [[ $selection == ALL ]]; then
      echo "check.sh: affected printed ALL; a change never falls back to every spec" >&2
      exit 1
    else
      echo "$selection"
      # shellcheck disable=SC2086
      run_specs "$h" --exclude-slow $selection
    fi
  fi
done

printf '\ngate wall time: %ss\n' "$(par_elapsed "$gate_start" "$(par_now)")"
printf '\nGATE PASSED (%s)\n' "$mode"
