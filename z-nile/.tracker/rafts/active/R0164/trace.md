# Trace: R0164

Commit: 9c70cc8d0738d1cc44176cee26e5649dd4c4b6a7

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0474:P1: Six entries in `.models.toml` set `xhigh`: `[clis.claude].ultra` (`claude-fable-5-2`), `[clis.agy].heavy` (`gemini-4-hydrogen-xhigh`), and the roles `idea-challenge`, `design-challenge` and `final-review` (`.models.toml:50`, `:69`, `:96`), so every step that resolves one of them pays for extra-high effort. |  |  |  |
| c0474:P2: On agy, normal design and normal code both resolve `light` (`gemini-4-hydrogen-high`), so design cannot get its own model at normal without moving code too, and every risky design, raft and code step and every approve walkthrough runs on `gemini-4-hydrogen-xhigh`. |  |  |  |
| c0474:P3: The idea step runs on `heavy` and idea-challenge on `ultra`, the two costliest tiers, for a text of a few paragraphs, and both are capped at 300,000 tokens. |  |  |  |
| c0474:P4: Final review is capped at 2,000,000 tokens, below the 3,000,000 the user chose on 2026-11-28. |  |  |  |
| c0474:P5: agy's light review (easy-ticket reviews, and idea-challenge once it moves to light) runs `gemini-4-neon-high` where the user chose medium effort. |  |  |  |
| c0474:S1: `[clis.claude].ultra` sets `effort = "high"`, and the roles `idea-challenge`, `design-challenge` and `final-review` set `effort = "high"`, so no `[clis.*]` or `[roles.*]` entry in `.models.toml` holds `xhigh`. |  |  |  |
| c0474:S2: `[clis.agy]` sets `heavy = gemini-4-neon-high` and keeps `xlight = gemini-3.8-flash-high`, `light = gemini-4-hydrogen-high` and `ultra = gemini-4-carbon-high`; `[clis.agy.review]` sets `light = gemini-4-neon-medium` and keeps `heavy = gemini-4-argon-high`. |  |  |  |
| c0474:S3: `[activities.idea]` becomes `all = "xlight"` with `max_tokens = 500000`, `[activities.idea-challenge]` becomes `all = "light"` with `max_tokens = 500000`, `[activities.design]` becomes `normal = "heavy"`, and `[activities.final-review]` becomes `max_tokens = 3000000`. |  |  |  |
| c0474:S4: Who can deliver changes like this, and the issue says so: idea goes from claude, agent, kimi and agy to claude and agy only, so agent and kimi lose it; idea-challenge goes from claude and agy to claude, grok and agy, so grok gains it; normal design goes from claude, grok and agy to claude, agent, kimi and agy, so grok loses it and agent and kimi gain it. |  |  |  |
| c0474:S5: `models-review-table.spec.luau` checks two things. First, no `[clis.*]` or `[roles.*]` entry in the root `.models.toml` uses `xhigh`. Second, for each writer and its review at the same risk level, agy resolves `same-model=no`: idea/idea-challenge, and design/design-review, raft/raft-review and code/final-review at each of easy, normal and risky. |  |  |  |
| c0474:S6: `root-5e8f5eaa4.models.toml` and `models-pin.expected.txt` stay unchanged as the frozen pin. `models-pin-agy-ultra.expected.txt` is regenerated from the new root table. The real-root case in `models-pin.spec.luau` checks that nothing else moved: it puts back the frozen value of every key this change sets (agy's block, `[clis.claude].ultra`, the three roles' `effort`, `[activities.idea]`, `[activities.idea-challenge]`, `[activities.design].normal`, `[activities.final-review].max_tokens`), not only agy's block, and must still produce `models-pin.expected.txt`. |  |  |  |
| c0474:AC1: no `[clis.*]` or `[roles.*]` entry in root `.models.toml` holds `xhigh`, and `claude` `ultra` plus `idea-challenge`, `design-challenge` and `final-review` set `effort = "high"` |  |  |  |
| c0474:AC2: `[clis.agy]` and `[clis.agy.review]` set the cost-optimal Gemini lineup and every same-risk writer/review pair on `agy` resolves `same-model=no` |  |  |  |
| c0474:AC3: `[activities.idea]`, `[activities.idea-challenge]`, `[activities.design].normal` and `[activities.final-review].max_tokens` match the new tiers, caps and deliverers with no tier added or removed |  |  |  |
| c0474:AC4: `root-5e8f5eaa4.models.toml` and `models-pin.expected.txt` stay frozen, `models-pin-agy-ultra.expected.txt` matches the new root table, and restoring only `c0474`'s keys reproduces `models-pin.expected.txt` |  |  |  |
| c0474:AC5: `models-review-table.spec.luau` asserts zero `xhigh` and `same-model=no`, and both `models-review-table.spec.luau` and `models-pin.spec.luau` pass |  |  |  |
| c0474:AC6: None. |  |  |  |
| c0474:AC7: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| .models.toml |  |
| z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt |  |
