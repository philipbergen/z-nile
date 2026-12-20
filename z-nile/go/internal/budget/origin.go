package budget

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"znile/internal/gitx"
	"znile/internal/statebus"
)

// ReadOriginConfig reads and strictly parses ref:z-nile/budgets.toml (never the working tree).
// A missing ref or missing file returns Config{Present: false}, nil.
func ReadOriginConfig(ctx context.Context, root string, environ []string, ref string) (Config, error) {
	if ref == "" {
		ref = "origin/main"
	}
	spec := ref + ":" + ConfigPath
	if r := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: root, Env: environ}); r != nil {
		obj, ok, err := r.Read(spec)
		if err != nil {
			return Config{}, cfgErr(0, "cannot read %s: %s", spec, err.Error())
		}
		if !ok {
			return Config{Present: false}, nil
		}
		return ParseConfig(string(obj.Data))
	}
	out, stderr, err := gitx.RunEnv(ctx, root, environ, nil, "show", spec)
	if err != nil {
		low := strings.ToLower(stderr)
		if strings.Contains(low, "does not exist") || strings.Contains(low, "exists on disk, but not in") ||
			strings.Contains(low, "invalid object name") || strings.Contains(low, "unknown revision") ||
			strings.Contains(low, "bad revision") || strings.Contains(low, "not a git repository") ||
			strings.Contains(low, "path '"+strings.ToLower(ConfigPath)+"'") {
			return Config{Present: false}, nil
		}
		return Config{}, cfgErr(0, "cannot read %s: %s", spec, strings.TrimSpace(stderr))
	}
	return ParseConfig(out)
}

func envLookup(environ []string, name string) string {
	for _, kv := range environ {
		if v, ok := strings.CutPrefix(kv, name+"="); ok {
			return v
		}
	}
	return ""
}

func defaultBus(root string, environ []string) *statebus.Bus {
	return &statebus.Bus{
		RepoRoot:    root,
		Remote:      "origin",
		Env:         environ,
		BrokerDir:   envLookup(environ, "ZN_PUBLISH_BROKER"),
		BrokerToken: envLookup(environ, "ZN_PUBLISH_TOKEN"),
	}
}

func hasOriginRemote(ctx context.Context, root string, environ []string) bool {
	out, _, err := gitx.RunEnv(ctx, root, environ, nil, "remote", "get-url", "origin")
	return err == nil && strings.TrimSpace(out) != ""
}

// ReadLedger reads and parses all rows from refs/zn/state/budget (and remote tracking ref).
// When fetch is true and an origin remote exists, it fetches ChannelBudget best-effort first.
func ReadLedger(ctx context.Context, root string, environ []string, fetch bool) ([]LedgerRow, error) {
	bus := defaultBus(root, environ)
	if fetch && hasOriginRemote(ctx, root, environ) {
		fctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_ = bus.FetchRemoteChannels(fctx, statebus.ChannelBudget)
		cancel()
	}
	all, _, err := bus.ReadBudgetAll(ctx)
	if err != nil {
		return nil, err
	}
	var out []LedgerRow
	for trib, writers := range all {
		for writer, body := range writers {
			rows, perr := ParseLedgerTSV(trib, body)
			if perr != nil {
				return nil, fmt.Errorf("refs/zn/state/budget tributaries/%s/%s.tsv: %w", trib, writer, perr)
			}
			out = append(out, rows...)
		}
	}
	return out, nil
}

// AppendLedger appends rows onto refs/zn/state/budget under this host's canonical writer key
// and best-effort syncs ChannelBudget with origin.
func AppendLedger(ctx context.Context, root string, environ []string, rows []LedgerRow, msg string) (string, error) {
	if len(rows) == 0 {
		return "", nil
	}
	writer := envLookup(environ, "ZN_HOST")
	if writer == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			writer = h
		} else {
			writer = "local"
		}
	}
	byTrib := make(map[string][]string)
	for _, r := range rows {
		trib := r.Tributary
		if trib == "" {
			trib = "unsorted"
		}
		r.Tributary = trib
		byTrib[trib] = append(byTrib[trib], RenderLedgerRow(r))
	}
	bus := defaultBus(root, environ)
	sha, err := bus.AppendLocalBudget(ctx, writer, byTrib, msg)
	if err != nil {
		return "", err
	}
	if hasOriginRemote(ctx, root, environ) {
		sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, _ = bus.SyncChannel(sctx, statebus.ChannelBudget)
		cancel()
	}
	return sha, nil
}
