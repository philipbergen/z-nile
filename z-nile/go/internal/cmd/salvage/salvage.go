package salvage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/fsx"
	"znile/internal/projects"
	"znile/internal/store"
)

type notStartedErr struct{}

// Error implements the error interface.
func (notStartedErr) Error() string { return "not started" }

// Run executes `./zn salvage <R-id> --from <stopped-R-id>` and returns its exit code (0, 1, or 75).
func Run(ctx context.Context, env guardutil.Env, args []string) int {
	e := env.Normalized()
	if err := runSalvage(ctx, e, args); err != nil {
		if errors.Is(err, notStartedErr{}) {
			return deliveryutil.ExitGateNotStarted(e.Stderr)
		}
		return stateutil.WriteErr(e.Stderr, "salvage", err)
	}
	return 0
}

func runSalvage(ctx context.Context, e guardutil.Env, args []string) error {
	pos, opts := cli.ParseFlags(args, nil)
	for k := range opts {
		if k != "--from" {
			return stateutil.CLIFailf("salvage: unknown option %s", k)
		}
	}
	if len(pos) != 1 {
		return stateutil.CLIFail("usage: salvage <R-id> --from <stopped-R-id>")
	}
	toID := pos[0]
	fromList := opts["--from"]
	if len(fromList) != 1 || fromList[0] == "" {
		return stateutil.CLIFail("usage: salvage <R-id> --from <stopped-R-id>")
	}
	fromID := fromList[0]
	if err := cli.RefuseInMainCheckout(ctx, e.RepoRoot, e.Environ, "salvage", toID, fmt.Sprintf("./zn salvage %s --from %s", toID, fromID)); err != nil {
		return stateutil.CLIFail(err.Error())
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	toRaft, err := tracker.Get(toID)
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if toRaft.Kind != store.KindRaft {
		return stateutil.CLIFailf("%s is not a raft", toRaft.ID)
	}
	if toRaft.ID == fromID {
		return stateutil.CLIFailf("cannot salvage %s from itself", toRaft.ID)
	}
	if !store.IsRaftID(fromID) {
		return stateutil.CLIFailf("%s is not a raft id", fromID)
	}
	stOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	if err != nil {
		return err // never read a status git cannot give as clean (zz-arch Rule 7)
	}
	if stOut != "" {
		return stateutil.CLIFail("working tree is not clean")
	}
	gdOut, gdErr, gdCode, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "--absolute-git-dir")
	if err != nil || gdCode != 0 {
		return deliveryutil.GitFailure([]string{"rev-parse", "--absolute-git-dir"}, gdCode, gdOut, gdErr, err)
	}
	gd := strings.TrimSpace(gdOut)
	if guardutil.IsDir(filepath.Join(gd, "rebase-merge")) ||
		guardutil.IsDir(filepath.Join(gd, "rebase-apply")) ||
		guardutil.IsFile(filepath.Join(gd, "CHERRY_PICK_HEAD")) ||
		guardutil.IsFile(filepath.Join(gd, "MERGE_HEAD")) {
		return stateutil.CLIFail("git operation in progress in this worktree")
	}
	hasOrigin := cli.HasOrigin(ctx, e.RepoRoot, e.Environ)
	if hasOrigin {
		if gout, fErr, fCode, ferr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin"); ferr != nil || fCode != 0 {
			return deliveryutil.GitFailure([]string{"fetch", "--quiet", "origin"}, fCode, gout, fErr, ferr)
		}
	}
	if toRaft.State != store.StateActive {
		return stateutil.CLIFailf("%s is %s, not active: run ./zn ready %s first", toRaft.ID, toRaft.State, toRaft.ID)
	}
	roots := tracker.Roots()
	mainRef, err := mainRefOf(ctx, e)
	if err != nil {
		return err
	}
	if hasOrigin && !existsAtAnyRoot(ctx, e, "origin/main", []string{fmt.Sprintf("rafts/active/%s/%s.md", toRaft.ID, toRaft.ID)}, roots) {
		return stateutil.CLIFailf("%s is not active on origin/main: run ./zn ready %s and ./zn sync", toRaft.ID, toRaft.ID)
	}

	stopInfo, err := readStopInfo(ctx, e, fromID, mainRef, roots)
	if err != nil {
		return err
	}
	mainTip, okMain := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, mainRef)
	if !okMain || mainTip == "" {
		return stateutil.CLIFailf("no %s", mainRef)
	}
	oldCommits := readOldFinishCommits(ctx, e, tracker, fromID, mainTip)
	ordered, err := deliveryutil.OrderedMembers(e.RepoRoot, tracker, *toRaft)
	if err != nil {
		return err
	}
	extraDeps := collectExtraDeps(e.RepoRoot, tracker, ordered)
	targets, err := buildTargets(ctx, e, tracker, *toRaft, ordered, oldCommits)
	if err != nil {
		return err
	}
	plan := PlanSalvage(toRaft.ID, stopInfo, targets, extraDeps)
	if plan.Refusal != "" {
		return stateutil.CLIFail(plan.Refusal)
	}
	if plan.AllFinished {
		fmt.Fprintf(e.Stdout, "%s: all eligible layers already finished; nothing to salvage\n", toRaft.ID)
		return nil
	}

	if guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, toRaft.ID).On != "" {
		if _, err := deliveryutil.BuildBase(ctx, e, tracker, *toRaft); err != nil {
			return err
		}
	}
	startBranch, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if err != nil {
		return err
	}
	startSHA, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	onto, prBase, err := guardutil.RaftBase(ctx, e.RepoRoot, e.Environ, tracker, toRaft.ID)
	if err != nil {
		return stateutil.CLIFail(err.Error())
	}
	salvagedLayers := make([]string, 0)

	for _, step := range plan.Steps {
		if step.Action == "skip-finished" {
			tip, _ := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, guardutil.Layer{
				Raft:     toRaft.ID,
				Position: step.Position,
				Issue:    step.ID,
				Name:     step.Branch,
			})
			onto = tip
			prBase = step.Branch
			continue
		}
		if step.Action == "stop-blocked" || step.Action == "stop-uneligible" {
			reason := step.Reason
			if reason == "" {
				reason = "not eligible"
			}
			fmt.Fprintf(e.Stdout, "skipped %s: %s\n", step.ID, reason)
			break
		}

		origLocal, hasOrigLocal := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/heads/"+step.Branch)
		// rollbackLayer follows legacy rollbackLayer: the clean-up steps (cherry-pick --quit, reset, clean, branch -D)
		// are best effort as sh.run is, and the moves back (switch, reset to the original tip) raise as sh.git does, so
		// a rollback that could not put the branch back says so instead of reporting a clean roll back.
		rollbackLayer := func() error {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "cherry-pick", "--quit")
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "reset", "--hard", "HEAD")
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "clean", "-fd")
			git := func(args ...string) error {
				_, gerr := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, args...)
				return gerr
			}
			if hasOrigLocal && origLocal != "" {
				if err := git("switch", "--quiet", step.Branch); err != nil {
					return err
				}
				return git("reset", "--hard", origLocal)
			}
			var swErr error
			if len(salvagedLayers) > 0 {
				swErr = git("switch", "--quiet", salvagedLayers[len(salvagedLayers)-1])
			} else if startBranch != "" && startBranch != step.Branch {
				swErr = git("switch", "--quiet", startBranch)
			} else {
				swErr = git("switch", "--quiet", "--detach", startSHA)
			}
			if swErr != nil {
				return swErr
			}
			if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/heads/"+step.Branch); ok {
				_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "-D", step.Branch)
			}
			return nil
		}

		if hasOrigLocal && origLocal != "" {
			if gout, sErr, sCode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", step.Branch); serr != nil || sCode != 0 {
				return deliveryutil.GitFailure([]string{"switch", "--quiet", step.Branch}, sCode, gout, sErr, serr)
			}
			if gout, rErr, rCode, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "reset", "--hard", onto); rerr != nil || rCode != 0 {
				return deliveryutil.GitFailure([]string{"reset", "--hard", onto}, rCode, gout, rErr, rerr)
			}
		} else {
			if gout, sErr, sCode, serr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", "-c", step.Branch, onto); serr != nil || sCode != 0 {
				return deliveryutil.GitFailure([]string{"switch", "--quiet", "-c", step.Branch, onto}, sCode, gout, sErr, serr)
			}
		}

		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "-c", "rerere.enabled=false", "cherry-pick", "--no-commit", step.FromSHA)
		if err := stripExcludedPaths(ctx, e, fromID, step.ID, roots); err != nil {
			return err
		}

		unmergedOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "diff", "--name-only", "--diff-filter=U")
		unmerged := splitNonEmpty(unmergedOut)
		if len(unmerged) > 0 {
			keptMsg := ""
			if len(salvagedLayers) > 0 {
				keptMsg = fmt.Sprintf(" (already salvaged: %s)", strings.Join(salvagedLayers, ", "))
			}
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFailf("salvage stopped on conflict in %s: %s%s; resolve manually with ./zn start %s", step.Branch, strings.Join(unmerged, ", "), keptMsg, toRaft.ID)
		}

		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "cherry-pick", "--quit")
		porcOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
		if err != nil {
			return err
		}
		if porcOut == "" {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFailf("salvage %s: cherry-pick of %s produced no changes", step.Branch, step.FromSHA)
		}

		issue, err := tracker.Get(step.ID)
		if err != nil {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.EngineErr(err)
		}
		if dropped, gerr := deliveryutil.GuessesKept(ctx, e, *issue, []string{"origin/main", "origin/" + step.Branch}); gerr != nil {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.EngineErr(gerr)
		} else if dropped != "" {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFail(dropped)
		}
		if drift, derr := checkApproval(ctx, e, tracker.Registry, *toRaft, *issue); derr != nil {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return derr
		} else if drift != "" {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFail(drift)
		}
		okCheck, checkCode, checkErr := deliveryutil.RunCheck(ctx, e, *issue, nil)
		if checkErr != nil {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return checkErr
		}
		if !okCheck {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			if checkCode == deliveryutil.ExitNotStarted {
				return notStartedErr{}
			}
			return stateutil.CLIFailf("%s check.sh failed; rolled back %s", issue.ID, step.Branch)
		}

		if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "add", "-A"); err != nil {
			return err
		}
		pathsOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "diff", "--cached", "--name-only", "HEAD")
		if err != nil {
			return err
		}
		paths := splitNonEmpty(pathsOut)
		if len(paths) == 0 {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFailf("%s: nothing to finish", issue.ID)
		}
		if err := deliveryutil.WatchCapture(ctx, e, issue.ID, issue.Dir+"/acceptance", paths); err != nil {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return err
		}

		specOK, specCode, specErr, specFail := runAffectedSpecs(ctx, e, tracker, *issue, paths)
		if specFail != nil {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return specFail
		}
		if !specOK {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			if specCode == deliveryutil.ExitNotStarted {
				return notStartedErr{}
			}
			return stateutil.CLIFail(specErr)
		}

		if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "add", "-A"); err != nil {
			return err
		}
		cachedOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "diff", "--cached", "--name-only")
		if err != nil {
			return err
		}
		if cachedOut == "" {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return stateutil.CLIFailf("%s: nothing to finish", issue.ID)
		}
		message := guardutil.FinishSubject(issue.ID, guardutil.IssueTitle(e.RepoRoot, *issue))
		if gout, cErr, cCode, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "-m", message); cerr != nil || cCode != 0 {
			if rerr := rollbackLayer(); rerr != nil {
				return rerr
			}
			return deliveryutil.GitFailure([]string{"commit", "--quiet", "-m", message}, cCode, gout, cErr, cerr)
		}
		newTip, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
		if err != nil {
			return err
		}
		if hasOrigin {
			if !guardutil.Owns(step.Branch, toRaft.ID) {
				return stateutil.CLIFailf("%s is not a layer of %s", step.Branch, toRaft.ID)
			}
			remote, hasRem := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+step.Branch)
			var pErr string
			var pCode int
			var perr error
			if hasRem && remote != "" {
				_, pErr, pCode, perr = cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "--force-with-lease=refs/heads/"+step.Branch+":"+remote, "origin", step.Branch)
			} else {
				_, pErr, pCode, perr = cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", "-u", "origin", step.Branch)
			}
			if perr != nil || pCode != 0 {
				return stateutil.EngineErr(fmt.Errorf("git push failed: %s", strings.TrimSpace(pErr)))
			}
			deliveryutil.NotePushed(ctx, e, step.Branch, newTip)
			members, _ := tracker.Members(toRaft.ID)
			raftRaw, _ := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(toRaft.Doc)))
			ftitle := cli.LenientFront(string(raftRaw))["title"]
			if ftitle == "" {
				ftitle = toRaft.Slug
			}
			if err := deliveryutil.PushAndOpenPR(ctx, e, *toRaft, members, step.Branch, ftitle, true, prBase, message); err != nil {
				return err
			}
		}
		deliveryutil.DefaultEmitter().Emit(ctx, e, "layer-finished", map[string]any{
			"unit":  issue.ID,
			"raft":  toRaft.ID,
			"round": step.Position,
		})
		salvagedLayers = append(salvagedLayers, step.Branch)
		fmt.Fprintf(e.Stdout, "salvaged %s: %s\n", step.Branch, message)
		onto = newTip
		prBase = step.Branch
	}

	fmt.Fprintf(e.Stdout, "salvaged %d layer(s) into %s from %s\n", len(salvagedLayers), toRaft.ID, fromID)
	return nil
}

