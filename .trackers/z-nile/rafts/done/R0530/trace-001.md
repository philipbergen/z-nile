# Trace: R0530

Commit: 903e7b6fc0ee002f64bcb028fcf9e7042f72d7e0

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0448:P1: A defect is proven and root caused in the idea stage and leaves lessons for idea, design and code | .trackers/z-nile/issues/active/f0448/f0448.md:51 | .trackers/z-nile/issues/active/f0448/check.sh:50 | z-nile/go/internal/trackerfmt/rounds.go:752 |
| f0448:AC1: defect idea stage requires failing Reproduction and Root cause lines at status preparing and land --capture, leaving features and chores unchanged | .trackers/z-nile/issues/active/f0448/f0448.md:51 | .trackers/z-nile/issues/active/f0448/check.sh:50 | z-nile/go/internal/trackerfmt/rounds.go:752 |
| f0448:AC2: defect checklist rewrites Reproduction and Root cause without altering other items, and z-idea and zz-rules document the new rules | .trackers/z-nile/issues/active/f0448/f0448.md:85 | .trackers/z-nile/issues/active/f0448/check.sh:51 | z-nile/go/internal/cmd/idea/idea.go:343 |
| f0448:AC3: defects with reworks require three-stage rework 1 harvest entries (idea, design, implementation) across lessons, status prepared, stagegate, ready, and done | .trackers/z-nile/issues/active/f0448/f0448.md:71 | .trackers/z-nile/issues/active/f0448/check.sh:52 | z-nile/go/internal/cmd/deliveryutil/harvest.go:181 |
| f0448:AC4: defects require a concrete unfenced Siblings answer in Design at check-design, status prepared, and stagegate, leaving features and chores unchanged | .trackers/z-nile/issues/active/f0448/f0448.md:64 | .trackers/z-nile/issues/active/f0448/check.sh:53 | z-nile/go/internal/trackerfmt/rounds.go:781 |
| f0448:AC5: existing Go unit tests in touched packages pass | .trackers/z-nile/issues/active/f0448/f0448.md:147 | .trackers/z-nile/issues/active/f0448/check.sh:54 | z-nile/go/internal/trackerfmt/defect_test.go:8 |
| f0448:AC6: None. | .trackers/z-nile/issues/active/f0448/f0448.md:168 | .trackers/z-nile/issues/active/f0448/check.sh:50 | z-nile/go/internal/trackerfmt/rounds.go:752 |
| f0448:AC7: None. | .trackers/z-nile/issues/active/f0448/f0448.md:171 | .trackers/z-nile/issues/active/f0448/check.sh:50 | z-nile/go/internal/trackerfmt/rounds.go:752 |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/checkdesign/checkdesign.go | f0448:AC4 |
| z-nile/go/internal/cmd/deliveryutil/defect_harvest_test.go | f0448:AC3, f0448:AC5 |
| z-nile/go/internal/cmd/deliveryutil/harvest.go | f0448:AC3 |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go | f0448:AC3 |
| z-nile/go/internal/cmd/idea/cmd.go | f0448:AC1 |
| z-nile/go/internal/cmd/idea/defect_test.go | f0448:AC1, f0448:AC5 |
| z-nile/go/internal/cmd/idea/idea.go | f0448:AC1, f0448:AC2 |
| z-nile/go/internal/cmd/land/scope.go | f0448:AC1 |
| z-nile/go/internal/trackerfmt/defect_test.go | f0448:AC1, f0448:AC4, f0448:AC5 |
| z-nile/go/internal/trackerfmt/rounds.go | f0448:P1, f0448:AC1, f0448:AC4, f0448:AC6, f0448:AC7 |
