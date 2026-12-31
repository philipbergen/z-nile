# decisions

## D1 | design | 2026-12-30 | Scope cache to StartSession instead of global process map
- Trigger: choice
- Choice: Cache canonicalDir and openNative on gitx.StartSession's *session context, leaving no-session callers (znlive, standalone tests) uncached.
- Alternatives: Global process-wide map with stat polling on every hit; or caching only inside gitx.Reader.
- Pros: Zero stale state across requests in znlive or daemon processes; zero extra stat polling on repeat CLI session hits; preserves existing no-session exported signatures.
- Cons: Adds *WithContext variants alongside existing exported helpers and requires CLI callers (cli.GitRun, gitx.RunEnv) to pass ctx.
- Ref: none

## D2 | design | 2026-12-30 | Cache mutex-guarded sessionRepo with LRU cap and clone metadata for Reader
- Trigger: choice
- Choice: Store mutex-guarded *sessionRepo entries (LRU cap 64) on *session for NativeWithContext/FetchAnswerWithContext, while Reader.nativeRepoLocked clones only immutable discovery metadata.
- Alternatives: Cache only immutable discovery metadata (re-opening packed-refs and pack-*.idx on every NativeWithContext call); or share *nativeRepo pointer directly with Reader.
- Pros: Race-free reuse of packedRefs, alternates, replace, and packFiles across repeat session calls; LRU cap and close on eviction/InvalidateSession/end() prevent FD leaks; Reader preserves c0858 idle-release and stamp checks.
- Cons: Slightly more lifecycle code (per-entry mutex, generation counter, LRU list) than an immutable metadata map.
- Ref: none

## D3 | design | 2026-12-30 | Fail-closed read-only git allowlist for session invalidation
- Trigger: choice
- Choice: Invalidate the session cache after any RunEnv or cli.GitRun command where IsReadOnlyGitArgs(args) is false, plus on NativeWriteWithContext and Reader stamp mismatch.
- Alternatives: Blocklist of known mutating git subcommands (fetch, push, config write, update-ref, etc.).
- Pros: Unknown or unusual git commands always fail closed and invalidate the cache (zz-arch rule 7).
- Cons: An uncommon read-only command not listed in the allowlist triggers one extra cache refill.
- Ref: none

## D4 | design | 2026-12-30 | Replace redundant gitx.Ask with RecallWithContext in cli.GitRun
- Trigger: choice
- Choice: Call gitx.RecallWithContext directly at cli.GitRun line 90 after NativeWithContext and ReadAnswer decline.
- Alternatives: Keep calling gitx.Ask (which calls gitx.Native a second time after it just returned ok=false).
- Pros: Removes a guaranteed duplicate canonicalDir and openNative lookup on every non-native git command.
- Cons: None; behavior is identical.
- Ref: none

## D5 | implementation | 2026-12-30 | Cache LookGitInEnv and GIT_CEILING_DIRECTORIES resolution per session
- Trigger: choice
- Choice: Add sessionLookGit (s.gits) and ceilingOfCtx (routing GIT_CEILING_DIRECTORIES through sessionCanonicalDir), both cleared on InvalidateSession and end(), and defer cli.GitRun's LookGitInEnv past native fast paths.
- Alternatives: Keep LookGitInEnv and ceilingOf EvalSymlinks uncached on every session hit; or cache them globally across processes.
- Pros: Eliminates ~286 allocs/run from GIT_CEILING_DIRECTORIES EvalSymlinks and ~360 allocs/run from PATH os.Stat inside fenced/CLI runs while keeping session scoping and fail-closed invalidation (E3).
- Cons: Adds one small map (s.gits) cleared alongside s.dirs on InvalidateSession and end().
- Ref: none