func checkApproval(ctx context.Context, e guardutil.Env, reg projects.Registry, raft, issue store.Item) (string, error) {
	if guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID).Lands {
		gap, err := deliveryutil.ApprovalGap(e.RepoRoot, reg, issue)
		if err != nil {
			return "", err
		}
		if gap != "" {
			fmt.Fprintf(e.Stdout, "note: %s is not approved (%s): %s will wait for ./zn approve %s before it lands\n", issue.ID, gap, raft.ID, issue.ID)
		}
		return "", nil
	}
	_, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "refs/remotes/origin/main:"+issue.Dir+"/"+query.ApprovalFile)
	onMain := err == nil && code == 0
	return deliveryutil.ApprovalRefusal(e.RepoRoot, reg, issue, onMain), nil
}

func splitNonEmpty(text string) []string {
	out := make([]string, 0)
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func isAncestor(ctx context.Context, e guardutil.Env, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	_, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", "--is-ancestor", a, b)
	return err == nil && code == 0
}

func showAtAnyRoot(ctx context.Context, e guardutil.Env, rev string, rels, roots []string) (string, bool) {
	for _, root := range roots {
		for _, rel := range rels {
			out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show", fmt.Sprintf("%s:%s/%s", rev, root, rel))
			if err == nil && code == 0 {
				return out, true
			}
		}
	}
	return "", false
}

func existsAtAnyRoot(ctx context.Context, e guardutil.Env, rev string, rels, roots []string) bool {
	for _, root := range roots {
		for _, rel := range rels {
			_, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", fmt.Sprintf("%s:%s/%s", rev, root, rel))
			if err == nil && code == 0 {
				return true
			}
		}
	}
	return false
}

func mainRefOf(ctx context.Context, e guardutil.Env) (string, error) {
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); ok {
		return "origin/main", nil
	}
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "main"); ok {
		return "main", nil
	}
	return "", stateutil.CLIFail("no main branch")
}

