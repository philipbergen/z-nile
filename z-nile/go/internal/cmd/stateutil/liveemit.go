package stateutil

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/live"
	"znile/internal/projects"
	"znile/internal/where"
	"znile/internal/wire"
)

// LiveFields carries optional metadata fields attached to a live layer emit event.
type LiveFields struct {
	Unit      string
	Raft      string
	Project   string
	Tributary string
	Risk      string
	Activity  string
	Round     int
	Model     string
}

func liveSocketPath(realDir string, env []string) string {
	if b, err := os.ReadFile(filepath.Join(realDir, "socket")); err == nil && len(b) > 0 {
		return strings.TrimSpace(string(b))
	}
	d, err := where.SocketDir(false, cli.EnvLookup(env, "ZN_LIVE_SOCKDIR"))
	if err != nil {
		d = os.TempDir()
	}
	return where.SocketPathIn(d, realDir)
}

func liveCall(ctx context.Context, env guardutil.Env, req live.Request) (live.Reply, bool) {
	e := env.Normalized()
	if cli.EnvLookup(e.Environ, "ZN_LIVE") == "off" {
		return nil, false
	}
	if ctx != nil && ctx.Err() != nil {
		return nil, false
	}
	stateDir, err := where.StateDir("", cli.EnvLookup(e.Environ, "ZN_LIVE_DIR"), e.RepoRoot)
	if err != nil {
		return nil, false
	}
	realDir, err := where.RealPath(stateDir)
	if err != nil {
		return nil, false
	}
	sock := liveSocketPath(realDir, e.Environ)
	lock := filepath.Join(realDir, "lock")
	conn, err := wire.Dial(sock, lock)
	if err != nil {
		return nil, false
	}
	req.Proto = live.Proto
	req.Dir = realDir
	res, err := wire.Call(conn, req, 2*time.Second, nil)
	if err != nil {
		return nil, false
	}
	return res.Reply, true
}

// LivePoke sends a best-effort silent poke to an already-running live daemon after a publish.
func LivePoke(ctx context.Context, env guardutil.Env, reason, ref string) {
	_, _ = liveCall(ctx, env, live.Request{
		Op:     "poke",
		Reason: reason,
		Ref:    ref,
	})
}

// LiveEmit sends a best-effort silent event to a running live daemon (never failing or blocking a command).
func LiveEmit(ctx context.Context, env guardutil.Env, kind string, f LiveFields) {
	_, _ = liveCall(ctx, env, live.Request{
		Op:       "emit",
		Kind:     kind,
		Unit:     f.Unit,
		Activity: f.Activity,
		Tags: live.Tags{
			Raft:      f.Raft,
			Project:   f.Project,
			Tributary: f.Tributary,
			Risk:      f.Risk,
			Round:     f.Round,
			Model:     f.Model,
		},
	})
}

// LiveSpent sends a best-effort silent spent event matching liveemit.spent (never failing or blocking a command).
func LiveSpent(ctx context.Context, env guardutil.Env, unit, activity, model string, tokens *int64, seconds *float64, wall *float64) {
	req := live.Request{
		Op:       "emit",
		Kind:     "spent",
		Unit:     unit,
		Activity: activity,
		Tags:     live.Tags{Model: model},
	}
	if tokens != nil && *tokens > 0 {
		req.Tokens = *tokens
	}
	if seconds != nil && *seconds > 0 {
		req.Seconds = int64(*seconds)
	}
	if wall != nil && *wall > 0 {
		req.Wall = int64(*wall)
	}
	_, _ = liveCall(ctx, env, req)
}

// LiveReleaseUnit releases any live daemon claim held on unitID with outcome (best-effort, silent).
func LiveReleaseUnit(ctx context.Context, env guardutil.Env, unitID, outcome string) {
	reply, ok := liveCall(ctx, env, live.Request{Op: "claims"})
	if !ok || !reply.OK() {
		return
	}
	claimsRaw, ok := reply["claims"].([]any)
	if !ok {
		return
	}
	for _, entry := range claimsRaw {
		m, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		unit, _ := m["unit"].(string)
		worker, _ := m["worker"].(string)
		if unit == unitID && worker != "" {
			_, _ = liveCall(ctx, env, live.Request{
				Op:      "release",
				Worker:  worker,
				Unit:    unitID,
				Outcome: outcome,
			})
		}
	}
}

// ProjectOfRoot returns the registered project name owning root in dir, or "" on any error.
func ProjectOfRoot(dir, root string) string {
	reg, err := projects.Load(dir)
	if err != nil {
		return ""
	}
	if p, ok := reg.ProjectOf(root); ok {
		return p.Name
	}
	return ""
}

// ProjectOfPath returns the registered project name for a tracker item path, or "".
func ProjectOfPath(dir, itemPath string) string {
	if idx := strings.Index(itemPath, "/issues/"); idx > 0 {
		return ProjectOfRoot(dir, itemPath[:idx])
	}
	if idx := strings.Index(itemPath, "/rafts/"); idx > 0 {
		return ProjectOfRoot(dir, itemPath[:idx])
	}
	return ""
}
