// Package release implements the tracker CLI `release` command (giving back a rafting claim on refs/zn/state/status).
package release

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
)

// Run executes `zn release <R-id> [--force]` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, opts := cli.ParseFlags(args, nil)
	if err := run(ctx, e, pos, opts); err != nil {
		return stateutil.WriteErr(e.Stderr, "release", err)
	}
	return 0
}

func run(ctx context.Context, e guardutil.Env, pos []string, opts map[string][]string) error {
	if len(pos) < 1 || !store.IsRaftID(pos[0]) {
		return stateutil.CLIFail("usage: release <R-id> [--force]")
	}
	raftID := pos[0]
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "release", "", ""); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	if !stateutil.Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return stateutil.CLIFail("release needs an origin remote (PICKMAN_PUBLISH=0 disables it)")
	}
	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}

	paths, roots, err := stateutil.OriginPaths(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return err
	}
	_, blobs, _, err := stateutil.OriginTreeWithBlobs(ctx, e.RepoRoot, e.Environ)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	rp := stateutil.DocPath(paths, raftID)
	if rp == "" {
		return stateutil.CLIFailf("%s is not on origin/main", raftID)
	}
	shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rp)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", rp, strings.TrimSpace(stderr)))
	}
	busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
	_, value, _ := stateutil.EffectiveStatusOverlayFor(cli.LenientFront(shown), string(stateutil.StateOfPath(rp)), blobs[rp], busRecs, raftID)
	if !strings.HasPrefix(value, "preparing-") {
		label := value
		if label == "" {
			label = "none"
		}
		return stateutil.CLIFailf("%s has no rafting claim on origin/main (status: %s)", raftID, label)
	}
	mine := stateutil.RememberedClaim(e.RepoRoot, raftID)
	force := len(opts["--force"]) > 0
	if mine != value && !force {
		return stateutil.CLIFailf("%s's claim %s is not this checkout's: give back only your own claim (--force when the user says it is abandoned)", raftID, value)
	}

	type target struct {
		id    string
		path  string
		value string
	}
	wantedMap := make(map[string]target)
	// Carriers on origin/main (legacy preparing-... stamps).
	carriers, cerr := stateutil.StampCarriers(ctx, e.RepoRoot, e.Environ, value, "", roots)
	if cerr != nil {
		return stateutil.CLIFailf("release: cannot list what carries %s: %s", value, cerr.Error())
	}
	for _, p := range carriers {
		if id, rel, _, ok := publish.ItemPath(p); ok && rel == id+".md" {
			wantedMap[id] = target{id: id, path: p, value: value}
		}
	}
	// Carriers on refs/zn/state/status.
	for id, rec := range busRecs {
		if rec.Stamp == value {
			if p := stateutil.DocPath(paths, id); p != "" {
				wantedMap[id] = target{id: id, path: p, value: value}
			}
		}
	}

	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raftItem, err := tracker.Find(raftID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raftItem != nil {
		names := make(map[string]bool)
		rfm, rerr := tracker.ReadFront(raftItem.Doc)
		if rerr != nil {
			return stateutil.EngineErr(rerr)
		}
		issuesVal, _ := rfm.Get("issues")
		for _, id := range frontmatter.IDList(issuesVal) {
			names[id] = true
		}
		members, merr := tracker.Members(raftID)
		if merr != nil {
			return stateutil.EngineErr(merr)
		}
		for _, m := range members {
			names[m.ID] = true
		}
		for _, id := range guardutil.SortedKeys(names) {
			mineIssue := stateutil.RememberedClaim(e.RepoRoot, id)
			if mineIssue != "" && mineIssue != value {
				if p := stateutil.DocPath(paths, id); p != "" {
					wantedMap[id] = target{id: id, path: p, value: mineIssue}
				}
			}
		}
	}

	wantedIDs := make([]string, 0, len(wantedMap))
	for id := range wantedMap {
		wantedIDs = append(wantedIDs, id)
	}
	sort.Slice(wantedIDs, func(i, j int) bool {
		return wantedMap[wantedIDs[i]].path < wantedMap[wantedIDs[j]].path
	})

	// Pre-read origin/main docs for all wanted targets.
	targetDocs := make(map[string]map[string]string, len(wantedIDs))
	for _, id := range wantedIDs {
		p := wantedMap[id].path
		text, _, scode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+p)
		if serr == nil && scode == 0 {
			targetDocs[id] = cli.LenientFront(text)
		}
	}

	var done []string
	bus := stateutil.NewBus(e)
	_, berr := bus.MutateStatusCAS(ctx, true, func(cur map[string]statebus.StatusRecord) (map[string]statebus.StatusRecord, string, error) {
		done = nil
		next := make(map[string]statebus.StatusRecord, len(cur)+len(wantedIDs))
		for k, v := range cur {
			next[k] = v
		}
		nowSec := float64(time.Now().UnixMilli()) / 1000.0
		changed := 0
		for _, id := range wantedIDs {
			w := wantedMap[id]
			if stateutil.StateOfPath(w.path) != store.StateBacklog {
				continue
			}
			fm, ok := targetDocs[id]
			if !ok {
				continue
			}
			_, curStamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(store.StateBacklog), blobs[w.path], cur, id)
			if curStamp != w.value {
				continue
			}
			to := "new"
			if fm["design"] == "ready" {
				to = "prepared"
			}
			stamp, serr := cli.CryptoStamp(to)
			if serr != nil {
				return nil, "", serr
			}
			next[id] = statebus.StatusRecord{
				Version:     1,
				ID:          id,
				State:       to,
				Stamp:       stamp,
				BaseDocBlob: blobs[w.path],
				UpdatedAt:   nowSec,
				Actor:       "release",
				Via:         "release",
				Unblocked:   cur[id].Unblocked,
			}
			done = append(done, fmt.Sprintf("%s (%s)", id, to))
			changed++
		}
		if changed == 0 {
			return nil, "", fmt.Errorf("%s: nothing on origin/main carries %s", raftID, value)
		}
		return next, fmt.Sprintf("tracker: release %s", raftID), nil
	})
	if berr != nil {
		return stateutil.CLIFailf("release: %s", berr.Error())
	}
	for _, d := range done {
		id, _, _ := strings.Cut(d, " ")
		stateutil.RemoveClaim(e.RepoRoot, id)
	}
	stateutil.LivePoke(ctx, e, fmt.Sprintf("tracker: %s release", raftID), "")
	fmt.Fprintf(e.Stdout, "released %s\n", strings.Join(done, ", "))
	fmt.Fprintln(e.Stdout, "this branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree")
	return nil
}
