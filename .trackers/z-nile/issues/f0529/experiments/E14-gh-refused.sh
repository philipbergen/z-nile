#!/usr/bin/env bash
# E14 (f0529 prep, review 002 F5): does the child environment's fixed token hide a gh login kept in the system
# credential store? Runs `gh auth status` and `gh api user` with GH_TOKEN/GITHUB_TOKEN=zn-eval-refused and an empty
# GH_CONFIG_DIR, in an empty mktemp folder, and records only the exit codes (no output is kept or printed).
#   ./zn run --time 120 -- bash .trackers/z-nile/issues/f0529/experiments/E14-gh-refused.sh
set -u
command -v gh >/dev/null || { echo "E14 gh not installed"; exit 0; }
w="$(mktemp -d)"; trap 'rm -rf "$w"' EXIT
mkdir "$w/gh-none" "$w/cwd"
cd "$w/cwd"
run() { env -u GH_ENTERPRISE_TOKEN -u GITHUB_ENTERPRISE_TOKEN GH_TOKEN=zn-eval-refused GITHUB_TOKEN=zn-eval-refused \
  GH_ENTERPRISE_TOKEN=zn-eval-refused GITHUB_ENTERPRISE_TOKEN=zn-eval-refused GH_CONFIG_DIR="$w/gh-none" GH_PROMPT_DISABLED=1 \
  gh "$@" >/dev/null 2>&1; echo $?; }
s=$(run auth status); a=$(run api user)
echo "E14 gh auth status exit=$s, gh api user exit=$a (pass: both non-zero), gh-none left empty: $([ -z "$(ls -A "$w/gh-none")" ] && echo yes || echo no)"
