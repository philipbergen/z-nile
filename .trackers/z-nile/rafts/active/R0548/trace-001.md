# Trace: R0548

Commit: 7b21654726aaea6ae2cd10bd991ae298267f054d

## Claims

| claim | design | test | code |
|---|---|---|---|
| f0802:P1: Add session-level --prefer model preference ordering and mismatch prompt to zn work |  |  |  |
| f0802:AC1: PreferOrder and MatchesPrefer stably reorder lists by exact ID or family without mutating entries |  |  |  |
| f0802:AC2: preferred resolution preserves c0801 defaults, explicit exclusivity, review safety, and non-delegated checks |  |  |  |
| f0802:AC3: zn work and zn work next validate --prefer/ZN_PREFER, emit mismatch prompt and unmatched notice, wait on mismatch, and leave .models.toml unchanged |  |  |  |
| f0802:AC4: Go hygiene and guardutil, work, and porttest suites pass |  |  |  |
| f0802:AC5: None. |  |  |  |
| f0802:AC6: None. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/cmd/zn/main.go |  |
| z-nile/go/internal/cmd/guardutil/models.go |  |
| z-nile/go/internal/cmd/guardutil/prefer.go |  |
| z-nile/go/internal/cmd/guardutil/prefer_test.go |  |
| z-nile/go/internal/cmd/work/cmd.go |  |
| z-nile/go/internal/cmd/work/prefer_test.go |  |
| z-nile/go/internal/cmd/work/workcan.go |  |
| z-nile/go/internal/cmd/work/workerlive.go |  |
| z-nile/go/internal/porttest/testdata/port/golden-work__nothing-ready.txt |  |
