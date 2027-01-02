package stateutil

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/cmd/checkdesign"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/frontmatter"
	"znile/internal/proc"
	"znile/internal/projects"
	"znile/internal/publish"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

var (
	finalReviewNameRe = regexp.MustCompile(`/final-review-\d+\.md$`)
	levelHeadingRe    = regexp.MustCompile(`^#+\s*`)
	levelQuoteRe      = regexp.MustCompile(`^>\s*`)
	levelBulletRe     = regexp.MustCompile(`^[-*+]\s+`)
	levelNumberRe     = regexp.MustCompile(`^\d+[.)]\s+`)
	levelLineRe       = regexp.MustCompile(`^level\s*:\s*(.*?)\s*$`)
	levelWordRe       = regexp.MustCompile(`^([A-Za-z0-9]+)\s*([A-Za-z0-9]*)`)
	nonNegStopIntRe   = regexp.MustCompile(`^[0-9]+$`)
)

// MainCheckoutGuards verifies env.RepoRoot is the clean main checkout on branch main with publishing enabled.
func MainCheckoutGuards(ctx context.Context, env guardutil.Env, name string) error {
	e := env.Normalized()
	inMain, err := cli.InMainCheckout(ctx, e.RepoRoot, e.Environ)
	if err != nil || !inMain {
		return CLIFailf("%s runs in the main checkout", name)
	}
	if !Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr) {
		return CLIFailf("%s needs an origin remote", name)
	}
	branchOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "branch", "--show-current")
	branch := strings.TrimSpace(branchOut)
	if branch != "main" {
		if branch == "" {
			branch = "a detached HEAD"
		}
		return CLIFailf("the main checkout is on %s, not main", branch)
	}
	dirtyOut, _, _, _ := cli.GitRun(ctx, e.RepoRoot, e.Environ, "status", "--porcelain")
	var dirtyLines []string
	for _, line := range strings.Split(dirtyOut, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, "?? ") {
			cand := strings.TrimSpace(strings.TrimPrefix(line, "?? "))
			if id, rel, _, ok := publish.ItemPath(cand); ok && store.IsRaftID(id) && rel == "prompt.md" && strings.Contains(cand, "/rafts/active/") {
				continue
			}
		}
		dirtyLines = append(dirtyLines, line)
	}
	if len(dirtyLines) > 0 {
		return CLIFailf("the main checkout is not clean: %s", strings.Join(dirtyLines, "\n"))
	}
	return nil
}

func itemDirOf(p string, roots []string) string {
	top := ""
	rest := ""
	for _, r := range roots {
		if strings.HasPrefix(p, r+"/") {
			top = r
			rest = p[len(r)+1:]
			break
		}
	}
	if top == "" {
		return ""
	}
	var kind, tail string
	switch {
	case strings.HasPrefix(rest, "issues/"):
		kind = "issues"
		tail = strings.TrimPrefix(rest, "issues/")
	case strings.HasPrefix(rest, "rafts/"):
		kind = "rafts"
		tail = strings.TrimPrefix(rest, "rafts/")
	default:
		return ""
	}
	parts := strings.Split(tail, "/")
	if len(parts) < 2 {
		return ""
	}
	a, b := parts[0], parts[1]
	id, state := a, ""
	if a == "active" || a == "done" {
		if len(parts) < 3 {
			return ""
		}
		id, state = b, a+"/"
	}
	if kind == "rafts" {
		if !store.IsRaftID(id) {
			return ""
		}
	} else {
		if !store.IsIssueID(id) {
			return ""
		}
	}
	return top + "/" + kind + "/" + state + id
}

