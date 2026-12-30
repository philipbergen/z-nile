# decisions

## D1 | design | 2026-12-30 | Active-only layerBuilt with (prevSHA, brSHA) cache instead of background worker
- Trigger: choice
- Choice: Filter layerBuilt evaluation to active rafts (Kind==raft && Where==active) and cache bool results keyed by (prevSHA, brSHA) inside Index (bounded to 4096 entries), keeping ReadLayerBranchesFast for all Links.Branch.
- Alternatives: Move the 423-branch git log loop onto an owned background goroutine like d0848; or drop Links.Branch for non-active rafts as well.
- Pros: Cuts cold-start git log calls by ~100x (423 -> 4) and unrelated RefsSig updates to 0 subprocesses with zero new goroutines, zero lock-order changes, and preserves Links.Branch for historical items.
- Cons: Cold start and origin/main advances still run one git log per active pos==1 layer synchronously under idx.mu (~25 ms each).
- Ref: G1

## D2 | design | 2026-12-30 | Key cache and invoke git log by immutable commit SHAs
- Trigger: assumption
- Choice: Add ReadLayerBranchRefsFast (loose-over-packed, local-over-origin) and pass prevSHA..ent.sha directly to idx.runGit, never caching errors or empty SHAs.
- Alternatives: Keep passing branch names prev..ent.br to git log while keying the cache by resolved SHAs.
- Pros: Prevents TOCTOU cache poisoning if a ref moves between resolution and git log, fixes loose-over-packed updates of the same branch name, and exposes layer git log calls to OnGitExec.
- Cons: Adds one small exported type LayerBranchRef and helper ReadLayerBranchRefsFast in refs.go.
- Ref: none
