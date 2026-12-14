// Package release implements the tracker CLI `release` command (giving back a rafting claim on origin/main).
package release

import (
	"context"
	"fmt"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/publish"
	"znile/internal/store"
)

// Run executes `zn release <R-id> [--force]` in env and returns the process exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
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
	rp := stateutil.DocPath(paths, raftID)
	if rp == "" {
		return stateutil.CLIFailf("%s is not on origin/main", raftID)
	}
	shown, stderr, code, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+rp)
	if gerr != nil || code != 0 {
		return stateutil.EngineErr(fmt.Errorf("git show origin/main:%s: %s", rp, strings.TrimSpace(stderr)))
	}
	value := cli.LenientFront(shown)["status"]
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

	carriers, cerr := stateutil.StampCarriers(ctx, e.RepoRoot, e.Environ, value, "", roots)
	if cerr != nil {
		return stateutil.CLIFailf("release: cannot list what carries %s: %s", value, cerr.Error())
	}

	type target struct {
		path  string
		value string
	}
	wanted := make([]target, 0, len(carriers))
	for _, p := range carriers {
		wanted = append(wanted, target{path: p, value: value})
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
			item, ferr := tracker.Find(id)
			if ferr != nil {
				return stateutil.EngineErr(ferr)
			}
			if mineIssue != "" && mineIssue != value && item != nil {
				wanted = append(wanted, target{path: item.Doc, value: mineIssue})
			}
		}
	}

	if err := stateutil.RefuseStale(ctx, e.RepoRoot, e.Environ, true); err != nil {
		return err
	}
	var done []string
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		done = nil
		changes := make([]publish.Change, 0, len(wanted))
		for _, w := range wanted {
			p := w.path
			text, ok, rerr := snap.Read(p)
			if rerr != nil || !ok {
				continue
			}
			id, rel, _, okPath := publish.ItemPath(p)
			if !okPath || rel != id+".md" || stateutil.StateOfPath(p) != store.StateBacklog {
				continue
			}
			fm := cli.LenientFront(text)
			if fm["status"] != w.value {
				continue
			}
			to := "new"
			if fm["design"] == "ready" {
				to = "prepared"
			}
			stamp, serr := cli.CryptoStamp(to)
			if serr != nil {
				return nil, serr
			}
			updated, werr := stateutil.WithFront(text, "status", stamp)
			if werr != nil {
				return nil, werr
			}
			done = append(done, fmt.Sprintf("%s (%s)", id, to))
			changes = append(changes, publish.Change{Path: p, Content: updated})
		}
		if len(changes) == 0 {
			return nil, fmt.Errorf("%s: nothing on origin/main carries %s", raftID, value)
		}
		return changes, nil
	}
	_, perr := stateutil.PublishCommit(ctx, e, build, func() string {
		return fmt.Sprintf("tracker: release %s", raftID)
	}, publish.Options{
		Guard: stateutil.GuardOptions(nil),
		Env:   e.Environ,
	})
	if perr != nil {
		return stateutil.CLIFailf("release: %s", perr.Error())
	}
	for _, d := range done {
		id, _, _ := strings.Cut(d, " ")
		stateutil.RemoveClaim(e.RepoRoot, id)
	}
	fmt.Fprintf(e.Stdout, "released %s\n", strings.Join(done, ", "))
	fmt.Fprintln(e.Stdout, "this branch's own rafting commits are left as they are: reset it to origin/main or remove the worktree")
	return nil
}
