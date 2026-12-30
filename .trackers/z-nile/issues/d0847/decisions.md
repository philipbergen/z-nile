# decisions

## D1 | design | 2026-12-30 | Fix canonical checkout detection in IsDefaultDir instead of forwarding ZN_LIVE_ROOT
- Trigger: choice
- Choice: Keep where.MainCheckout strictly refusing .cache/.git and extend where.IsDefaultDir to probe filepath.Dir(filepath.Dir(realDir)) only when MainCheckout(parent) fails and realDir ends in /.cache/live.
- Alternatives: Forward ZN_LIVE_ROOT in where.DaemonEnv; relax MainCheckout to skip .cache/.git sentinels.
- Pros: Preserves MainCheckout and fence-sentinel isolation, keeps autostarted daemons decoupled from caller env, and fixes all IsDefaultDir callers at once.
- Cons: Adds one extra Lstat when both cwd and parent fail and dir ends in /.cache/live.
- Ref: none

## D2 | design | 2026-12-30 | Validate explicit --page against caller CWD before autostart and explain empty canonicalRepo
- Trigger: choice
- Choice: Add checkOwnerCanonicalPage in livecmd/client.go returning ExitUsage before daemon startup, and report missing canonical repo with zn live shutdown in appd.handleApp.
- Alternatives: Only check on the daemon side; leave the worktree/custom-page error message unchanged.
- Pros: Avoids waking or creating state for invalid --page calls and gives actionable recovery instructions for stale daemons without canonicalRepo.
- Cons: Duplicates the canonical-page comparison rule on client and daemon (daemon stays authoritative).
- Ref: none
