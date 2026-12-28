# decisions

## D1 | design | 2026-12-28 | Verify issue reviews via measure.tsv issue ID plus fail-closed state.json and filed.log fallback
- Trigger: choice
- Choice: Check measure.tsv by issue ID first, then fall back to <main>/.cache/dispatch/<issue>/state.json (step=zz-review, reviewMode=code, outcome=ok, model!=empty) paired with filed.log matching issues/(active/)?<issue>/<stem>.md
- Alternatives: A) measure.tsv issue ID only; B) state.json only; C) measure.tsv issue ID plus fail-closed state.json+filed.log fallback
- Pros: Fixes the live R0513/f0563 measure.tsv mismatch, satisfies the captured Solution wording for .cache/dispatch/<issue>/state.json, and prevents a stale state.json from authorizing an un-dispatched review stem
- Cons: Reads two small local files when measure.tsv has no matching row
- Ref: none

## D2 | design | 2026-12-28 | Resolve dispatch dir via git-common-dir and spendutil.DispatchHomeAt without new .cache literal
- Trigger: assumption
- Choice: Reuse spendutil.DispatchHomeAt(mainDir) after git rev-parse --git-common-dir and keep bufPath line verbatim in modelguard.go
- Alternatives: A) literal filepath.Join(mainDir, .cache, dispatch, issue) and edit cachepaths.luau; B) spendutil.DispatchHomeAt(mainDir) with no cachepaths.luau edit
- Pros: Works from linked worktrees, reuses existing single-source dispatch path helper, and avoids touching cachepaths.luau
- Cons: Requires os.Lstat checks on filepath.Dir(dispatchHome), dispatchHome, dispatchDir, state.json, and filed.log
- Ref: none
