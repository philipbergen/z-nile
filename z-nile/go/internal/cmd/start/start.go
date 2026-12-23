// Package start implements the native Go handler for `./zn start <R-id>`.
package start

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"znile/internal/budget"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
)

// Run executes `./zn start <R-id>` and returns its exit code.
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	ctx, endSession := gitx.StartSession(ctx) // one Reader per repository for the command (f0643)
	defer endSession()
	e := env.Normalized()
	pos, _ := cli.ParseFlags(args, nil)
	if err := runStart(ctx, e, pos); err != nil {
		return stateutil.WriteErr(e.Stderr, "start", err)
	}
	return 0
}

func runStart(ctx context.Context, e guardutil.Env, pos []string) error {
	if len(pos) == 0 || pos[0] == "" {
		return stateutil.CLIFail("usage: start <R-id>")
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft, err := tracker.Get(pos[0])
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if raft.Kind != store.KindRaft {
		return stateutil.CLIFail("only rafts are started; make a `--single` raft with `new raft ... --single` (z-design)")
	}
	if raft.State == store.StateActive {
		return startReadiedRaft(ctx, e, tracker, *raft)
	}
	if raft.State != store.StateBacklog {
		return stateutil.CLIFailf("%s is already %s", raft.ID, raft.State)
	}
	return startBacklogRaft(ctx, e, tracker, *raft)
}

func startReadiedRaft(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item) error {
	porcelain, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil {
		return err // a status git cannot give is never "clean" (zz-arch Rule 7; legacy sh.git raises)
	}
	if porcelain != "" {
		return stateutil.CLIFail("working tree is not clean")
	}
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		if gout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin", "main"); err != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin", "main"}, code, gout, stderr, err)
		}
		_, originFiles := deliveryutil.OriginTree(ctx, e)
		theirs := stateutil.DocPath(originFiles, raft.ID)
		readied := false
		if theirs != "" {
			shown, _, sc, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+theirs)
			if serr == nil && sc == 0 && stateutil.StateOfPath(theirs) == store.StateActive && cli.EffectiveStatus(cli.LenientFront(shown), "active") == "active" {
				readied = true
			}
		}
		if !readied {
			return stateutil.CLIFailf("%s is not readied on origin/main: run ./zn ready %s in the main checkout", raft.ID, raft.ID)
		}
	}
	if guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID).On != "" && len(guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)) == 0 {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "start", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
		if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
		}
		if _, err := deliveryutil.BuildBase(ctx, e, tracker, raft); err != nil {
			return err
		}
	}
	issue, _, branch, startAt, prBase, err := deliveryutil.StartLayer(ctx, e, tracker, raft)
	if err != nil {
		return err
	}
	if startAt != "" {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "start", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
		_, hasLocal := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/heads/"+branch)
		_, hasRemote := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/"+branch)
		if hasLocal || hasRemote {
			return stateutil.CLIFailf("%s is claimed on %s", issue.ID, branch)
		}
		if gout, stderr, code, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--no-track", "-c", branch, startAt); serr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"switch", "--no-track", "-c", branch, startAt}, code, gout, stderr, serr)
		}
		ftitle := raftTitleOf(e.RepoRoot, raft)
		if gout, stderr, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "--allow-empty", "-m", fmt.Sprintf("tracker: start %s %s", raft.ID, ftitle)); cerr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"commit", "--quiet", "--allow-empty", "-m", fmt.Sprintf("tracker: start %s %s", raft.ID, ftitle)}, code, gout, stderr, cerr)
		}
	}
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	ftitle := raftTitleOf(e.RepoRoot, raft)
	fmt.Fprintf(e.Stdout, "on branch %s; %s and %d issue(s) are active\n", branch, raft.ID, len(members))
	if err := deliveryutil.PushAndOpenPR(ctx, e, raft, members, branch, ftitle, true, prBase, fmt.Sprintf("%s: %s", issue.ID, guardutil.IssueTitle(e.RepoRoot, issue))); err != nil {
		return err
	}
	deliveryutil.RefreshPRBodies(ctx, e, tracker, raft)
	return nil
}

