## 2026-12-26, c0394, step

### Decided and why
- Built all 16 ACs of `c0394` across `z-nile/go/` (`internal/added`, `internal/cmd/reject`, `guardutil.LayerBelow`/`TopLayer`/`AnswerChecksFor`, `query.OrderedRaftMembers`, `newcmd --wait/--found/--before/--with`, `done`/`start`/`finish`/`restack`/`trace`/`work`/`list`/`board`/`stack`/`status`/`fold`/`unfold`/`recombine`/`readycheck`/`lessons`/`idea`/`publish`), `cmd/zn`, skills (`zz-rules`, `zz-execute`, `z-design`, `z-idea`, `z-stop`, `zz-review`), and `live-cli.watch.txt`.
- Recorded minimal fixture-only adaptations to `acceptance/c0394_test.go` as `G5`–`G8` and `D3` (all assertions/AC invariants preserved); documented in `c0394.md` Verification log.
- Fixed real bugs uncovered by acceptance/regression tests: `approve/place.go` (`waits: approval` on `origin/main`), `approve/approve.go` and `approve/batch.go` (`provenance.md` `approved` row for active `waits: approval`), `done/done.go` (`floorModes`/`raftMode` over `bindIssues` only), `guardutil/answers.go` (`IsBacklog` falls back to `origin/main`), `worktree/worktree.go` (switch clean existing raft worktree to top ordered layer), `query/added_order.go` (keep disk `item.Doc` when present locally), `finish/finish.go` (still refuse missing non-waiting lower layer).
- Stopped instead of modifying shared `/Users/philipbergen/code/pickman/.git/config` or running `./zn hooks` because `AGENTS.md` forbids repairing shared git configuration.

### Done and left
- Done: `./zn check c0394` **16/16 PASS**; `./zn promote-check R0516` **OK**; all **96/96** Go packages (including `repoguards`, `cmd/zn`, `cmd/znlive`, `modtest`) **PASS**; `gofmt`, `go vet`, `types`, `skills`, `doctor --parity`, `go build (znlive)`, `go build (zn)` **PASS**; `c0038/deferred.spec.luau` **9/9 PASS**; `models-skills`, `rounds-skills`, `ruling-wording` **14/14 PASS**; draft PR #1658 pushed.
- Left: fix host git hooks (`core.hooksPath` / `reference-transaction`), re-run `./zn finish c0394`, then trace skeleton + final adversarial review (`Acceptance audit:` on `acceptance/c0394_test.go`) + `./zn done R0516` (owner approval owed for `G1`–`G8`).

### Key files
- `z-nile/go/internal/added/added.go`
- `z-nile/go/internal/cmd/reject/reject.go`
- `z-nile/go/internal/cmd/newcmd/added.go`, `z-nile/go/internal/cmd/newcmd/newcmd.go`
- `z-nile/go/internal/cmd/guardutil/answers.go`, `z-nile/go/internal/cmd/guardutil/layergit.go`
- `z-nile/go/internal/cmd/query/added_order.go`, `z-nile/go/internal/cmd/query/cluster.go`, `z-nile/go/internal/cmd/query/raftplan.go`, `z-nile/go/internal/cmd/query/list.go`
- `z-nile/go/internal/cmd/done/done.go`, `z-nile/go/internal/cmd/finish/finish.go`, `z-nile/go/internal/cmd/restack/restack.go`, `z-nile/go/internal/cmd/deliveryutil/layergit_ext.go`, `z-nile/go/internal/cmd/approve/{place,approve,batch,land}.go`
- `z-nile/go/internal/trackerfmt/rounds.go`, `z-nile/go/internal/completion/completion.go`, `z-nile/go/internal/publish/{guard,publish}.go`
- `z-nile/skills/{zz-rules,zz-execute,z-design,z-idea,z-stop,zz-review}/SKILL.md`
- `.trackers/z-nile/issues/active/c0394/acceptance/c0394_test.go`

