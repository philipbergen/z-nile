#!/usr/bin/env bash
# Claude Code SessionEnd and Antigravity Stop hook (c0191, f0475, c0611): delegates to compiled Go `./zn hook session-end` with a 15s CPU limit.
export PATH="$HOME/.rokit/bin:$PATH"
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || exit 0
export ZN_CHECKOUT="$top"
source "$top/z-nile/lib/cpu.sh"
zn_lower_cpu 15
"$top/zn" hook session-end || true
exit 0
