# Design refute 002

- F1: fixed: imported `"strings"` in both `acceptance/ac4_refusal_classification_test.go` and `acceptance/ac5_schema_failure_retry_test.go`, changed all `feedAll` calls over stream strings to `feedAll(t, "claude-cli", strings.Split(<stream>, "\n")...)` while leaving `FinalAnswer(<stream>)` on the raw multi-line string, and verified line-by-line parsing at runtime via a scratch `./zn tmp new` probe and E5 update; consequences: none (`modelstep_test.go` remains untouched and every stream line decodes individually as JSON).