// SweepStale removes leftover ignored files and empty item folders after fast-forwarding root from oldSHA to newSHA.
func SweepStale(ctx context.Context, root string, env []string, stderrWriter interface{ Write([]byte) (int, error) }, oldSHA, newSHA string) error {
	if oldSHA == newSHA {
		return nil
	}
	reg, err := projects.Load(root)
	if err != nil {
		return CLIFailf("sweep: %s", err.Error())
	}
	diffOut, diffErr, code, derr := cli.GitRun(ctx, root, env, "diff-tree", "-r", "--name-status", "--no-renames", oldSHA, newSHA)
	if derr != nil || code != 0 {
		return CLIFailf("sweep: %s", strings.TrimSpace(diffErr))
	}
	roots := reg.AllRoots()
	seen := make(map[string]bool)
	for _, line := range strings.Split(diffOut, "\n") {
		if line == "" {
			continue
		}
		tab := strings.IndexByte(line, '\t')
		if tab <= 0 {
			continue
		}
		if line[:tab] == "D" {
			if dir := itemDirOf(line[tab+1:], roots); dir != "" {
				seen[dir] = true
			}
		}
	}
	for _, dir := range guardutil.SortedKeys(seen) {
		base := filepath.Join(root, filepath.FromSlash(dir))
		if !guardutil.IsDir(base) {
			continue
		}
		trackedOut, _, tcode, terr := cli.GitRun(ctx, root, env, "ls-tree", "-r", "--name-only", "HEAD", "--", dir)
		if terr == nil && tcode == 0 && strings.TrimSpace(trackedOut) == "" {
			_, _, _, _ = cli.GitRun(ctx, root, env, "clean", "-ffdXq", "--", dir)
			entries, rerr := os.ReadDir(base)
			if rerr == nil && len(entries) == 0 {
				_ = os.Remove(base)
			} else if rerr == nil && len(entries) > 0 && stderrWriter != nil {
				names := make([]string, 0, len(entries))
				for _, e := range entries {
					names = append(names, e.Name())
				}
				leaf := dir
				if slash := strings.LastIndexByte(dir, '/'); slash >= 0 {
					leaf = dir[slash+1:]
				}
				fmt.Fprintf(stderrWriter, "warning: %s is no longer tracked but holds untracked files (%s); move them and remove it, or zn will see %s twice\n", dir, strings.Join(names, ", "), leaf)
			}
		}
	}
	return nil
}

func withMainSyncLock(ctx context.Context, env guardutil.Env, fn func(mainRoot string) (string, error)) (string, error) {
	e := env.Normalized()
	mainRoot, mrErr := cli.MainRoot(ctx, e.RepoRoot, e.Environ)
	if mrErr != nil {
		return "", EngineErr(mrErr)
	}
	cacheDir := filepath.Join(mainRoot, ".cache")
	if err := os.MkdirAll(cacheDir, 0o755); err != nil {
		return fmt.Sprintf("main-sync lock (%s): %s", cacheDir, err.Error()), nil
	}
	lockPath := filepath.Join(cacheDir, "main-sync.lock")
	lock, lerr := proc.AcquireLock(ctx, lockPath, proc.LockOptions{
		Wait:         30 * time.Second,
		PollInterval: 25 * time.Millisecond,
		Holder:       fmt.Sprintf("pid=%d", os.Getpid()),
	})
	if lerr != nil {
		return fmt.Sprintf("main-sync lock (%s): %s", lockPath, lerr.Error()), nil
	}
	defer func() { _ = lock.Release() }()
	return fn(mainRoot)
}

// FetchMain fetches origin's main branch into refs/remotes/origin/main under the main-sync lock.
func FetchMain(ctx context.Context, env guardutil.Env) (string, error) {
	e := env.Normalized()
	return withMainSyncLock(ctx, e, func(mainRoot string) (string, error) {
		fOut, fErr, fCode, fRun := cli.GitRun(ctx, mainRoot, e.Environ, "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main")
		if fRun != nil || fCode != 0 {
			return "git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main: " + strings.TrimSpace(fErr+fOut), nil
		}
		return "", nil
	})
}