func readStopInfo(ctx context.Context, e guardutil.Env, fromID, mainRef string, roots []string) (*StopInfo, error) {
	if existsAtAnyRoot(ctx, e, mainRef, []string{fmt.Sprintf("rafts/active/%s/%s.md", fromID, fromID)}, roots) {
		return nil, stateutil.CLIFailf("%s is active on %s, not stopped", fromID, mainRef)
	}
	if existsAtAnyRoot(ctx, e, mainRef, []string{fmt.Sprintf("rafts/done/%s/%s.md", fromID, fromID)}, roots) {
		return nil, stateutil.CLIFailf("%s is done on %s, not stopped", fromID, mainRef)
	}
	out, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ,
		"log", "--first-parent", "-1", "-E",
		fmt.Sprintf("--grep=^tracker: (ready|stop) %s ", fromID),
		"--format=%H%x09%s",
		mainRef,
	)
	line := ""
	if err == nil && code == 0 {
		line = strings.TrimSpace(out)
	}
	stopSHA, subject, ok := strings.Cut(line, "\t")
	if !ok || stopSHA == "" {
		return nil, stateutil.CLIFailf("%s was not stopped with a raise on %s", fromID, mainRef)
	}
	beforeRaft, hasBefore := showAtAnyRoot(ctx, e, stopSHA+"^", []string{
		fmt.Sprintf("rafts/active/%s/%s.md", fromID, fromID),
		fmt.Sprintf("rafts/%s/%s.md", fromID, fromID),
	}, roots)
	afterRaft, hasAfter := showAtAnyRoot(ctx, e, stopSHA, []string{
		fmt.Sprintf("rafts/%s/%s.md", fromID, fromID),
		fmt.Sprintf("rafts/active/%s/%s.md", fromID, fromID),
	}, roots)
	var beforeIDs []string
	if hasBefore {
		beforeIDs = frontmatter.IDList(cli.LenientFront(beforeRaft)["issues"])
	}
	members := make([]StopMember, 0, len(beforeIDs))
	for _, id := range beforeIDs {
		bDoc, bOK := showAtAnyRoot(ctx, e, stopSHA+"^", []string{
			fmt.Sprintf("issues/active/%s/%s.md", id, id),
			fmt.Sprintf("issues/%s/%s.md", id, id),
		}, roots)
		aDoc, aOK := showAtAnyRoot(ctx, e, stopSHA, []string{
			fmt.Sprintf("issues/%s/%s.md", id, id),
			fmt.Sprintf("issues/active/%s/%s.md", id, id),
		}, roots)
		members = append(members, StopMember{
			ID:        id,
			BeforeDoc: bDoc,
			HasBefore: bOK,
			AfterDoc:  aDoc,
			HasAfter:  aOK,
		})
	}
	info, msg := ParseStopCommit(fromID, subject, beforeRaft, hasBefore, afterRaft, hasAfter, members)
	if info == nil {
		return nil, stateutil.CLIFail(msg)
	}
	return info, nil
}

