package deliveryutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"znile/internal/added"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/frontmatter"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// DoneAttempts is the maximum number of CAS landing attempts ./zn done makes when main advances concurrently.
const DoneAttempts = 9

// CommitRow represents a commit subject and first-parent SHA for rebase upstream calculation.
type CommitRow struct {
	Subject string
	Parent  string
}

var (
	finalReviewNumRe = regexp.MustCompile(`^final-review-(\d+)\.md$`)
	verdictLineRe    = regexp.MustCompile(`\n[Vv]erdict:[ \t]*([A-Za-z]+)`)
)

// MemberSpecs returns raft's members as query.OrderMember specs and an ID-to-Item map.
func MemberSpecs(dir string, tracker *store.Tracker, raft store.Item) ([]query.OrderMember, map[string]store.Item, error) {
	members, err := tracker.Members(raft.ID)
	if err != nil {
		return nil, nil, stateutil.EngineErr(err)
	}
	byID := make(map[string]store.Item, len(members))
	specs := make([]query.OrderMember, 0, len(members))
	for _, m := range members {
		byID[m.ID] = m
		raw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(m.Doc)))
		fm := cli.LenientFront(string(raw))
		specs = append(specs, query.OrderMember{
			ID:        m.ID,
			DependsOn: frontmatter.IDList(fm["depends_on"]),
		})
	}
	return specs, byID, nil
}

// OrderProblem validates raft's Order & dependencies text against its members' specs.
func OrderProblem(dir string, tracker *store.Tracker, raft store.Item) error {
	specs, _, err := MemberSpecs(dir, tracker, raft)
	if err != nil {
		return err
	}
	raftRaw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	if err != nil {
		return stateutil.EngineErr(err)
	}
	if oerr := query.OrderProblem(raft.ID, trackerfmt.OrderSection(string(raftRaw)), specs); oerr != nil {
		return stateutil.CLIFail(oerr.Error())
	}
	return nil
}

// Order returns raft's members in its declared Order & dependencies sequence.
func Order(dir string, tracker *store.Tracker, raft store.Item) ([]store.Item, error) {
	specs, byID, err := MemberSpecs(dir, tracker, raft)
	if err != nil {
		return nil, err
	}
	raftRaw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	if err != nil {
		return nil, stateutil.EngineErr(err)
	}
	ids, err := query.OrderMembers(raft.ID, trackerfmt.OrderSection(string(raftRaw)), specs)
	if err != nil {
		return nil, stateutil.CLIFail(err.Error())
	}
	out := make([]store.Item, 0, len(ids))
	for _, id := range ids {
		if m, ok := byID[id]; ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// OrderedMembers returns raft's members in execution order (with added issues placed by before:/last).
func OrderedMembers(dir string, tracker *store.Tracker, raft store.Item) ([]store.Item, error) {
	items, _, err := query.OrderedRaftMembers(context.Background(), dir, nil, tracker, raft)
	return items, err
}

// OrderedMembersWithFacts returns raft's members and their added.Fact metadata in execution order.
func OrderedMembersWithFacts(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) ([]store.Item, []added.Fact, error) {
	e := env.Normalized()
	return query.OrderedRaftMembers(ctx, e.RepoRoot, e.Environ, tracker, raft)
}

// NotePushed updates refs/zn/pushed/<branch> to sha when branch is a valid layer branch.
func NotePushed(ctx context.Context, env guardutil.Env, branch, sha string) {
	e := env.Normalized()
	if _, ok := guardutil.ParseLayer(branch); ok && sha != "" {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "update-ref", "refs/zn/pushed/"+branch, sha)
	}
}

// PushedTip returns the SHA recorded at refs/zn/pushed/<branch>, or "".
func PushedTip(ctx context.Context, env guardutil.Env, branch string) string {
	e := env.Normalized()
	sha, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/zn/pushed/"+branch)
	if !ok {
		return ""
	}
	return sha
}

// CanMergeCleanly performs a read-only git merge-tree --write-tree check between onto and tip.
func CanMergeCleanly(ctx context.Context, env guardutil.Env, onto, tip string) (bool, string) {
	if onto == "" || tip == "" {
		return false, "missing commit for merge check"
	}
	e := env.Normalized()
	stdout, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge-tree", "--write-tree", onto, tip)
	if err == nil && code == 0 {
		return true, ""
	}
	return false, strings.TrimSpace(stderr + "\n" + stdout)
}

// OldShapeRefusal returns a refusal if origin holds an unmigrated single-branch raft branch.
func OldShapeRefusal(ctx context.Context, env guardutil.Env, raft store.Item) string {
	e := env.Normalized()
	if len(guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)) > 0 {
		return ""
	}
	old := raft.ID + "-" + raft.Slug
	sha, okS := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+old)
	base, okB := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main")
	if !okS || !okB || sha == base {
		return ""
	}
	logOut, _, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "log", "--format=%s", base+".."+sha)
	if err == nil && code == 0 && strings.Contains(logOut, "tracker: start "+raft.ID) {
		return fmt.Sprintf("%s is an active raft in the old single-branch shape (%s) and is not migrated. It is being stopped separately.", raft.ID, old)
	}
	return ""
}