// PullMain fast-forwards the main checkout to origin/main and sweeps any moved item folders.
func PullMain(ctx context.Context, env guardutil.Env) (string, error) {
	e := env.Normalized()
	return withMainSyncLock(ctx, e, func(mainRoot string) (string, error) {
		beforeOut, stderr, code, err := cli.GitRun(ctx, mainRoot, e.Environ, "rev-parse", "HEAD")
		if err != nil || code != 0 {
			return strings.TrimSpace(stderr), nil
		}
		before := strings.TrimSpace(beforeOut)
		fOut, fErr, fCode, fRun := cli.GitRun(ctx, mainRoot, e.Environ, "fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main")
		if fRun != nil || fCode != 0 {
			return "git fetch --quiet origin +refs/heads/main:refs/remotes/origin/main: " + strings.TrimSpace(fErr+fOut), nil
		}
		mOut, mErr, mCode, mRun := cli.GitRun(ctx, mainRoot, e.Environ, "merge", "--ff-only", "--quiet", "refs/remotes/origin/main")
		if mRun != nil || mCode != 0 {
			return "git merge --ff-only --quiet refs/remotes/origin/main: " + strings.TrimSpace(mErr+mOut), nil
		}
		afterOut, aErr, aCode, aRun := cli.GitRun(ctx, mainRoot, e.Environ, "rev-parse", "HEAD")
		if aRun != nil || aCode != 0 {
			return strings.TrimSpace(aErr), nil
		}
		if err := SweepStale(ctx, mainRoot, e.Environ, e.Stderr, before, strings.TrimSpace(afterOut)); err != nil {
			return "", err
		}
		return "", nil
	})
}

func levelValueOfLine(line string) (string, bool) {
	plain := strings.TrimSpace(line)
	for i := 0; i <= len(plain); i++ {
		before := plain
		plain = strings.TrimSpace(levelHeadingRe.ReplaceAllString(plain, ""))
		plain = strings.TrimSpace(levelQuoteRe.ReplaceAllString(plain, ""))
		plain = strings.TrimSpace(levelBulletRe.ReplaceAllString(plain, ""))
		plain = strings.TrimSpace(levelNumberRe.ReplaceAllString(plain, ""))
		if plain == before {
			break
		}
	}
	plain = strings.ReplaceAll(plain, "**", "")
	plain = strings.ReplaceAll(plain, "__", "")
	plain = strings.ReplaceAll(plain, "`", "")
	plain = strings.ToLower(plain)
	m := levelLineRe.FindStringSubmatch(plain)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// RaisedBy parses Level: lines in reviews against member risk levels and short-note flags (matching easy.raisedBy).
func RaisedBy(reviews []string, levels map[string]string, noted map[string]bool) (map[string]string, string) {
	ids := guardutil.SortedKeys(levels)
	rank := map[string]int{"normal": 1, "risky": 2}
	out := make(map[string]string)
	for _, text := range reviews {
		fenced := false
		for _, line := range strings.Split(text, "\n") {
			trim := strings.TrimSpace(line)
			if strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~") {
				fenced = !fenced
				continue
			}
			if fenced {
				continue
			}
			rest, ok := levelValueOfLine(line)
			if !ok {
				continue
			}
			first, second := "", ""
			if m := levelWordRe.FindStringSubmatch(rest); m != nil {
				first, second = m[1], m[2]
			}
			var ticket, word string
			if first != "" && (first == "easy" || rank[first] > 0) {
				if len(ids) != 1 {
					return nil, fmt.Sprintf(`a review has the line %q: name the ticket (Level: <ticket> <level>) in a raft of several`, trim)
				}
				ticket, word = ids[0], first
			} else {
				if first == "" || levels[first] == "" {
					name := first
					if name == "" {
						name = "?"
					}
					return nil, fmt.Sprintf(`a review has the line %q: no ticket %s in the raft's issues: list (an issue the raft does not list, an emergent one included, is judged with its raft, never raised by name)`, trim, name)
				}
				ticket, word = first, second
				if word != "easy" && rank[word] == 0 {
					return nil, fmt.Sprintf(`a review has the line %q: a Level line holds easy, normal or risky`, trim)
				}
			}
			current := rank[levels[ticket]]
			if word != "easy" && (rank[word] > current || (rank[word] == current && noted[ticket])) && (out[ticket] == "" || rank[word] > rank[out[ticket]]) {
				out[ticket] = word
			}
		}
	}
	return out, ""
}