type oldFinish struct {
	branch    string
	finishSHA string
}

func readOldFinishCommits(ctx context.Context, e guardutil.Env, tracker *store.Tracker, fromID, mainTip string) map[string]oldFinish {
	layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, fromID)
	byPos := make(map[int]guardutil.Layer, len(layers))
	for _, l := range layers {
		byPos[l.Position] = l
	}
	out := make(map[string]oldFinish)
	for _, layer := range layers {
		tip, ok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, layer)
		if !ok || tip == "" {
			continue
		}
		base := ""
		if layer.Position == 1 {
			baseName := fromID + "/base"
			baseRef, hasBase := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+baseName)
			if !hasBase {
				baseRef, hasBase = guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, baseName)
			}
			if hasBase && isAncestor(ctx, e, baseRef, tip) {
				base = baseRef
			} else if mbOut, _, mbCode, mbErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-base", mainTip, tip); mbErr == nil && mbCode == 0 {
				base = strings.TrimSpace(mbOut)
			}
		} else if prev, ok := byPos[layer.Position-1]; ok {
			base, _ = guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, prev)
		}
		if base != "" {
			if fsha, fok := guardutil.LayerFinishSHA(ctx, e.RepoRoot, e.Environ, tracker, layer, base, ""); fok && fsha != "" {
				out[layer.Issue] = oldFinish{branch: layer.Name, finishSHA: fsha}
			}
		}
	}
	return out
}

