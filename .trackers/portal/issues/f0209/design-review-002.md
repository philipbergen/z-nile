# Review 002: f0209 (design mode)
Inputs: stage `/Users/philipbergen/code/pickman/.cache/plumbing/f0209/.trackers/portal/issues/f0209` (`f0209.md`, `check.sh`, `acceptance/{start,deploy,runtime,rollback,docs}.spec.luau`, `experiments/prototype.patch`, `design-review-001.md`, `design-refute-001.md`, `harvest.md`, `approval.md`); `origin/main` at `79fba48f8c` (`portal/experience.json`, `portal/default.project.json`, `portal/scripts/lib/{beta,experience}.luau`, `portal/scripts/cicd.luau`, `portal/tests/runtime/games/structure.luau`, `portal/tests/acceptance/{c0210,f0550}/*.spec.luau`, `pickman/tests/acceptance/c0064/docs.spec.luau`, `.trackers/portal/issues/c0392/c0392.md`, `taste.md`, `./zn capture f0209`, `./zn affected`).

Run by the reviewer (in a throwaway scratch clone under `.cache/.tmp/review-f0209`, removed on exit, with `experiments/prototype.patch` applied and `portal/tests/acceptance/c0210/lobby-start.spec.luau` removed to simulate `c0392`):
- `bash .trackers/portal/issues/f0209/check.sh`: 6/6 criteria passed (AC1–AC6, including `c0210`'s 9 remaining specs, pickman's `c0003`/`c0015`/`c0051`/`c0064`, and z-nile's `c0120/ci`/`c0172`/`c0193/tree`/`c0194/callers`/`c0557` under `ZN_LUAU_SPECS=run`).
- `portal/tests/acceptance/f0550/docs.spec.luau`: 9 passed, 0 failed.
- `stylua --check` and `selene` on all five acceptance specs and `portal/tests/runtime/portal/structure.luau`: 0 errors, 0 warnings.

Round 1 check (F1–F7, carried through the 2026-12-22 two-place redesign):
- F1 (Observed precondition, queued pre-merge deploy run, `docs.spec.luau` needles): fixed and verified. Observed checks `git show <m>:portal/experience.json` from the latest completed deploy run's checkout merge commit; §6, Guess, E1, and `SETUP.md` state the post-merge event rule and queued-run behavior; `docs.spec.luau` pins the anchors and absence of `"until the portal replaces it"`.
- F2 (`structure.luau` single-change failure coverage): fixed and verified. `runtime.spec.luau` mutates all 13 required attributes, properties, and instances one at a time on the published place (`PortalPlaceId` unset/0/1.5, `GamesPlaceId` 0, `GamesHosted` unset, `PaidPlay` unset, `CharacterAutoLoads` true, unparented `ReplicatedStorage.Arcade`, `ServerStorage.Arcade`, `ServerScriptService.Server`, `ReplicatedStorage.Remotes`, added `ServerScriptService.Lobby`, added `Remotes.Snapshot`), asserting each fails naming the changed part, then restores and passes.
- F3 (selector watch, Maintainability, `portal-test` rename rule, `deploy.spec.luau` membership): fixed and verified. `portal-test` states the rename rule and that only the full gate and `cicd` run `f0209`'s built-place specs for portal source renames (pinned by `docs.spec.luau`); `deploy.spec.luau` checks membership of `portal/src/server` (folders included).
- F4 (`rollback.spec.luau` reasoned row): resolved; ticket now uses `Mutants: mutants.md` (valid for `risk: normal`) with behavioural rules stated in Design.
- F5 (`ServerStorage.Arcade` in Open Cloud task): fixed and verified. E6 states the pass/fail question and Implementation step 3 names the fallback (and `portal/tests/runtime/games/structure.luau` already reads `ServerStorage`).
- F6 (Affected specs, E3 base): fixed and updated for the two-place redesign on `origin/main` where `c0210`, `f0206`, `f0208`, `c0202`, `f0550`, `f0568`, `f0207`, and `f0396` are all in `done/`.
- F7 (rollback overrides list and `SETUP.md` bullet): fixed and verified. §7 and `SETUP.md` name all five promoted `f0209` specs (`start`, `deploy`, `runtime`, `rollback`, `docs`), pinned by `docs.spec.luau`.

2026-12-22 two-place redesign check:
- Scope matches `./zn capture f0209`; Producer/Consumer/Lifecycle Matrix (§5) covers all four mandatory lines including `c0392`, `f0187` (`LobbyPlaceId == nil or 222` tolerance), and `c0188` (`fs.isFile(LOBBY)` guard); `Overrides:` names `portal/tests/acceptance/c0210/lobby-start.spec.luau` with `c0392` in `depends_on` and exact `origin/main` blobs; no repo-safety, Avoid, or `taste.md` violations. (Minor non-blocking note: `c0392` was already redesigned on `origin/main` in `79fba48f8c` right after E3's `35b970d101` base, so the note in `f0209.md` saying `c0392` still pins pre-`f0550` blobs is harmlessly behind `HEAD`; step 0's precondition that `c0392` be in `done/` on `origin/main` remains exact.)

No findings.

Verdict: approve
