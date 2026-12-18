#!/usr/bin/env bash
# Claude Code PreToolUse hook on Bash and Monitor (c0191, c0611): routes to compiled Go `zn hook pre-bash`
# (falling back to the ./zn shim if no built binary exists). Exit 2 refuses; any other exit lets the call run.
# Bounded itself: two seconds of CPU.
export PATH="$HOME/.rokit/bin:$PATH"
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || exit 0
export ZN_CHECKOUT="$top"
source "$top/z-nile/lib/cpu.sh"
zn_lower_cpu 2
zn="$top/.cache/bin/zn"
[[ ! -L $zn && -f $zn && -x $zn ]] || zn="$top/zn"
ZN_LAUNCHER_TOP="$top" exec "$zn" hook pre-bash
