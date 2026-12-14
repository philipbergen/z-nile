#!/usr/bin/env bash
# E3: Prototype AGENTS.md and z-nile/skills/zz-rules/SKILL.md in a standalone clone under $TMPDIR,
# then run c0560/check.sh (AC1-AC4) and every promoted/tooling doc spec mentioning AGENTS.md or zz-rules
# to confirm `Overrides: none` and end-to-end passability.
set -euo pipefail

SRC="$(git rev-parse --show-toplevel)"
REAL_GIT="$(git rev-parse --path-format=absolute --git-common-dir)"
DIR="$(mktemp -d)"
trap 'rm -rf "$DIR"' EXIT

case "$DIR" in
  "$SRC"/*) echo "E3: TMPDIR is inside repo; refusing" >&2; exit 2 ;;
esac

git clone -q --no-hardlinks "$SRC" "$DIR/repo"
git -C "$DIR/repo" remote remove origin

# Copy uncommitted prep files for c0560 into the clone
cp -R "$SRC/.trackers/z-nile/issues/c0560/acceptance" "$DIR/repo/.trackers/z-nile/issues/c0560/"
cp "$SRC/.trackers/z-nile/issues/c0560/check.sh" "$DIR/repo/.trackers/z-nile/issues/c0560/check.sh"

# Apply prototype edits to AGENTS.md and z-nile/skills/zz-rules/SKILL.md
python3 - "$DIR/repo" <<'PY'
import pathlib, sys

repo = pathlib.Path(sys.argv[1])

agents_path = repo / "AGENTS.md"
agents = agents_path.read_text()
anchor = 'The zz-test skill\'s "Bounded commands" has the rest.\n'
assert anchor in agents, "AGENTS.md anchor missing"
addition = (
    '\n**Approval monitor on wait:** Whenever an interactive agent session stops waiting for a human to run '
    '`./zn approve <id>` (never under `ZN_DISPATCH=1`, and never running `./zn approve` without `--check`), '
    'immediately launch a background `./zn run --time 1800` poll loop (or host-CLI `schedule` or `Monitor` '
    'equivalent) before ending your turn so the host CLI\'s task-completion notification wakes the session to '
    'resume once approved. Poll every 20 seconds with `git fetch -q origin` (plus `./zn sync` only on `main` '
    'when `origin/main` advances past `HEAD`) and `./zn approve <id> --check` for every pending issue, exiting 0 '
    'once all pass (and leaving the turn ended without foreground polling); see `z-nile/skills/zz-rules/SKILL.md` '
    '(`## Approval monitor on wait`) for the exact command and worktree placement.\n'
)
agents_path.write_text(agents.replace(anchor, anchor + addition, 1))

rules_path = repo / "z-nile/skills/zz-rules/SKILL.md"
rules = rules_path.read_text()
r_anchor = "\n## Headless (under `./zn dispatch`)\n"
assert r_anchor in rules, "zz-rules Headless anchor missing"
r_section = """
## Approval monitor on wait
Whenever an **interactive** agent session pauses waiting for a human to run `./zn approve <id>` (for example `z-design` step 5.5, `z-work` step 6 `Stops` listing owed approvals, or `zz-execute` Phase 5 step 6), immediately launch a background bounded poll loop before ending the turn so the host CLI's task-completion notification wakes the session to resume once approved:
```bash
./zn run --time 1800 -- bash -c '[ "$#" -gt 0 ] || exit 2; while true; do git fetch -q origin 2>/dev/null || true; om=$(git rev-parse -q --verify origin/main 2>/dev/null) && [ "$(git branch --show-current)" = main ] && [ "$(git rev-parse HEAD)" != "$om" ] && ./zn sync >/dev/null 2>&1; ok=1; for id in "$@"; do ./zn approve "$id" --check >/dev/null 2>&1 || ok=0; done; [ "$ok" = 1 ] && exit 0; sleep 20; done' _ <id1> [<id2> ...]
```
- **Interactive only; never self-approve**: never launch this monitor under `ZN_DISPATCH=1` (headless steps end and hand back to `./zn dispatch`), never run `./zn approve` without `--check`, and never edit `approval.md`.
- **Placement**: run in the prep worktree (`.worktree/prep-<slug>`) when waiting on a prep branch; in the raft worktree (`cd "$(./zn worktree <R-id>)"`) when waiting on an active raft's member(s); or in the main checkout (on `main`) when waiting on a prepared issue already on `origin/main` (where the command calls `./zn sync` only once `origin/main` advances past `HEAD`, never mutating a non-`main` worktree branch).
- **Host-CLI launch and equivalents**: run the command in the background (`run_in_background: true` in Claude Code `Bash`; `WaitMsBeforeAsync: 500` in Antigravity `run_command`), print the wait/Stops message, and end the turn without foreground polling. Host-CLI `Monitor` (running the inner loop bounded by its timeout) or `schedule` equivalents may be used where available.
- **On wakeup**: on exit `0`, re-verify state (`./zn work next` or `./zn approve <id> --check`) and resume immediately. On exit `124` (`--time 1800` expired before approval) or any non-zero exit, do not assume approval: report that the monitor timed out or failed and re-launch only if approval is still owed.
"""
rules_path.write_text(rules.replace(r_anchor, r_section + r_anchor, 1))
PY

export PICKMAN_FENCE_REAL_GIT="${PICKMAN_FENCE_REAL_GIT:+$PICKMAN_FENCE_REAL_GIT:}$REAL_GIT"
cd "$DIR/repo"

echo "=== E3: Running c0560/check.sh on prototype ==="
bash .trackers/z-nile/issues/c0560/check.sh

echo "=== E3: Running all doc-reading specs mentioning AGENTS.md or zz-rules ==="
cd "$DIR/repo/z-nile"
lune run tests/run -- \
  tests/acceptance/c0048/board-docs.spec.luau \
  tests/acceptance/c0052/skill-doc.spec.luau \
  tests/acceptance/c0081/skill-doc.spec.luau \
  tests/acceptance/c0111/skill-docs.spec.luau \
  tests/acceptance/c0114/docs.spec.luau \
  tests/acceptance/c0115/docs.spec.luau \
  tests/acceptance/c0116/docs.spec.luau \
  tests/acceptance/c0117/docs.spec.luau \
  tests/acceptance/c0118/docs.spec.luau \
  tests/acceptance/c0119/scope-docs.spec.luau \
  tests/acceptance/c0120/docs.spec.luau \
  tests/acceptance/c0136/docs.spec.luau \
  tests/acceptance/c0138/docs.spec.luau \
  tests/acceptance/c0183/docs.spec.luau \
  tests/acceptance/c0184/docs.spec.luau \
  tests/acceptance/c0191/docs.spec.luau \
  tests/acceptance/c0239/docs.spec.luau \
  tests/acceptance/c0266/docs.spec.luau \
  tests/acceptance/c0278/docs.spec.luau \
  tests/acceptance/c0283/docs.spec.luau \
  tests/acceptance/c0284/docs.spec.luau \
  tests/acceptance/c0369/docs.spec.luau \
  tests/acceptance/c0441/lessons-and-docs.spec.luau \
  tests/acceptance/c0447/docs-and-gate.spec.luau \
  tests/acceptance/c0455/docs.spec.luau \
  tests/acceptance/c0457/boilerplate.spec.luau \
  tests/acceptance/c0458/docs.spec.luau \
  tests/acceptance/c0466/docs.spec.luau \
  tests/acceptance/c0467/slim-skills.spec.luau \
  tests/acceptance/c0476/agents-md.spec.luau \
  tests/acceptance/c0489/host-and-docs.spec.luau \
  tests/acceptance/c0492/docs-wording.spec.luau \
  tests/acceptance/c0494/docs-preflight.spec.luau \
  tests/acceptance/d0331/docs.spec.luau \
  tests/acceptance/f0399/docs.spec.luau \
  tests/acceptance/f0459/delegation-docs.spec.luau \
  tests/acceptance/f0464/docs.spec.luau \
  tests/acceptance/f0465/docs-and-handoff.spec.luau \
  tests/acceptance/f0472/docs.spec.luau \
  tests/meta/bound-every-probe.spec.luau \
  tests/tooling/autonomy-matrix.spec.luau \
  tests/tooling/dispatch-texts.spec.luau \
  tests/tooling/headless-autonomy.spec.luau \
  tests/tooling/models-skills.spec.luau \
  tests/tooling/rounds-skills.spec.luau \
  tests/tooling/ruling-wording.spec.luau

echo "E3 PASS: c0560/check.sh and all 46 doc-reading specs passed on prototype."
