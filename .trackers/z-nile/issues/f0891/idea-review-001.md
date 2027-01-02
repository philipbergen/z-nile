# Idea review 001

## Findings

- F1: not a ticket: a first incident is a lesson (zz-rules, Findings) — `## Problem` neither quotes a user ask nor cites two incidents.
- F2: "higher-ranked", "ranked higher than or equal to", and "ranked lower than" in `## Problem` and `## Solution` are not falsifiable without naming the ranking order (for example, a CLI's `xlight < light < heavy < ultra` alias ladder vs. `[catalog]` tiers vs. `[roles.*].rank`), since a model like `gemini-helium-high` sits at `xlight` under `[clis.agy]` but `heavy` in `[catalog]`.
- F3: The third non-goal ("Lower-ranked models are not allowed to run higher-ranked risky activities.") is not a real fence; it restates the second Solution bullet while narrowing it to risky activities.
- F4: Escalate `approval:` to at least `pre-code` (if currently `auto` or `post-code`), because this relaxes model-enforcement guards across `zn model`, `zn commit`, `zn finish`, `zn status`, and `zn work fanout`.

## Verdict

revise
