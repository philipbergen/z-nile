## 2026-12-24, c0763, step

### Decided and why
- Applied the designed edits to `z-nile/tests/acceptance/c0547/parity-cmds.spec.luau` and `z-nile/tests/acceptance/c0547/cmd-dispatch.spec.luau` (adding `## Steelman\nSimpler: none simpler.` to both `c0010.md` fixtures, adding `ZN_LAUNCHER_TOP="+bareRepo`, and moving `{"stack", "R0001"}` from `readOnlyCmds` to `guardedCmds`).
- Omitted `GIT_CEILING_DIRECTORIES` from `cmd-dispatch.spec.luau` because `TestRepoFence` bans that token in `z-nile/check.sh --affected`; `ZN_LAUNCHER_TOP` alone isolates `bareRepo` and passes `TestC0763AC2_CmdDispatchFixture`.
- Did not edit sequestered `.trackers/z-nile/issues/active/c0763/check.sh` when line 22's `grep -qE` bug caused AC1/AC2 false negatives; escalated via `questions.md` and a `BLOCKED:` PR comment.

### Done and left
- Done: red baseline captured (`0/3`), both `c0547` spec files updated and verified green (`z-nile/check.sh --affected` `GATE PASSED (affected)` in `20.3s`, AC3 `PASS`, `TestC0763AC1_ParityCmdsFixture` `PASS (0.00s)`, `TestC0763AC2_CmdDispatchFixture` `PASS (3.68s)`).
- Left: fix the trailing `$` bug on `.trackers/z-nile/issues/active/c0763/check.sh:22` (outside execution scope because sequestered), then rerun `./zn check c0763`, `./zn finish c0763`, trace, final review, and `./zn done R0462`.

### Key files
- `z-nile/tests/acceptance/c0547/parity-cmds.spec.luau`
- `z-nile/tests/acceptance/c0547/cmd-dispatch.spec.luau`
- `.trackers/z-nile/issues/active/c0763/check.sh` (line 22: `grep -qE -- "^--- PASS: ${run_re#^}" "$log"`)
- `.trackers/z-nile/issues/active/c0763/c0763.md`

### Tried and failed
- Including `GIT_CEILING_DIRECTORIES` in `cmd-dispatch.spec.luau` failed `TestRepoFence` (`repo-fence banned token GIT_CEILING_DIRECTORIES`) during `z-nile/check.sh --affected`; removing it fixed the gate while keeping `TestC0763AC2_CmdDispatchFixture` green.
- `./zn check c0763` failed AC1/AC2 despite both Go tests printing `--- PASS:` and `PASS`, because `run_re` ends in `$` and `go test -v` appends ` (0.00s)` on the `--- PASS:` line.
