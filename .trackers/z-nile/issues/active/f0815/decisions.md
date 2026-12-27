# decisions

## D1 | design | 2026-12-27 | Use quoted YYYY-MM-DD strings for tributary deadlines
- Trigger: choice
- Choice: Store deadline as a quoted ISO calendar date string (YYYY-MM-DD) validated with time.Parse
- Alternatives: Bare TOML local date literal; Unix epoch integer
- Pros: Matches internal/tomlx (which does not parse bare TOML dates) and matches created: YYYY-MM-DD across tracker docs and JSON APIs
- Cons: Requires quotes in tributaries.toml
- Ref: none

## D2 | design | 2026-12-27 | Share pure ownership validators in internal/trackerfmt and parse TOML via tomlx in trackerindex
- Trigger: choice
- Choice: Place ValidateISODate, ValidatePOC, ValidateAssignees, SanitizeAssignees, and ParseAssignees in internal/trackerfmt/ownership.go and switch trackerindex/parse.go to tomlx.Parse
- Alternatives: Duplicate helpers in query, trackerindex, and web; move ParseTributaries out of cmd/query
- Pros: Single source of validation truth, zero internal/cmd imports from leaf packages, supports multi-line TOML arrays in trackerindex without churning query.ParseTributaries callers
- Cons: Adds one small shared file and switches trackerindex/parse.go from line splitting to tomlx.Parse
- Ref: none

## D3 | design | 2026-12-27 | Omit empty ownership fields on JSON APIs and sanitize defensively in read-only readers
- Trigger: choice
- Choice: Add deadline, poc, and assignees with json omitempty and drop only invalid optional fields while incrementing dropped in web/trackerindex
- Alternatives: Always emit null/empty fields; fail entire /api/themes or /api/units payload on bad optional fields
- Pros: Zero wire growth when unused, keeps existing exact-key web tests green, and keeps live dashboard available while zn audit fails closed
- Cons: Consumers must treat missing optional keys as unset
- Ref: none

## D4 | implementation | 2026-12-27 | Check control chars before trimming assignees
- Trigger: choice
- Choice: Call hasControlChar(raw) before strings.TrimSpace(raw) in ValidateAssignees and SanitizeAssignees
- Alternatives: TrimSpace first then check control chars
- Pros: Rejects/drops trailing newlines and tabs instead of silently stripping them
- Cons: Slightly stricter than post-trim check; spaces are still trimmed
- Ref: none
