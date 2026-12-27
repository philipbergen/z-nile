# Trace: R0530

Commit: 903e7b6fc0ee002f64bcb028fcf9e7042f72d7e0

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0448:P1: A defect is proven and root caused in the idea stage and leaves lessons for idea, design and code |  |  |  |
| f0448:AC1: defect idea stage requires failing Reproduction and Root cause lines at status preparing and land --capture, leaving features and chores unchanged |  |  |  |
| f0448:AC2: defect checklist rewrites Reproduction and Root cause without altering other items, and z-idea and zz-rules document the new rules |  |  |  |
| f0448:AC3: defects with reworks require three-stage rework 1 harvest entries (idea, design, implementation) across lessons, status prepared, stagegate, ready, and done |  |  |  |
| f0448:AC4: defects require a concrete unfenced Siblings answer in Design at check-design, status prepared, and stagegate, leaving features and chores unchanged |  |  |  |
| f0448:AC5: existing Go unit tests in touched packages pass |  |  |  |
| f0448:AC6: None. |  |  |  |
| f0448:AC7: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/cmd/checkdesign/checkdesign.go |  |
| z-nile/go/internal/cmd/deliveryutil/defect_harvest_test.go |  |
| z-nile/go/internal/cmd/deliveryutil/harvest.go |  |
| z-nile/go/internal/cmd/deliveryutil/readycheck.go |  |
| z-nile/go/internal/cmd/idea/cmd.go |  |
| z-nile/go/internal/cmd/idea/defect_test.go |  |
| z-nile/go/internal/cmd/idea/idea.go |  |
| z-nile/go/internal/cmd/land/scope.go |  |
| z-nile/go/internal/trackerfmt/defect_test.go |  |
| z-nile/go/internal/trackerfmt/rounds.go |  |