// BuildBase builds and pushes <R>/base for a raft readied --on one or more bases, returning its SHA or "".
func BuildBase(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) (string, error) {
	e := env.Normalized()
	rec := guardutil.ReadyRecordOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	ons := append([]string(nil), rec.Ons...)
	if len(ons) == 0 && rec.On != "" {
		ons = []string{rec.On}
	}
	if len(ons) == 0 {
		return "", nil
	}
	sort.Strings(ons)
	_, prBase, err := guardutil.RaftBase(ctx, e.RepoRoot, e.Environ, tracker, raft.ID)
	if err != nil {
		return "", stateutil.CLIFail(err.Error())
	}
	name := raft.ID + "/base"
	have, okHave := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+name)
	if !okHave {
		have, okHave = guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, name)
	}
	if okHave && prBase != name {
		return "", nil
	}
	mainRef := "main"
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); ok {
		mainRef = "origin/main"
	}
	unlanded := make([]string, 0, len(ons))
	anyLanded := false
	for _, onID := range ons {
		done := false
		for _, root := range tracker.Roots() {
			doc := fmt.Sprintf("%s/%s.md", store.DirFor(store.KindRaft, store.StateDone, onID, root), onID)
			if _, _, code, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "cat-file", "-e", mainRef+":"+doc); cerr == nil && code == 0 {
				done = true
				break
			}
		}
		if done {
			anyLanded = true
		} else {
			unlanded = append(unlanded, onID)
		}
	}
	if len(unlanded) == 0 {
		return "", nil
	}
	tipByID := make(map[string]string, len(unlanded)+1)
	for _, onID := range unlanded {
		layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, onID)
		top, ok := guardutil.OrderedTopLayer(ctx, e.RepoRoot, e.Environ, nil, onID, layers)
		if !ok {
			return "", nil
		}
		tip, okTip := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, top)
		if !okTip || tip == "" {
			return "", stateutil.CLIFailf("%s has no tip", top.Name)
		}
		tipByID[onID] = tip
	}
	mainSHA := ""
	if anyLanded {
		var merr error
		mainSHA, merr = guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
		if merr != nil {
			return "", stateutil.CLIFail(merr.Error())
		}
	}
	tipKeys := append([]string(nil), unlanded...)
	if anyLanded {
		tipKeys = append(tipKeys, "main")
	}
	sort.Strings(tipKeys)
	entries := make([]string, 0, len(tipKeys))
	for _, k := range tipKeys {
		if k == "main" {
			entries = append(entries, "main="+mainSHA)
		} else {
			entries = append(entries, k+"="+tipByID[k])
		}
	}
	baseTipsLine := "Base-Tips: " + strings.Join(entries, " ")
	if okHave {
		bodyOut, _, bCode, bErr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "log", "-1", "--format=%B", have)
		if bErr == nil && bCode == 0 {
			hasTrailer := false
			for _, line := range strings.Split(bodyOut, "\n") {
				if strings.HasPrefix(line, "Base-Tips: ") {
					hasTrailer = true
					if strings.TrimSpace(line) == baseTipsLine {
						return have, nil
					}
				}
			}
			if !hasTrailer && len(unlanded) == 1 && !anyLanded {
				if parent, okP := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, have+"^"); okP && parent == tipByID[unlanded[0]] {
					return have, nil
				}
			}
		}
	}
	members, err := OrderedMembers(e.RepoRoot, tracker, raft)
	if err != nil {
		return "", err
	}
	items := make([]store.Item, 0, 1+len(members))
	items = append(items, raft)
	items = append(items, members...)
	branchOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	branch := strings.TrimSpace(branchOut)
	back := branch
	if back == "" {
		headOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
		back = strings.TrimSpace(headOut)
	}
	startID := unlanded[0]
	startTip := tipByID[unlanded[0]]
	mergeIDs := unlanded[1:]
	if anyLanded {
		startID = "main"
		startTip = mainSHA
		mergeIDs = unlanded
	}
	if _, stderr, code, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", "--detach", startTip); rerr != nil || code != 0 {
		return "", stateutil.CLIFailf("git switch --detach %s: %s", startTip, strings.TrimSpace(stderr))
	}
	restore := func() {
		if branch != "" {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", back)
		} else {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", "--detach", back)
		}
	}
	mergedDesc := startID
	for _, mID := range mergeIDs {
		mTip := tipByID[mID]
		if stdout, stderr, mc, merr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--no-ff", "--no-edit", mTip); merr != nil || mc != 0 {
			_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "merge", "--abort")
			restore()
			detail := strings.TrimSpace(stderr + "\n" + stdout)
			return "", stateutil.CLIFailf("conflicting base rafts %s and %s while building %s: %s", mergedDesc, mID, name, detail)
		}
		mergedDesc += " " + mID
	}
	for _, item := range items {
		for _, st := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			dir := store.DirFor(item.Kind, st, item.ID, item.Root)
			if _, _, c, gerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "ls-files", "--error-unmatch", "--", dir); gerr == nil && c == 0 {
				if _, stderr, rc, rerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rm", "-r", "--quiet", "--", dir); rerr != nil || rc != 0 {
					restore()
					return "", stateutil.CLIFailf("git rm -r %s: %s", dir, strings.TrimSpace(stderr))
				}
			}
		}
		if _, stderr, cc, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "checkout", mainRef, "--", item.Dir); cerr != nil || cc != 0 {
			restore()
			return "", stateutil.CLIFailf("git checkout %s -- %s: %s", mainRef, item.Dir, strings.TrimSpace(stderr))
		}
	}
	msg := guardutil.BaseSubject(raft.ID, strings.Join(unlanded, " ")) + "\n\n" + baseTipsLine
	if _, stderr, cc, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "commit", "--quiet", "--allow-empty", "-m", msg); cerr != nil || cc != 0 {
		restore()
		return "", stateutil.CLIFailf("git commit base: %s", strings.TrimSpace(stderr))
	}
	shaOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-parse", "HEAD")
	sha := strings.TrimSpace(shaOut)
	restore()
	if _, stderr, bc, berr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "--force", name, sha); berr != nil || bc != 0 {
		return "", stateutil.CLIFailf("git branch --force %s: %s", name, strings.TrimSpace(stderr))
	}
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		lease := "--force-with-lease"
		if remote, okR := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+name); okR {
			lease = fmt.Sprintf("--force-with-lease=refs/heads/%s:%s", name, remote)
		}
		if _, stderr, pc, perr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "push", "--quiet", lease, "origin", fmt.Sprintf("refs/heads/%s:refs/heads/%s", name, name)); perr != nil || pc != 0 {
			return "", stateutil.CLIFailf("git push %s: %s", name, strings.TrimSpace(stderr))
		}
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin", name)
	}
	return sha, nil
}

