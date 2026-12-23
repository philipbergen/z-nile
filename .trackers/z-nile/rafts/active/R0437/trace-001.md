# Trace: R0437

Commit: 62a951168b872a3d6f72d32b1ae7c3feb70226ad

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0742:P1: Anthropic released Claude Opus 5.6 (`claude-opus-5-6`) and Sonnet 5.6 (`claude-sonnet-5-6`) on 2026-12-21 at the same prices as 5.5 (per the owner's brief), yet z-nile still pins `claude-opus-5-5` and `claude-sonnet-5-5` in `.models.toml`, the setup seed, legacy roles, `[fallback.agent]` and promoted specs, and no owner record yet states this account's Opus 5.6 retention posture. |  |  |  |
| f0742:S1: Sonnet pins move to `claude-sonnet-5-6` in every listed place, while Opus pins stay on `claude-opus-5-5` until the owner records an acceptable 5.6 posture (30-day retention or ZDR eligibility), and if no acceptable record exists they stay and the outcome is recorded as blocked; the wrapper stops sending `thinking.type` `between_tools` or `disabled` if the CLI still does, treats `stop_reason` `schema_enforcement_failed` (or its Bedrock 400 equivalent) as a limited-retry failure rather than valid output, records `stop_reason` `refusal` as a refusal rather than quota or success, keeps `.models.toml` `max_tokens` kill caps unchanged while recording any gap against Anthropic's 128000 and 16000/64000 compaction advice for the owner, and re-runs the targeted `./zn eval` suites after the swap; the refusal-failover choice (older Claude models, cross-CLI, both, or neither) stays an open owner decision that does not block the recording and wrapper work. |  |  |  |
| f0742:AC1: Root `.models.toml` (parsed via `internal/tomlx`) moves Sonnet pins off `claude-sonnet-5-5`, keeps `[activities.*].max_tokens` above `128000` and non-Claude lineups valid, keeps Opus pins on `claude-opus-5-5` while `!Opus56Allowed()`, and `modelstep.ParsePostureRecord` fails closed on missing, duplicate, unknown, out-of-set, or unevidenced records. |  |  |  |
| f0742:AC2: `z-nile/go/internal/setup` seed (`claudeCatalog`, `PresetBindings("claude")`, `RenderPresetTOML("claude")`) moves Sonnet off `claude-sonnet-5-5` to a newer `claude-sonnet-*` id and keeps `claude-opus-5-5` for Opus while `!Opus56Allowed()`. |  |  |  |
| f0742:AC3: `modelstep` strips deprecated `thinking.type` (`between_tools`, `disabled`) from `CLAUDE_CODE_EXTRA_BODY` on `claude-cli` without touching other values or non-`claude-cli` runtimes (tested end-to-end with `grok-cli`), and `claude-cli` `Argv` emits no deprecated `thinking.type` flags. |  |  |  |
| f0742:AC4: `modelstep` classifies `stop_reason` `refusal` (on assistant or result events, even on exit 0 or with quota words) as outcome `refusal` rather than `ok` or `quota`, preserves `"stop_reason: refusal"` on benign trailing results, and `FinalAnswer` returns `""` on both direct and assistant-latched refusal streams. |  |  |  |
| f0742:AC5: `modelstep` classifies `stop_reason` `schema_enforcement_failed` and Bedrock 400 schema-enforcement failures (end-to-end via `feedAll`, `Finish` on stderr, and `FinalAnswer`, including `subtype != "success"` with `is_error: false`) as `schema_enforcement_failed` (never `ok` or `quota`), `FinalAnswer` returns `""`, and `Drive` retries at most `ClaudeSchemaRetryLimit` (1) time without retrying `refusal`. |  |  |  |
| f0742:AC6: `dispatch` retries `schema_enforcement_failed` up to `ClaudeSchemaRetryLimit` (1) time on the primary or quota-fallback CLI (covering retry-to-`ok`, persistent failure, and fallback refusal) and never triggers cross-CLI quota fallback on `refusal` or `schema_enforcement_failed`. |  |  |  |
| f0742:AC7: One-time `f0742` exact delivery pins (`claude-sonnet-5-6`, `"Claude Sonnet 5.6"`, unchanged `max_tokens` kill caps) hold; `z-nile/claude-56-posture.md` records the blocked Opus 5.6 posture, the `max_tokens` vs `128000` / `16000 / 64000` gap table, and the four refusal-failover options; Go hygiene, package tests, and fenced `./zn eval zz-review --model light --cli claude --dry-run` (asserting `claude-sonnet-5-6-medium`) pass. |  |  |  |
| f0742:AC8: none |  |  |  |
| f0742:AC9: OC1: Owner confirms whether this account has Opus 5.6 30-day retention or ZDR eligibility and, if acceptable, updates `z-nile/claude-56-posture.md` and schedules a follow-up PR to move Opus pins to `claude-opus-5-6`. |  |  |  |
| f0742:AC10: OC2: Owner chooses the refusal-failover option (`older-claude`, `cross-cli`, `both`, or `neither`) recorded in `z-nile/claude-56-posture.md`. |  |  |  |
| f0742:AC11: OC3: After swapping `.models.toml` to `claude-sonnet-5-6`, run the targeted eval suite from the raft worktree at default trials (`./zn eval zz-review --model light --cli claude`: 10 cases x 3 trials = 30 subject + 30 judge calls) with Claude CLI credentials, verifying `claude-sonnet-5-6-medium` runs and recording the report path and scorecard in `## Verification log` (or recording the exact model-unavailable error and escalating per E6). |  |  |  |

## Source files

| file | claims |
|---|---|
| .models.toml |  |
| z-nile/go/internal/cmd/dispatch/run_test.go |  |
| z-nile/go/internal/cmd/dispatch/step.go |  |
| z-nile/go/internal/cmd/idea/idea_test.go |  |
| z-nile/go/internal/modelstep/adapters.go |  |
| z-nile/go/internal/modelstep/claude56.go |  |
| z-nile/go/internal/modelstep/claude56_test.go |  |
| z-nile/go/internal/modelstep/final.go |  |
| z-nile/go/internal/modelstep/modelstep.go |  |
| z-nile/go/internal/modelstep/runner.go |  |
| z-nile/go/internal/setup/models.go |  |
