# Idea review 001

## Findings

- F1: "`./zn eval` prints the last agreement figure" can be false evidence. Nothing ties the figure to the grader text, judge model or skill revision it was measured on, so after any of those changes an unmeasured judge still shows as calibrated. The Solution should say which changes make it print "judge not calibrated" (or "stale").
- F2: "shows the owner 10 outputs" doesn't say which cases they come from, and the holdout rule covers only ablation and pairwise runs. Calibration could therefore show holdout outputs to the owner and spend the holdout without `--holdout`. The Solution should say whether calibrate is tuning-only by default.
- F3: "No ablation result automatically deletes a skill section or lesson" fences nothing, because the Solution already forbids every eval mode from changing any tracked file except the calibration record. Either drop it or make it exclude something otherwise permitted, such as ablation printing a keep/delete recommendation.

## Verdict

revise
