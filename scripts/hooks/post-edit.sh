#!/usr/bin/env bash
# Claude Code PostToolUse and Antigravity PostToolUse/PreInvocation hook (c0191, c0611):
# routes to compiled Go `zn hook post-edit` (falling back to the ./zn shim if no built binary exists).
# Passes through status 0 or 2; any other status warns on stderr and exits 1.
export PATH="$HOME/.rokit/bin:$PATH"
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || {
  echo "zn hook unavailable: checkout root could not be resolved, so stylua and selene did not run" >&2
  exit 1
}
zn="$top/.cache/bin/zn"
[[ ! -L $zn && -f $zn && -x $zn ]] || zn="$top/zn"
ZN_LAUNCHER_TOP="$top" "$zn" hook post-edit
status=$?
if [[ $status -eq 0 || $status -eq 2 ]]; then
  exit "$status"
fi
echo "zn hook unavailable: $zn exited $status, so stylua and selene did not run" >&2
exit 1