func startBacklogRaft(ctx context.Context, e guardutil.Env, tracker *store.Tracker, raft store.Item) error {
	porcelain, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil {
		return err // a status git cannot give is never "clean" (zz-arch Rule 7; legacy sh.git raises)
	}
	if porcelain != "" {
		return stateutil.CLIFail("working tree is not clean")
	}
	pub := deliveryutil.Publishing(ctx, e)
	if pub {
		if gout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin", "main"); err != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin", "main"}, code, gout, stderr, err)
		}
		_, originFiles := deliveryutil.OriginTree(ctx, e)
		theirs := stateutil.DocPath(originFiles, raft.ID)
		if theirs != "" && stateutil.StateOfPath(theirs) == store.StateActive {
			return stateutil.CLIFailf("%s is readied on origin/main: run ./zn sync first", raft.ID)
		}
	}
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if cfg, berr := budget.ReadOriginConfig(ctx, e.RepoRoot, e.Environ, "origin/main"); berr != nil {
		return stateutil.CLIFailf("start: %s", berr.Error())
	} else if cfg.Present {
		primaryTrib := "unsorted"
		if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Doc))); rerr == nil {
			if t := cli.LenientFront(string(raw))["tributary"]; t != "" {
				primaryTrib = t
			}
		}
		memberTribs := make([]string, 0, len(members))
		for _, m := range members {
			if raw, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc))); rerr == nil {
				memberTribs = append(memberTribs, cli.LenientFront(string(raw))["tributary"])
			}
		}
		rows, lerr := budget.ReadLedger(ctx, e.RepoRoot, e.Environ, true)
		if lerr != nil {
			return stateutil.CLIFailf("start: cannot read budget ledger: %v", lerr)
		}
		if blocked, reason, _ := budget.CheckStart(cfg, rows, query.TributaryThemesOf(primaryTrib, memberTribs), time.Now().UTC()); blocked {
			return stateutil.CLIFailf("start: budget wall: %s", reason)
		}
	}
	inRaft := make(map[string]bool, len(members))
	for _, m := range members {
		inRaft[m.ID] = true
		raw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		if cli.LenientFront(string(raw))["design"] != "ready" {
			return stateutil.CLIFailf("%s is not design: ready (run z-design first)", m.ID)
		}
	}
	for _, m := range members {
		raw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(m.Doc)))
		for _, dep := range frontmatter.IDList(cli.LenientFront(string(raw))["depends_on"]) {
			if inRaft[dep] {
				continue
			}
			found, _ := tracker.Find(dep)
			if found == nil || found.State != store.StateDone {
				st := "unknown"
				if found != nil {
					st = string(found.State)
				}
				return stateutil.CLIFailf("%s depends on %s, which is %s as this branch sees it: it must be done first. If it has merged, run ./zn sync (or merge origin/main by hand) and retry; never edit depends_on to get past this", m.ID, dep, st)
			}
		}
	}
	issue, _, branch, startAt, prBase, err := deliveryutil.StartLayer(ctx, e, tracker, raft)
	if err != nil {
		return err
	}
	prTitle := fmt.Sprintf("%s: %s", issue.ID, guardutil.IssueTitle(e.RepoRoot, issue))
	onBranch := startAt == ""
	if !onBranch {
		curBranch, berr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
		if berr != nil {
			return berr
		}
		onBranch = curBranch == branch
	}
	if !onBranch {
		if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "start", "", ""); err != nil {
			return stateutil.CLIFail(err.Error())
		}
		_, hasLocal := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/heads/"+branch)
		_, hasRemote := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/"+branch)
		if hasLocal || hasRemote {
			return stateutil.CLIFailf("%s is claimed on %s", issue.ID, branch)
		}
	}
	if pub {
		if err := deliveryutil.RefuseStale(ctx, e); err != nil {
			return err
		}
		ids := make([]string, 0, len(members)+1)
		ids = append(ids, raft.ID)
		for _, m := range members {
			ids = append(ids, m.ID)
		}
		cacheDir := filepath.Join(e.RepoRoot, ".cache")
		if err := os.MkdirAll(cacheDir, 0o755); err != nil {
			return stateutil.EngineErr(err)
		}
		claimFile := filepath.Join(e.RepoRoot, filepath.FromSlash(stateutil.ClaimFile(raft.ID)))
		mine := ""
		if raw, rerr := os.ReadFile(claimFile); rerr == nil {
			mine = strings.TrimSpace(string(raw))
		}
		_, originFiles := deliveryutil.OriginTree(ctx, e)
		raftOnOrigin := stateutil.DocPath(originFiles, raft.ID)
		carried := ""
		if raftOnOrigin != "" {
			if out, _, sc, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+raftOnOrigin); serr == nil && sc == 0 {
				carried = cli.LenientFront(out)["status"]
			}
		}
		claim := mine
		if mine == "" || carried != mine {
			var cerr error
			claim, cerr = deliveryutil.ClaimStamp(ctx, e)
			if cerr != nil {
				return stateutil.EngineErr(cerr)
			}
		}
		if err := fsx.ReplaceFile(claimFile, []byte(claim), 0o644); err != nil {
			return stateutil.EngineErr(err)
		}
		if err := deliveryutil.RefuseStale(ctx, e); err != nil {
			return err
		}
		raftPath := ""
		build := func(snap publish.Snapshot) ([]publish.Change, error) {
			changes := make([]publish.Change, 0)
			for _, id := range ids {
				p := stateutil.DocPath(snap.Paths, id)
				if id == raft.ID {
					raftPath = p
				}
				if p == "" {
					return nil, fmt.Errorf("%s is not on origin/main", id)
				}
				text, ok, rerr := snap.Read(p)
				if rerr != nil || !ok {
					return nil, fmt.Errorf("%s is not on origin/main", id)
				}
				fm := cli.LenientFront(text)
				busRecs, _ := stateutil.ReadStatusOverlay(ctx, e.RepoRoot, e.Environ, true, false)
				blob := stateutil.OriginBlobSHA(ctx, e.RepoRoot, e.Environ, p)
				st, effStamp, _ := stateutil.EffectiveStatusOverlayFor(fm, string(stateutil.StateOfPath(p)), blob, busRecs, id)
				if mine != "" && (fm["status"] == mine || effStamp == mine) {
					continue
				}
				if st != "prepared" {
					return nil, fmt.Errorf("%s is %s on origin/main, not prepared", id, st)
				}
				next, werr := stateutil.WithFront(text, "status", claim)
				if werr != nil {
					return nil, werr
				}
				changes = append(changes, publish.Change{Path: p, Content: next})
			}
			return changes, nil
		}
		res, perr := deliveryutil.PublishCommit(ctx, e, build, func() string { return "tracker: start " + raft.ID }, publish.Options{
			Guard: stateutil.GuardOptions(nil),
			Env:   e.Environ,
		})
		if perr != nil && raftPath != "" {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "-q", "origin", "main")
			if nowOut, _, sc, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", "origin/main:"+raftPath); serr == nil && sc == 0 && cli.LenientFront(nowOut)["status"] == claim {
				if shaOut, _, rc, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "origin/main"); rerr == nil && rc == 0 {
					res = publish.Result{SHA: strings.TrimSpace(shaOut)}
					perr = nil
				}
			}
		}
		if perr != nil || res.SHA == "" {
			if mine != "" {
				_ = fsx.ReplaceFile(claimFile, []byte(mine), 0o644)
			} else {
				_ = os.Remove(claimFile)
			}
		}
		if perr != nil {
			return stateutil.CLIFail(perr.Error())
		}
		if err := deliveryutil.MergeOrigin(ctx, e); err != nil {
			return err
		}
		tracker, err = store.OpenTracker(e.RepoRoot)
		if err != nil {
			return stateutil.EngineErr(err)
		}
		r2, gerr := tracker.Get(raft.ID)
		if gerr != nil {
			return stateutil.EngineErr(gerr)
		}
		raft = *r2
		members, err = tracker.Members(raft.ID)
		if err != nil {
			return stateutil.EngineErr(err)
		}
	}
	if !onBranch {
		if gout, stderr, code, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--no-track", "-c", branch, startAt); serr != nil || code != 0 {
			return deliveryutil.GitFailure([]string{"switch", "--no-track", "-c", branch, startAt}, code, gout, stderr, serr)
		}
	}
	if err := gitMoveItem(ctx, e, raft, store.StateActive); err != nil {
		return err
	}
	for _, m := range members {
		if err := gitMoveItem(ctx, e, m, store.StateActive); err != nil {
			return err
		}
	}
	tracker, err = store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	rActive, err := tracker.Get(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	raft = *rActive
	members, err = tracker.Members(raft.ID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	ftitle := raftTitleOf(e.RepoRoot, raft)
	if gout, stderr, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", fmt.Sprintf("tracker: start %s %s", raft.ID, ftitle)); cerr != nil || code != 0 {
		return deliveryutil.GitFailure([]string{"commit", "--quiet", "-m", fmt.Sprintf("tracker: start %s %s", raft.ID, ftitle)}, code, gout, stderr, cerr)
	}
	fmt.Fprintf(e.Stdout, "on branch %s; %s and %d issue(s) are active\n", branch, raft.ID, len(members))
	return deliveryutil.PushAndOpenPR(ctx, e, raft, members, branch, ftitle, false, prBase, prTitle)
}

func gitMoveItem(ctx context.Context, e guardutil.Env, item store.Item, state store.State) error {
	dest := store.DirFor(item.Kind, state, item.ID, item.Root)
	if err := os.MkdirAll(filepath.Dir(filepath.Join(e.RepoRoot, filepath.FromSlash(dest))), 0o755); err != nil {
		return stateutil.EngineErr(err)
	}
	if gout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "mv", item.Dir, dest); err != nil || code != 0 {
		return deliveryutil.GitFailure([]string{"mv", item.Dir, dest}, code, gout, stderr, err)
	}
	return nil
}

func raftTitleOf(dir string, raft store.Item) string {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	if err == nil {
		if t := cli.LenientFront(string(raw))["title"]; t != "" {
			return t
		}
	}
	return raft.Slug
}