### Tried and failed
- `./zn finish c0394` failed solely at `== hooks (./zn hooks --check)`: local `/Users/philipbergen/code/pickman/.git/config` sets `core.hooksPath` to `/Users/philipbergen/.cursor/agent-hooks/L1VzZXJzL3BoaWxpcGJlcmdlbi9jb2RlL3BpY2ttYW4` and `/Users/philipbergen/code/pickman/.git/hooks/reference-transaction` is missing.
- `c0394` initial `z-nile/check.sh --affected` failed on 6 Go tests (`commands_test`/`gostatus_test` count 101→102, `live-cli.watch.txt` missing 6 new files, `finish.go` missing-lower-layer check, `done/prsync_test.go` load flake); all fixed and re-verified green in `finish`'s 96-package run.

## 2026-12-27, c0394, step

### Decided and why
- Did not bypass `pickman_signal_jail` or push an untested restack over `origin/R0516/1/c0394` (`a6ded14866`) because this dispatched macOS shell blocks nested `sandbox-exec` (`sandbox_apply: Operation not permitted`, exit 71) and `znlive pool-status` reports `can_sandbox: false`.
- Restored local `HEAD` back to `a6ded14866` after verifying the clean restack tree (`git merge-tree --write-tree 70302ad95c a6ded14866` = `442753be947ee0150a985eb9cf4f2baeb599ceea`, zero conflicts, zero unexpected files).
- Kept Phil Bergen's approval intact (`approval.md` / `provenance.md` from `1884ebf01e`, hash `a7cc2990d6116b676d0e3e3783c250f03262c4a4b7db49908d1c9f61abfcdf63`, `stage=post-code`).

