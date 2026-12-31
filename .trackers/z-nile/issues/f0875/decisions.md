# decisions

## D1 | design | 2026-12-31 | Break leadfacts->cmd/dispatch->cmd/stats cycle
- Trigger: choice
- Choice: Move read-only attempt-log helpers to internal/dispatch/times.go with thin re-exports in cmd/dispatch/times.go
- Alternatives: Duplicate attempt-log parsing inside cmd/stats; split Collect into two packages
- Pros: Keeps one reader per format (zz-arch Rule 5) and preserves all existing cmd/dispatch callers and f0532 tests
- Cons: Touches two small dispatch files in addition to leadfacts
- Ref: none

## D2 | design | 2026-12-31 | Trigger RefreshFacts from znlive without daemon->cmd import
- Trigger: choice
- Choice: Add Options.RefreshStats callback wired in cmd/zn/main.go:liveOpts and invoked by busSyncer on mainSHA advance
- Alternatives: Import cmd/stats from livecmd (blocked by modtest/twins_test.go); spawn zn subprocess on every main advance
- Pros: Preserves modtest/twins_test.go daemon boundary and avoids subprocess overhead while remaining directly testable
- Cons: Adds one optional function field to livecmd.Options
- Ref: none
