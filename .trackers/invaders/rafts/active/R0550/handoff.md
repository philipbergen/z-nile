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

## 2026-12-27, f0219, step

### Decided and why
- Restacked `R0550` onto `origin/main` (pulling in `d0817`'s `repo-fence.spec.luau` fix), resolved all 5 `f0218` `review-001` findings (`F1`–`F5`, settled via `refute-001.md` on `306ec4edff`), implemented and finished all of `f0219` (`e60a494f16`), and resolved all 5 `final-review-001` findings (`F1`–`F5`, committed at `f902d63b3d` with regression spec `invaders/tests/unit/RunEnd/revives.spec.luau`).
- Recorded minimal `offer.spec.luau` type-annotation adaptation (`for i = 1, 2 do local reason: RunEnd.Reason = if i == 1 then "lives" else "invasion"`) as build guess `G4` and `decisions.md` `D1` rather than weakening `RunEnd.Reason` to `string`; `final-review-001` issued `Acceptance audit: f0219 pass`.
- Stopped cleanly instead of bypassing the macOS jail guard after `sandbox-exec -p '(version 1) (allow default)' true` began returning `sandbox_apply: Operation not permitted` (`SB=71`) inside both this shell and the reviewer's dispatch shell.

### Done and left
- Done:
  - Layer 1 (`f0218`): finished at `306ec4edff` (9/9 ACs PASS, all affected projects green: `invaders` 81/81, `portal` 163/163, `pickman` 37/37, `arcade` 31/31, `snake` 25/25, `asteroids` 25/25, `c0193-tree` 5/5); `review-001.md` + `refute-001.md` committed and settled (`302079d50a`, PR #1707).
  - Layer 2 (`f0219`): finished at `e60a494f16` (4/4 ACs PASS, `invaders` 60/60, `portal` 138/138, `pickman` 22/22, `arcade` 6/6, `c0193-tree` 5/5); `promote-check R0550` OK; `RC0` and `RC2` PASS; `final-review-001.md` committed (`1 high`, `2 medium`, `2 low`, `Acceptance audit: f0219 pass`); all 5 fixes + `revives.spec.luau` committed (`f902d63b3d`), `invaders` static gate PASS (`6.3s`), `final-refute-001.md` and `harvest.md` updated (PR #1719).
- Left (requires a shell/worker where `sandbox-exec` is permitted):
  1. Run `./zn finish f0219` (verifies `f902d63b3d` including new `revives.spec.luau` and affected suites).
  2. Re-run `ZN_SPEC_CACHE=off bash .trackers/invaders/rafts/active/R0550/check.sh` (confirm `RC1` `portal --affected` passes cleanly).
  3. Refresh `trace-001.md` `Commit:` stamp and add `revives.spec.luau` row; commit and push `R0550/2/f0219`.
  4. Run final review round 2 (`./zn dispatch zz-review R0550 --mode final`) to verify `F1`–`F5` and re-state `Acceptance audit: f0219 pass`.
  5. Owner re-approves `f0219` (contract changed by `G4` / `acceptance/offer.spec.luau`), then `./zn done R0550`.

### Key files
- `invaders/src/shared/Logic/RunEnd/init.luau`, `invaders/tests/unit/RunEnd/{runend,revives}.spec.luau`
- `invaders/src/server/{Submits,Ranks,Returns,Revives,Endings,init}.luau`
- `invaders/src/client/{OfferView,ReturnView,Input,View,init}.luau`, `invaders/src/bootstrap/server/Main.server.luau`
- `.trackers/invaders/issues/active/f0219/{guesses.md,decisions.md,acceptance/offer.spec.luau}`
- `.trackers/invaders/rafts/active/R0550/{final-review-001.md,final-refute-001.md,trace-001.md,harvest.md}`

### Tried and failed
- `ZN_SPEC_CACHE=off bash z-nile/check.sh --project portal --affected` and `R0550/check.sh` `RC1` both failed on macOS jail creation (`cannot jail this run (already inside a sandbox, and macOS can't nest them)`). Direct probe `sandbox-exec -p '(version 1) (allow default)' true` returned `sandbox_apply: Operation not permitted` (`SB=71`), matching `final-review-001.md`'s note that the outer dispatch sandbox blocks nested `sandbox-exec`.
- Earlier transient `results file missing` runner exits occurred on `c0193-tree`, `invaders`, `f0218` `AC9`/`AC5`, and `pickman`; each passed cleanly on immediate retry.

## 2026-12-27, f0219, step

### Decided and why
- Moved `revives.spec.luau` from `invaders/tests/unit/RunEnd/` to `invaders/tests/place/` to satisfy `tests/meta/architecture.spec.luau` spec tier rules (`tests/unit/` cannot load `tests/lib/place.luau` or `@arcade/*`).
- Updated `final-refute-001.md` and `trace-001.md` for squashed layer-2 commit `da0b6bf720`, updated `f0219/explainer.html` for contract `181c38071b38` (G4), ran final review round 2 (`approve`, 0 findings), and ran `f0219` per-layer code review (`approve`, 1 low finding `F1`: `OfferView.render` leaves `REVIVE`/`DECLINE` buttons visible on `phase == "over"`).
- Deferred low finding `F1` to new backlog chore `c0824` (`21d7d8288e` on `origin/main`) in `f0219/refute-001.md` and `f0219/harvest.md` to keep `da0b6bf720`, `final-review-002.md`, and `f0219/review-001.md` intact.
- Stopped instead of bypassing `sandbox-exec` or force-updating `refs/zn/pushed/R0550/1/f0218` when `./zn restack R0550 --continue` stopped on diverged origin ref and `lune run tests/run` / `./zn specs run` failed on nested macOS sandbox (`SB=71`).

### Done and left
- Done:
  - `invaders/tests/place/revives.spec.luau`: moved, 3/3 PASS; `revives.watch.txt` generated by `./zn finish f0219`.
  - `./zn finish f0219`: PASS (`da0b6bf720`, 4/4 ACs, static 46.0s, `pickman` 22/22, `arcade` 6/6, `portal` 138/138, `invaders` 63/63).
  - `R0550/check.sh`: 5/6 PASS (`f0218`, `f0219`, `promote-check`, `RC1`, `RC2`); `z-nile/check.sh --project invaders --affected` directly: `GATE PASSED (affected)` (175.4s, all projects green including `asteroids` 25/25).
  - `trace-001.md`: refreshed to `da0b6bf720`, `./zn trace R0550 --check` -> `ok: R0550`.
  - `final-review-002.md` (`a295d6d91c`): `Verdict: approve`, 0 findings, F1–F5 closed, `Acceptance audit: f0219 pass`.
  - `f0219/explainer.html` (`eb4ba38044`): updated for contract `181c38071b38` (`./zn explain f0219` -> `ok`).
  - `f0219/review-001.md` (`ae4dc884d8`) + `f0219/refute-001.md` + `f0219/harvest.md` (`d6a19b04eb`, pushed): `Verdict: approve`, F1 deferred to `c0824` (`21d7d8288e` on `origin/main`).
- Left:
  1. Complete `R0550` restack onto `origin/main` (which now has `f0213` Snake + `c0824`): local `R0550/1/f0218` is at `a8d0dad2d8` (already cleanly rebased with both `snake` and `invaders` in the 3 `portal/` files), while `origin/R0550/1/f0218` is `302079d50a` (`f0218: refute-001 and harvest`, 1 commit above `refs/zn/pushed/R0550/1/f0218` at `306ec4edff`).
  2. Run affected `portal`/`invaders` specs in a shell where `sandbox-exec` is allowed, confirm `./zn work next R0550` accepts `c0824` after restack, have owner run `./zn approve f0219` (for G4), then `./zn done R0550`.

### Key files
- `invaders/tests/place/{revives.spec.luau,revives.watch.txt}`
- `.trackers/invaders/rafts/active/R0550/{trace-001.md,final-refute-001.md,final-review-002.md}`
- `.trackers/invaders/issues/active/f0219/{explainer.html,review-001.md,refute-001.md,harvest.md}`
- Conflicted/resolved during restack (on local `R0550/1/f0218` `a8d0dad2d8`): `portal/games.project.json`, `portal/src/games/{client,server}/Main.*.luau`

### Tried and failed
- `./zn check f0219` failed once on `AC4` (`architecture.spec.luau`) before moving `revives.spec.luau` out of `tests/unit/RunEnd/`; also hit transient empty `AC1`/`AC2` fails once before `ZN_SPEC_CACHE=off ./zn check f0219` passed 4/4.
- First `R0550/check.sh` and first `invaders --affected` exited 1 without printing a failing spec; immediate retry `invaders --affected` passed (`GATE PASSED (affected)`, 175.4s).
- `./zn sync` on `R0550/2/f0219` aborted on 3 `portal/` content conflicts against `f0213` (Snake, `63e182c7e1`).
- `./zn restack R0550` stopped on those 3 `portal/` conflicts; resolved keeping both `snake` and `invaders`.
- Direct `lune run tests/run` in `portal/` and `./zn specs run` in both `portal/` and `invaders/` failed with `cannot jail this run (already inside a sandbox, and macOS can't nest them)` / `results file missing`; `sandbox-exec -p '(version 1) (allow default)' true` returned `SB=71` both directly and under `./zn run`.
- `./zn restack R0550 --continue` refused to push `R0550/1/f0218` (`a8d0dad2d8`) because `origin/R0550/1/f0218` (`302079d50a`) sits 1 commit above `refs/zn/pushed/R0550/1/f0218` (`306ec4edff`).
