# Idea review 001

## Findings

- F1: The Problem's "nine promoted specs fail" and the Solution's "so all nine specs pass with f0461's refusal in place" cannot be found true or false when this chore lands. The refusal is not built: `z-nile/engine/checkdesign.luau` does not exist, f0461 is still `preparing`, and its E7 records no prototype. The third Solution sentence then puts this chore on main before the refusal exists. f0461's own Regression guard calls the nine "candidates found by search" that "the chore's design runs each to confirm", so the count is a search result, not an observed failure. Only the first half of the first Solution sentence (each fixture ticket's guard, and its `check.sh` lines against its Checked ACs) is checkable by this chore's `check.sh`, and the idea names nothing that stands in for the refusal at landing.

## Verdict

revise
