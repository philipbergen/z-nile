package audit

import (
	"context"
	"fmt"

	"znile/internal/cmd/conflicts"
)

// RunConflicts reports whole merge-conflict markers under registered project roots and skills folders.
func RunConflicts(ctx context.Context, root string, env []string) []Problem {
	if conflicts.OutsideRepo(root, env) {
		return nil
	}
	folders, err := conflicts.Folders(root)
	if err != nil {
		// RunAudit already reports the registry error; do not duplicate it or widen the scan.
		return nil
	}
	hits, err := conflicts.Marked(ctx, root, env, folders)
	if err != nil {
		return []Problem{{
			Level:   "error",
			Code:    "conflict-markers",
			Path:    ".",
			Message: err.Error(),
		}}
	}
	problems := make([]Problem, 0, len(hits))
	for _, h := range hits {
		problems = append(problems, Problem{
			Level:   "error",
			Code:    "conflict-markers",
			Path:    h.Path,
			Message: fmt.Sprintf("merge conflict markers starting at line %d: %s", h.Line, conflicts.Recovery),
		})
	}
	return problems
}
