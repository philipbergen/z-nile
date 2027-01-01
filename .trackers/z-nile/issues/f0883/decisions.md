# decisions

## D1 | design | 2027-01-01 | Orthogonal leadtime.DecomposeWaits API
- Trigger: choice
- Choice: Add pure BlockedSpans/DecomposeWaits/SummarizeWaits in internal/leadtime/waits.go instead of expanding leadtime.Buckets
- Alternatives: Mutate leadtime.Buckets from 6 to 8 elements and file an override chore for f0532
- Pros: Preserves f0532 promoted [6]int64 contract and zn metrics with Overrides: none, keeps active-over-blocked precedence and unknown-dep honesty
- Cons: Adds a second pure summary type alongside leadtime.Split/Summary
- Ref: none

## D2 | design | 2027-01-01 | Single settings.toml reader with pure stats.Targets mirror
- Trigger: choice
- Choice: Extend host.ParseSettings with comparable TargetsConfig and mirror pure stats.Targets in internal/stats/targets.go
- Alternatives: Add a separate TOML parser for [targets] or import internal/host from internal/stats
- Pros: Keeps one reader per format (zz-arch Rule 5), preserves SettingsFile struct equality in setup_test.go, and keeps internal/stats free of os/os/exec (f0446 stats_hygiene_test.go)
- Cons: Thin struct conversion between host.TargetsConfig and stats.Targets in cmd/stats and cmd/report
- Ref: none
