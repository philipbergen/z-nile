package query

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/frontmatter"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

func resolveApplyBinary(dir string) (string, error) {
	if exe, err := os.Executable(); err == nil && exe != "" && !strings.HasSuffix(filepath.Base(exe), ".test") {
		return exe, nil
	}
	local := filepath.Join(dir, "zn")
	if isFile(local) {
		return local, nil
	}
	return exec.LookPath("zn")
}

func defaultApplyRunner(opts Options) func(ctx context.Context, args []string) error {
	return func(ctx context.Context, args []string) error {
		bin, err := resolveApplyBinary(opts.Dir)
		if err != nil {
			if opts.Stderr != nil {
				fmt.Fprintln(opts.Stderr, err)
			}
			return err
		}
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Dir = opts.Dir
		if opts.Env != nil {
			cmd.Env = opts.Env
		}
		cmd.Stdout = opts.Stdout
		cmd.Stderr = opts.Stderr
		return cmd.Run()
	}
}

func hasOpenBacklogRework(dir, itemDir string, designReady bool) bool {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(itemDir), "rework.md"))
	if err != nil {
		return false
	}
	entries, err := trackerfmt.ParseRework(string(raw))
	if err != nil {
		return true
	}
	for _, e := range entries {
		if trackerfmt.EntryOpen(e, designReady, "", false, "", false, "", "") {
			return true
		}
	}
	return false
}

func proposalArgs(p RaftProposal) []string {
	if p.Action == "fold" {
		return append([]string{"fold", p.RaftID}, p.Members...)
	}
	args := []string{"new", "raft", p.Type, p.Slug}
	args = append(args, p.Members...)
	if p.Project != "" {
		args = append(args, "--project", p.Project)
	}
	return args
}

