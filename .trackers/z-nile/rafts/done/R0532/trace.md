# Trace: R0532

Commit: 5449de00130aad294fba53e14bb825e96c47b7c4

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0804:P1: Allow kzone warn and refuse reboot suffixes in portKzoneLine regex in port_golden_test.go |  |  |  |
| c0804:AC1: `go test ./internal/porttest -run TestKzoneStderr` passes with warn, refuse, and malformed-suffix cases, and both copies of `port_golden_test.go` remain byte-identical with the widened `portKzoneLine` regex. |  |  |  |

## Source files

| file | claims |
|---|---|
| z-nile/go/internal/porttest/kzone_stderr_test.go |  |
| z-nile/go/internal/porttest/port_golden_test.go |  |
| z-nile/tests/acceptance/c0594/port_golden_test.go |  |