// DependsOnRaised returns the lowest-id raised ticket reachable from id through deps, or "". Cycle-safe.
func DependsOnRaised(id string, raised map[string]string, deps map[string][]string) string {
	visited := make(map[string]bool)
	best := ""
	var visit func(cur string)
	visit = func(cur string) {
		if visited[cur] {
			return
		}
		visited[cur] = true
		for _, dep := range deps[cur] {
			if _, isRaised := raised[dep]; isRaised {
				if best == "" || dep < best {
					best = dep
				}
			}
			visit(dep)
		}
	}
	visit(id)
	return best
}

// ApprovalRaisedBy delegates to trackerfmt.ApprovalRaisedBy for ratchet-up Approval: review lines.
func ApprovalRaisedBy(reviews []string, currentModes map[string]string) (map[string]string, string) {
	return trackerfmt.ApprovalRaisedBy(reviews, currentModes)
}

// RaisedOf reads final-review-NNN.md files from raft's top layer tip and returns any tickets raised by Level: lines.
func RaisedOf(ctx context.Context, dir string, env []string, tracker *store.Tracker, raft store.Item) (map[string]string, string) {
	layers := guardutil.LayersOf(ctx, dir, env, raft.ID)
	top, ok := guardutil.OrderedTopLayer(ctx, dir, env, tracker, raft.ID, layers)
	if !ok {
		return nil, ""
	}
	tip, okTip := guardutil.LayerTip(ctx, dir, env, top)
	if !okTip || tip == "" {
		return nil, ""
	}
	listed, _, code, rerr := cli.GitRun(ctx, dir, env, "ls-tree", "--name-only", tip, raft.Dir+"/")
	texts := make([]string, 0)
	if rerr == nil && code == 0 {
		for _, p := range strings.Split(listed, "\n") {
			if p != "" && finalReviewNameRe.MatchString(p) {
				shown, _, scode, serr := cli.GitRun(ctx, dir, env, "show", tip+":"+p)
				if serr == nil && scode == 0 {
					texts = append(texts, shown)
				}
			}
		}
	}
	levels := make(map[string]string)
	noted := make(map[string]bool)
	raftRaw, _ := os.ReadFile(filepath.Join(dir, filepath.FromSlash(raft.Doc)))
	raftFM := cli.LenientFront(string(raftRaw))
	for _, id := range frontmatter.IDList(raftFM["issues"]) {
		doc := ""
		if found, ferr := tracker.Find(id); ferr == nil && found != nil {
			if b, rerr := os.ReadFile(filepath.Join(dir, filepath.FromSlash(found.Doc))); rerr == nil {
				doc = string(b)
			}
		}
		f := cli.LenientFront(doc)
		risk := f["risk"]
		if risk == "" {
			risk = "normal"
		}
		levels[id] = risk
		if checkdesign.HasEasyShortNote(doc) {
			noted[id] = true
		}
	}
	by, problem := RaisedBy(texts, levels, noted)
	if problem != "" {
		return nil, problem
	}
	if len(by) == 0 {
		return nil, ""
	}
	return by, ""
}

