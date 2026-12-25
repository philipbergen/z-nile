# decisions

## D1 | design | 2026-12-25 | Encode Claude project dir inline matching guardutil_test.go
- Trigger: choice
- Choice: Use strings.NewReplacer("/", "-", ".", "-").Replace(strings.TrimRight(f.wtDir, "/")) directly in spend_test.go:322 and keep risk: normal with a Go acceptance test.
- Alternatives: Export claudeProjectDir from guardutil for tests, or mark risk: easy with a .spec.luau short note.
- Pros: Matches guardutil_test.go:521 with zero production API changes, keeps production code untouched per Non-goals, and satisfies z-nile Go acceptance test policy without being blocked by EasyNote requiring .spec.luau.
- Cons: Two-line duplication of the replacer rule across guardutil_test.go and spend_test.go; normal risk takes one final review round instead of light path.
- Ref: none
