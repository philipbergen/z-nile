package stats

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/stateutil"
	"znile/internal/fsx"
	st "znile/internal/stats"
)

const maxViewsFileBytes = 256 << 10

// RefreshFacts collects current stats facts, writes <liveDir>/stats.json atomically, and pokes the live daemon.
func RefreshFacts(ctx context.Context, e guardutil.Env) (st.StatsFacts, error) {
	liveDir := livefacts.LiveDir(e.RepoRoot, e.Environ)
	if liveDir == "" {
		return st.StatsFacts{}, nil
	}
	facts, err := Collect(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return st.StatsFacts{}, err
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return st.StatsFacts{}, err
	}
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		return st.StatsFacts{}, err
	}
	target := filepath.Join(liveDir, "stats.json")
	if err := fsx.ReplaceFile(target, raw, 0o644); err != nil {
		return st.StatsFacts{}, err
	}
	stateutil.LiveFactsPoke(ctx, e, "stats")
	return facts, nil
}

// LoadViews reads saved views from <liveDir>/stats-views.json, returning an empty slice when absent.
func LoadViews(root string, env []string) ([]st.SavedView, error) {
	liveDir := livefacts.LiveDir(root, env)
	if liveDir == "" {
		return []st.SavedView{}, nil
	}
	path := filepath.Join(liveDir, "stats-views.json")
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		if os.IsNotExist(err) {
			return []st.SavedView{}, nil
		}
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxViewsFileBytes {
		return nil, os.ErrInvalid
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxViewsFileBytes+1))
	if err != nil || len(raw) > maxViewsFileBytes {
		return nil, os.ErrInvalid
	}
	return st.ParseViews(raw)
}

// SaveViews atomically writes validated saved views to <liveDir>/stats-views.json and pokes the live daemon.
func SaveViews(ctx context.Context, e guardutil.Env, views []st.SavedView) error {
	liveDir := livefacts.LiveDir(e.RepoRoot, e.Environ)
	if liveDir == "" {
		return nil
	}
	raw, err := st.RenderViews(views)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(liveDir, 0o755); err != nil {
		return err
	}
	target := filepath.Join(liveDir, "stats-views.json")
	if err := fsx.ReplaceFile(target, raw, 0o644); err != nil {
		return err
	}
	stateutil.LiveFactsPoke(ctx, e, "stats-views")
	return nil
}
