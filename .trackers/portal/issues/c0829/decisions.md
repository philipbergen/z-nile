# decisions

## D1 | design | 2026-12-28 | Guard push with github.ref == 'refs/heads/main' while leaving workflow_dispatch unrestricted
- Trigger: choice
- Choice: Allow (push && refs/heads/main) || workflow_dispatch || (ready same-repo PR)
- Alternatives: A) Allow bare event_name == 'push' without ref check; B) Also restrict workflow_dispatch to refs/heads/main; C) Guard push with refs/heads/main and allow workflow_dispatch on any ref
- Pros: Defense-in-depth on push matches on.push.branches; matches capture wording for workflow_dispatch; prevents non-main pushes if trigger config changes later
- Cons: Manual dispatch from a non-main branch could publish Beta if triggered by a collaborator
- Ref: none

## D2 | design | 2026-12-28 | Narrow z-nile/tests/acceptance/c0172/deploy.spec.luau in this chore
- Trigger: choice
- Choice: Override and narrow lines 97-103 of c0172/deploy.spec.luau inside c0829
- Alternatives: A) Narrow in this chore (c0829) with Overrides entry; B) Split into a separate z-nile chore ticket before c0829
- Pros: Follows z-design override rule for chores (a chore changes overridden promoted specs in its own raft); avoids keeping main broken or creating unnecessary sequencing
- Cons: c0829 (a portal chore) touches one promoted spec under z-nile/tests/acceptance/ (same precedent as c0210)
- Ref: none
