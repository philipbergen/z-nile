# decisions

## D1 | design | 2026-12-29 | In-place syscall.Exec vs spawn-and-exit on binary replacement
- Trigger: choice
- Choice: Drain requests/pool/state and call syscall.Exec into the replaced binary in the same PID.
- Alternatives: Spawn a detached Setsid child and exit the old PID; or keep stop() and rely on manual zn app / CLI autostart.
- Pros: Keeps the same PID for supervisors and test cleanup, avoids orphan daemons, matches the user request, and keeps the lock continuously held.
- Cons: Updates TestBinaryReplacedExits in znlive_test.go and requires POSIX FD inheritance helpers in reexec.go.
- Ref: none

## D2 | design | 2026-12-29 | Inherited flock and dup'd loopback HTTP listener FDs across exec
- Trigger: choice
- Choice: Carry both the flock FD and a F_DUPFD_CLOEXEC copy of the loopback HTTP listener FD across syscall.Exec, with --http --port <port> / http.last fallback.
- Alternatives: Close both FDs and re-open/rebind via http.last after exec.
- Pros: Zero lock-takeover race with concurrent client autostart and zero port-loss or connection-refused gap for browser reconnects.
- Cons: Adds ~80 lines of stdlib fcntl/FileListener validation and requires immediate unset + FD_CLOEXEC restoration on startup.
- Ref: none

## D3 | design | 2026-12-29 | SSE hello.build reload signal without persisting owner tokens
- Trigger: choice
- Choice: Include web.BuildID in the initial /api/events hello event and have live.js call location.reload() once when a subsequent hello reports a different non-empty build.
- Alternatives: Poll /api/state for a new build field; or persist/carry owner tokens across restart.
- Pros: Reuses the existing hello event and BuildID, zero extra polling, handles read-only tabs cleanly, and leaves owner-token security unchanged.
- Cons: Owner tabs must re-authenticate with zn app --owner after a daemon binary rebuild.
- Ref: none

## D4 | design | 2026-12-29 | Risk level set to normal
- Trigger: guess
- Choice: Keep risk: normal (0 separate design-review rounds; judged at final review).
- Alternatives: Raise to risk: risky for mandatory pre-build design review; or lower to risk: easy.
- Pros: Right-sized for a focused livecmd/web/live.js change with full Go acceptance specs and E1 spike verified.
- Cons: Relies on the raft's final review rather than an extra pre-build design review round.
- Ref: G1
