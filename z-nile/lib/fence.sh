# Guards for everything a check runs (zz-test skill, "Specs never touch the real repository").
#   pickman_fence <checkout>          # check.sh files (z-nile/lib/ac.sh)
#   pickman_fence <checkout> specs [<jail>]   # spec runs (tests/lib/fence.luau): also no network, no credentials,
#                                             # no fetch; under the jail (<jail> = sandbox-exec) no hooks either
# <checkout> is the physical folder the checks or specs run in: the checkout's root, or a project's home inside it
# (pickman/, c0120), whose own .cache is then the fixtures' folder. After it, every git command this shell and its children run:
#   - finds no repository above <checkout>/.cache (GIT_CEILING_DIRECTORIES, plus a sentinel .cache/.git that
#     fails git run in .cache itself), so a fixture whose own repository is missing is an error;
#   - ignores inherited repository overrides (GIT_DIR, GIT_INDEX_FILE, ... are unset);
#   - refuses ref updates in the real repository (check.sh flows may still fetch into refs/remotes/, even a fetch with nothing new)
#     (z-nile/lib/git-hooks/reference-transaction), and pushes into it by any local URL (pre-push);
#   - runs no background gc or maintenance (fixtures are throwaway, and are re-created mid-run).
# The guards accumulate: a fence set up inside another keeps the outer checkout's ceiling and ref guard.
# On macOS, tests/lib/fence.luau also runs specs in a jail that denies every write to the checkout outside .cache.
# The ref guard's hooks are the git-hooks/ folder beside this file (c0120: a project's home has none of its own).
_pickman_fence_lib="$(cd "$(dirname "${BASH_SOURCE[0]}")" 2>/dev/null && pwd -P)"
zn_prefer_real_git_path() { :; }
[[ -f $_pickman_fence_lib/gitpath.sh ]] && source "$_pickman_fence_lib/gitpath.sh"
# The fence, in four steps, each callable alone (c0120 review 002 F1); pickman_fence runs them in this order:
#   pickman_fence_ceiling <dir>    git never looks above <dir>/.cache: environment only, cannot fail, always first
#   pickman_fence_refusals <dir>   reads only: a .cache that isn't a plain folder, or a sentinel that is a folder,
#                                  refuses (in every mode, never waived)
#   pickman_fence_env <dir> [<mode>] [<jail>]
#                                  the git and spec guards in the environment: its one refusal (no ref guard
#                                  hooks) comes before it changes anything, and from its first change to
#                                  GIT_CONFIG_COUNT it never returns early, so a failure leaves inherited guards whole
#   pickman_fence_sentinel <dir>   the writes: .cache, the sentinel, gh's empty configuration; last, so a write the
#                                  jail refuses leaves the environment fully guarded
# git with none of the inherited variables that redirect discovery or hide the repository: every repository override
# and the ceiling. For the guards' own reads of what they protect, never for anything a check runs.
_pickman_fence_git() {
  env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY \
    -u GIT_ALTERNATE_OBJECT_DIRECTORIES -u GIT_NAMESPACE -u GIT_PREFIX -u GIT_CONFIG_PARAMETERS -u GIT_CONFIG_COUNT \
    -u GIT_CEILING_DIRECTORIES git "$@"
}

pickman_fence_ceiling() {
  case ":${GIT_CEILING_DIRECTORIES:-}:" in
  *":$1/.cache:"*) ;;
  *) export GIT_CEILING_DIRECTORIES="${GIT_CEILING_DIRECTORIES:+$GIT_CEILING_DIRECTORIES:}$1/.cache" ;;
  esac
  return 0
}

pickman_fence_refusals() {
  local here=$1
  # .cache must be a plain folder of this checkout: a symlink there would turn every write below into a write
  # elsewhere, the real repository included (review 004 F1). Nothing here ever deletes recursively.
  if [[ -L $here/.cache || ( -e $here/.cache && ! -d $here/.cache ) ]]; then
    echo "fence: $here/.cache is not a plain folder (a symlink or a file); refusing. Stop and report this." >&2
    return 1
  fi
  # a folder at the sentinel's place could hold a commondir leading to the real repository (review 003 F2): refused,
  # not deleted
  if [[ ! -L $here/.cache/.git && -d $here/.cache/.git ]]; then
    echo "fence: $here/.cache/.git is a folder; refusing (remove it yourself after checking it). Stop and report this." >&2
    return 1
  fi
  return 0
}