// StartLayer determines the next layer to open or unfinished layer to resume for raft.
func StartLayer(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raft store.Item) (issue store.Item, pos int, branch, startAt, prBase string, err error) {
	e := env.Normalized()
	if cli.HasOrigin(ctx, e.RepoRoot, e.Environ) {
		_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "origin")
	}
	if why := OldShapeRefusal(ctx, e, raft); why != "" {
		return store.Item{}, 0, "", "", "", stateutil.CLIFail(why)
	}
	issues, facts, err := OrderedMembersWithFacts(ctx, e, tracker, raft)
	if err != nil {
		return store.Item{}, 0, "", "", "", err
	}
	if len(issues) == 0 {
		return store.Item{}, 0, "", "", "", stateutil.CLIFailf("%s has no issues", raft.ID)
	}
	factByID := make(map[string]added.Fact, len(facts))
	for _, f := range facts {
		factByID[f.ID] = f
	}
	allLayers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)
	byIssue := guardutil.LayersByIssue(allLayers)
	nextPos := guardutil.NextLayerPos(allLayers)
	firstTip := ""
	if l1, ok := byIssue[issues[0].ID]; ok {
		firstTip, _ = guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, l1)
	}
	baseTip, basePR, berr := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, firstTip, "")
	if berr != nil {
		return store.Item{}, 0, "", "", "", stateutil.CLIFail(berr.Error())
	}
	mainSHA, _ := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
	curOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	if cur, ok := guardutil.ParseLayer(strings.TrimSpace(curOut)); ok && cur.Raft == raft.ID {
		if _, exists := byIssue[cur.Issue]; exists {
			if !guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, cur.Issue) {
				below, pb, bErr := guardutil.LayerBelow(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, issues, allLayers, cur.Issue, mainSHA)
				if bErr == nil && below != "" && !guardutil.LayerFinished(ctx, e.RepoRoot, e.Environ, tracker, cur, below) {
					iss, gerr := tracker.Get(cur.Issue)
					if gerr != nil {
						return store.Item{}, 0, "", "", "", stateutil.EngineErr(gerr)
					}
					return *iss, cur.Position, cur.Name, "", pb, nil
				}
			}
		}
	}
	waitingID := ""
	var prevBuilt *guardutil.Layer
	var prevBuiltIssue *store.Item
	for i := range issues {
		iss := issues[i]
		if guardutil.Landed(ctx, e.RepoRoot, e.Environ, tracker, iss.ID) {
			continue
		}
		if existing, exists := byIssue[iss.ID]; exists {
			lCopy := existing
			iCopy := iss
			prevBuilt = &lCopy
			prevBuiltIssue = &iCopy
			continue
		}
		if added.IsWaiting(factByID[iss.ID]) {
			if waitingID == "" {
				waitingID = iss.ID
			}
			continue
		}
		if prevBuilt != nil {
			below := *prevBuilt
			belowTip, okT := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, below)
			if !okT || belowTip == "" {
				return store.Item{}, 0, "", "", "", stateutil.CLIFailf("%s has no tip", below.Name)
			}
			belowBase, _, bbErr := guardutil.LayerBelow(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, issues, allLayers, below.Issue, mainSHA)
			if bbErr != nil || belowBase == "" {
				return store.Item{}, 0, "", "", "", stateutil.CLIFailf("%s is not finished: zn finish %s", below.Issue, below.Issue)
			}
			if why := guardutil.CompleteReason(ctx, e.RepoRoot, e.Environ, tracker, raft, *prevBuiltIssue, below, belowBase, belowTip); why != "" {
				return store.Item{}, 0, "", "", "", stateutil.CLIFail(why)
			}
			st := below.Name
			if _, okRem := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+below.Name); okRem {
				st = "origin/" + below.Name
			}
			return iss, nextPos, guardutil.Branch(raft.ID, nextPos, iss.ID), st, below.Name, nil
		}
		if basePR != "main" {
			return iss, nextPos, guardutil.Branch(raft.ID, nextPos, iss.ID), baseTip, basePR, nil
		}
		st := ""
		if _, okOM := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/main"); okOM {
			st = "origin/main"
		} else if _, okM := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "main"); okM {
			st = "main"
		} else {
			mt, merr := guardutil.MainTip(ctx, e.RepoRoot, e.Environ)
			if merr != nil {
				return store.Item{}, 0, "", "", "", stateutil.CLIFail(merr.Error())
			}
			st = mt
		}
		return iss, nextPos, guardutil.Branch(raft.ID, nextPos, iss.ID), st, "main", nil
	}
	if waitingID != "" {
		return store.Item{}, 0, "", "", "", stateutil.CLIFailf("%s waits for the user: ./zn approve %s, or ./zn reject %s", raft.ID, waitingID, waitingID)
	}
	return store.Item{}, 0, "", "", "", stateutil.CLIFailf("%s is already active", raft.ID)
}

