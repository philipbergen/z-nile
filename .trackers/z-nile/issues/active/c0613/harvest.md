# Harvest: c0613

- design-review-001 F1 (erred z-design): one-off: `proofcache.proofDir` duplicated `PICKMAN_FENCE_SPECS` instead of following `c0614`'s `PICKMAN_TEST_JAIL` + `gate.doneGate` pattern; fixed by removing the banned token name and using `gate.doneGate` at engine call sites.
- design-review-001 F2 (erred z-design): one-off: `zn done` design missed `promote-check` / `ac.sh` receipt hooks for the real raft template and omitted post-promotion `repo-fence`/`spec-isolation`/`graph`/`results.txt` + emergent-member rules in `validateDoneFast`; fixed in `c0613.md` and `done-proof-reuse.spec.luau`.
- design-review-001 F3 (erred z-design): one-off: `zn finish` key computation order collided with `watchcmd.capture`/`results.txt` and over-broadly emitted `gate-affected` on Layer 2+ / `--on`; fixed by computing keys pre-mutation and restricting `gate-affected` emission to `base == merge-base(HEAD, mainRef)`.
- design-review-001 F4 (erred z-design): one-off: `GateKeyInput`/`ItemCheckKeyInput` omitted `--base` scope (`luauScopeSha`, `baseEngineSha`), cross-project spec owners, `trackerLuauSha`/`memberIds`, pre-`check-gate` `globalTypes.d.luau` fetch, and pre-detach `landGateKey` across full `staticProjects`; fixed in `c0613.md` and acceptance specs.
- design-review-001 F5 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-001 F6 (erred zz-test, upstream z-design): zz-test/dry-run-promoted-specs-under-the-guard-scan
- design-review-001 F7 (erred z-design): one-off: `Regression guard` omitted `source z-nile/lib/fence.sh` before `pickman_signal_jail`; fixed in `c0613.md`.
- design-review-002 F1 (erred zz-test, upstream z-design): zz-test/guard-needs-its-own-case
- design-review-002 F2 (erred z-design): one-off: `ToolPins.globalTypesSha` lacked a linked-worktree fallback to `<mainRoot>/.cache/globalTypes.d.luau` and AC2/AC3 fixtures did not seed it; fixed in `c0613.md` and both specs.
- design-review-002 F3 (erred z-design): one-off: `z-nile/lib/ac.sh` spec invoked `lune run z-nile/proof-cache` after `cd "$_ac_home"` without `(cd "$ZN_ROOT" && ...)`; fixed in `c0613.md`.
- design-review-002 F4 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-003 F1 (erred zz-test, upstream z-design): zz-test/gate-fixtures-own-their-home
- design-review-003 F2 (erred z-design): one-off: `makeValidDoneTree` omitted `z-nile/projects.toml` and `validateDoneFast` did not specify `state = "active"` for `checkpaths.lintItem` or `provenance.parse` instead of exiting `lifecycle.check`; fixed in `c0613.md` and `done-proof-reuse.spec.luau`.
