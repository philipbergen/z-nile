package deliveryutil

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/explain"
	"znile/internal/cmd/guardutil"
	"znile/internal/decisions"
	"znile/internal/explainer"
	"znile/internal/store"
)

// DesignCapVerificationReady reports whether item at itemRoot passes check-design, check.sh lint,
// explainer validation (when explainer.html exists), and decisions.md validation (when decisions.md exists).
// Any error fails closed by returning false.
func DesignCapVerificationReady(ctx context.Context, env guardutil.Env, itemRoot string, tracker *store.Tracker, item *store.Item) bool {
	if item == nil || tracker == nil || item.Kind != store.KindIssue {
		return false
	}
	env = env.Normalized()
	if itemRoot == "" {
		itemRoot = env.RepoRoot
	}
	refusal, err := checkdesign.RefusalAt(ctx, env, itemRoot, item)
	if err != nil || refusal != "" {
		return false
	}
	target := CheckLintTarget{Dir: item.Dir, ID: item.ID, Kind: item.Kind, State: item.State}
	var lintProbs []string
	if itemRoot != env.RepoRoot && guardutil.IsFile(filepath.Join(itemRoot, filepath.FromSlash(item.Dir), "check.sh")) {
		lintProbs, err = LintStagedCheck(env.RepoRoot, itemRoot, target)
	} else {
		lintProbs, err = LintCheckItem(env.RepoRoot, target, nil)
	}
	if err != nil || len(lintProbs) > 0 {
		return false
	}
	explainerPath := filepath.Join(itemRoot, filepath.FromSlash(explainer.PagePath(item.Dir)))
	if _, statErr := os.Stat(explainerPath); statErr == nil {
		_, _, probs, expErr := explain.CheckItem(itemRoot, tracker, *item)
		if expErr != nil || len(probs) > 0 {
			return false
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return false
	}
	decisionsPath := filepath.Join(itemRoot, filepath.FromSlash(item.Dir), decisions.FileName)
	if raw, readErr := os.ReadFile(decisionsPath); readErr == nil {
		if _, probs := decisions.Parse(string(raw)); len(probs) > 0 {
			return false
		}
	} else if !errors.Is(readErr, os.ErrNotExist) {
		return false
	}
	return true
}
