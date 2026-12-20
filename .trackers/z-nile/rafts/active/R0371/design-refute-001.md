# Design refute 001: R0371

- F1: fixed — rewrote `## Order & dependencies` in `R0371.md` so `f0714` and `f0715` each appear exactly once in execution order and removed all references to non-member `c0716` from that section (the external-dependency note remains under `## Risks & rollback`).
- F2: fixed — added `acceptance/rc1-cluster-approval.spec.luau` and `RC1` to `R0371/check.sh` (and documented it in `R0371.md` `## Exit criteria`) testing that an unapproved coupled `[pre-code, post-code]` pair emits `rafting` in `work next` (bypassing per-member `isApprovalBlock`) and refuses `ready` with collapsed raft-level approval once rafted.
