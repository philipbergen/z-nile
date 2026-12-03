#!/usr/bin/env bash
# f0459 (final-review-001 F3): runs "$@" without a dispatched step's variables (every ZN_*, so d0298's STEP_VARS, the
# publish broker, ZN_REAL_GIT and ZN_REAL_GH go) and with every z-nile/bin entry off PATH (the lesson
# z-design/checks-pass-in-a-dispatched-step), as c0267's experiments/nostep.sh does. The jail and the fence still guard
# the repository. Use: bash z-nile/.tracker/issues/<active/>f0459/experiments/nostep.sh bash "$(./zn find R0161)/check.sh"
args=()
for v in $(compgen -e); do case $v in ZN_*) args+=(-u "$v");; esac; done
PATH="$(printf '%s' "$PATH" | tr ':' '\n' | grep -v '/z-nile/bin$' | paste -sd: -)"
exec env "${args[@]}" PATH="$PATH" "$@"