// DiffPaths returns changed file paths between base and HEAD.
func DiffPaths(ctx context.Context, env guardutil.Env, base string) ([]string, error) {
	e := env.Normalized()
	out, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "diff", "--name-only", base, "HEAD")
	if err != nil || code != 0 {
		return nil, stateutil.EngineErr(fmt.Errorf("git diff --name-only %s HEAD: %s", base, strings.TrimSpace(stderr)))
	}
	paths := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		if line != "" {
			paths = append(paths, line)
		}
	}
	return paths, nil
}

// CheckoutLayer switches the working tree to layer's local branch (creating it from origin/<layer> if absent).
func CheckoutLayer(ctx context.Context, env guardutil.Env, layer guardutil.Layer) error {
	e := env.Normalized()
	if _, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "refs/heads/"+layer.Name); ok {
		if _, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", layer.Name); err != nil || code != 0 {
			return stateutil.CLIFailf("git switch %s: %s", layer.Name, strings.TrimSpace(stderr))
		}
		return nil
	}
	remote, ok := guardutil.SHAOf(ctx, e.RepoRoot, e.Environ, "origin/"+layer.Name)
	if !ok {
		return stateutil.CLIFailf("%s is not on origin", layer.Name)
	}
	if _, stderr, code, err := cli.GitRun(ctx, e.RepoRoot, e.Environ, "switch", "--quiet", "-c", layer.Name, remote); err != nil || code != 0 {
		return stateutil.CLIFailf("git switch -c %s: %s", layer.Name, strings.TrimSpace(stderr))
	}
	return nil
}

