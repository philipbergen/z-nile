# Trace: R0202

Commit: 5f191d54f34ccd566946bd1edb64b2e9b1c108a5

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0475:P1: pickman only configures .claude/settings.json and .claude/skills/* symlinks without .agents/ equivalents, so agy sessions do not run bounded-command guards or linter hooks, cannot resolve skills via .agents/skills.json, and provide no repo-defined read-only sandboxed verification subagent at .agents/agents/verifier.md. |  |  |  |
| f0475:P2: Adding z-nile to a new repository or onboarding a new host provides no read-only diagnostic command executing in under one second to verify prerequisite tools, .claude/ and .agents/ parity, and whether .models.toml tier aliases resolve to locally installed CLI binaries without executing live model network probes. |  |  |  |
| f0475:S1: ./zn skills writes and ./zn skills --check verifies .agents/skills.json alongside .claude/skills/* from skills.folders(registry). |  |  |  |
| f0475:S2: guard-bash.luau, scripts/hooks/post-edit.sh, scripts/hooks/session-end.sh, and new .agents/hooks.json support agy camelCase toolCall and hookEventName JSON alongside existing Claude tool_input formats. |  |  |  |
| f0475:S3: .agents/agents/verifier.md defines a read-only sandboxed verification subagent restricted to inspection tools and sandboxed command execution. |  |  |  |
| f0475:S4: ./zn doctor in READ_ONLY and z-nile/setup.sh provide a read-only diagnostic check executing in under one second that verifies git, gh, rokit tools, optional go, .claude/ and .agents/ parity, and whether configured .models.toml aliases resolve to locally installed CLI binaries without live model network probes. |  |  |  |
| f0475:AC1: `./zn skills` writes and `./zn skills --check` verifies `.agents/skills.json` alongside `.claude/skills/*` from `skills.folders(registry)`, refusing drift and symlinks, and the repository commits `.agents/skills.json`. |  |  |  |
| f0475:AC2: `z-nile/guard-bash.luau`, `scripts/hooks/post-edit.sh`, `scripts/hooks/session-end.sh`, and `.agents/hooks.json` support Antigravity camelCase `toolCall` and `hookEventName` JSON payloads while preserving existing Claude `tool_input` hook behavior. |  |  |  |
| f0475:AC3: `.agents/agents/verifier.md` defines a read-only sandboxed verification subagent (`subagent: true`, `mainAgent: false`, `commandExecutionPolicy: sandbox`) restricted to inspection tools and `run_command` with zero mutating tools. |  |  |  |
| f0475:AC4: `z-nile/engine/doctor.luau` purely evaluates `git`, `gh`, `rokit.toml` tools, optional `go` (`>= 1.24` warning only when absent/old), `.claude/` and `.agents/` skills/hooks/verifier parity, and `.models.toml` tier alias binary coverage. |  |  |  |
| f0475:AC5: `./zn doctor` is in `READ_ONLY`, runs in a `.git`-less sandbox and normal checkouts in under one second, writes nothing, executes zero live model or `gh` network probes, and is listed in usage, `tracker-guarded.spec.luau`, `zz-rules/SKILL.md`, `zz-arch/SKILL.md`, and `SETUP.md`. |  |  |  |
| f0475:AC6: `z-nile/setup.sh --doctor` provides the same read-only `< 1s` diagnostic check (with a fast fallback before `lune` is installed), without installing tools or running `check.sh`, and fails when configured `.models.toml` tiers have no locally installed CLI binary. |  |  |  |
| f0475:AC7: none |  |  |  |
| f0475:AC8: none |  |  |  |

## Source files

| file | claims |
|---|---|
| .agents/hooks.json |  |
| .agents/skills.json |  |
| scripts/hooks/post-edit.sh |  |
| scripts/hooks/session-end.sh |  |
| z-nile/engine/boundcmd.luau |  |
| z-nile/engine/doctor.luau |  |
| z-nile/engine/main.luau |  |
| z-nile/engine/skills.luau |  |
| z-nile/guard-bash.luau |  |
| z-nile/setup.sh |  |