func restampOnOrigin(ctx context.Context, env guardutil.Env, ids []string, statusVal, message string, verify func(id, st string) string) (publish.Result, error) {
	e := env.Normalized()
	pub := Publishing(ctx, e.RepoRoot, e.Environ, e.Stderr)
	if err := RefuseStale(ctx, e.RepoRoot, e.Environ, pub); err != nil {
		return publish.Result{}, err
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		changes := make([]publish.Change, 0, len(ids))
		for _, id := range ids {
			doc := DocPath(snap.Paths, id)
			if doc == "" {
				return nil, fmt.Errorf("%s is not on origin/main", id)
			}
			text, ok, err := snap.Read(doc)
			if err != nil || !ok {
				return nil, fmt.Errorf("%s is not on origin/main", id)
			}
			st := cli.EffectiveStatus(cli.LenientFront(text), string(StateOfPath(doc)))
			if refusal := verify(id, st); refusal != "" {
				return nil, fmt.Errorf("%s", refusal)
			}
			next, werr := WithFront(text, "status", statusVal)
			if werr != nil {
				return nil, werr
			}
			changes = append(changes, publish.Change{Path: doc, Content: next})
		}
		return changes, nil
	}
	return PublishCommit(ctx, e, build, func() string { return message }, publish.Options{
		Guard: GuardOptions(nil),
		Env:   e.Environ,
	})
}

func onGitHub(ctx context.Context, dir string, env []string) bool {
	out, _, code, err := cli.GitRun(ctx, dir, env, "config", "--get", "remote.origin.url")
	if err != nil || code != 0 {
		return false
	}
	return strings.Contains(out, "github.com")
}

// CurrentRaft returns the active raft whose branch or layer branch is checked out in dir, or nil when none matches.
func CurrentRaft(ctx context.Context, dir string, env []string, tracker *store.Tracker) (*store.Item, error) {
	branchOut, _, code, err := cli.GitRun(ctx, dir, env, "branch", "--show-current")
	if err != nil || code != 0 {
		return nil, nil
	}
	branch := strings.TrimSpace(branchOut)
	if branch == "" {
		return nil, nil
	}
	rafts, err := tracker.All(store.KindRaft)
	if err != nil {
		return nil, EngineErr(err)
	}
	layer, isLayer := guardutil.ParseLayer(branch)
	for i := range rafts {
		r := rafts[i]
		if r.State != store.StateActive {
			continue
		}
		if r.ID+"-"+r.Slug == branch {
			return &r, nil
		}
		if isLayer && layer.Raft == r.ID {
			return &r, nil
		}
	}
	return nil, nil
}

