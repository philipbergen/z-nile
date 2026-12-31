# decisions

## D1 | design | 2026-12-31 | Raise risk from easy to normal to use Go acceptance tests
- Trigger: choice
- Choice: Raise risk from easy to normal (keeping approval auto under pre_code_approval = off and 0 design-review rounds per c0666) so d0881 uses sequestered Go acceptance tests instead of a .spec.luau file.
- Alternatives: Keep risk: easy with a .spec.luau wrapper satisfying deliveryutil.EasyNote; change deliveryutil.EasyNote inside d0881
- Pros: Follows c0720 and taste.md (Go for z-nile tooling, no new Luau acceptance specs for Go defects); keeps d0881 minimal without modifying deliveryutil.
- Cons: Moves d0881 off the easy short-note path (still auto-approved and 0 design-review rounds because type is defect and risk is normal).
- Ref: none

## D2 | design | 2026-12-31 | Default GIT_OPTIONAL_LOCKS=0 in trackerindex and pass --no-optional-locks before status
- Trigger: choice
- Choice: Add readOnlyGitEnv(env) inside internal/trackerindex/index.go (called via idx.gitEnv() for read-only git calls) to default GIT_OPTIONAL_LOCKS=0 when unset, and pass --no-optional-locks before status in both evalWorktreeStaged and cmd/worktree/worktree.go runWorktree.
- Alternatives: Set GIT_OPTIONAL_LOCKS=0 only in livecmd/serve.go; pass --no-optional-locks across all 20+ foreground status callers in z-nile/go
- Pros: Protects znlive (Env: nil), direct &Index callers in tests, and callers explicitly setting GIT_OPTIONAL_LOCKS=1, while keeping the diff strictly scoped to trackerindex and zn worktree.
- Cons: Does not add --no-optional-locks to unrelated foreground CLI callers outside trackerindex and cmd/worktree.
- Ref: none
