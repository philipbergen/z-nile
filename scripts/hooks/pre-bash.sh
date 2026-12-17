#!/usr/bin/env bash
# Claude Code and Antigravity PreToolUse hook (c0191, c0611): delegates to compiled Go `./zn hook pre-bash` with a 2s CPU limit.
export PATH="$HOME/.rokit/bin:$PATH"
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || exit 0
export ZN_CHECKOUT="$top"
source "$top/z-nile/lib/cpu.sh"
zn_lower_cpu 2
exec "$top/zn" hook pre-bash
