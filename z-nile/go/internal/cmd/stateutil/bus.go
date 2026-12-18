package stateutil

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/live"
	"znile/internal/statebus"
	"znile/internal/where"
	"znile/internal/wire"
)

// NewBus returns a statebus.Bus configured for env's repository, origin remote, and optional dispatch broker credentials.
func NewBus(e guardutil.Env) *statebus.Bus {
	return &statebus.Bus{
		RepoRoot:    e.RepoRoot,
		Remote:      "origin",
		Env:         e.Environ,
		BrokerDir:   cli.EnvLookup(e.Environ, "ZN_PUBLISH_BROKER"),
		BrokerToken: cli.EnvLookup(e.Environ, "ZN_PUBLISH_TOKEN"),
	}
}

// FetchStatusBus fetches refs/zn/state/status from origin when configured. If required is false, offline/network failures are ignored.
func FetchStatusBus(ctx context.Context, dir string, env []string, required bool) error {
	if !cli.HasOrigin(ctx, dir, env) {
		return nil
	}
	bus := &statebus.Bus{RepoRoot: dir, Remote: "origin", Env: env}
	if err := bus.FetchRemoteChannels(ctx, statebus.ChannelStatus); err != nil {
		if required {
			return err
		}
	}
	return nil
}

// FetchAllBus fetches all four refs/zn/state/* channels from origin when configured.
func FetchAllBus(ctx context.Context, dir string, env []string, required bool) error {
	if !cli.HasOrigin(ctx, dir, env) {
		return nil
	}
	bus := &statebus.Bus{RepoRoot: dir, Remote: "origin", Env: env}
	if err := bus.FetchRemoteChannels(ctx); err != nil {
		if required {
			return err
		}
	}
	return nil
}

// ReadStatusOverlay reads merged local + remote refs/zn/state/status records, optionally fetching first when origin exists.
func ReadStatusOverlay(ctx context.Context, dir string, env []string, fetch, required bool) (map[string]statebus.StatusRecord, error) {
	if fetch {
		if err := FetchStatusBus(ctx, dir, env, required); err != nil {
			return nil, err
		}
	}
	bus := &statebus.Bus{RepoRoot: dir, Remote: "origin", Env: env}
	recs, _, err := bus.ReadStatusAll(ctx)
	if err != nil {
		return nil, err
	}
	if recs == nil {
		recs = map[string]statebus.StatusRecord{}
	}
	return recs, nil
}

// EffectiveStatusOverlayFor evaluates an item's effective status and claim stamp by overlaying refs/zn/state/status onto origin/main frontmatter.
func EffectiveStatusOverlayFor(fm map[string]string, where, docBlob string, busRecs map[string]statebus.StatusRecord, id string) (effective string, stamp string, applied bool) {
	mainEff := cli.EffectiveStatus(fm, where)
	closed := mainEff == "closed"
	var recPtr *statebus.StatusRecord
	if busRecs != nil {
		if r, ok := busRecs[id]; ok {
			rr := r
			recPtr = &rr
		}
	}
	eff, st, app := statebus.EffectiveStatusOverlay(recPtr, docBlob, where, mainEff, closed)
	if !app {
		return mainEff, fm["status"], false
	}
	return eff, st, true
}

// OriginBlobSHA returns the Git blob OID of origin/main:<path>, or "" if absent.
func OriginBlobSHA(ctx context.Context, dir string, env []string, path string) string {
	out, _, code, err := cli.GitRun(ctx, dir, env, "rev-parse", "--verify", "--quiet", "origin/main:"+path)
	if err != nil || code != 0 {
		return ""
	}
	return strings.TrimSpace(out)
}

// OriginTreeWithBlobs lists every file path and its blob OID under origin/main's registered project roots in one git ls-tree call.
func OriginTreeWithBlobs(ctx context.Context, dir string, env []string) (paths []string, blobs map[string]string, roots []string, err error) {
	roots, regErr := OriginRoots(ctx, dir, env)
	if regErr != nil {
		return nil, nil, nil, regErr
	}
	args := make([]string, 0, len(roots)+6)
	args = append(args, "ls-tree", "-r", "--full-tree", "origin/main", "--")
	for _, r := range roots {
		args = append(args, r+"/")
	}
	stdout, stderr, code, gerr := cli.GitRun(ctx, dir, env, args...)
	if gerr != nil || code != 0 {
		return nil, nil, nil, fmt.Errorf("git ls-tree origin/main: %s", strings.TrimSpace(stderr))
	}
	blobs = make(map[string]string)
	for _, line := range strings.Split(stdout, "\n") {
		if line == "" {
			continue
		}
		meta, path, ok := strings.Cut(line, "\t")
		if !ok || path == "" {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) >= 3 && fields[1] == "blob" {
			paths = append(paths, path)
			blobs[path] = fields[2]
		}
	}
	return paths, blobs, roots, nil
}

// CallLiveIndex sends a read-only hot index RPC directly to a running znlive daemon over Unix socket without auto-starting one.
func CallLiveIndex(ctx context.Context, dir string, env []string, req live.Request) (live.Reply, bool) {
	if cli.EnvLookup(env, "ZN_LIVE") == "off" {
		return nil, false
	}
	stateDir, _, err := ResolveInProcessLiveDir(dir, env)
	if err != nil {
		return nil, false
	}
	realDir, err := filepath.EvalSymlinks(stateDir)
	if err != nil {
		return nil, false
	}
	conn, err := wire.Dial(where.ClientSocket(realDir), filepath.Join(realDir, "lock"))
	if err != nil {
		return nil, false
	}
	req.Dir = realDir
	req.Proto = live.Proto
	budget := LiveCallBudget(env)
	if budget > 2*time.Second {
		budget = 2 * time.Second
	}
	res, err := wire.Call(conn, req, budget, nil)
	if err != nil || res.Reply == nil {
		return nil, false
	}
	return res.Reply, true
}
