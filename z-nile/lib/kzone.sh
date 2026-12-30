#!/usr/bin/env bash
# d0426: the meter and the guard for the macOS kernel zone that spec runs leak into.
# On 2026-11-21 the owner's Mac panicked with "zone map exhausted ... data.kalloc.1024" at 20,764,352 elements in
# use. Each gate run adds a few thousand that only a reboot frees, from every session and worker on the machine.
# Sourced by z-nile/check.sh. `zprint` needs no root; where it is missing (another OS) the guard says nothing.

# The zone's in-use element count on stdout, or a non-zero exit when it cannot be read.
kzone_count() {
  command -v zprint >/dev/null 2>&1 || return 1
  zprint 2>/dev/null | awk '$1 == "data.kalloc.1024" { print $7; found = 1 } END { exit !found }'
}

# Prints the warning or the refusal on stderr. Returns 1 only to refuse.
# ZN_KZONE_WARN and ZN_KZONE_REFUSE override the levels (whole numbers); both defaults are far below the panic.
kzone_guard() {
  local zn_bin=""
  if [[ -n "${ZN_GO_BIN:-}" && -f "${ZN_GO_BIN}" && -x "${ZN_GO_BIN}" ]]; then
    zn_bin="${ZN_GO_BIN}"
  elif [[ -n "${ZN_PREBUILT_ZN:-}" && -f "${ZN_PREBUILT_ZN}" && -x "${ZN_PREBUILT_ZN}" ]]; then
    zn_bin="${ZN_PREBUILT_ZN}"
  elif [[ -n "${root:-}" && -f "${root}/zn" && -x "${root}/zn" ]]; then
    zn_bin="${root}/zn"
  fi
  if [[ -n "${root:-}" && -n "$zn_bin" ]]; then
    (cd "$root" && "$zn_bin" kzone --guard)
    return $?
  fi
  local n warn refuse
  n="$(kzone_count)" || return 0
  [[ "$n" =~ ^[0-9]+$ ]] || return 0
  warn="${ZN_KZONE_WARN:-5000000}"
  refuse="${ZN_KZONE_REFUSE:-10000000}"
  [[ "$warn" =~ ^[0-9]+$ ]] && (( warn > 0 )) || warn=5000000
  [[ "$refuse" =~ ^[0-9]+$ ]] && (( refuse > 0 )) || refuse=10000000
  if (( n >= refuse )); then
    echo "gate: not started: the kernel zone data.kalloc.1024 holds $n elements, at or over the refuse level $refuse (this machine panicked at 20764352). Spec runs leak into it until a reboot (d0426): save your work, reboot, then run the gate again." >&2
    return 1
  fi
  if (( n >= warn )); then
    echo "gate: a reboot is due: the kernel zone data.kalloc.1024 holds $n elements (warning level $warn, refuse level $refuse; this machine panicked at 20764352). Spec runs leak into it until a reboot (d0426)." >&2
  fi
  return 0
}
