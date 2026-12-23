# Harvest: f0743

- design-review-001 F1 (erred zz-test, upstream z-design): one-off: `check.sh` `gotest` stripped only `^` and left trailing `$` on `^--- PASS:` regex, and E4 bypassed `check.sh`.
- design-review-001 F2 (erred z-design): one-off: `boundcmd.ParseHookCall` needed explicit precedence because Claude payloads also carry `hook_event_name`.
- design-review-001 F3 (erred z-design): one-off: `setup.PlanApply` full-file `.git/info/exclude` write clashed with `host.Init`/`host.InitLocal` order, non-git `TestRerunAndPlanApply`, `LookPath` isolation, and `/api/setup` `track_harness` persistence.
- design-review-001 F4 (erred zz-test, upstream z-design): one-off: `harness_test.go` stripped `GIT_CONFIG_` (turning off `ac.sh` fence hooks) and used `t.TempDir()` instead of `z-nile/.cache/`.
- design-review-001 F5 (erred z-design): one-off: `runInstall` rebuild path, explicit `--skills-only` on checkout binary, failed-rebuild skip, and `TestInstallFromACheckoutBuildsOriginMain` mock seam needed explicit specification.
- design-review-001 F6 (erred z-design): one-off: `z-nile/tests/tooling/live-cli.watch.txt` and `cachepaths.luau` avoidance via `fenceAllow` callback were omitted from Touched modules and Implementation steps.
- design-review-001 F7 (erred z-design): one-off: `.agents/skills.json` `localDirs` discovery rule and AC4 assertions were omitted.
- design-review-001 F8 (erred z-design): one-off: E3 cited internal files without verifying `~/.kimi-code/skills` on the local machine.
- design-review-001 F9 (erred z-design): one-off: `skills_fs.go` omitted parent-dir symlink checks, cross-root preflight atomicity, and stale `.zn-tmp-*`/`.zn-old-*` cleanup.
- design-review-001 F10 (erred z-design): one-off: `.claude/settings.json` allowlist wildcarded state-mutating `zn status:*` and omitted vendored missing-hook script format.
- design-review-001 F11 (erred z-design): one-off: E4 overstated its recorded expected-red command scope.
- design-review-002 F1 (erred zz-test, upstream z-design): one-off: Host A2 `.agents/skills.json` check used substring match `"skills"` instead of exact slice membership + length 2.
- design-review-002 F2 (erred z-design): one-off: `wizard.go` Step 8 prompt placement, `cfg.TrackHarness` default with dynamic `[y]`/`[n]`, and `cur.Root != ""` guard in `PlanApply` needed explicit specification.