// LatestReview finds the highest final-review-NNN.md round number in raft's directory.
func LatestReview(dir string, raft store.Item) (reviewPrefix, refutePrefix string, latest int) {
	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(raft.Dir)))
	if err == nil {
		for _, entry := range entries {
			if m := finalReviewNumRe.FindStringSubmatch(entry.Name()); m != nil {
				if n, nerr := strconv.Atoi(m[1]); nerr == nil && n > latest {
					latest = n
				}
			}
		}
	}
	return "final-review", "final-refute", latest
}

// ReviewVerdict reads the Verdict word from raft's latest final-review-NNN.md, or "" when missing.
func ReviewVerdict(dir string, raft store.Item) string {
	return ReviewVerdictSince(dir, raft, 1)
}

// ReviewVerdictSince reads the Verdict word from raft's latest final-review-NNN.md with round >= minRound, or "".
func ReviewVerdictSince(dir string, raft store.Item, minRound int) string {
	revPrefix, _, latest := LatestReview(dir, raft)
	if latest == 0 || latest < minRound {
		return ""
	}
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Dir), fmt.Sprintf("%s-%03d.md", revPrefix, latest)))
	if err != nil {
		return ""
	}
	if m := verdictLineRe.FindStringSubmatch("\n" + string(raw)); m != nil {
		return m[1]
	}
	return ""
}

// LayerReworkState classifies issueID's layer state in raftID as "backlog", "unfinished", or "finished" plus finish patch-id.
func LayerReworkState(ctx context.Context, env guardutil.Env, tracker *store.Tracker, raftID, issueID string) (string, string) {
	if raftID == "" {
		return "backlog", ""
	}
	e := env.Normalized()
	layers := guardutil.OrderedLayers(ctx, e.RepoRoot, e.Environ, tracker, raftID, guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raftID))
	if len(layers) == 0 {
		return "backlog", ""
	}
	firstTip, _ := guardutil.LocalOrOriginTip(ctx, e.RepoRoot, e.Environ, layers[0])
	base, _, err := guardutil.LayerOneBase(ctx, e.RepoRoot, e.Environ, tracker, raftID, firstTip, "")
	if err != nil {
		return "backlog", ""
	}
	for _, layer := range layers {
		tip, okTip := guardutil.LocalOrOriginTip(ctx, e.RepoRoot, e.Environ, layer)
		if layer.Issue == issueID {
			if !okTip || tip == "" || base == "" {
				return "backlog", ""
			}
			if finishSHA, okFin := guardutil.LayerFinishSHA(ctx, e.RepoRoot, e.Environ, tracker, layer, base, tip); okFin {
				pid, _ := guardutil.PatchID(ctx, e.RepoRoot, e.Environ, finishSHA)
				return "finished", pid
			}
			cntOut, _, ccode, cerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "rev-list", "--count", base+".."+tip)
			count := 0
			if cerr == nil && ccode == 0 {
				count, _ = strconv.Atoi(strings.TrimSpace(cntOut))
			}
			if count == 0 {
				return "backlog", ""
			}
			logOut, _, lcode, lerr := cli.GitRun(ctx, e.RepoRoot, e.Environ, "log", "--format=%s", base+".."+tip)
			if lerr == nil && lcode == 0 {
				allMeta := true
				anyLine := false
				for _, line := range strings.Split(logOut, "\n") {
					if line == "" {
						continue
					}
					anyLine = true
					if !strings.HasPrefix(line, "tracker: start") && !strings.HasPrefix(line, "tracker: approve") {
						allMeta = false
						break
					}
				}
				if anyLine && allMeta {
					return "backlog", ""
				}
			}
			return "unfinished", ""
		}
		base = tip
	}
	return "backlog", ""
}

