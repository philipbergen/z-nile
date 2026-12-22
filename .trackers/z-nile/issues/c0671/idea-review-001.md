# Idea review 001

## Findings

- F1: The Problem statement is false against the current repository: `.models.toml` already routes `[clis.agy]` (`xlight`/`light`/`heavy`/`ultra`) to `gemini-helium-{low,medium,high,xhigh}` and `[clis.agy.review]` (`light`/`heavy`/`ultra`) to `gemini-4-neon-{low,medium,high}` (per c0671).
- F2: The Solution does not specify which config aliases (`xlight`, `light`, `heavy`, `ultra`) map to which effort tiers (`low`, `medium`, `high`, `xhigh`) or which activities count as writing vs. review, so a reader cannot verify the exact routing table from the statement alone.

## Verdict

revise
