#!/usr/bin/env bash
# The live layer's Go toolchain, shared by the gate and gobuild.sh (f0424). Sourced.
# The toolchain is the local one only: GOTOOLCHAIN=local, so an older Go fails instead of downloading another.
export GOTOOLCHAIN=local
GO_MIN_MINOR=24 # Go 1.24 or newer (z-nile/go/go.mod, SETUP.md)

# go_status prints nothing and returns 0 when a usable Go is on PATH; returns 1 and prints why otherwise
# (no go: "absent"; too old: "old").
go_status() {
  command -v go >/dev/null 2>&1 || { echo absent; return 1; }
  local v minor
  v=$(go env GOVERSION 2>/dev/null) || { echo old; return 1; }
  v=${v#go}
  minor=${v#*.}
  minor=${minor%%[!0-9]*}
  if [[ ${v%%.*} == 1 && -n $minor && $minor -ge $GO_MIN_MINOR ]] || [[ ${v%%.*} =~ ^[0-9]+$ && ${v%%.*} -gt 1 ]]; then
    return 0
  fi
  echo old
  return 1
}

# go_shared_cache <fallback>: prints the Go build cache path (c0609).
# Uses explicit GOCACHE if set; falls back inside PICKMAN_TEST_JAIL or when the shared cache or any ancestor
# beneath HOME/XDG_CACHE_HOME is a symlink or unwriteable; otherwise uses ZN_GOCACHE or $HOME/.cache/zn/go-build.
go_shared_cache() {
  local fallback=$1
  if [[ -n ${GOCACHE:-} ]]; then
    printf '%s\n' "$GOCACHE"
    return 0
  fi
  if [[ -n ${PICKMAN_TEST_JAIL:-} ]]; then
    printf '%s\n' "$fallback"
    return 0
  fi
  local base=${XDG_CACHE_HOME:-$HOME/.cache}
  local shared=${ZN_GOCACHE:-$base/zn/go-build}
  local cur=$shared
  while [[ -n $cur && $cur != "$HOME" && $cur != "${XDG_CACHE_HOME:-}" && $cur != / ]]; do
    if [[ -L $cur ]]; then
      printf '%s\n' "$fallback"
      return 0
    fi
    [[ $cur == *'/'* ]] || break
    cur=${cur%/*}
  done
  if [[ -L ${HOME:-} ]] || [[ -L $base ]] || ! mkdir -p "$shared" 2>/dev/null || [[ ! -d $shared || -L $shared ]]; then
    printf '%s\n' "$fallback"
    return 0
  fi
  local probe
  probe=$(mktemp "$shared/.zn-probe.XXXXXX" 2>/dev/null) || { printf '%s\n' "$fallback"; return 0; }
  rm -f "$probe"
  printf '%s\n' "$shared"
}
