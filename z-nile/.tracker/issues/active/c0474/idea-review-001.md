# Idea review 001

## Findings

- F1: Problem 2's consequence is false today, and the proposed lineup is what creates the overlap. On agy the writers currently run on Flash and Hydrogen and the reviewers on Neon, Argon and Carbon (`.models.toml:139-146`), so no writer and reviewer can share a model at any risk level. The Solution then puts Neon on both sides: normal design on `gemini-4-neon-high`, light review on `gemini-4-neon-medium`. The engine treats those as one model because it ignores effort (`models.sameModel`, `z-nile/engine/models.luau:1271`). So "every writer and its reviewer run on different models" holds only for a pair at the same risk level. The gate sentence says "any agy writer and reviewer"; read literally, it fails on the lineup the idea itself sets.
- F2: "The idea activity runs on the extra-light tier for every CLI" is not true for agent and kimi. They define only a heavy tier and can deliver the idea today (`all = "heavy"`). With no tiers added (non-goal 3), they can no longer run it. Grok, which has only light, gains idea-challenge. Neither change in who can deliver is stated, and non-goal 1 ("no other CLI's models change beyond what is listed here") reads as if nothing of the kind happens.
- F3: Problem 3 cannot be found true or false. "Don't have the tiers or token budgets they should" names no standard. It does not say what is wrong today (idea on heavy at 300,000, idea-challenge on ultra at 300,000, final review at 2,000,000, agy light review on `gemini-4-neon-high`) or what harm that causes.
- F4: Problem 1 undercounts. Three roles also use xhigh today: idea-challenge, design-challenge and final-review (`.models.toml:50`, `:69`, `:96`). The Solution and the gate cover roles, but the Problem never names them, and the Solution does not say what effort they run at instead.
- F5: "The pinned copies of the model tables match the new settings" does not say which copies. `models-pin.expected.txt` pins the root table frozen at 5e8f5eaa4 on purpose, and `z-nile/tests/tooling/models-pin.spec.luau` proves nothing outside agy's block moved by swapping that block back. This change moves settings outside agy's block (Claude ultra, idea, idea-challenge, design normal, final-review budget), so that pin cannot both stay the frozen copy and match the new settings.

## Verdict

revise
