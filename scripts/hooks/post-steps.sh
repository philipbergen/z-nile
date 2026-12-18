#!/usr/bin/env bash
# Antigravity PostToolUse hook for update_steps (f0526, c0611): routes to compiled Go `zn hook post-steps`
# (falling back to the ./zn shim if no built binary exists). Always prints {} and exits 0.
# Stands down in a headless run, under a spec or check, or with ZN_LIVE=off.
done_json() { [[ -t 0 ]] || { while IFS= read -r -d '' _; do :; done; }; printf '{}\n'; exit 0; }
[[ ${ZN_LIVE:-} != off && -z ${ZN_DISPATCH:-}${PICKMAN_FENCE_SPECS:-}${PICKMAN_TEST_FENCE:-}${ZN_BOUNDED_DEADLINE:-} ]] || done_json
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || done_json
zn="$top/.cache/bin/zn"
[[ ! -L $zn && -f $zn && -x $zn ]] || zn="$top/zn"
out=$(ZN_LAUNCHER_TOP="$top" "$zn" hook post-steps) || out=""
if [[ -n $out ]]; then
  printf '%s\n' "$out"
else
  printf '{}\n'
fi
exit 0
