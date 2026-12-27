## 2026-12-27, f0218, step

### Decided and why
- Kept `f0218`'s implementation intact and fixed 5 `luau-lsp` strict type errors (plus `Context.mode: string` in `invaders/src/server/init.luau` to match `arcade/src/server/Host.luau`) so both `invaders` and `portal` static checks pass cleanly.
- Stopped instead of bypassing `ZN_SCRATCH_DIR` or editing `z-nile/tests/tooling/repo-fence.spec.luau` (a repository guard outside `R0550`'s scope and forbidden by the worker contract).

### Done and left
- Done on `R0550/1/f0218` (commit `f15197ed96`): all `f0218` Logic modules, adapters, bootstraps, unit specs, docs, `portal/` mounting; `./zn check f0218` **9/9 PASS**; 24/24 unit specs PASS; `invaders` static PASS (5.0s); `portal` static PASS (9.5s).
- Left: `./zn finish f0218` is blocked by a red-`main` guard mismatch in `z-nile/tests/tooling/repo-fence.spec.luau:277` under `ZN_SCRATCH_DIR=/Volumes/zn-scratch` (triggered via `arcade/tests/meta/fence.spec.luau`). After that is fixed on `main`, re-run `./zn finish f0218`, complete layer-1 review (`layers: reviewed`), then build/finish/review `f0219` and finalize `R0550`.
- Note: `z-nile/settings.toml` currently suspends `mutants`, `lessons_harvest`, and `luau_specs`. Both `f0218` and `f0219` have fresh approvals dated `2026-12-27T20:02:19Z`.

### Key files
- `invaders/src/shared/Logic/{CannonInput,FieldRadar,BeatCue,CannonSnapshot,CannonSession}/init.luau`
- `invaders/src/server/init.luau`, `invaders/src/client/{init,Input,View}.luau`, `invaders/src/shared/{Config,Remotes}.luau`
- `invaders/src/bootstrap/{server,client}/Main.*.luau`, `invaders/default.project.json`, `invaders/architecture.md`, `invaders/tests/inputs.tsv`
- `portal/games.project.json`, `portal/src/games/{server,client}/Main.*.luau`
- Blocking guard (not edited): `z-nile/tests/tooling/repo-fence.spec.luau:268-277`, `z-nile/tests/lib/fence.luau:1290-1319,1597`

### Tried and failed
- First `./zn finish f0218` failed transiently on `AC1` (`input.spec.luau`), which then passed 5/5 directly (10s) and 9/9 on the second `./zn finish f0218` run.
- Second `./zn finish f0218` passed all 9 ACs, `GATE PASSED (static)` (182.6s), `pickman` specs (37/37), and `arcade` non-fence specs, then failed solely on `arcade/tests/meta/fence.spec.luau` (`repo-fence.spec:277: expected true, got false`) because `ZN_SCRATCH_DIR=/Volumes/zn-scratch` redirects `TMPDIR` away from `{here}/.cache/.tmp` and `fence.luau:1597` unsets `ZN_SCRATCH_DIR` inside the spec.
- Running `arcade`'s `tests/meta/fence.spec.luau` directly confirmed the exact same failure at `repo-fence.spec:277`.