func collectExtraDeps(repoRoot string, tracker *store.Tracker, ordered []store.Item) map[string][]string {
	out := make(map[string][]string)
	visited := make(map[string]bool)
	var visit func(item store.Item)
	visit = func(item store.Item) {
		if visited[item.ID] {
			return
		}
		visited[item.ID] = true
		raw, _ := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(item.Doc)))
		deps := frontmatter.IDList(cli.LenientFront(string(raw))["depends_on"])
		out[item.ID] = deps
		for _, depID := range deps {
			if store.IsIssueID(depID) {
				if depItem, err := tracker.Find(depID); err == nil && depItem != nil {
					visit(*depItem)
				}
			}
		}
	}
	for _, item := range ordered {
		visit(item)
	}
	return out
}

func tipFinished(ctx context.Context, e guardutil.Env, tracker *store.Tracker, layer guardutil.Layer, belowTip, tip string) bool {
	if belowTip == "" || tip == "" {
		return false
	}
	fsha, ok := guardutil.LayerFinishSHA(ctx, e.RepoRoot, e.Environ, tracker, layer, belowTip, tip)
	return ok && fsha != ""
}

func tipHasWork(ctx context.Context, e guardutil.Env, tracker *store.Tracker, layer guardutil.Layer, belowTip, tip, toRaftID string) (bool, error) {
	if tip == "" {
		return false, nil
	}
	if belowTip == "" {
		return true, nil
	}
	cntOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "rev-list", "--count", belowTip+".."+tip)
	if err != nil {
		return false, err
	}
	count, _ := strconv.Atoi(cntOut)
	if count == 0 {
		return false, nil
	}
	if tipFinished(ctx, e, tracker, layer, belowTip, tip) {
		return false, nil
	}
	subjOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "log", "-1", "--format=%s", tip)
	if err != nil {
		return false, err
	}
	diffOut, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "diff-tree", "--no-commit-id", "--name-only", "-r", tip)
	if err != nil {
		return false, err
	}
	return !IsEmptyStartOnly(count, subjOut, splitNonEmpty(diffOut), toRaftID), nil
}

