# Idea review 001

## Findings

- F1: Problem bullet 1 ("excessive CPU and memory consumption") gives no measurable threshold or named process, so a reader cannot objectively verify whether it is true or false.
- F2: Problem bullet 4 and Solution bullet 4 refer to "stale scratch worktrees" without defining what makes a scratch worktree stale, leaving no testable criterion for which worktrees pruning must remove.
- F3: The solution bundles five distinct mechanisms (editor exclusions, macOS Spotlight/Time Machine exclusions, test temp cleanup, expanded worktree pruning, and configurable scratch-volume redirection) rather than the smallest fix; in particular, adding a configurable scratch-volume redirection layer is not shown to be necessary alongside cleanup and pruning.
- F4: Non-goal 1 ("Unmerged worktrees or worktrees with uncommitted or unpushed changes are never deleted") is a safety invariant of pruning rather than a scope fence, while plausible scope edges—such as provisioning or mounting the fsevents-disabled volume, or which editors are in scope—remain unfenced.

## Verdict

revise