pickman_fence_env() {
  local here=$1 mode=${2:-checks} jail=${3:-} real n=0 hooks=
  # inside a spec run every guard stays a spec guard: a check.sh started there keeps the spec's limits
  [[ ${PICKMAN_FENCE_SPECS:-} == 1 ]] && mode=specs
  # The hooks guard refs and pushes where no jail does: Linux, check.sh files, runs nested inside a jail. Under
  # the jail (macOS spec runs) the kernel already denies every write to the repository, and hooks would only
  # add a process start, slow inside the sandbox, to every fixture commit; fixtures' own hooks then run natively.
  if [[ $jail != sandbox-exec ]]; then
    # the first guard's hook stays in force: a nested copy may lack z-nile/lib/git-hooks
    hooks=${PICKMAN_FENCE_HOOKS:-}
    [[ -n $hooks && -x $hooks/reference-transaction ]] || hooks="$_pickman_fence_lib/git-hooks"
    # no hooks there (moved, deleted): fail closed rather than run with the ref and push guards off (c0114), except
    # inside a jailed spec run, where the kernel already refuses every write to the repository. The waiver rests on
    # all three of the runner's markers: the jail, the spec guards, and this checkout lying under the run's own .cache
    local jailed=
    if [[ ${PICKMAN_TEST_JAIL:-} == sandbox-exec && ${PICKMAN_FENCE_SPECS:-} == 1 && -n ${PICKMAN_TEST_FENCE:-} &&
      $here == "$PICKMAN_TEST_FENCE"/.cache/* ]]; then
      jailed=1
    fi
    # read-only, and before anything below changes the environment
    if [[ -z $jailed ]] && [[ ! -x $hooks/reference-transaction || ! -x $hooks/pre-push ]]; then
      echo "fence: no ref guard at $hooks (reference-transaction, pre-push); refusing. Stop and report this." >&2
      return 1
    fi
  fi
  # The repository this fence protects, read once and read-only, before anything changes: in a clean environment
  # for that one read (every inherited override, which could redirect it, code review 001 F1, and the inherited
  # ceiling, which could hide it from a project home, code review 002 F1; the shell keeps its ceiling, which nested
  # fences accumulate). Finding none refuses, in every mode: an empty answer never means "nothing to protect".
  zn_prefer_real_git_path
  real=$(_pickman_fence_git -C "$here" rev-parse --path-format=absolute --git-common-dir 2>/dev/null) || real=
  if [[ -z $real ]]; then
    echo "fence: $here is in no git repository (or git can't read it); refusing. Stop and report this." >&2
    return 1
  fi
  # From here on nothing returns early: every inherited override is replaced by the whole set at once
  unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY GIT_ALTERNATE_OBJECT_DIRECTORIES
  unset GIT_NAMESPACE GIT_PREFIX GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT
  export PICKMAN_FENCE_REAL_GIT="${PICKMAN_FENCE_REAL_GIT:+$PICKMAN_FENCE_REAL_GIT:}$real"
  if [[ -n $hooks ]]; then
    export PICKMAN_FENCE_HOOKS=$hooks
    export "GIT_CONFIG_KEY_$n=core.hooksPath" "GIT_CONFIG_VALUE_$n=$PICKMAN_FENCE_HOOKS"
    n=$((n + 1))
  fi
  export "GIT_CONFIG_KEY_$n=gc.auto" "GIT_CONFIG_VALUE_$n=0"
  n=$((n + 1))
  export "GIT_CONFIG_KEY_$n=maintenance.auto" "GIT_CONFIG_VALUE_$n=false"
  n=$((n + 1))
  # the live layer (f0424) is off for everything a check runs: a tracker command a spec or a check.sh starts emits no
  # event and starts no daemon, so it can never reach the real repository's live state. A spec that tests the live
  # layer opts in by setting ZN_LIVE to nothing in the environment of its own commands (tests/lib/live.luau does).
  export ZN_LIVE=off
  if [[ $mode == specs ]]; then
    # a spec never reaches the network: pushes go only into local fixtures (pre-push), and there are no
    # credentials to use: no GitHub tokens, an empty gh configuration, no git credential helper (the system
    # gitconfig may name the keychain), no ssh agent and no ssh at all
    export PICKMAN_FENCE_SPECS=1
    unset GH_TOKEN GITHUB_TOKEN GH_ENTERPRISE_TOKEN GITHUB_ENTERPRISE_TOKEN SSH_AUTH_SOCK ZN_WORK_PROFILE
    # no proxy (loopback is open in the jail, a local proxy would reach the network), and git's own protocol
    # allowlist, which overrides protocol.allow, pinned to local paths (review 002 F2, F5)
    unset http_proxy https_proxy HTTP_PROXY HTTPS_PROXY all_proxy ALL_PROXY GIT_PROXY_COMMAND
    export GIT_ALLOW_PROTOCOL=file
    # gh's configuration folder is made by pickman_fence_sentinel; gh reads none from a missing one either
    export GH_CONFIG_DIR="$here/.cache/gh-none" GIT_TERMINAL_PROMPT=0
    export GIT_SSH_COMMAND='echo "fence: a spec tried to use ssh; refused" >&2; exit 1; :'
    export "GIT_CONFIG_KEY_$n=credential.helper" "GIT_CONFIG_VALUE_$n="
    n=$((n + 1))
    # no network at all, hooks or not: git may use only local repositories (any spelling of a URL, a pushurl or an
    # insteadOf alias resolves to a transport, and every transport but file is refused)
    export "GIT_CONFIG_KEY_$n=protocol.allow" "GIT_CONFIG_VALUE_$n=never"
    n=$((n + 1))
    export "GIT_CONFIG_KEY_$n=protocol.file.allow" "GIT_CONFIG_VALUE_$n=always"
    n=$((n + 1))
  fi
  export GIT_CONFIG_COUNT=$n
  return 0
}

# Inline symlink-safe .metadata_never_index + macOS backup-exclusion xattr stamper (c0610).
# Kept inline so fixtures copying fence.sh alone never gain an extra file dependency.
_pickman_fence_stamp_cache() {
  local dir=$1 jail=${2:-${PICKMAN_TEST_JAIL:-}}
  [[ -n $dir && ! -L $dir && -d $dir ]] || return 1
  local marker="$dir/.metadata_never_index"
  if [[ ! -L $marker && -d $marker ]]; then
    return 1
  fi
  if [[ -L $marker || ! -f $marker ]]; then
    local fresh
    fresh=$(mktemp "$dir/.noindex.XXXXXX" 2>/dev/null) || return 1
    perl -e 'rename $ARGV[0], $ARGV[1] or die "rename: $!\n"' "$fresh" "$marker" 2>/dev/null || { rm -f "$fresh"; return 1; }
  fi
  if [[ $(uname -s) == Darwin ]]; then
    local attr="com.apple.metadata:com_apple_backup_excludeItem"
    local hex="62706c69737430305f1011636f6d2e6170706c652e6261636b75706408000000000000010100000000000000010000000000000000000000000000001c"
    if ! xattr -s -p "$attr" "$dir" >/dev/null 2>&1; then
      local err
      if ! err=$(xattr -s -wx "$attr" "$hex" "$dir" 2>&1); then
        case "$err" in
          *"Operation not supported"*|*"not supported"*) return 0 ;;
        esac
        if [[ $jail == sandbox-exec && ${PICKMAN_FENCE_SPECS:-} == 1 ]]; then
          case "$err" in
            *"Operation not permitted"*) return 0 ;;
          esac
        fi
        return 1
      fi
    fi
  fi
  return 0
}

pickman_fence_sentinel() {
  local here=$1 jail=${2:-${PICKMAN_TEST_JAIL:-}}
  mkdir -p "$here/.cache" || return 1
  # the sentinel is rewritten every time: a spec could have repointed it at the real .git (review 002 F7). A
  # symlink there is unlinked (never followed); a folder there was refused by pickman_fence_refusals
  local sentinel="$here/.cache/.git"
  [[ -L $sentinel ]] && rm -f "$sentinel"
  # written beside it and renamed in with rename(2): a rename replaces whatever is there (a link to a file or to a
  # directory) instead of writing through it. Inline, not ./zn replace-file: fixtures copy this file alone
  local fresh
  fresh=$(mktemp "$here/.cache/.sentinel.XXXXXX") || return 1 # created exclusively, before any spec runs
  printf 'gitdir: /nonexistent/pickman-fence\n' >"$fresh" || { rm -f "$fresh"; return 1; }
  perl -e 'rename $ARGV[0], $ARGV[1] or die "rename: $!\n"' "$fresh" "$sentinel" || { rm -f "$fresh"; return 1; }
  _pickman_fence_stamp_cache "$here/.cache" "$jail" || return 1
  if [[ ${PICKMAN_FENCE_SPECS:-} == 1 ]]; then
    mkdir -p "$here/.cache/gh-none" || return 1
  fi
  return 0
}

# A project home a check.sh runs in, inside a checkout already fenced (c0120, review 002 F1). The same four steps;
# only the last, the sentinel's write, may fail without refusing, and only where the runner's jail forbids it: all
# three of its markers (the jail, the spec guards, the run's own checkout) and <home>/.cache outside the run's own
# .cache, the one place the jail lets a spec write (review 003 F2, as c0114's `jailed` compares them); never "the write
# failed". The jail then refuses every write there, the environment is fully guarded, and git still finds no
# repository below <home>/.cache. A new jail (R0039's bwrap) adds its name to this test, with c0034's list mode as its
# regression case (review 003 F3).
pickman_home_fence() {
  local home=$1
  pickman_fence_ceiling "$home"
  pickman_fence_refusals "$home" || return 1
  pickman_fence_env "$home" || return 1
  pickman_fence_sentinel "$home" && return 0
  if [[ ${PICKMAN_TEST_JAIL:-} == sandbox-exec && ${PICKMAN_FENCE_SPECS:-} == 1 && -n ${PICKMAN_TEST_FENCE:-} &&
    $home/.cache != "$PICKMAN_TEST_FENCE"/.cache && $home/.cache != "$PICKMAN_TEST_FENCE"/.cache/* ]]; then
    echo "fence: the jail refused $home/.cache's sentinel; its ceiling and every other guard hold" >&2
    return 0
  fi
  echo "fence: cannot write $home/.cache's sentinel; refusing. Stop and report this." >&2
  return 1
}

pickman_fence() {
  local here=$1
  pickman_fence_ceiling "$here"
  pickman_fence_refusals "$here" || return 1
  pickman_fence_env "$@" || return 1
  pickman_fence_sentinel "$here" "${3:-}" || return 1
}

# Answers whether the repository holding <dir> is one these guards protect (a check is running there): prints exactly
# `guarded` or `unguarded` and exits 0. Anything else (no answer, another exit code) means it could not tell, and the
# caller must treat that as guarded (c0114: "unguarded" is the one explicit "no"). The tracker's publisher asks this
# instead of reading the guards' variables itself (c0650).
# The one owner of the set of folders the guards cover (c0120 code review 005 F2): the checkout's top and every
# project home its registry lists (`./zn roots --projects`), one per line. The runner, the gate and ac.sh all
# take the set from here. A copy without the engine or the registry (some fixtures copy only z-nile/lib and the
# runner) lists the top folders that hold a .tracker/; only a copy without the registry itself does.
pickman_fence_dirs() {
  local top=$1 out name home root d
  printf '%s\n' "$top"
  # the registry present but its reader missing is a broken copy, never a reason to guess (code review 006 F4)
  if [[ -f $top/z-nile/projects.toml && ! -x $top/zn ]]; then
    echo "fence: $top/z-nile/projects.toml has no reader ($top/zn); refusing to guess the homes. Stop and report this." >&2
    return 1
  fi
  if [[ -f $top/z-nile/projects.toml ]]; then
    out=$(cd "$top" && "$top/zn" roots --projects) || {
      echo "fence: cannot read $top/z-nile/projects.toml's homes; refusing. Stop and report this." >&2
      return 1
    }
    # process substitution, not a here-string: bash writes a here-string to a temp file, which a jail may refuse
    while IFS=$'\t' read -r name home root; do
      [[ -n $home && $home != . ]] && printf '%s\n' "$top/$home"
    done < <(printf '%s\n' "$out")
    return 0
  fi
  for d in "$top"/*/; do
    if [[ -d $d.tracker ]]; then
      printf '%s\n' "${d%/}"
    elif [[ -d $top/.trackers/$(basename "${d%/}") ]]; then
      printf '%s\n' "${d%/}"
    fi
  done
  return 0
}

# Every registered project home relative to <top> (including "." when a `.trackers/__root__` root project is registered,
# f0490), one per line. Used by the spec runner to decide which folders are valid spec homes while keeping
# pickman_fence_dirs free of duplicate "$top" entries.
pickman_fence_homes() {
  local top=$1 out name home root d
  if [[ -f $top/z-nile/projects.toml && ! -x $top/zn ]]; then
    echo "fence: $top/z-nile/projects.toml has no reader ($top/zn); refusing to guess the homes. Stop and report this." >&2
    return 1
  fi
  if [[ -f $top/z-nile/projects.toml ]]; then
    out=$(cd "$top" && "$top/zn" roots --projects) || {
      echo "fence: cannot read $top/z-nile/projects.toml's homes; refusing. Stop and report this." >&2
      return 1
    }
    while IFS=$'\t' read -r name home root; do
      [[ -n $home ]] && printf '%s\n' "$home"
    done < <(printf '%s\n' "$out")
    return 0
  fi
  for d in "$top"/*/; do
    if [[ -d $d.tracker ]]; then
      printf '%s\n' "$(basename "${d%/}")"
    elif [[ -d $top/.trackers/$(basename "${d%/}") ]]; then
      printf '%s\n' "$(basename "${d%/}")"
    fi
  done
  return 0
}

# Fences every folder of pickman_fence_dirs <top>, in one of three modes:
#   refusals  the refusals only (reads; the gate before --plan and its builds)
#   strict    ceiling, refusals and sentinel, every failure refusing (the runner, before it enters its jail)
#   check     pickman_home_fence: the four steps, the sentinel's write waived only where the jail forbids it (ac.sh)
# Prints nothing; the set is pickman_fence_dirs'.
pickman_fence_all() {
  local top=$1 mode=$2 dirs d
  dirs=$(pickman_fence_dirs "$top") || return 1
  while IFS= read -r d; do
    [[ -n $d ]] || continue
    case $mode in
    refusals) pickman_fence_refusals "$d" || return 1 ;;
    strict)
      pickman_fence_ceiling "$d"
      pickman_fence_refusals "$d" || return 1
      pickman_fence_sentinel "$d" || { echo "fence: cannot write $d/.cache's sentinel; refusing. Stop and report this." >&2; return 1; }
      ;;
    check) pickman_home_fence "$d" || return 1 ;;
    *) echo "fence: pickman_fence_all: unknown mode $mode" >&2; return 1 ;;
    esac
  done < <(printf '%s\n' "$dirs")
}

pickman_guarded() {
  # Both ways (code review 003 F1): the clean read (no inherited override or ceiling hides the repository, code review
  # 002 F1) and the caller's own environment, which is how the caller's git will act (a GIT_DIR it set itself).
  # Guarded when either names a protected repository; exit 1 when either read fails or finds nothing (the caller
  # treats that as guarded); unguarded only when both name unprotected repositories.
  zn_prefer_real_git_path
  local clean own c
  clean=$(cd "$1" 2>/dev/null && _pickman_fence_git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) || return 1
  own=$(cd "$1" 2>/dev/null && git rev-parse --path-format=absolute --git-common-dir 2>/dev/null) || return 1
  [[ -n $clean && -n $own ]] || return 1
  for c in "$clean" "$own"; do
    c=$(cd "$c" && pwd -P) || return 1
    case ":${PICKMAN_FENCE_REAL_GIT:-}:" in
    *":$c:"*) echo guarded; return 0 ;;
    esac
  done
  echo unguarded
}

# Answers whether this process runs inside a guarded run (a spec run, or a check.sh fenced through ac.sh): prints exactly
# `checking` or `free` and exits 0. Anything else means it could not tell, and the caller treats it as `checking`
# (c0117: inside a check, ./zn dispatch starts no model CLI but a fake one under the checkout's .cache).
pickman_checking() {
  if [[ ${PICKMAN_FENCE_SPECS:-} == 1 || -n ${PICKMAN_FENCE_REAL_GIT:-} ]]; then
    echo checking
  else
    echo free
  fi
}

# Empirically checks on macOS whether this process already runs inside an outer sandbox that confines signals to the
# sandbox. Uses Darwin sysctl(CTL_KERN=1, KERN_PROC=14, KERN_PROC_UID=5, euid) with dynamic two-call sizing, walks up
# the ppid chain (up to 64 steps, pid > 1), and confirms confinement only when a same-euid ancestor returns EPERM to
# kill(0, ancestor). Never uses PID 1 or environment variables to waive confinement.
_pickman_signal_jail_outer_confined() {
  /usr/bin/perl -e '
    use strict;
    use warnings;
    use Errno qw(EPERM ENOMEM);
    exit 1 unless kill(0, $$);
    my $mib = pack("iiii", 1, 14, 5, $>);
    my $ksize = 648;
    my ($buf, $got, $ok) = ("", 0, 0);
    for my $try (1..3) {
      my $len = pack("Q", 0);
      exit 1 if syscall(202, $mib, 4, 0, $len, 0, 0) != 0;
      my $need = unpack("Q", $len);
      exit 1 unless $need > 0;
      my $alloc = $need + 128 * $ksize;
      $buf = "\0" x $alloc;
      $len = pack("Q", $alloc);
      if (syscall(202, $mib, 4, $buf, $len, 0, 0) == 0) {
        $got = unpack("Q", $len);
        $ok = 1;
        last;
      }
      exit 1 unless $!{ENOMEM};
    }
    exit 1 unless $ok && $got >= $ksize;
    my %ppid;
    my $n = int($got / $ksize);
    for (my $i = 0; $i < $n; $i++) {
      my $off = $i * $ksize;
      my $p = unpack("l<", substr($buf, $off + 40, 4));
      my $pp = unpack("l<", substr($buf, $off + 560, 4));
      $ppid{$p} = $pp if $p > 0;
    }
    my $cur = $$;
    for (my $step = 0; $step < 64 && $cur > 1; $step++) {
      my $p = $ppid{$cur};
      last unless defined $p && $p > 1 && $p != $cur;
      if (exists $ppid{$p} && !kill(0, $p) && $!{EPERM}) {
        exit 0;
      }
      $cur = $p;
    }
    exit 1;
  '
}

_pickman_signal_jail_has_code() {
  local file=$1 needle=$2
  [[ -f $file ]] || return 1
  /usr/bin/perl -e '
    my ($f, $needle) = @ARGV;
    open(my $fh, "<", $f) or exit 1;
    while (my $line = <$fh>) {
      next if $line =~ /^\s*--/;
      if (index($line, $needle) >= 0) { exit 0; }
    }
    exit 1;
  ' "$file" "$needle"
}

_pickman_signal_jail_sandbox_exec() {
  [[ -x /usr/bin/sandbox-exec ]] || return 127
  /usr/bin/sandbox-exec "$@"
}

_pickman_signal_jail_resolve_main() {
  local start=$1
  if [[ -n ${ZN_LIVE_ROOT:-} ]]; then
    printf '%s\n' "${ZN_LIVE_ROOT%/}"
    return 0
  fi
  local cur="${start%/}" step=0
  while (( step < 64 )) && [[ -n $cur ]]; do
    if [[ -d $cur/.git ]]; then
      printf '%s\n' "$cur"
      return 0
    elif [[ -f $cur/.git ]]; then
      local gd cd_val common
      gd=$(sed -n 's/^gitdir:[[:space:]]*//p' "$cur/.git" | head -n 1)
      [[ -n $gd ]] || return 1
      [[ $gd == /* ]] || gd="$cur/$gd"
      [[ -f $gd/commondir ]] || return 1
      cd_val=$(tr -d '\r\n' <"$gd/commondir")
      [[ -n $cd_val ]] || return 1
      [[ $cd_val == /* ]] || cd_val="$gd/$cd_val"
      common=$(cd "$cd_val" 2>/dev/null && pwd -P) || return 1
      printf '%s\n' "${common%/*}"
      return 0
    fi
    local up="${cur%/*}"
    [[ $up != "$cur" ]] || break
    cur="$up"
    step=$((step + 1))
  done
  return 1
}

_pickman_signal_jail_find_znlive() {
  local checkout_root=$1
  if [[ -n ${ZN_LIVE_BIN:-} ]]; then
    [[ -x $ZN_LIVE_BIN ]] || return 1
    printf '%s\n' "$ZN_LIVE_BIN"
    return 0
  fi
  local main
  main=$(_pickman_signal_jail_resolve_main "$checkout_root") || return 1
  [[ -n $main && -d $main/z-nile/go/internal/testpool ]] || return 1
  local bin="$main/.cache/bin/znlive"
  if [[ -f $main/z-nile/lib/gobuild.sh && -f $main/z-nile/go/go.mod ]]; then
    if [[ ! -x $bin || ! -f $bin.id ]] || [[ -n $(find "$main/z-nile/go" \( -name '*.go' -o -name go.mod \) ! -name '*_test.go' -newer "$bin.id" -print -quit 2>/dev/null) ]]; then
      bash "$main/z-nile/lib/gobuild.sh" "$main" "$bin" --auto >/dev/null 2>&1 || true
    fi
  fi
  [[ -x $bin ]] || return 1
  printf '%s\n' "$bin"
  return 0
}

# Runs a command inside a signal-confining sandbox (d0603):
#   pickman_signal_jail [--require] [--] <command> [args...]
# On macOS, enters a pre-jailed znlive test worker pool (f0616) for go test / go vet / go run / *.test and lune run tests/run preflight
# when available, or falls back to a fresh /usr/bin/sandbox-exec signal jail (allowing file-write-setugid for
# setuid/setgid bit tests, denying signals outside same-sandbox). If already sandboxed, confirms outer signal
# confinement empirically via KERN_PROC_UID; otherwise refuses (exit 1). Verified `lune run tests/run` invocations
# delegate to tests/run's stricter macOS sandbox with fence/jail override variables stripped. On non-macOS, --require
# refuses (exit 1); without --require, runs with PICKMAN_SIGNAL_JAIL=none (backed by the static AST check).
pickman_signal_jail() {
  local require=0
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --require) require=1; shift ;;
      --) shift; break ;;
      -*)
        echo "usage: pickman_signal_jail [--require] [--] <command> [args...]" >&2
        return 2
        ;;
      *) break ;;
    esac
  done
  if [[ $# -eq 0 ]]; then
    echo "usage: pickman_signal_jail [--require] [--] <command> [args...]" >&2
    return 2
  fi

  local os_name
  os_name=$(uname -s)
  if [[ $os_name != Darwin ]]; then
    if (( require )); then
      echo "signal-jail: signal confinement cannot be enforced on $os_name; refusing to start (--require)" >&2
      return 1
    fi
    echo "signal-jail: not macOS ($os_name); running without signal jail (backed by static AST check)" >&2
    (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; PICKMAN_SIGNAL_JAIL=none "$@")
    return $?
  fi

  # Rule R2: detect and verify `lune run tests/run` before the fresh-jail / outer-sandbox split.
  local is_tests_run=0 runner_arg="" bad_env_reason=""
  local -a args=("$@")
  local idx=0 n=${#args[@]} saw_env=0
  while (( idx < n )); do
    local tok="${args[$idx]}"
    if [[ $tok == env || $tok == */env ]]; then
      saw_env=1
      idx=$((idx + 1))
      while (( idx < n )); do
        local etok="${args[$idx]}"
        if [[ $etok == -- ]]; then
          idx=$((idx + 1))
          break
        elif [[ $etok == -u || $etok == -C || $etok == -S || $etok == -P ]]; then
          bad_env_reason="refusing env flag $etok before lune run tests/run"
          idx=$((idx + 2))
        elif [[ $etok == -* ]]; then
          bad_env_reason="refusing env flag $etok before lune run tests/run"
          idx=$((idx + 1))
        elif [[ $etok == *=* ]]; then
          local k="${etok%%=*}"
          if [[ $k == PICKMAN_TEST_* || $k == PICKMAN_FENCE_* ]]; then
            bad_env_reason="refusing fence/jail variable $k before lune run tests/run"
          fi
          idx=$((idx + 1))
        else
          break
        fi
      done
    elif [[ $tok == *=* && $saw_env -eq 0 ]]; then
      local k="${tok%%=*}"
      if [[ $k == PICKMAN_TEST_* || $k == PICKMAN_FENCE_* ]]; then
        bad_env_reason="refusing fence/jail variable $k before lune run tests/run"
      fi
      idx=$((idx + 1))
    else
      break
    fi
  done

  if (( idx + 1 < n )) && [[ ${args[$idx]} == lune || ${args[$idx]} == */lune ]] && [[ ${args[$((idx + 1))]} == run ]]; then
    local ridx=$((idx + 2))
    if (( ridx < n )) && [[ ${args[$ridx]} == -- ]]; then
      ridx=$((ridx + 1))
    fi
    if (( ridx < n )); then
      local cand="${args[$ridx]}"
      case "$cand" in
        tests/run|./tests/run|tests/run.luau|./tests/run.luau|*/tests/run|*/tests/run.luau)
          is_tests_run=1
          runner_arg="$cand"
          ;;
      esac
    fi
  fi

  local checkout_root=""
  if (( is_tests_run )); then
    if [[ -n $bad_env_reason ]]; then
      echo "signal-jail: $bad_env_reason; refusing to delegate" >&2
      return 1
    fi
    local runner_file="$runner_arg"
    [[ $runner_file == *.luau ]] || runner_file="${runner_file}.luau"
    if [[ ! -f $runner_file ]]; then
      echo "signal-jail: runner $runner_file does not exist; refusing to delegate" >&2
      return 1
    fi
    local rphys canonical_run canonical_fence
    checkout_root=$(cd "$_pickman_fence_lib/../.." 2>/dev/null && pwd -P) || {
      echo "signal-jail: cannot resolve checkout root; refusing to delegate" >&2
      return 1
    }
    rphys=$(/usr/bin/perl -MCwd=realpath -e 'my $p = realpath($ARGV[0]); exit 1 unless defined $p; print $p' "$runner_file" 2>/dev/null) || {
      echo "signal-jail: cannot resolve runner path $runner_file; refusing to delegate" >&2
      return 1
    }
    if [[ $rphys != "$checkout_root"/* ]]; then
      echo "signal-jail: runner $rphys is outside checkout $checkout_root; refusing to delegate" >&2
      return 1
    fi
    canonical_run=$(/usr/bin/perl -MCwd=realpath -e 'my $p = realpath($ARGV[0]); exit 1 unless defined $p; print $p' "$_pickman_fence_lib/../tests/run.luau" 2>/dev/null) || {
      echo "signal-jail: missing canonical tests/run.luau; refusing to delegate" >&2
      return 1
    }
    canonical_fence=$(/usr/bin/perl -MCwd=realpath -e 'my $p = realpath($ARGV[0]); exit 1 unless defined $p; print $p' "$_pickman_fence_lib/../tests/lib/fence.luau" 2>/dev/null) || {
      echo "signal-jail: missing canonical tests/lib/fence.luau; refusing to delegate" >&2
      return 1
    }
    if [[ $rphys != "$canonical_run" ]] && ! _pickman_signal_jail_has_code "$rphys" 'z-nile/tests/run'; then
      echo "signal-jail: sibling runner $rphys does not forward to z-nile/tests/run; refusing to delegate" >&2
      return 1
    fi
    if ! _pickman_signal_jail_has_code "$canonical_run" 'require("./lib/fence").enter()'; then
      echo "signal-jail: $canonical_run does not call require(\"./lib/fence\").enter(); refusing to delegate" >&2
      return 1
    fi
    if ! _pickman_signal_jail_has_code "$canonical_fence" '(deny signal' ||
      ! _pickman_signal_jail_has_code "$canonical_fence" '(allow signal (target same-sandbox))'; then
      echo "signal-jail: $canonical_fence lacks signal confinement rules; refusing to delegate" >&2
      return 1
    fi
  fi

  if _pickman_signal_jail_outer_confined; then
    (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; PICKMAN_SIGNAL_JAIL=outer-sandbox "$@")
    return $?
  fi

  # Pre-jailed znlive test worker pool fast path (f0616): macOS unjailed only, never general shell commands.
  [[ -n $checkout_root ]] || checkout_root=$(cd "$_pickman_fence_lib/../.." 2>/dev/null && pwd -P) || checkout_root=""
  local pool_eligible=1
  if [[ ${ZN_TEST_POOL:-} == off ]]; then
    pool_eligible=0
  elif [[ ${ZN_LIVE:-} == off && ${ZN_TEST_POOL:-} != on ]]; then
    pool_eligible=0
  elif [[ -z ${ZN_LIVE_DIR:-} ]] && [[ ${PICKMAN_FENCE_SPECS:-} == 1 || -n ${PICKMAN_TEST_FENCE:-} || $checkout_root == */.cache/* || $checkout_root == */.cache ]]; then
    pool_eligible=0
  fi

  if (( pool_eligible )) && [[ -n $checkout_root ]]; then
    local pool_bin=""
    if pool_bin=$(_pickman_signal_jail_find_znlive "$checkout_root"); then
      local -a pool_dir_args=()
      local pool_live_root=""
      if [[ -z ${ZN_LIVE_DIR:-} ]]; then
        local pool_main=""
        if pool_main=$(_pickman_signal_jail_resolve_main "$checkout_root") && [[ -n $pool_main ]]; then
          pool_dir_args=(--dir "$pool_main/.cache/live")
          pool_live_root="$pool_main"
        fi
      fi
      if (( is_tests_run )); then
        local ps_out=""
        if ps_out=$(if [[ -n $pool_live_root ]]; then export ZN_LIVE_ROOT="$pool_live_root"; fi; "$pool_bin" pool-status --autostart ${pool_dir_args[@]+"${pool_dir_args[@]}"} 2>/dev/null) &&
          [[ $ps_out == *'"can_sandbox":true'* || $ps_out == *'"can_sandbox": true'* ]]; then
          env -u PICKMAN_TEST_FENCE -u PICKMAN_TEST_JAIL -u PICKMAN_FENCE_SPECS -u ZN_BIND_MEMBERS -u ZN_BIND_EARLY PICKMAN_SIGNAL_JAIL=tests-run-sandbox "$@"
          return $?
        fi
      else
        local is_signal_test=0
        local base0="${args[0]##*/}"
        if [[ $base0 == go && $n -ge 2 && ( ${args[1]} == test || ${args[1]} == vet || ${args[1]} == run ) ]]; then
          is_signal_test=1
        elif [[ $base0 == *.test && $base0 != .test ]]; then
          is_signal_test=1
        fi
        if (( is_signal_test )); then
          local sf=""
          if sf=$(mktemp "${TMPDIR:-/tmp}/pickman-pool-sf.XXXXXX" 2>/dev/null); then
            rm -f "$sf"
            local prc=0
            (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; if [[ -n $pool_live_root ]]; then export ZN_LIVE_ROOT="$pool_live_root"; fi; "$pool_bin" pool-exec --kind signal ${pool_dir_args[@]+"${pool_dir_args[@]}"} --checkout "$checkout_root" --cwd "$(pwd -P)" --status-file "$sf" -- "$@") || prc=$?
            if [[ -f $sf ]] && grep -q '"ran"[[:space:]]*:[[:space:]]*true' "$sf" 2>/dev/null; then
              rm -f "$sf"
              return "$prc"
            fi
            rm -f "$sf"
            if (( prc != 2 && prc != 3 )); then
              return "$prc"
            fi
          fi
        fi
      fi
    fi
  fi

  local profile='(version 1)(allow default)(allow file-write-setugid)(deny signal (with no-log))(allow signal (target same-sandbox))'
  if _pickman_signal_jail_sandbox_exec -p "$profile" /usr/bin/true >/dev/null 2>&1; then
    if (( is_tests_run )); then
      env -u PICKMAN_TEST_FENCE -u PICKMAN_TEST_JAIL -u PICKMAN_FENCE_SPECS -u ZN_BIND_MEMBERS -u ZN_BIND_EARLY PICKMAN_SIGNAL_JAIL=tests-run-sandbox "$@"
      return $?
    fi
    (unset ZN_BIND_MEMBERS ZN_BIND_EARLY; PICKMAN_SIGNAL_JAIL=sandbox-exec _pickman_signal_jail_sandbox_exec -p "$profile" -- "$@")
    return $?
  fi

  echo "signal-jail: signal confinement could not be enforced on macOS (/usr/bin/sandbox-exec unavailable or outer sandbox does not confine signals); refusing to start" >&2
  return 1
}
