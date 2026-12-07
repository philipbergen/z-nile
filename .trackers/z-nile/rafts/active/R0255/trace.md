# Trace: R0255

Commit: a525a74f93152675f5e2fd04ff936ffa744fb893

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0527:P1: Autonomy boundaries in z-nile are scattered across `AGENTS.md`, `z-design` (Execution mechanics), `zz-execute` (Stop conditions), `z-work` (Guess mode), and `zz-rules` (Headless), causing agents to either stall on trivial mechanical choices or inconsistently cross ask-first boundaries. |  |  |  |
| c0527:S1: Add a single scannable Autonomy Matrix table (~10 lines) in `z-nile/skills/zz-rules/SKILL.md`, and reference it from `AGENTS.md`, `z-design`, `z-work`, and `zz-execute` instead of duplicating the rules. |  |  |  |
| c0527:S2: Define Tier 1 (Act autonomously) to cover reversible execution mechanics, local naming, test layout, `depends_on` sequencing, chore splits, and review tactics. |  |  |  |
| c0527:S3: Define Tier 2 (Record a guess via `./zn guess`) to cover product or design ambiguities in guess mode, waiting on `./zn approve` before landing. |  |  |  |
| c0527:S4: Define Tier 3 (Hard stop / Ask first) to cover product or design ambiguities in interactive mode, scope cuts or shrinking captured outcomes, irreversible external actions, missing credentials, and edits to `.models.toml`, guards, or `main` protection. |  |  |  |
| c0527:AC1: `tests/tooling/autonomy-matrix.spec.luau` passes, verifying the Autonomy Matrix table in `z-nile/skills/zz-rules/SKILL.md` and references from `AGENTS.md`, `z-design`, `z-work`, and `zz-execute`. |  |  |  |

## Source files

| file | claims |
|---|---|
