#!/usr/bin/env bash
# Antigravity PostToolUse hook for update_steps (f0526, c0611): delegates to compiled Go `./zn hook post-steps`.
[[ ${ZN_LIVE:-} != off && -z ${ZN_DISPATCH:-}${PICKMAN_FENCE_SPECS:-}${PICKMAN_TEST_FENCE:-}${ZN_BOUNDED_DEADLINE:-} ]] || { printf '{}\n'; exit 0; }
top="$(cd "$(dirname "$0")/../.." && pwd -P)" || { printf '{}\n'; exit 0; }
exec "$top/zn" hook post-steps
