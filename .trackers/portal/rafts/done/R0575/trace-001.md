# Trace: R0575

Commit: b52c42389a6be75a4fc4903444dc18faed2cd00a

## Claims

| claim | design | test | code |
|---|---|---|---|
| c0829:P1: Allow push to main and workflow_dispatch in .github/workflows/deploy.yml so main deploys Pickman (Beta) instead of always skipping | .trackers/portal/issues/active/c0829/c0829.md:39 | .trackers/portal/issues/active/c0829/check.sh:12 | .github/workflows/deploy.yml:17 |
| c0829:AC1: deploy.yml allows push to refs/heads/main, workflow_dispatch, and ready same-repo PRs while blocking drafts, forks, non-main pushes, and pull_request_target, and keeps PR comment gating and workflow invariants intact | .trackers/portal/issues/active/c0829/c0829.md:40 | .trackers/portal/issues/active/c0829/check.sh:12 | .github/workflows/deploy.yml:17 |
| c0829:AC2: SETUP.md Beta publishing section documents that main pushes and manual dispatches publish alongside ready same-repo PRs instead of skipping | .trackers/portal/issues/active/c0829/c0829.md:50 | .trackers/portal/issues/active/c0829/check.sh:14 | .github/workflows/deploy.yml:17 |
| c0829:AC3: deploy-area promoted specs pass from their homes (including narrowed z-nile/tests/acceptance/c0172/deploy.spec.luau) | .trackers/portal/issues/active/c0829/c0829.md:55 | .trackers/portal/issues/active/c0829/check.sh:23 | .github/workflows/deploy.yml:17 |
| c0829:AC4: none | .trackers/portal/issues/active/c0829/c0829.md:160 | .trackers/portal/issues/active/c0829/check.sh:12 | .github/workflows/deploy.yml:17 |
| c0829:AC5: OC1 (optional, post-merge): Trigger `workflow_dispatch` on `.github/workflows/deploy.yml` in GitHub Actions (or push a non-tracker change to `main`) and confirm the `deploy` job runs instead of skipping, publishes Pickman (Beta), and skips the PR comment step. | .trackers/portal/issues/active/c0829/c0829.md:164 | .trackers/portal/issues/active/c0829/check.sh:12 | .github/workflows/deploy.yml:17 |

## Source files

| file | claims |
|---|---|
| .github/workflows/deploy.yml | c0829:P1, c0829:AC1, c0829:AC2, c0829:AC3, c0829:AC4, c0829:AC5 |
