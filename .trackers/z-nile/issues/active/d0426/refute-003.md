Commit: eb97ba7aae9a75df135bada8cae707076667e199
Patch: eb2304515996be3487e35f0496e97020b0ce5934
# Refute 003: d0426 (code mode)

- F1: fixed — added `"kzone": true` to `preRunLocal` in `z-nile/go/cmd/zn/conflicts_test.go:101`, matching `main.go:446-451` where `case "kzone":` dispatches before `wantsFrontDoor` and `runLocal`.
