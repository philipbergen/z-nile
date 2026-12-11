package deliveryutil

import (
	"context"
	"strings"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/store"
)

// MainCheckoutGuards delegates to stateutil.MainCheckoutGuards enforcing main checkout, publishing, branch main, and clean tree.
func MainCheckoutGuards(ctx context.Context, env guardutil.Env, name string) error {
	return stateutil.MainCheckoutGuards(ctx, env, name)
}

// ItemDirOf extracts the repo-relative tracker item directory owning path under roots, or ("", false).
func ItemDirOf(p string, roots []string) (string, bool) {
	top := ""
	rest := ""
	for _, r := range roots {
		if strings.HasPrefix(p, r+"/") {
			top = r
			rest = p[len(r)+1:]
			break
		}
	}
	if top == "" {
		return "", false
	}
	var kind, tail string
	switch {
	case strings.HasPrefix(rest, "issues/"):
		kind = "issues"
		tail = strings.TrimPrefix(rest, "issues/")
	case strings.HasPrefix(rest, "rafts/"):
		kind = "rafts"
		tail = strings.TrimPrefix(rest, "rafts/")
	default:
		return "", false
	}
	parts := strings.Split(tail, "/")
	if len(parts) < 2 {
		return "", false
	}
	a, b := parts[0], parts[1]
	id, state := a, ""
	if a == "active" || a == "done" {
		if len(parts) < 3 {
			return "", false
		}
		id, state = b, a+"/"
	}
	if kind == "rafts" {
		if !store.IsRaftID(id) {
			return "", false
		}
	} else {
		if !store.IsIssueID(id) {
			return "", false
		}
	}
	return top + "/" + kind + "/" + state + id, true
}

// SweepStale delegates to stateutil.SweepStale to remove leftover ignored files and empty item folders after fast-forwarding.
func SweepStale(ctx context.Context, env guardutil.Env, root, oldSHA, newSHA string) error {
	e := env.Normalized()
	return stateutil.SweepStale(ctx, root, e.Environ, e.Stderr, oldSHA, newSHA)
}

// PullMain delegates to stateutil.PullMain to fast-forward the main checkout and sweep stale item folders.
func PullMain(ctx context.Context, env guardutil.Env) (string, error) {
	return stateutil.PullMain(ctx, env)
}

// FreshStamp delegates to stateutil.FreshStamp to draw a state stamp unused on origin/main.
func FreshStamp(ctx context.Context, env guardutil.Env, state string) (string, error) {
	e := env.Normalized()
	return stateutil.FreshStamp(ctx, e.RepoRoot, e.Environ, state)
}

// ClaimStamp delegates to stateutil.ClaimStamp to draw an active claim stamp unused on origin/main.
func ClaimStamp(ctx context.Context, env guardutil.Env) (string, error) {
	e := env.Normalized()
	return stateutil.ClaimStamp(ctx, e.RepoRoot, e.Environ)
}
