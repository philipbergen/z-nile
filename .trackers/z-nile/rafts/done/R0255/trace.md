# Trace: R0255

Commit: a525a74f93152675f5e2fd04ff936ffa744fb893

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0527:P1: Autonomy boundaries in z-nile are scattered across `AGENTS.md`, `z-design` (Execution mechanics), `zz-execute` (Stop conditions), `z-work` (Guess mode), and `zz-rules` (Headless), causing agents to either stall on trivial mechanical choices or inconsistently cross ask-first boundaries. | .trackers/z-nile/issues/active/c0527/c0527.md:35 | z-nile/tests/tooling/autonomy-matrix.spec.luau:29 ("zz-rules defines the Autonomy Matrix table with Tier 1, Tier 2, and Tier 3"); z-nile/tests/tooling/autonomy-matrix.spec.luau:55 ("AGENTS.md, z-design, z-work, and zz-execute reference the Autonomy Matrix in zz-rules") | none |
| c0527:S1: Add a single scannable Autonomy Matrix table (~10 lines) in `z-nile/skills/zz-rules/SKILL.md`, and reference it from `AGENTS.md`, `z-design`, `z-work`, and `zz-execute` instead of duplicating the rules. | .trackers/z-nile/issues/active/c0527/c0527.md:36 | z-nile/tests/tooling/autonomy-matrix.spec.luau:55 ("AGENTS.md, z-design, z-work, and zz-execute reference the Autonomy Matrix in zz-rules") | none |
| c0527:S2: Define Tier 1 (Act autonomously) to cover reversible execution mechanics, local naming, test layout, `depends_on` sequencing, chore splits, and review tactics. | .trackers/z-nile/issues/active/c0527/c0527.md:36 | z-nile/tests/tooling/autonomy-matrix.spec.luau:29 ("zz-rules defines the Autonomy Matrix table with Tier 1, Tier 2, and Tier 3") | none |
| c0527:S3: Define Tier 2 (Record a guess via `./zn guess`) to cover product or design ambiguities in guess mode, waiting on `./zn approve` before landing. | .trackers/z-nile/issues/active/c0527/c0527.md:36 | z-nile/tests/tooling/autonomy-matrix.spec.luau:29 ("zz-rules defines the Autonomy Matrix table with Tier 1, Tier 2, and Tier 3") | none |
| c0527:S4: Define Tier 3 (Hard stop / Ask first) to cover product or design ambiguities in interactive mode, scope cuts or shrinking captured outcomes, irreversible external actions, missing credentials, and edits to `.models.toml`, guards, or `main` protection. | .trackers/z-nile/issues/active/c0527/c0527.md:36 | z-nile/tests/tooling/autonomy-matrix.spec.luau:29 ("zz-rules defines the Autonomy Matrix table with Tier 1, Tier 2, and Tier 3") | none |
| c0527:AC1: `tests/tooling/autonomy-matrix.spec.luau` passes, verifying the Autonomy Matrix table in `z-nile/skills/zz-rules/SKILL.md` and references from `AGENTS.md`, `z-design`, `z-work`, and `zz-execute`. | .trackers/z-nile/issues/active/c0527/c0527.md:38 | .trackers/z-nile/issues/active/c0527/check.sh:12 (`check "AC1: tests/tooling/autonomy-matrix.spec.luau"`) | none |

## Source files

| file | claims |
|---|---|
