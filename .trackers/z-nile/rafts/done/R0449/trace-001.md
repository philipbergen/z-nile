# Trace: R0449

Commit: ba604fca2a6d173ae1be395b8916de3bbd70e087

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0743:P1: Today `zn install` only puts the zn binary on PATH and checks PATH order, and `zn init` only attaches `.trackers`, updates `.git/info/exclude` or the host `.gitignore`, and runs model setup, so neither installs skills or harness integration and a fresh machine or host repo still needs manual wiring before Claude Code, Cursor, Kimi, Grok, Codex, or another z-nile harness can use the pipeline skills. | .trackers/z-nile/issues/active/f0743/f0743.md:44 | .trackers/z-nile/issues/active/f0743/check.sh:46 | z-nile/go/cmd/zn/install.go:271 |
| f0743:S1: `zn install` still installs and refreshes the zn binary onto PATH and additionally installs and refreshes the embedded z-nile skills into the user-level skill directories of the supported harnesses (including `~/.claude/skills/` and `~/.cursor/skills/`, and the matching user-level directories for Kimi, Grok and Codex where those harnesses look for skills), so a new session on the machine has the pipeline skills without a manual copy, stays in sync when zn self-refreshes after `done` or `sync` and when `zn install` is re-run, is idempotent when nothing is stale, refreshes only the z-nile-owned skill folders when the zn version or embedded skills change, and merges non-destructively, leaving files and skill folders z-nile did not install untouched; and `zn init` still attaches `.trackers` and runs model setup, and additionally wires repo-local integration (hooks, a `.claude/settings.json` allowlist for bare zn commands, and any per-repo harness config or skills, including the Cursor/agy equivalents of `.agents/hooks.json` and `.agents/skills.json` when those harnesses are in use), merges non-destructively with existing settings, hooks and harness config, lists the generated integration files in `.git/info/exclude` by default, and offers an opt-in for a tracked repo the person owns so those files can be committed. | .trackers/z-nile/issues/active/f0743/f0743.md:44 | .trackers/z-nile/issues/active/f0743/check.sh:46 | z-nile/go/internal/harness/skills_fs.go:168 |
| f0743:AC1: Standalone `znbuild.sh` embeds every `z-nile/skills/<name>/` folder containing `SKILL.md` (with non-lesson supporting files such as `z-design/checklists/*.md`) while excluding `lessons/`, `graduated.tsv`, and `legacy-lessons.txt`; non-root `zn install` installs `~/.local/bin/zn` mode `0755` and installs those embedded skills into `~/.claude/skills/`, `~/.cursor/skills/`, `~/.kimi-code/skills/`, `~/.grok/skills/`, `~/.codex/skills/`, and `~/.agents/skills/` with a `.zn-skills.json` ownership manifest per root, without creating `~/.cache/zn`. | .trackers/z-nile/issues/active/f0743/f0743.md:50 | .trackers/z-nile/issues/active/f0743/check.sh:46 | z-nile/lib/znbuild.sh:77 |
| f0743:AC2: `zn install` and `zn install --skills-only` are idempotent when nothing is stale (mtimes unchanged), leave unowned skill folders (including colliding names not in `.zn-skills.json`) untouched with a stderr warning on collision, restore mutated/missing owned skill files, remove retired z-nile-owned folders listed in `.zn-skills.json`, and refuse symlinks at any managed skill root, folder, or manifest path. | .trackers/z-nile/issues/active/f0743/f0743.md:70 | .trackers/z-nile/issues/active/f0743/check.sh:47 | z-nile/go/internal/harness/skills_sync.go:172 |
| f0743:AC3: After `sync` or `done` exits `0`, `refreshAfterExit0` refreshes user-level skills from `~/.local/bin/zn` when `origin/main`'s `z-nile/` commit changed or owned skills are missing/stale, and makes no rebuild or skill writes on non-`z-nile/` commits when skills are current (tracker behavior unchanged; foreign/system binary non-writes are pinned in AC6 unit tests). | .trackers/z-nile/issues/active/f0743/f0743.md:148 | .trackers/z-nile/issues/active/f0743/check.sh:48 | z-nile/go/cmd/zn/install.go:535 |
| f0743:AC4: `zn init` merges repo-local harness config non-destructively: `.claude/settings.json` gains bare `zn` `permissions.allow` entries (with no wildcard `Bash(zn status:*)`), `Agent(fork)` deny, and `zn hook` entries while preserving existing custom permissions/hooks; `.agents/hooks.json` (and `.agents/skills.json` omitted when no local skills/manifest exist, merged non-destructively when present) is wired only when `agy` is active; `.cursor/hooks.json` (`version: 1`, `beforeShellExecution` and `stop`) is wired only when `agent` is active; Claude payloads carrying `hook_event_name` stay `HarnessClaude` (exit `2` + stderr refusal) while `zn hook pre-bash` handles Cursor's JSON `{"permission":"allow"/"deny"}` contract; re-running `zn init` is idempotent and `zn init --models` leaves harness files untouched. | .trackers/z-nile/issues/active/f0743/f0743.md:99 | .trackers/z-nile/issues/active/f0743/check.sh:49 | z-nile/go/internal/harness/repo_merge.go:151 |
| f0743:AC5: By default `zn init` appends generated untracked harness paths to `.git/info/exclude` (never adding already-tracked paths or writing through symlinks), keeps `HEAD` unchanged, and preserves vendored `.claude/skills/*` links and `scripts/hooks/*.sh` entries; passing `--track-harness` omits generated harness paths from `.git/info/exclude` without auto-committing. | .trackers/z-nile/issues/active/f0743/f0743.md:133 | .trackers/z-nile/issues/active/f0743/check.sh:50 | z-nile/go/internal/harness/repo_fs.go:238 |
| f0743:AC6: Go formatting (`gofmt -l`), `go vet ./...`, `cmd/sigguard`, unit tests for `./internal/assets`, `./internal/boundcmd`, `./internal/harness`, `./internal/setup`, `./internal/cmd/hook`, and `./cmd/zn` (covering foreign/system non-writes, rebuild skill refresh, checkout `--skills-only` refusal, failed-rebuild skip, parent-dir symlinks, stale temp cleanup, `ModeSeparate`/`ModeLocal` exclude preservation, non-git `TestRerunAndPlanApply`, and `track_harness` persistence), `TestNativeGoCommands`, and `TestLiveSpecsWatchEveryGoSource` pass with no `.luau` files in `acceptance/`. | .trackers/z-nile/issues/active/f0743/f0743.md:425 | .trackers/z-nile/issues/active/f0743/check.sh:51 | z-nile/go/internal/harness/harness_test.go:22 |
| f0743:AC7: none | .trackers/z-nile/issues/active/f0743/f0743.md:444 | .trackers/z-nile/issues/active/f0743/check.sh:46 | z-nile/go/internal/harness/skills_fs.go:168 |
| f0743:AC8: OC1: On a fresh machine after running `zn install`, open a new session in Claude Code, Cursor, Kimi, Grok, Codex, or Antigravity and verify the pipeline skills (`/z-idea`, `/z-design`, `/z-work`, etc.) appear without manual copying. | .trackers/z-nile/issues/active/f0743/f0743.md:447 | .trackers/z-nile/issues/active/f0743/check.sh:46 | z-nile/go/internal/harness/skills_sync.go:29 |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/init.go | f0743:P1, f0743:S1, f0743:AC4, f0743:AC5 |
| z-nile/go/cmd/zn/init_test.go | f0743:AC5, f0743:AC6 |
| z-nile/go/cmd/zn/install.go | f0743:P1, f0743:S1, f0743:AC1, f0743:AC2, f0743:AC3, f0743:AC8 |
| z-nile/go/cmd/zn/install_test.go | f0743:AC1, f0743:AC2, f0743:AC3, f0743:AC6 |
| z-nile/go/cmd/zn/main.go | f0743:S1, f0743:AC1, f0743:AC3, f0743:AC5 |
| z-nile/go/cmd/zn/wave_b3_test.go | f0743:AC3, f0743:AC6 |
| z-nile/go/internal/assets/assets.go | f0743:S1, f0743:AC1, f0743:AC2 |
| z-nile/go/internal/assets/assets_embed.go | f0743:AC1 |
| z-nile/go/internal/assets/assets_test.go | f0743:AC1, f0743:AC6 |
| z-nile/go/internal/boundcmd/boundcmd_test.go | f0743:AC4, f0743:AC6 |
| z-nile/go/internal/boundcmd/hook.go | f0743:S1, f0743:AC4 |
| z-nile/go/internal/harness/harness_test.go | f0743:AC1, f0743:AC2, f0743:AC4, f0743:AC5, f0743:AC6 |
| z-nile/go/internal/harness/repo_fs.go | f0743:S1, f0743:AC4, f0743:AC5 |
| z-nile/go/internal/harness/repo_merge.go | f0743:S1, f0743:AC4, f0743:AC5 |
| z-nile/go/internal/harness/skills_fs.go | f0743:S1, f0743:AC1, f0743:AC2, f0743:AC3, f0743:AC8 |
| z-nile/go/internal/harness/skills_sync.go | f0743:S1, f0743:AC1, f0743:AC2, f0743:AC8 |
| z-nile/go/internal/host/settings.go | f0743:S1, f0743:AC5, f0743:AC6 |
| z-nile/go/internal/setup/setup.go | f0743:S1, f0743:AC4, f0743:AC5 |
| z-nile/go/internal/setup/setup_test.go | f0743:AC4, f0743:AC5, f0743:AC6 |
| z-nile/go/internal/setup/wizard.go | f0743:S1, f0743:AC5 |
| z-nile/lib/znbuild.sh | f0743:S1, f0743:AC1 |
