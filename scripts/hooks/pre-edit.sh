#!/usr/bin/env bash
# PreToolUse hook on edit/write tools (d0738): routes to compiled Go `zn hook pre-edit`
# (falling back to the ./zn shim if no built binary exists). Exit 2 refuses for Claude Code; JSON deny for Antigravity.
# Bounded itself: two seconds of CPU.
export PATH="$HOME/.rokit/bin:$PATH"
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || exit 0
export ZN_CHECKOUT="$top"
source "$top/z-nile/lib/cpu.sh"
zn_lower_cpu 2
zn="$top/.cache/bin/zn"
[[ ! -L $zn && -f $zn && -x $zn ]] || zn="$top/zn"
ZN_LAUNCHER_TOP="$top" exec "$zn" hook pre-edit