// StopActiveRaft performs the full stop <R-id> protocol from the main checkout (used internally by rework).
func StopActiveRaft(ctx context.Context, env guardutil.Env, raftID string) error {
	e := env.Normalized()
	if err := MainCheckoutGuards(ctx, e, "stop"); err != nil {
		return err
	}
	pulled, err := PullMain(ctx, e)
	if err != nil {
		return err
	}
	if pulled != "" {
		return CLIFailf("stop: cannot fast-forward the main checkout: %s", pulled)
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return EngineErr(err)
	}
	raft, err := tracker.Get(raftID)
	if err != nil {
		return EngineErr(err)
	}
	raftRaw, err := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(raft.Doc)))
	if err != nil {
		return EngineErr(err)
	}
	raftFM := cli.LenientFront(string(raftRaw))
	st := cli.EffectiveStatus(raftFM, string(raft.State))
	claim := raftFM["status"]
	rtitle := raftFM["title"]
	if rtitle == "" {
		rtitle = raft.Slug
	}
	value, err := cli.CryptoStamp("prepared")
	if err != nil {
		return EngineErr(err)
	}
	if !((raft.State == store.StateActive || raft.State == store.StateBacklog) && st == "active") {
		return CLIFailf("%s is %s in %s on origin/main: only a readied or started raft is stopped", raft.ID, st, raft.Dir)
	}
	if !strings.HasPrefix(claim, "active-") {
		label := claim
		if label == "" {
			label = "none"
		}
		return CLIFailf("%s has no claim stamp on origin/main (status: %s): give it back by hand", raft.ID, label)
	}

	issues, err := tracker.All(store.KindIssue)
	if err != nil {
		return EngineErr(err)
	}
	ids := make([]string, 0)
	left := make([]string, 0)
	for _, issue := range issues {
		rawBytes, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(issue.Doc)))
		if rerr != nil {
			return EngineErr(rerr)
		}
		ifm := cli.LenientFront(string(rawBytes))
		rawStatus := ifm["status"]
		if rawStatus == claim && issue.State != store.StateDone {
			if issue.State != raft.State {
				return CLIFailf("%s is in %s on origin/main, not beside %s: stop does not move it back", issue.ID, issue.Dir, raft.ID)
			}
			ids = append(ids, issue.ID)
		} else if ifm["raft"] == raft.ID && issue.State != store.StateDone {
			left = append(left, issue.ID)
		}
	}
	all := append([]string{raft.ID}, ids...)
	stillActive := func(id, now string) string {
		if now == "active" {
			return ""
		}
		return fmt.Sprintf("%s is %s on origin/main, not active: nothing to stop", id, now)
	}

	_, _, _, _ = cli.GitRun(ctx, e.RepoRoot, e.Environ, "fetch", "--quiet", "--prune", "origin")
	layers := guardutil.LayersOf(ctx, e.RepoRoot, e.Environ, raft.ID)

	rawStops := strings.TrimSpace(raftFM["stops"])
	prevStops := 0
	if rawStops != "" {
		n, cerr := strconv.Atoi(rawStops)
		if !nonNegStopIntRe.MatchString(rawStops) || cerr != nil || n < 0 {
			return CLIFailf("stop: %s: stops: must be a non-negative integer, got %q", raft.ID, rawStops)
		}
		prevStops = n
	}
	newStops := 0
	tipSHA := ""
	stopEscape := false
	if raft.State == store.StateActive && len(layers) > 0 {
		if top, okTop := guardutil.OrderedTopLayer(ctx, e.RepoRoot, e.Environ, tracker, raft.ID, layers); okTop {
			if tip, ok := guardutil.LayerTip(ctx, e.RepoRoot, e.Environ, top); ok && len(tip) == 40 {
				if tip != strings.TrimSpace(raftFM["stopped_tip"]) {
					newStops = prevStops + 1
					tipSHA = tip
					stopEscape = true
				}
			}
		}
	}

	raised, levelProblem := RaisedOf(ctx, e.RepoRoot, e.Environ, tracker, *raft)
	if levelProblem != "" {
		return CLIFailf("stop: %s: %s: fix the review's Level line before stopping the raft", raft.ID, levelProblem)
	}

	var pubErr error
	if raft.State == store.StateActive && len(raised) > 0 {
		ticketStamp, serr := cli.CryptoStamp("new")
		if serr != nil {
			return EngineErr(serr)
		}
		// Order claimed member IDs by pre-stop issues: list, appending any extra claimed IDs sorted.
		claimedSet := make(map[string]bool, len(ids))
		for _, id := range ids {
			claimedSet[id] = true
		}
		orderedIDs := make([]string, 0, len(ids))
		for _, id := range frontmatter.IDList(raftFM["issues"]) {
			if claimedSet[id] && !slices.Contains(orderedIDs, id) {
				orderedIDs = append(orderedIDs, id)
			}
		}
		var extras []string
		for _, id := range ids {
			if !slices.Contains(orderedIDs, id) {
				extras = append(extras, id)
			}
		}
		slices.Sort(extras)
		orderedIDs = append(orderedIDs, extras...)

		deps := make(map[string][]string, len(orderedIDs))
		memberFront := make(map[string]map[string]string, len(orderedIDs))
		memberType := make(map[string]string, len(orderedIDs))
		for _, id := range orderedIDs {
			doc := ""
			if found, ferr := tracker.Find(id); ferr == nil && found != nil {
				if b, rerr := os.ReadFile(filepath.Join(e.RepoRoot, filepath.FromSlash(found.Doc))); rerr == nil {
					doc = string(b)
				}
			}
			fm := cli.LenientFront(doc)
			memberFront[id] = fm
			deps[id] = frontmatter.IDList(fm["depends_on"])
			mt := fm["type"]
			if mt == "" && len(id) > 0 {
				mt, _ = store.TypeForPrefix(id[:1])
			}
			memberType[id] = mt
		}

		edits := map[string]map[string]string{
			raft.ID: {"issues": "[]"},
		}
		if stopEscape {
			edits[raft.ID]["stops"] = strconv.Itoa(newStops)
			edits[raft.ID]["stopped_tip"] = tipSHA
		}
		released := make([]string, 0)
		named := make([]string, 0)
		salvageable := make([]string, 0)
		blocked := make([]string, 0)
		blockedBy := make(map[string]string)
		for _, id := range orderedIDs {
			if level, ok := raised[id]; ok {
				ed := map[string]string{"status": ticketStamp, "risk": level, "design": "draft", "raft": ""}
				if memberFront[id]["cohort"] != "" {
					ed["cohort"] = ""
				}
				edits[id] = ed
				named = append(named, fmt.Sprintf("%s raised to %s", id, level))
			} else {
				edits[id] = map[string]string{"raft": ""}
				released = append(released, id)
				if blocker := DependsOnRaised(id, raised, deps); blocker != "" {
					blocked = append(blocked, id)
					blockedBy[id] = blocker
				} else {
					salvageable = append(salvageable, id)
				}
			}
		}
		var cohortMap map[string]string
		cohortVal := "salvage-" + strings.ToLower(raft.ID)
		if len(salvageable) >= 2 {
			cohortMap = make(map[string]string, len(salvageable))
			for _, id := range salvageable {
				edits[id]["cohort"] = cohortVal
				cohortMap[id] = cohortVal
			}
		}
		for _, ticket := range guardutil.SortedKeys(raised) {
			if !slices.Contains(ids, ticket) {
				return CLIFailf("stop: %s: a final review raised %s, which was not claimed with the raft", raft.ID, ticket)
			}
		}
		_, pubErr = MoveOnOrigin(
			ctx, e, all, store.StateBacklog, value,
			fmt.Sprintf("tracker: stop %s %s (%s)", raft.ID, rtitle, strings.Join(named, ", ")),
			stillActive, nil, edits,
			&RaiseSpec{Raft: raft.ID, Raised: raised, Released: released, Cohort: cohortMap},
		)
		if pubErr == nil {
			for _, id := range orderedIDs {
				if level, ok := raised[id]; ok {
					extra := ""
					if level == "risky" {
						extra = " (a risky ticket needs a design review)"
					}
					fmt.Fprintf(e.Stdout, "%s raised to %s: risk: %s, design: draft, no raft; z-design takes it from the start%s\n", id, level, level, extra)
				}
			}
			if len(salvageable) >= 2 {
				clusterMembers := make([]query.ClusterIssue, 0, len(salvageable))
				for _, id := range salvageable {
					clusterMembers = append(clusterMembers, query.ClusterIssue{ID: id, Type: memberType[id]})
				}
				succType := query.DominantRaftType(clusterMembers)
				projName := strings.TrimPrefix(raft.Root, ".trackers/")
				if p, ok := tracker.Registry.ProjectOf(raft.Root); ok {
					projName = p.Name
				}
				joinedComma := strings.Join(salvageable, ", ")
				joinedSpace := strings.Join(salvageable, " ")
				fmt.Fprintf(e.Stdout, "surviving unraised siblings (%s) remain grouped (cohort: %s): create one successor raft with zn new raft %s %s %s --project %s, ready it, and run zn salvage <new-R> --from %s\n",
					joinedComma, cohortVal, succType, cohortVal, joinedSpace, projName, raft.ID)
			} else {
				for _, id := range salvageable {
					fmt.Fprintf(e.Stdout, "%s is prepared with no raft: zn ready %s readies it alone\n", id, id)
				}
			}
			for _, id := range blocked {
				fmt.Fprintf(e.Stdout, "%s depends on raised ticket %s: kept ungrouped until %s lands\n", id, blockedBy[id], blockedBy[id])
			}
		}
	} else if raft.State == store.StateActive {
		var edits map[string]map[string]string
		if stopEscape {
			edits = map[string]map[string]string{
				raft.ID: {"stops": strconv.Itoa(newStops), "stopped_tip": tipSHA},
			}
		}
		_, pubErr = MoveOnOrigin(ctx, e, all, store.StateBacklog, value, fmt.Sprintf("tracker: stop %s %s", raft.ID, rtitle), stillActive, nil, edits, nil)
	} else {
		_, pubErr = restampOnOrigin(ctx, e, all, value, fmt.Sprintf("tracker: %s prepared", raft.ID), stillActive)
	}
	if pubErr != nil {
		return CLIFailf("stop: %s", pubErr.Error())
	}
	if stopEscape {
		fmt.Fprintf(e.Stdout, "stop %d of %s is an escape: its lesson goes in %s's harvest.md before it is readied again (- escape stop %d (erred <skill>): ...)\n", newStops, raft.ID, raft.ID, newStops)
	}
	if len(left) > 0 {
		fmt.Fprintf(e.Stderr, "warning: %s name %s but were not claimed with it; left as they are\n", strings.Join(left, ", "), raft.ID)
	}
	if prompt, perr := cli.PromptPath(ctx, e.RepoRoot, e.Environ, raft.Root, raft.ID); perr == nil && guardutil.IsFile(prompt) {
		_ = os.Remove(prompt)
	}
	LiveReleaseUnit(ctx, e, raft.ID, "back")
	failed, err := PullMain(ctx, e)
	if err != nil {
		return err
	}
	if failed != "" {
		return CLIFailf("stopped on origin/main, but pulling the main checkout failed: %s", failed)
	}
	RemoveClaim(e.RepoRoot, raft.ID)

	branch := fmt.Sprintf("%s-%s", raft.ID, raft.Slug)
	exists := false
	if len(layers) > 0 {
		exists = true
		names := make([]string, len(layers))
		for i, l := range layers {
			names[i] = l.Name
		}
		branch = strings.Join(names, ", ")
	} else {
		_, _, c1, e1 := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show-ref", "--verify", "--quiet", "refs/heads/"+branch)
		_, _, c2, e2 := cli.GitRun(ctx, e.RepoRoot, e.Environ, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+branch)
		exists = (e1 == nil && c1 == 0) || (e2 == nil && c2 == 0)
	}
	if exists {
		pr := "its pull request, if any"
		head := branch
		if len(layers) > 0 {
			head = layers[0].Name
		}
		if onGitHub(ctx, e.RepoRoot, e.Environ) {
			ghCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			// gh resolves against the command's own PATH (env), as every Wave C gh call does
			if cmd, cerr := CommandInEnv(ghCtx, e.RepoRoot, e.Environ, "gh", "pr", "list", "--head", head, "--state", "open", "--json", "url", "-q", ".[0].url"); cerr == nil {
				out, gerr := cmd.Output()
				url := strings.TrimSpace(string(out))
				if gerr == nil && url != "" && url != "null" {
					pr = "its pull request " + url
				}
			}
			cancel()
		}
		fmt.Fprintf(e.Stdout, "%s and %s are left as they are: close or keep them yourself\n", branch, pr)
	}
	fmt.Fprintf(e.Stdout, "stopped %s (%s)\n", raft.ID, strings.Join(ids, ", "))
	if raft.State == store.StateActive {
		held, herr := PropagateStackHold(ctx, e, tracker, raft.ID, statebus.HoldCauseStopped, fmt.Sprintf("%s was stopped", raft.ID))
		if herr != nil {
			fmt.Fprintf(e.Stderr, "warning: could not record stack hold on refs/zn/state/stack-hold for %s: %v (live derived holds still apply)\n", raft.ID, herr)
		} else {
			for _, u := range held {
				fmt.Fprintf(e.Stdout, "held %s in inbox (stacked on %s: stopped)\n", u, raft.ID)
			}
		}
	}
	return nil
}
