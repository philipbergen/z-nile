#!/usr/bin/env bash
# Claude Code SessionEnd and Antigravity Stop hook (c0191, f0475, c0611): routes to compiled Go
# `zn hook session-end` (falling back to the ./zn shim if no built binary exists). Bounded: 15s CPU.
# Always exits 0, printing {"decision":"allow"} for Antigravity payloads when zn produces no output.
export PATH="$HOME/.rokit/bin:$PATH"
input=$(cat)
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || {
  [[ $input == *'"hookEventName"'* || $input == *'"toolCall"'* ]] && printf '{"decision":"allow"}\n'
  exit 0
}
export ZN_CHECKOUT="$top"
source "$top/z-nile/lib/cpu.sh"
zn_lower_cpu 15
zn="$top/.cache/bin/zn"
[[ ! -L $zn && -f $zn && -x $zn ]] || zn="$top/zn"
out=$(printf '%s' "$input" | ZN_LAUNCHER_TOP="$top" "$zn" hook session-end) || true
if [[ -n $out ]]; then
  printf '%s\n' "$out"
elif [[ $input == *'"hookEventName"'* || $input == *'"toolCall"'* ]]; then
  printf '{"decision":"allow"}\n'
fi
exit 0
