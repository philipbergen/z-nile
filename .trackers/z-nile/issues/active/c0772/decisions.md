# decisions

## D1 | design | 2026-12-25 | Pure line-scanning check with quote-aware comment stripping
- Trigger: choice
- Choice: Use stdlib RE2 regexes plus a small quote-aware stripShellComment helper inside checkdesign.Problems
- Alternatives: Full bash AST parser; naive file-wide regex without comment stripping
- Pros: Zero new deps, matches checkA-checkD, linear time, avoids false positives on comments and preserves # inside quotes and ${var#^}
- Cons: Targets single-line grep idioms rather than multi-line bash AST constructs
- Ref: none

## D2 | design | 2026-12-25 | Scope stripped-variable tracking per shell function
- Trigger: choice
- Choice: Reset stripped-variable set on shell function start and column-0 closing brace
- Alternatives: File-wide stripped-variable set across all helpers
- Pros: Prevents an earlier helper stripping want from masking a later helper that forgets to strip want
- Cons: Does not assume callers pre-strip variables passed into another helper
- Ref: none