// RunRaftPlan prints concept-coupled raft proposals and skip lines, and executes proposals sequentially with --apply.
func RunRaftPlan(ctx context.Context, pos []string, flagOpts map[string][]string, opts Options) error {
	opts = opts.normalized()
	if len(pos) > 0 {
		return cliFail("usage: raft-plan [--apply]")
	}
	for k := range flagOpts {
		if k != "--apply" && k != "--closure" {
			return cliFail("usage: raft-plan [--apply]")
		}
	}
	closureID := ""
	if vals, hasClosure := flagOpts["--closure"]; hasClosure {
		if len(vals) != 1 || strings.TrimSpace(vals[0]) == "" {
			return cliFail("usage: raft-plan [--apply] (missing id for --closure)")
		}
		closureID = strings.TrimSpace(vals[0])
	}
	apply := len(flagOpts["--apply"]) > 0
	if apply {
		if err := cli.RefuseInMainCheckout(ctx, opts.Dir, opts.Env, "raft-plan --apply", "", ""); err != nil {
			return cliFail(err.Error())
		}
	}
	tracker, err := store.OpenTracker(opts.Dir)
	if err != nil {
		return engineErr(err)
	}
	rawIssues, err := tracker.All(store.KindIssue)
	if err != nil {
		return engineErr(err)
	}
	rawRafts, err := tracker.All(store.KindRaft)
	if err != nil {
		return engineErr(err)
	}
	bus := &statebus.Bus{RepoRoot: opts.Dir, Remote: "origin", Env: opts.Env}
	if cli.HasOrigin(ctx, opts.Dir, opts.Env) {
		_ = bus.FetchRemoteChannels(ctx, statebus.ChannelStatus)
	}
	busRecs, _, _ := bus.ReadStatusAll(ctx)

	statusOf := func(id, doc, where string, fm map[string]string) string {
		st := cli.EffectiveStatus(fm, where)
		if busRecs != nil {
			if rec, ok := busRecs[id]; ok {
				if out, _, code, gerr := cli.GitRun(ctx, opts.Dir, opts.Env, "rev-parse", "--verify", "--quiet", "origin/main:"+doc); gerr == nil && code == 0 {
					blob := strings.TrimSpace(out)
					rr := rec
					st, _, _ = statebus.EffectiveStatusOverlay(&rr, blob, where, st, st == "closed")
				}
			}
		}
		return st
	}

	_, _, vcode, verr := cli.GitRun(ctx, opts.Dir, opts.Env, "rev-parse", "--verify", "-q", "origin/main")
	hasOriginMain := verr == nil && vcode == 0
	originFolderFiles := func(itemDir string) (map[string]string, bool) {
		listed, _, lcode, lerr := cli.GitRun(ctx, opts.Dir, opts.Env, "ls-tree", "-r", "--name-only", "origin/main", "--", itemDir+"/")
		if lerr != nil || lcode != 0 {
			return nil, false
		}
		out := make(map[string]string)
		prefix := itemDir + "/"
		for _, p := range strings.Split(listed, "\n") {
			if p == "" {
				continue
			}
			shown, _, scode, serr := cli.GitRun(ctx, opts.Dir, opts.Env, "show", "origin/main:"+p)
			if serr == nil && scode == 0 && strings.HasPrefix(p, prefix) {
				out[p[len(prefix):]] = shown
			}
		}
		return out, true
	}

	clusterIssues := make([]ClusterIssue, 0, len(rawIssues))
	preparedRaftless := 0
	var staleSkips []string
	for _, it := range rawIssues {
		raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(it.Doc)))
		if rerr != nil {
			return engineErr(rerr)
		}
		docText := string(raw)
		fm := cli.LenientFront(docText)
		st := statusOf(it.ID, it.Doc, string(it.State), fm)
		iType := fm["type"]
		if iType == "" {
			iType, _ = store.TypeForPrefix(it.ID[:1])
		}
		projName := ""
		if p, ok := tracker.Registry.ProjectOf(it.Root); ok {
			projName = p.Name
		}
		designReady := fm["design"] == "ready"
		if it.State == store.StateBacklog && st == "prepared" && designReady && fm["raft"] == "" {
			if hasOriginMain {
				if files, ok := originFolderFiles(it.Dir); ok {
					if prob := trackerfmt.PreparedReadProblem(files, trackerfmt.DesignRecord(it.ID, files)); prob != "" {
						staleSkips = append(staleSkips, fmt.Sprintf("skip %s: is prepared on origin/main but %s", it.ID, prob))
						continue
					}
				}
			}
			preparedRaftless++
		}
		reworkOpen := it.State == store.StateBacklog && hasOpenBacklogRework(opts.Dir, it.Dir, designReady)
		clusterIssues = append(clusterIssues, ClusterIssue{
			ID:          it.ID,
			Root:        it.Root,
			Project:     projName,
			Type:        iType,
			Status:      st,
			DesignReady: designReady,
			Raft:        fm["raft"],
			Solo:        fm["solo"] == "true",
			Deps:        frontmatter.IDList(fm["depends_on"]),
			Tributary:   fm["tributary"],
			Cohort:      fm["cohort"],
			With:        fm["with"],
			Touched:     trackerfmt.TouchedModules(docText),
			ReworkOpen:  reworkOpen,
		})
	}

	blockedRaftMembers := make(map[string]string)
	clusterRafts := make([]ClusterRaft, 0, len(rawRafts))
	for _, rf := range rawRafts {
		raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(rf.Doc)))
		if rerr != nil {
			return engineErr(rerr)
		}
		fm := cli.LenientFront(string(raw))
		st := statusOf(rf.ID, rf.Doc, string(rf.State), fm)
		rType := fm["type"]
		if rType == "" {
			if t, terr := tracker.TypeOf(rf); terr == nil {
				rType = t
			}
		}
		members := frontmatter.IDList(fm["issues"])
		if st == "blocked" {
			for _, mid := range members {
				blockedRaftMembers[mid] = rf.ID
			}
		}
		clusterRafts = append(clusterRafts, ClusterRaft{
			ID:      rf.ID,
			Root:    rf.Root,
			Type:    rType,
			Status:  st,
			Single:  fm["single"] == "true",
			Members: members,
		})
	}
	if len(blockedRaftMembers) > 0 {
		filtered := make([]ClusterIssue, 0, len(clusterIssues))
		for _, ci := range clusterIssues {
			if br := blockedRaftMembers[ci.ID]; br != "" {
				if ci.Status == "prepared" && ci.DesignReady && ci.Raft == "" && preparedRaftless > 0 {
					preparedRaftless--
				}
				continue
			}
			filtered = append(filtered, ci)
		}
		clusterIssues = filtered
	}

	var closureIDs map[string]bool
	if closureID != "" {
		closureIDs = ClosureOf(clusterIssues, clusterRafts, closureID)
		if len(closureIDs) == 0 {
			return cliFail(fmt.Sprintf("raft-plan: unknown issue or raft id %s", closureID))
		}
		preparedRaftless = 0
		for _, ci := range clusterIssues {
			if closureIDs[ci.ID] && ci.Status == "prepared" && ci.DesignReady && ci.Raft == "" {
				preparedRaftless++
			}
		}
	}

	for _, s := range staleSkips {
		fmt.Fprintln(opts.Stdout, s)
	}
	if preparedRaftless == 0 {
		anyBound := false
		for _, it := range clusterIssues {
			if it.With != "" && it.Raft == "" {
				anyBound = true
				fmt.Fprintf(opts.Stdout, "bound %s with %s (not prepared yet): group together when prepared\n", it.ID, it.With)
			}
		}
		if !anyBound && len(staleSkips) == 0 {
			fmt.Fprintln(opts.Stdout, "raft-plan: nothing to raft (no prepared issue without a raft)")
		}
		return nil
	}

	takenRafts := make(map[string]bool)
	for _, it := range ScanItems(opts.Dir, tracker.Registry) {
		if it.Kind != "raft" {
			continue
		}
		raw, rerr := os.ReadFile(filepath.Join(opts.Dir, filepath.FromSlash(it.Path+"/"+it.ID+".md")))
		if rerr != nil {
			continue
		}
		if s := cli.LenientFront(string(raw))["slug"]; s != "" {
			takenRafts[s] = true
		}
	}
	plan := PlanCoupledRaftsScopedWithSlugs(clusterIssues, clusterRafts, closureIDs, takenRafts)
	for _, p := range plan.Proposals {
		fmt.Fprintln(opts.Stdout, FormatProposal(p))
	}
	for _, s := range plan.Skips {
		fmt.Fprintln(opts.Stdout, s.Reason)
	}
	if !apply || len(plan.Proposals) == 0 {
		return nil
	}
	runner := opts.ApplyRunner
	if runner == nil {
		runner = defaultApplyRunner(opts)
	}
	for _, p := range plan.Proposals {
		if err := runner(ctx, proposalArgs(p)); err != nil {
			return silentFailError{}
		}
	}
	return nil
}
