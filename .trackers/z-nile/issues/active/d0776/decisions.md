# decisions

## D1 | implementation | 2026-12-25 | Seed tributaries.toml in budget_test.go fixture
- Trigger: choice
- Choice: Add .trackers/z-nile/tributaries.toml defining pipeline in TestAC2AC3EndToEndWithValidRFC3339
- Alternatives: A: Add tributaries.toml to budget_test.go fixture; B: Exempt pipeline or empty-list cases in ready.go
- Pros: Keeps ready tributary validation strictly aligned with audit.RunTributaries with no special cases
- Cons: Touches one test file outside d0776's initial Touched modules list
- Ref: none