### Done and left
- Done (verified on `a6ded14866`): `./zn explain c0394` `ok`; `./zn promote-check R0516` `OK`; `z-nile/check.sh --project z-nile --affected` passed via `proof-cache: hit gate-affected (de594c657057)`; `./zn lessons --uncovered/--unattributed/--check` all `SKIP harvest` (exit 0).
- Left (requires a shell where `sandbox-exec` or the `znlive` sandbox pool works):
  1. Rebase/restack `R0516/1/c0394` cleanly onto `origin/main` (folding `e343e13b5b`'s `want 103` → `want 104` test fix into the finish commit, removing the three post-finish `origin/main` merges `77975f704d`/`7896d70a03`/`a6ded14866`, removing stale `staged.md`, preserving `1884ebf01e` approval/provenance).
  2. Run `./zn finish c0394` (runs `--static`, guard specs, `c0394/check.sh`, and affected gate; pushes `--force-with-lease`).
  3. Run `./zn dispatch zz-review c0394 --mode code` (round 2, needed because folding `e343e13b5b` changes the finish commit's `patch-id` relative to `review-001.md`/`refute-001.md`).
  4. Update `trace-003.md` `Commit:` to the new finish SHA, verify `./zn trace R0516 --check` passes, commit via `./zn commit`, and land via `./zn done R0516`.

### Key files
- `.trackers/z-nile/rafts/active/R0516/trace-003.md`
- `.trackers/z-nile/issues/active/c0394/review-001.md`, `.trackers/z-nile/issues/active/c0394/refute-001.md`
- `.trackers/z-nile/issues/active/c0394/approval.md`, `.trackers/z-nile/issues/active/c0394/provenance.md`
- `z-nile/go/cmd/zn/commands_test.go`, `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `z-nile/lib/fence.sh`

### Tried and failed
- `./zn finish c0394` on restacked commit `5f7c66c700` (local, discarded): failed 0/16 ACs solely because `/usr/bin/sandbox-exec` returned `sandbox_apply: Operation not permitted` (exit 71) and `znlive pool-status --dir /Users/philipbergen/code/pickman/.cache/live` returned `can_sandbox: false`.
- `./zn trace R0516 --check` on `a6ded14866`: failed (`row Commit, commit: table is stale (commit 77975f704df7 added to R0516/1/c0394 after trace.md)`).
- `./zn work next R0516 --one` (with and without `ZN_LIVE=off`, with `GIT_TERMINAL_PROMPT=0`): timed out while fetching `refs/zn/state/*` (though `git fetch -q --no-tags origin '+refs/zn/state/*:refs/zn/remote/origin/state/*'` later succeeded).

## 2026-12-27, c0394, step

### Decided and why
- Did not bypass `pickman_signal_jail` or run `./zn finish` / modify branch history without jailed tests, because this dispatched macOS shell blocks nested `sandbox-exec` (exit 71), `_pickman_signal_jail_outer_confined` exits 1, and `znlive pool-status` reports `"can_sandbox":false`.
- Preserved Phil Bergen's newest approval (`5fb3f6e17b`, `2026-12-28T00:18:37Z`, hash `a7cc2990d6116b676d0e3e3783c250f03262c4a4b7db49908d1c9f61abfcdf63`, `stage=post-code`), `review-002.md` (`approve`), and `final-review-003.md` (`approve`).
- Did not run `zn done` or restart the shared `znlive` daemon (outside worktree scope).

### Done and left
- Done (verified at `5fb3f6e17b`): `./zn approve --check c0394` PASS (with `acceptance/c0394_test.go` audit pass); `./zn explain c0394` `ok`; `./zn promote-check R0516` `OK`; `./zn rounds R0516 --kind final` (`settled at round 3`); `./zn rounds c0394 --kind code` (`settled at round 2`); `./zn lessons --uncovered/--unattributed/--check` exit 0 (`SKIP harvest`); `git merge-tree --write-tree origin/main HEAD` (`170d4634fe`) = `729ba0f128573f906d3fc2c42c6766b3717e4bfc` (zero conflicts).
- Left (requires a host shell where `sandbox-exec` works, or `znlive` restarted outside the sandbox with `"can_sandbox":true`):
  1. Rebase/restack `R0516/1/c0394` cleanly onto `origin/main` (`170d4634fe`), folding `75f08bce44`'s `104` -> `105` command-count resolution in `commands_test.go` and `gostatus_test.go` into the finish commit (keeping `5fb3f6e17b` approval/provenance).
  2. Run `./zn finish c0394` (runs `--static`, guard specs, `c0394/check.sh`, and pushes).
  3. Run `./zn dispatch zz-review c0394 --mode code` (round 3 of 3 for the changed finish patch-id) if the folded commit changes `cae48fcf25`'s patch-id, update `trace-003.md` `Commit:` to the new finish SHA, verify `./zn trace R0516 --check`, commit via `./zn commit`, and land via `./zn done R0516`.

### Key files
- `.trackers/z-nile/issues/active/c0394/approval.md`, `.trackers/z-nile/issues/active/c0394/provenance.md`
- `.trackers/z-nile/rafts/active/R0516/trace-003.md`, `.trackers/z-nile/rafts/active/R0516/final-review-003.md`
- `.trackers/z-nile/issues/active/c0394/review-002.md`
- `z-nile/go/cmd/zn/commands_test.go`, `z-nile/go/internal/cmd/gostatus/gostatus_test.go`
- `z-nile/lib/fence.sh`

### Tried and failed
- `/usr/bin/sandbox-exec -p '(version 1)(allow default)' /usr/bin/true`: failed (`sandbox_apply: Operation not permitted`, exit 71).
- `bash -c 'source z-nile/lib/fence.sh && pickman_signal_jail --require -- /usr/bin/true'`: exited 1 (`signal confinement could not be enforced on macOS`).
- `/Users/philipbergen/code/pickman/.cache/bin/znlive pool-status --dir /Users/philipbergen/code/pickman/.cache/live`: returned `"can_sandbox":false`.
- `./zn trace R0516 --check` (default and `--file trace-003.md`): failed (`row Commit, commit: table is stale (commit 75f08bce44a8 added to R0516/1/c0394 after trace.md)`).
- `./zn work next R0516`: hung fetching `refs/zn/state/*`; cancelled after waiting.