// DoneConflict formats the merge conflict refusal for ./zn done.
func DoneConflict(layerName, raftID, detail string) string {
	return fmt.Sprintf("%s does not merge onto main: zn restack %s, resolve the conflict, then done again\n%s", layerName, raftID, detail)
}

// DoneSkipGate formats the gate-skip status line for ./zn done.
func DoneSkipGate(raftID string, attempt int) string {
	return fmt.Sprintf("done: %s blast-radius tree hash unchanged; skipping gate on attempt %d", raftID, attempt)
}

// DoneGateArgs are the arguments of ./zn done's affected gate on a done tree built on mergedOnto.
// The gate selects from the done tree's own changes, never from what main gained since the fork (d0535).
// When mergedOnto differs from originMain (a merge-train slot verifying on its predecessor's speculative commit,
// f0619 / R0338 final-review-001 F4), --base mergedOnto excludes the predecessor's changes too.
func DoneGateArgs(mergedOnto, originMain string) []string {
	args := []string{"z-nile/check.sh", "--affected"}
	if mergedOnto != "" && originMain != "" && mergedOnto != originMain {
		return append(args, "--base", mergedOnto)
	}
	return args
}

// DoneRetry decides the next action after a binding-commit push fails ("failed", "lost", "again", or "moved").
func DoneRetry(mainMoved bool, attempt int, basesRestored bool) string {
	if !mainMoved {
		return "failed"
	}
	if !basesRestored {
		return "lost"
	}
	if attempt < DoneAttempts {
		return "again"
	}
	return "moved"
}

// DoneAgain formats the retry notice when main gained commits inside the blast radius.
func DoneAgain(raftID string, attempt int) string {
	return fmt.Sprintf("main gained commits during the gate: merging %s onto the new main and running the gate again (attempt %d of %d)", raftID, attempt, DoneAttempts)
}

// DoneAgainSkip formats the retry notice when main gained commits outside the blast radius.
func DoneAgainSkip(raftID string, attempt int) string {
	return fmt.Sprintf("main gained commits outside blast radius: merging %s onto the new main and skipping the gate (attempt %d of %d)", raftID, attempt, DoneAttempts)
}

// DoneLost formats the refusal when a PR base could not be restored after a push rejection.
func DoneLost(raftID string, fixes []string) string {
	return fmt.Sprintf("main gained commits during the gate, and a pull request base could not be put back (rolled back). Put it back with: %s. Then run zn done %s again", strings.Join(fixes, "; "), raftID)
}

// DoneMoved formats the refusal after exhausting DoneAttempts due to concurrent main advances.
func DoneMoved(raftID string) string {
	return fmt.Sprintf("main gained commits during each of %d attempts (rolled back): run zn done %s again", DoneAttempts, raftID)
}

// DonePushLanded formats the notice when a push errored on the wire yet origin/main already holds the binding commit.
func DonePushLanded(raftID string) string {
	return fmt.Sprintf("the push of %s's binding commit reported a failure, and origin's main holds it: it landed", raftID)
}

// BindMessage formats the binding merge commit message for ./zn done.
func BindMessage(raftID string, issueIDs []string, verdict, tracePath string) string {
	p := tracePath
	if p == "" {
		p = raftID + "/trace.md"
	}
	return fmt.Sprintf("%s: bind %s\n\nVerdict: %s\nTrace: %s\n", raftID, strings.Join(issueIDs, ", "), verdict, p)
}

// RestackHint formats the optional restack hint appended to ./zn done gate failures.
func RestackHint(raftID string) string {
	return fmt.Sprintf(". If main moved under the stack: zn restack %s", raftID)
}

// RebaseUpstream computes the upstream commit for git rebase --onto <newLower> <upstream> <layer>, or "" for merge-base.
// It matches the layer's start commit ("tracker: start <raftID>") in rows first, and otherwise returns finishParent
// (the verified parent SHA of the layer's squashed finish commit, or "" when unfinished).
func RebaseUpstream(raftID, finishParent string, rows []CommitRow) string {
	mark := "tracker: start " + raftID
	for _, row := range rows {
		if strings.HasPrefix(row.Subject, mark) {
			return row.Parent
		}
	}
	return finishParent
}
