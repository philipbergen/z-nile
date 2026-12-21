## 2026-12-19, c0649, step

### Decided and why
- Stopped and escalated rather than editing sequestered `c0649/check.sh`, `origin/main`'s `f0568/experiments/prototype.patch`, or game source `pickman/src/client/Main.client.luau`. All three are outside R0333's worker contract and non-goals.
- Kept the 51 files from `c0649/experiments/narrowing.patch` applied and committed on `R0333/1/c0649` because preconditions, formatting, lint, and AC1/AC2/AC3/AC5 all pass cleanly.

### Done and left
- Done: started layer `R0333/1/c0649` (draft PR #1511); verified preconditions (`c0650` in `done/`, patch SHA-256 `3f19f456baaf12a4cfc477fcb51da427d77ef1987023418aac5df730fd917cad`, `c0182` absent, `narrowing.patch` applies cleanly); applied all 51 files; `stylua --check` and `selene` passed on all 50 Luau files (0 errors, 0 warnings); `./zn check c0649` passed 4/5 (AC1, AC2, AC3, AC5 PASS; AC4 FAIL).
- Left: resolve the stale `f0568` prototype patch conflict on `pickman/src/client/Main.client.luau` so AC4 can pass; then run `./zn check c0649`, update `Verification log`, `./zn finish c0649`, run whole-raft verification, trace skeleton, final review, harvest check, and `./zn done R0333`.

### Key files
- `.trackers/pickman/issues/active/c0649/check.sh` (AC4 applies `origin/main:.trackers/pickman/issues/f0568/experiments/prototype.patch` with `--exclude=pickman/skills/pickman-arch/SKILL.md`)
- `.trackers/pickman/issues/f0568/experiments/prototype.patch` (stale hunk deleting `pickman/src/client/Main.client.luau` at blob `f86bd0d190`)
- `pickman/src/client/Main.client.luau` (modified by `c0228` in `abc365a33a`, now blob `d91c678d41`)
- `.trackers/pickman/issues/active/c0649/experiments/narrowing.patch` (applied cleanly, all 51 files)
- `/Users/philipbergen/code/pickman/.cache/dispatch/R0333/questions.md` (`Q1` with 3 alternatives and recommendation)

### Tried and failed
- `./zn check c0649`: AC4 failed with `error: patch failed: pickman/src/client/Main.client.luau:1` / `error: patch does not apply`. Verified via `git apply --check --exclude=pickman/skills/pickman-arch/SKILL.md --exclude=pickman/src/client/Main.client.luau` that `pickman/src/client/Main.client.luau` is the only failing hunk in `f0568`'s prototype patch.
