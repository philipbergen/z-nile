# Review 003: f0598 (design mode)
Inputs: stage `.cache/plumbing/f0598` (base `bb37a8c20527`), `.trackers/z-nile/issues/f0598/{design-review-002.md,design-refute-002.md,harvest.md,acceptance/wait_test.go}`

Round 2 fix verified: F1 (`TestMain` now delegates to `runMain(m *testing.M) int` in `.trackers/z-nile/issues/f0598/acceptance/wait_test.go:27-70`, so `defer os.RemoveAll(tmp)` runs on every error and normal return path before `os.Exit`; verified via `gofmt -d`, `go vet`, compilation, and `go test -count=1 -run '^$'` under `z-nile/lib/fence.sh` + `pickman_signal_jail` as well as an isolated `TMPDIR` on both normal and `F0598_GO_DIR`-missing error paths with zero leaked `f0598-zn-*` directories; `harvest.md` records `design-review-002 F1 (erred zz-review)` matching round 2's attribution). No findings remain.

Verdict: approve
