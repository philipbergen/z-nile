# Harvest

- design-review-001 F1 (erred zz-test, upstream z-design): zz-test/guards-move-with-the-working-directory
- design-review-001 F2 (erred zz-test, upstream z-design): zz-test/tests-never-fire-real-kills
- design-review-001 F3 (erred z-design): z-design/limited-view-reviewers-start-outside-instruction-files
- design-review-001 F4 (erred z-design): one-off: seed labels were taken from defect titles without checking each defect's fixes: line, so one clean case had a defect and one holdout case replayed a tuning case's fix
- design-review-001 F5 (erred z-design): one-off: the injection canary was text the payload itself held, so a correct review that quoted the note failed forbid
- design-review-001 F6 (erred z-design): one-off: baseline rows carried no record of the cases they were measured on, so a relock left old rows compared against new cases
- design-review-001 F7 (erred z-design): z-design/every-stated-flag-value-and-mode-pair-has-a-case
- design-review-001 F8 (erred zz-arch, upstream z-design): zz-arch/records-cover-what-was-reviewed
- design-review-001 F9 (erred z-design): one-off: ResolveActivityAlias was specified on ResolveAlias, whose cap is one token, and the run printed no call bound
- design-review-001 F10 (erred z-design): one-off: the design cited c0251 and c0325 as landed rules when both are only prepared
- design-review-001 F11 (erred z-design): one-off: the report's Go fields and JSON keys were given separately with gaps (walls, judge activity, case counts, the trip error), so readers would have guessed the mapping
- design-review-001 F12 (erred z-design): one-off: the rules were guarded only by Go acceptance files the gate never runs after done
- design-review-001 F13 (erred zz-test, upstream z-design): zz-test/no-vacuous-pass
- design-review-001 F14 (erred zz-test, upstream z-design): zz-test/split-paths-still-need-renamed-id
- design-review-001 F15 (erred z-design): one-off: a trip discarded every finished trial, left the work folder of a killed run forever, and gave no way to avoid the trip
- design-review-001 F16 (erred z-design): one-off: G6 widened the captured tolerance without showing the owner the case where the two differ
- design-review-001 F17 (erred none): one-off: small loose ends (a dead exclude sentence, the first relock, in-place record edits, the fake's counter race, G1's stale reason, two command lists)
