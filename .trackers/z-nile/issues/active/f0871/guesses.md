# guesses
- G1 (design, 2026-12-31): risk of f0871 Chose: risky Why: changes trackerindex concurrency model to lock-free SWR snapPtr with coalesced background rebuilds
- G2 (build, 2027-01-01): acceptance/f0871_test.go fixture wrote stats-views.json as a bare JSON array instead of versioned SavedViewsDoc Chose: Wrap fixture stats-views.json in {"version":1,"views":[...]} in acceptance/f0871_test.go Why: stats.ParseViews requires version: 1 SavedViewsDoc; minimal fixture adaptation preserves AC4 invariant without weakening production schema validation