func buildTargets(ctx context.Context, e guardutil.Env, tracker *store.Tracker, toRaft store.Item, ordered []store.Item, oldCommits map[string]oldFinish) ([]TargetMember, error) {
	existing := make(map[int]guardutil.Layer)
	for _, l := range guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, toRaft.ID) {
		existing[l.Position] = l
	}
	baseTip, _, err := guardutil.RaftBase(ctx, e.RepoRoot, e.Environ, tracker, toRaft.ID)
	if err != nil {
		return nil, stateutil.CLIFail(err.Error())
	}
	below := baseTip
	out := make([]TargetMember, 0, len(ordered))
	for i, issue := range ordered {
		pos := i + 1
		branch := guardutil.Branch(toRaft.ID, pos, issue.ID)
		layerObj := guardutil.Layer{Raft: toRaft.ID, Position: pos, Issue: issue.ID, Name: branch}
		localTip, hasLocal := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/heads/"+branch)
		remoteTip, hasRemote := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/remotes/origin/"+branch)
		var finished bool
		switch {
		case hasLocal && hasRemote:
			finished = tipFinished(ctx, e, tracker, layerObj, below, localTip) && tipFinished(ctx, e, tracker, layerObj, below, remoteTip)
		case hasLocal:
			finished = tipFinished(ctx, e, tracker, layerObj, below, localTip)
		default:
			finished = tipFinished(ctx, e, tracker, layerObj, below, remoteTip)
		}
		hasWork := false
		if !finished {
			localWork, werr := tipHasWork(ctx, e, tracker, layerObj, below, localTip, toRaft.ID)
			if werr != nil {
				return nil, werr
			}
			hasWork = localWork
			if !hasWork {
				remoteWork, rerr := tipHasWork(ctx, e, tracker, layerObj, below, remoteTip, toRaft.ID)
				if rerr != nil {
					return nil, rerr
				}
				hasWork = remoteWork
			}
		}
		old := oldCommits[issue.ID]
		out = append(out, TargetMember{
			ID:            issue.ID,
			Position:      pos,
			Branch:        branch,
			Finished:      finished,
			HasWork:       hasWork,
			FromBranch:    old.branch,
			FromFinishSHA: old.finishSHA,
		})
		if ex, ok := existing[pos]; ok {
			below, _ = guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, ex)
		} else {
			below = ""
		}
	}
	return out, nil
}

