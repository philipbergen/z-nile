#!/usr/bin/env bash
# E11 (f0529 prep, review 001 F3): which instruction or memory files does a real claude session load when it starts in
# a folder inside this checkout's .cache, and in the work root outside every checkout ($HOME/.cache/zn/eval-work)?
#   ./zn run --time 300 -- bash .trackers/z-nile/issues/f0529/experiments/E11-instruction-files.sh
# Two one-turn calls on the cheapest model; writes only the two probe folders, removed at the end.
set -u
root=$(git rev-parse --show-toplevel)
inside="$root/.cache/e11-probe/trial"
outside="$HOME/.cache/zn/eval-work/e11-probe/trial"
q='List, by full path, every instruction or memory file (CLAUDE.md, AGENTS.md, or any other) loaded into your context before this message, or NONE. Then print your working directory. Do not use any tool.'
for d in "$inside" "$outside"; do
  mkdir -p "$d"
  echo "== $d"
  (cd "$d" && env -u CLAUDECODE -u CLAUDE_CODE_ENTRYPOINT -u CLAUDE_CODE_SESSION_ID -u AI_AGENT \
    claude -p "$q" --model claude-haiku-5-5 --output-format json --max-turns 1 2>&1 |
    sed -n 's/.*"result":"\([^"]*\)".*/\1/p' | head -c 2000)
  echo
done
rm -rf "$root/.cache/e11-probe" "$HOME/.cache/zn/eval-work/e11-probe"
rmdir "$HOME/.cache/zn/eval-work" 2>/dev/null || true
