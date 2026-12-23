# Idea review 001

## Findings

- F1: The third Problem sentence is false about rework. `zz-stats` defines rework % as shipped defects ÷ (shipped defects + features), so a dropped hunch that shipped nothing does not count. The claim that it distorts the backlog names no count or report a reader could check, and the matching "excluded from backlog and rework counts" in the third Solution sentence asks for a rework exclusion that already holds.
- F2: The second Solution sentence says the investigation "changes nothing in the repository" but also that it leaves a saved report, without saying where. The first Non-goal is narrower (code, configuration and the tracker's issues). A reader cannot tell whether writing the hunch record or report into the repository passes or fails.
- F3: "Background" is more than the Problem asks for. The second Problem sentence complains of manual digging and unsaved findings, which an investigation that saves its report would solve whether it runs in the background or in the session. No Problem sentence mentions waiting or being blocked.

## Verdict

revise
