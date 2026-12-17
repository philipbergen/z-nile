#!/usr/bin/env bash
# Claude Code PostToolUse and Antigravity PostToolUse/PreInvocation hook (c0611): delegates to compiled Go `./zn hook post-edit`.
export PATH="$HOME/.rokit/bin:$PATH"
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || exit 0
exec "$top/zn" hook post-edit