func collectChangedPaths(ctx context.Context, e guardutil.Env) []string {
	seen := make(map[string]bool)
	out := make([]string, 0)
	cmds := [][]string{
		{"diff", "--name-only", "--diff-filter=U"},
		{"diff", "--cached", "--name-only", "HEAD"},
		{"diff", "--name-only", "HEAD"},
		{"ls-files", "--others", "--exclude-standard"},
	}
	for _, argv := range cmds {
		stdout, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, argv...)
		if err == nil && code == 0 {
			for _, p := range splitNonEmpty(stdout) {
				if !seen[p] {
					seen[p] = true
					out = append(out, p)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

// stripExcludedPaths drops the paths salvage must not carry (the old raft, sibling issues, sequestered files): a
// checkout or removal that fails is returned, never left in the layer (legacy sh.git and fs.removeFile raise).
func stripExcludedPaths(ctx context.Context, e guardutil.Env, fromID, issueID string, roots []string) error {
	for _, p := range collectChangedPaths(ctx, e) {
		if !IsExcludedPath(p, fromID, issueID, roots) {
			continue
		}
		if _, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", "HEAD:"+p); err == nil && code == 0 {
			if _, err := deliveryutil.Git(ctx, e.RepoRoot, e.Environ, "checkout", "HEAD", "--", p); err != nil {
				return err
			}
		} else {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "rm", "-f", "--quiet", "--", p)
			abs := filepath.Join(e.RepoRoot, filepath.FromSlash(p))
			if guardutil.IsFile(abs) {
				if err := os.Remove(abs); err != nil {
					return stateutil.EngineErr(err)
				}
			}
		}
	}
	return nil
}

func runAffectedSpecs(ctx context.Context, e guardutil.Env, tracker *store.Tracker, issue store.Item, paths []string) (bool, int, string, error) {
	resultsRel := issue.Dir + "/results.txt"
	resultsAbs := filepath.Join(e.RepoRoot, filepath.FromSlash(resultsRel))
	if err := fsx.ReplaceFile(resultsAbs, nil, 0o644); err != nil {
		return false, 1, "", stateutil.EngineErr(err)
	}
	if deliveryutil.DoneGate(e.Environ) == "promoted" {
		fmt.Fprintf(e.Stdout, "salvage: inside a spec run, so affected specs are skipped for %s\n", issue.ID)
		return true, 0, "", nil
	}
	for _, project := range tracker.Registry.Projects {
		argv := append([]string{"run", "z-nile/affected", "--", "--project", project.Name, "--own-acceptance"}, paths...)
		out, errOut, code, err := deliveryutil.CaptureCommand(ctx, e.RepoRoot, e.Environ, "lune", argv...)
		if err != nil || code != 0 {
			_ = os.Remove(resultsAbs)
			return false, 1, fmt.Sprintf("affected failed: %s", errOut), nil
		}
		specs := splitNonEmpty(out)
		if len(specs) > 0 {
			runArgs := append([]string{"run", "z-nile/specs", "--", "run", "--project", project.Name, "--out", resultsRel, "--"}, specs...)
			ok, sCode := deliveryutil.StreamCommand(ctx, e.RepoRoot, e.Environ, e.Stdout, e.Stderr, "lune", runArgs...)
			if !ok {
				_ = os.Remove(resultsAbs)
				return false, sCode, fmt.Sprintf("%s: a spec the watch map selects is red", issue.ID), nil
			}
		}
	}
	return true, 0, "", nil
}
