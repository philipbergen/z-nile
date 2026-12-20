# Design refute 002

- F1: fixed: Extracted `runMain(m *testing.M) int` from `TestMain` in `.trackers/z-nile/issues/f0598/acceptance/wait_test.go` so `defer os.RemoveAll(tmp)` executes on every return path (including missing `goDir` and `go build` failure) before `TestMain` calls `os.Exit(code)`; consequences: zero `f0598-zn-*` temp binary directories leak in `$TMPDIR`.
