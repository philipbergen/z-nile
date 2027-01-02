# decisions

## D1 | design | 2026-12-28 | Commit blocked/resolve directly to origin/main
- Trigger: choice
- Choice: Commit status: blocked-..., blocked:, escalation.md, ## Resolution, Decided/Scope lines, and provenance unblocked rows atomically to origin/main via publish.GuardOptions.Escalation; leave refs/zn/state/status unchanged (EffectiveStatusOverlay drops stale overlays when doc blob SHA changes).
- Alternatives: Keep blocked on refs/zn/state/status bus; write escalation.md to local .cache only
- Pros: Cross-host atomic visibility; survives host loss; matches close/stop; zero statebus churn for claims
- Cons: Requires one origin/main publish commit per block or resolve and a dedicated publish guard mode
- Ref: none

## D2 | design | 2026-12-28 | Own escalation.md FileName in internal/escalation with handoff integration
- Trigger: choice
- Choice: Create pure internal/escalation owning FileName = "escalation.md" and delegating raft four-part validation/rendering to internal/handoff; other packages import escalation.FileName.
- Alternatives: Scatter "escalation.md" string literals across command packages; skip f0627 handoff parts in escalation notes
- Pros: Satisfies f0627 WriterProblems by construction; single closed reason/decision list and PlanOf transition table
- Cons: Other packages import internal/escalation instead of defining a local constant
- Ref: none

## D3 | design | 2026-12-28 | Put CLI commands in internal/cmd/escalation
- Trigger: choice
- Choice: Place RunBlock, RunResolve, and RunRulings in z-nile/go/internal/cmd/escalation instead of internal/cmd/rulings.
- Alternatives: Extend existing internal/cmd/rulings package
- Pros: Avoids colliding with existing approval/rework rulings reader package; isolates publish builders BlockEdits and ResolveEdits
- Cons: Adds one small command package
- Ref: none

## D4 | design | 2026-12-28 | Scope guess-mode vs dispatch blocking and preserve c0256 item questions path
- Trigger: guess
- Choice: Keep f0399 guess mode in z-work (needs-decision and review-exhausted fire under zn dispatch, or for scope/credentials) and keep c0256's non-blocked item questions.md exchange path beside escalation.md.
- Alternatives: Block on every ambiguity even in guess mode; delete c0256 item questions.md path
- Pros: Honors owner rulings W1 F2(a) and F4(a); keeps c0256 and f0399 specs green
- Cons: Two mechanisms exist side by side (capture/c0256 questions.md and item block escalation.md)
- Ref: G5

## D5 | design | 2026-12-28 | Align skill/prompt doc assertions with c0485 zn convention
- Trigger: assumption
- Choice: Check zn block/resolve/rulings/done in skills and templates/prompt.md (matching c0485), keep ./zn in README.md and keep zz-execute's f0627 handoff phrasing ("Until c0250 lands") untouched.
- Alternatives: Force ./zn in skills (fighting c0485); rewrite f0627's Handoff note phrasing (adding another override)
- Pros: Stays consistent with c0485 and avoids an unnecessary f0627/docs_test.go override
- Cons: Skills say zn while README.md and CLI error text still say ./zn
- Ref: none
