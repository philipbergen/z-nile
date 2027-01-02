package work

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"znile/internal/added"
	"znile/internal/budget"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/restack"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/trace"
	"znile/internal/completion"
	"znile/internal/frontmatter"
	"znile/internal/gitx"
	"znile/internal/host"
	"znile/internal/optstack"
	"znile/internal/projects"
	"znile/internal/questions"
	"znile/internal/stageproof"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/tributaryplan"
	"znile/internal/workprofile"
)

const (
	originMain   = "origin/main"
	approvalFile = "approval.md"
	ideaReview   = "idea-review-001.md"
)

var (
	slotRe     = regexp.MustCompile(`^(.*)/(rafts|issues)/(active/|done/)?([A-Za-z]\d{4})/([A-Za-z]\d{4})\.md$`)
	sideRe     = regexp.MustCompile(`^(questions\.md|trace(-\d+)?\.md|(final-)?(review|refute)-\d+\.md)$`)
	itemDirRe  = regexp.MustCompile(`([fdcR]\d{4})$`)
	raftTreeRe = regexp.MustCompile(`/\.worktree/(R\d{4})$`)
)

// at is where an item's document is on origin/main.
type at struct {
	path  string
	state string // backlog, active, done
	dir   string
}

func (a at) root() string {
	root, _, _ := strings.Cut(a.dir, "/issues/")
	root, _, _ = strings.Cut(root, "/rafts/")
	return root
}

func slotOf(path string) (id string, a at, ok bool) {
	m := slotRe.FindStringSubmatch(path)
	if m == nil || m[4] != m[5] {
		return "", at{}, false
	}
	if id = m[4]; store.IsRaftID(id) != (m[2] == "rafts") || store.IsIssueID(id) != (m[2] == "issues") {
		return "", at{}, false
	}
	a = at{path: path, state: cmp.Or(strings.TrimSuffix(m[3], "/"), "backlog"), dir: strings.TrimSuffix(path, "/"+id+".md")}
	return id, a, true
}

// tip is the commit of a layer branch.
type tip struct {
	layer guardutil.Layer
	sha   string
}

// refRow is a local or origin/ branch.
type refRow struct{ sha, name string }

// reader holds what origin/main has, read in a few batches.
type reader struct {
	ctx             context.Context
	env             guardutil.Env
	tracker         *store.Tracker
	reg             projects.Registry
	main            string // origin/main's commit
	mainRoot        string // the main checkout, "" when git cannot say
	profile         *workprofile.Profile
	names           []string
	inTree          map[string]bool
	byID            map[string]at
	docBlobs        map[string]string
	busRecs         map[string]statebus.StatusRecord
	docs            map[string]string // a path on origin/main -> its text, "" when it has none
	refs            []refRow
	tips            map[string]map[int]tip       // active raft -> position -> layer
	order           map[string][]string          // active raft -> ordered member IDs (added.Place)
	onLayers        map[string]map[string]string // active raft -> file of its folder -> the highest layer's text
	promoted        map[string]map[string]string // issue folder -> promoted spec -> text
	holders         map[string]holder
	hotStatus       map[string][2]string // optional pre-overlaid (status, stamp) from znlive hot index
	hotBranch       string               // optional pre-resolved current branch name (avoids git branch)
	hotBranchS      bool
	preCodeOff      bool
	harvestOn       bool
	groupedByLoaded bool
	groupedBy       map[string]string
}

// holder is the newest ready commit of a raft.
type holder struct {
	who, when  string
	lands      bool
	on         string
	ons        []string
	optimistic bool
	host       string
}

// git runs git in the checkout; false when it failed.
func (r *reader) git(args ...string) (string, bool) {
	out, _, code, err := cli.GitRun(r.ctx, r.env.RepoRoot, r.env.Environ, args...)
	return out, err == nil && code == 0
}

func (r *reader) at(rel string) string { return filepath.Join(r.env.RepoRoot, filepath.FromSlash(rel)) }

// fetch reads files of origin/main into docs, those not read yet, in one batch.
func (r *reader) fetch(paths []string) error {
	specs := make([]string, 0, len(paths))
	for _, p := range paths {
		if _, read := r.docs[p]; !read {
			r.docs[p] = ""
			specs = append(specs, originMain+":"+p)
		}
	}
	got, err := guardutil.BatchBlobs(r.ctx, r.env.RepoRoot, r.env.Environ, specs)
	for spec, text := range got {
		r.docs[strings.TrimPrefix(spec, originMain+":")] = text
	}
	return err
}

func (r *reader) isBacklog(id string) bool {
	return store.IsIssueID(id) && r.byID[id].state == "backlog"
}

func (r *reader) landed(id string) bool { return r.byID[id].state == "done" }

// folder returns the read files of an item's folder that take accepts, by their path in it.
func (r *reader) folder(dir string, take func(rel string) bool) map[string]string {
	out := make(map[string]string)
	for _, path := range r.under(dir) {
		if rel := path[len(dir)+1:]; r.docs[path] != "" && take(rel) {
			out[rel] = r.docs[path]
		}
	}
	return out
}

// under returns the paths of origin/main in dir; names are sorted, as git lists them.
func (r *reader) under(dir string) []string {
	from, _ := slices.BinarySearch(r.names, dir+"/")
	to := from
	for to < len(r.names) && strings.HasPrefix(r.names[to], dir+"/") {
		to++
	}
	return r.names[from:to]
}

// designFile says whether a file of an issue's folder is part of its design or of what its approval is judged on.
func designFile(rel, id string) bool {
	return stateutil.IsDesignFile(rel, id) || strings.HasPrefix(rel, "experiments/") || slices.Contains([]string{approvalFile, query.GuessesFile, guardutil.ReworkFile, ideaReview}, rel)
}

func (r *reader) design(id string, a at) map[string]string {
	return r.folder(a.dir, func(rel string) bool { return designFile(rel, id) })
}

func newReader(ctx context.Context, env guardutil.Env) (*reader, error) {
	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		return nil, err
	}
	reg, err := projects.Load(env.RepoRoot)
	if err != nil {
		return nil, err
	}
	r := &reader{ctx: ctx, env: env, tracker: tracker, reg: reg, inTree: make(map[string]bool), byID: make(map[string]at), docBlobs: make(map[string]string), docs: make(map[string]string),
		tips: make(map[string]map[int]tip), onLayers: make(map[string]map[string]string), promoted: make(map[string]map[string]string)}
	r.mainRoot, _ = cli.MainRoot(ctx, env.RepoRoot, env.Environ)
	sha, ok := r.git("rev-parse", "--verify", "--quiet", originMain)
	if r.main = strings.TrimSpace(sha); !ok || r.main == "" {
		return r, nil
	}
	listed, ok := r.git("ls-tree", "-r", originMain)
	if !ok {
		return nil, fmt.Errorf("git cannot list the files of %s", originMain)
	}
	for _, line := range restack.Lines(listed) {
		meta, path, hasTab := strings.Cut(line, "\t")
		if !hasTab || path == "" {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) >= 3 && fields[1] == "blob" {
			r.docBlobs[path] = fields[2]
		}
		r.names = append(r.names, path)
	}
	slices.Sort(r.names)
	for _, path := range r.names {
		r.inTree[path] = true
		if id, a, ok := slotOf(path); ok {
			r.byID[id] = a
		}
	}
	r.busRecs, _ = stateutil.ReadStatusOverlay(ctx, env.RepoRoot, env.Environ, false, false)
	rows, _ := r.git("for-each-ref", "--format=%(objectname) %(refname:short)", "refs/heads", "refs/remotes/origin")
	for _, line := range restack.Lines(rows) {
		if sha, name, ok := strings.Cut(line, " "); ok {
			r.refs = append(r.refs, refRow{sha, name})
		}
	}
	return r, nil
}

// tipsOf returns the layer branches of a raft by position, a local one before origin's.
func (r *reader) tipsOf(raft string) map[int]tip {
	out := make(map[int]tip)
	for _, origin := range []bool{true, false} {
		seen := make(map[int]bool)
		for _, row := range r.refs {
			layer, ok := guardutil.ParseLayer(row.name)
			if !ok || layer.Raft != raft || strings.HasPrefix(row.name, "origin/") != origin || seen[layer.Position] {
				continue
			}
			seen[layer.Position] = true
			out[layer.Position] = tip{layer: layer, sha: row.sha}
		}
	}
	return out
}

func topOf(tips map[int]tip, order ...[]string) (tip, bool) {
	if len(tips) == 0 {
		return tip{}, false
	}
	if len(order) > 0 && len(order[0]) > 0 {
		byIssue := make(map[string]tip, len(tips))
		for _, t := range tips {
			byIssue[t.layer.Issue] = t
		}
		for i := len(order[0]) - 1; i >= 0; i-- {
			if t, ok := byIssue[order[0][i]]; ok {
				return t, true
			}
		}
	}
	return tips[slices.Max(slices.Collect(maps.Keys(tips)))], true
}

func (r *reader) orderOf(id string, a at) []string {
	if r.order == nil {
		r.order = make(map[string][]string)
	}
	if cached, ok := r.order[id]; ok {
		return cached
	}
	text := r.docs[a.path]
	if text == "" {
		// loadLayers runs before r.fetch(want); read directly from origin/main so multi-layer rafts order properly.
		if raw, ok := r.git("show", originMain+":"+a.path); ok {
			text = raw
		}
	}
	if text == "" {
		return nil
	}
	front := cli.LenientFront(text)
	listed := frontmatter.IDList(front["issues"])
	if len(listed) == 0 {
		return nil
	}
	specs := make([]query.OrderMember, 0, len(listed))
	addedFacts := make([]added.Fact, 0, len(listed))
	for _, member := range listed {
		m, ok := r.byID[member]
		doc := r.docs[m.path]
		if ok && doc == "" {
			if raw, okShow := r.git("show", originMain+":"+m.path); okShow {
				doc = raw
			} else if raw, err := os.ReadFile(r.at(m.path)); err == nil {
				doc = string(raw)
			}
		}
		mf := cli.LenientFront(doc)
		waits := mf["waits"]
		addedFacts = append(addedFacts, added.Fact{
			ID:       member,
			Landed:   r.landed(member),
			Waits:    waits,
			Before:   mf["before"],
			Approved: ok && r.inTree[m.dir+"/"+query.ApprovalFile],
		})
		if waits == "" {
			specs = append(specs, query.OrderMember{ID: member, DependsOn: frontmatter.IDList(mf["depends_on"])})
		}
	}
	baseOrder := make([]string, 0, len(specs))
	for _, sp := range specs {
		baseOrder = append(baseOrder, sp.ID)
	}
	if ordered, err := query.OrderMembers(id, trackerfmt.OrderSection(text), specs); err == nil && len(ordered) > 0 {
		baseOrder = ordered
	}
	res := added.Place(baseOrder, addedFacts)
	r.order[id] = res
	return res
}

func (r *reader) answerChecks(raftID string, issues []string, landingIssues ...[]string) trackerfmt.AnswerChecks {
	memberSet := make(map[string]bool, len(issues))
	for _, mid := range issues {
		memberSet[mid] = true
	}
	topSHA := ""
	if top, ok := topOf(r.tips[raftID], landingIssues...); ok {
		topSHA = top.sha
	}
	return trackerfmt.AnswerChecks{
		IsBacklog: r.isBacklog,
		HasNotWorthDoingLesson: func(lessonID string) bool {
			return guardutil.HasNotWorthDoingLessonAt(r.ctx, r.env.RepoRoot, r.env.Environ, r.reg, topSHA, lessonID)
		},
		IsAddedOfRaft: func(candID string) bool {
			if !memberSet[candID] {
				return false
			}
			m, ok := r.byID[candID]
			if !ok {
				return false
			}
			fm := cli.LenientFront(r.docs[m.path])
			return fm["waits"] == "approval" || fm["found"] != "" || fm["idea"] == "finding"
		},
		IsInFrontOfTarget: func(candID, targetID string) bool {
			if targetID == "" || !memberSet[candID] {
				return false
			}
			m, ok := r.byID[candID]
			if !ok {
				return false
			}
			return cli.LenientFront(r.docs[m.path])["before"] == targetID
		},
	}
}

func landingPrefix(issues []string, blocker, below string) []string {
	if blocker == "" {
		return issues
	}
	if below == "" {
		return nil
	}
	idx := slices.Index(issues, below)
	if idx < 0 {
		return issues
	}
	return issues[:idx+1]
}

func shasOf(tips map[int]tip) map[int]string {
	out := make(map[int]string, len(tips))
	for position, t := range tips {
		out[position] = t.sha
	}
	return out
}

// load reads the documents the facts are made of, for the rafts in keep and every issue that is not done.
func (r *reader) load(keep []string) error {
	var want []string
	for _, id := range sortedKeys(r.byID) {
		a := r.byID[id]
		if store.IsIssueID(id) && a.state != "done" {
			want = append(want, a.path)
			if rework := a.dir + "/" + guardutil.ReworkFile; r.inTree[rework] {
				want = append(want, rework)
			}
		}
	}
	for _, id := range keep {
		a := r.byID[id]
		want = append(want, a.path)
		for _, path := range r.under(a.dir) {
			if rel := path[len(a.dir)+1:]; sideRe.MatchString(rel) {
				want = append(want, path)
			}
		}
		if a.state == "active" {
			if err := r.loadLayers(id, a); err != nil {
				return err
			}
			for _, folder := range guardutil.ModelFolders(a.dir) {
				want = append(want, strings.TrimPrefix(folder+"/"+guardutil.ModelsFile, "./"))
			}
		}
	}
	if err := r.fetch(want); err != nil {
		return err
	}
	// the design record of each backlog raft, of its members, and of each backlog issue with a rework
	dirs := make(map[string]string)
	for _, id := range keep {
		a := r.byID[id]
		if a.state != "backlog" {
			continue
		}
		dirs[a.dir] = id
		for _, member := range frontmatter.IDList(cli.LenientFront(r.docs[a.path])["issues"]) {
			if m, ok := r.byID[member]; ok {
				dirs[m.dir] = member
			}
		}
	}
	want = nil
	for id, a := range r.byID {
		if !r.isBacklog(id) {
			continue
		}
		if r.inTree[a.dir+"/"+guardutil.ReworkFile] {
			dirs[a.dir] = id
		}
		front := cli.LenientFront(r.docs[a.path])
		status, _, _ := stateutil.EffectiveStatusOverlayFor(front, a.state, r.docBlobs[a.path], r.busRecs, id)
		if review := a.dir + "/" + ideaReview; front["raft"] == "" && status == "new" && r.inTree[review] {
			want = append(want, review)
		}
		if front["raft"] == "" && status == "prepared" && front["design"] == "ready" { // judged as ready <issue> judges it
			for _, path := range r.under(a.dir) {
				if designFile(path[len(a.dir)+1:], id) {
					want = append(want, path)
				}
			}
		}
	}
	for dir, id := range dirs {
		for _, path := range r.under(dir) {
			if designFile(path[len(dir)+1:], id) {
				want = append(want, path)
			}
		}
	}
	if err := r.fetch(want); err != nil {
		return err
	}
	return r.loadPromoted(dirs)
}

// loadPromoted reads the promoted specs of each issue folder that has none of its own.
func (r *reader) loadPromoted(dirs map[string]string) error {
	of := make(map[string]string)
	var want []string
	for dir, id := range dirs {
		own := func(path string) bool {
			return strings.HasPrefix(path, dir+"/acceptance/") && strings.HasSuffix(path, ".spec.luau") && r.docs[path] != ""
		}
		if !store.IsIssueID(id) || slices.ContainsFunc(r.under(dir), own) {
			continue
		}
		of[dir] = r.reg.PromotedDir(r.byID[id].root(), id)
		for _, path := range r.under(of[dir]) {
			if strings.HasSuffix(path, ".spec.luau") {
				want = append(want, path)
			}
		}
	}
	if err := r.fetch(want); err != nil {
		return err
	}
	for dir, dest := range of {
		r.promoted[dir] = r.folder(dest, func(rel string) bool { return strings.HasSuffix(rel, ".spec.luau") })
	}
	return nil
}

// loadLayers reads an active raft's layers and the files they hold of its folder, the highest ordered layer's copy of each.
func (r *reader) loadLayers(id string, a at) error {
	tips := r.tipsOf(id)
	r.tips[id] = tips
	files := make(map[string]string)
	r.onLayers[id] = files
	var specs []string
	ordered := r.orderOf(id, a)
	positions := make([]int, 0, len(tips))
	seen := make(map[int]bool, len(tips))
	byIssue := make(map[string]tip, len(tips))
	for _, t := range tips {
		byIssue[t.layer.Issue] = t
	}
	for _, iss := range ordered {
		if t, ok := byIssue[iss]; ok && !seen[t.layer.Position] {
			positions = append(positions, t.layer.Position)
			seen[t.layer.Position] = true
		}
	}
	for _, position := range slices.Sorted(maps.Keys(tips)) {
		if !seen[position] {
			positions = append(positions, position)
		}
	}
	nameOf := make(map[string]string)
	for _, position := range positions {
		sha := tips[position].sha
		listed, _ := r.git("ls-tree", "-r", "--name-only", sha, "--", a.dir)
		for _, path := range restack.Lines(listed) {
			if name := path[strings.LastIndex(path, "/")+1:]; sideRe.MatchString(name) || name == id+".md" {
				spec := sha + ":" + path
				specs = append(specs, spec)
				nameOf[spec] = name
			}
		}
	}
	got, err := guardutil.BatchBlobs(r.ctx, r.env.RepoRoot, r.env.Environ, specs)
	if err != nil {
		return err
	}
	for _, spec := range specs { // in layer order: a higher layer's copy wins
		if got[spec] != "" {
			files[nameOf[spec]] = got[spec]
		}
	}
	return nil
}

// readHolders reads who holds each raft, since when, and the trailers of its newest ready commit.
func (r *reader) readHolders() {
	r.holders = make(map[string]holder)
	log, _ := r.git("log", originMain, "--format=%x1e%s%x09%an <%ae>%x09%cI%x0a%b", "--grep=^tracker: ready")
	for _, record := range strings.Split(log, "\x1e") {
		head, body, _ := strings.Cut(record, "\n")
		parts := strings.SplitN(head, "\t", 3)
		id, ok := strings.CutPrefix(parts[0], "tracker: ready ")
		if len(parts) != 3 || !ok || len(id) < 5 || !store.IsRaftID(id[:5]) {
			continue
		}
		id = id[:5]
		if _, newer := r.holders[id]; newer {
			continue
		}
		h := holder{who: parts[1], when: parts[2]}
		tr := trackerfmt.ParseReadyTrailers(body)
		h.lands = tr.Lands
		h.optimistic = tr.Optimistic
		h.ons = tr.Ons
		if len(tr.Ons) > 0 {
			h.on = tr.Ons[0]
		}
		h.host = tr.Host
		r.holders[id] = h
	}
}

// layerFacts returns the layers of a raft whose branches are there, and the commit the first is judged from.
func (r *reader) layerFacts(raftItem store.Item, marked bool, issues []string, tips map[int]tip, base string) []LayerFact {
	byIssue := make(map[string]tip, len(tips))
	for _, t := range tips {
		byIssue[t.layer.Issue] = t
	}
	if len(issues) > 0 {
		if first, ok := byIssue[issues[0]]; ok {
			base = r.mainFork(first.sha, base)
		}
	} else if first, ok := tips[1]; ok {
		base = r.mainFork(first.sha, base)
	}
	var out []LayerFact
	prevLanded := false
	for i, issue := range issues {
		landed := r.landed(issue)
		t, ok := byIssue[issue]
		if !ok {
			if landed {
				out = append(out, LayerFact{Position: i + 1, Issue: issue, Name: guardutil.Branch(raftItem.ID, i+1, issue), Landed: true})
				prevLanded = true
			}
			continue
		}
		layerBase := base
		if prevLanded && r.main != "" {
			if ab, abErr := guardutil.AboveLandingBase(r.ctx, r.env.RepoRoot, r.env.Environ, t.sha, r.main, issue, raftItem.ID); abErr == nil {
				layerBase = ab
			}
		}
		fact := LayerFact{Position: i + 1, Issue: issue, Name: t.layer.Name, Landed: landed}
		if layerBase != "" {
			if counted, ok := r.git("rev-list", "--count", layerBase+".."+t.sha); ok {
				fact.Commits, _ = strconv.Atoi(strings.TrimSpace(counted))
			}
			_, fact.Finished = guardutil.LayerFinishSHA(r.ctx, r.env.RepoRoot, r.env.Environ, r.tracker, t.layer, layerBase, t.sha)
			if fact.Commits > 0 && !fact.Finished {
				// a layer with only `tracker: start` and `tracker: approve` has no code yet, so its pre-code approval still counts
				logged, _ := r.git("log", "--format=%s", layerBase+".."+t.sha)
				subjects := restack.Lines(logged)
				fact.OnlyStart = len(subjects) > 0 && !slices.ContainsFunc(subjects, func(s string) bool {
					return !strings.HasPrefix(s, "tracker: start") && !strings.HasPrefix(s, "tracker: approve")
				})
			}
			if fact.Finished && !fact.Landed && marked && (r.profile == nil || r.profile.ReviewRounds != 0) {
				if issItem, ierr := r.tracker.Find(issue); ierr == nil && issItem != nil {
					fact.ReviewReason = guardutil.CompleteReason(r.ctx, r.env.RepoRoot, r.env.Environ, r.tracker, raftItem, *issItem, t.layer, layerBase, t.sha)
				}
			}
		}
		out = append(out, fact)
		prevLanded = landed
		base = t.sha
	}
	return out
}

func (r *reader) mainFork(sha, main string) string {
	fork, err := guardutil.MainFork(r.ctx, r.env.RepoRoot, r.env.Environ, sha, main)
	if err != nil {
		return main
	}
	return fork
}

// stacked says whether every layer is there, each on the one below, and, once all are finished and the raft is built on main, whether
// the top still merges cleanly.
func (r *reader) stacked(issues []string, layers []LayerFact, tips map[int]tip, base string, onMain bool) bool {
	if len(layers) < len(issues) || base == "" || len(issues) == 0 {
		return false
	}
	byIssue := make(map[string]tip, len(tips))
	for _, t := range tips {
		byIssue[t.layer.Issue] = t
	}
	onto := base
	if first, ok := byIssue[issues[0]]; ok {
		onto = r.mainFork(first.sha, base)
	} else if first, ok := tips[1]; ok {
		onto = r.mainFork(first.sha, base)
	}
	prevLanded := false
	for _, issue := range issues {
		if r.landed(issue) {
			prevLanded = true
			continue
		}
		t, ok := byIssue[issue]
		if !ok {
			return false
		}
		layerBase := onto
		if prevLanded && r.main != "" {
			if ab, abErr := guardutil.AboveLandingBase(r.ctx, r.env.RepoRoot, r.env.Environ, t.sha, r.main, issue, t.layer.Raft); abErr == nil {
				layerBase = ab
			}
		}
		if _, ok := r.git("merge-base", "--is-ancestor", layerBase, t.sha); !ok {
			return false
		}
		prevLanded = false
		onto = t.sha
	}
	if !onMain || slices.ContainsFunc(layers, func(l LayerFact) bool { return !l.Finished }) {
		return true
	}
	clean, _ := deliveryutil.CanMergeCleanly(r.ctx, r.env, base, onto)
	return clean
}

// unlandedBasesStacked reports whether layer 1 descends from the current top layer tip of every unlanded base raft.
func (r *reader) unlandedBasesStacked(unlanded []string, tips map[int]tip) bool {
	if len(unlanded) == 0 {
		return true
	}
	l1, ok := tips[1]
	if !ok || l1.sha == "" {
		return false
	}
	for _, baseID := range unlanded {
		top, okTop := topOf(r.tipsOf(baseID))
		if !okTop || top.sha == "" {
			return false
		}
		if _, ok := r.git("merge-base", "--is-ancestor", top.sha, l1.sha); !ok {
			return false
		}
	}
	return true
}

// restackStopped reads the marker a stopped restack leaves in the raft's worktree; nil when none is open.
func (r *reader) restackStopped(id string) *RestackStop {
	tree := filepath.Join(r.mainRoot, ".worktree", id)
	if r.mainRoot == "" || !guardutil.IsDir(tree) {
		return nil
	}
	in := func(args ...string) (string, bool) {
		out, _, code, err := cli.GitRun(r.ctx, tree, r.env.Environ, args...)
		return strings.TrimSpace(out), err == nil && code == 0
	}
	dir, ok := in("rev-parse", "--absolute-git-dir")
	if !ok {
		return nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, "zn-restack.state"))
	if err != nil {
		return nil
	}
	state := restack.ParseState(string(raw))
	if state == nil || state.Raft != id {
		return nil
	}
	if !guardutil.IsDir(filepath.Join(dir, "rebase-merge")) && !guardutil.IsDir(filepath.Join(dir, "rebase-apply")) {
		// no rebase: one that stopped on a red check.sh leaves the restacked tip to fix, and is open while the branch is at it
		if state.Red == "" {
			return nil
		}
		if sha, ok := in("rev-parse", "--verify", "--quiet", "refs/heads/"+state.Red); !ok || sha != state.RedSHA {
			return nil
		}
		return &RestackStop{Layer: state.Red, Red: true}
	}
	stop := &RestackStop{Layer: state.Conflict}
	if stop.Layer == "" { // a marker written before the stop was recorded: the branch git is rebasing
		if head, err := os.ReadFile(filepath.Join(dir, "rebase-merge", "head-name")); err == nil {
			stop.Layer = strings.TrimPrefix(strings.TrimSpace(string(head)), "refs/heads/")
		}
	}
	if unmerged, ok := in("diff", "--name-only", "--diff-filter=U"); ok {
		stop.Files = restack.Lines(unmerged)
	}
	return stop
}

// reviewState is where the final review is: its state as RaftFact names it, the latest round and a note.
func reviewState(sides map[string]string, doc string, isBacklog func(string) bool, most int, checks ...trackerfmt.AnswerChecks) (state string, round int, note string) {
	var latest *query.RoundInfo
	if len(checks) > 0 {
		latest = query.LatestRoundWith(sides, "final", doc, "", checks[0])
	} else {
		latest = query.LatestRound(sides, "final", doc, isBacklog)
	}
	step := query.NextRoundStep(latest, most)
	switch {
	case step.Kind == "settled":
		if step.AtMaximum > 0 && latest != nil {
			note = fmt.Sprintf("%s settled at the maximum (round %d of %d) with %d serious findings answered: record it as a guess (zn guess <issue> --step build) so the owner sees it at approval.", latest.File, step.Number, step.Max, step.AtMaximum)
		}
		return "approved", step.Number, note
	case step.Kind == "answer":
		return "open", step.Number, ""
	case step.Kind == "malformed" || step.Kind == "rule":
		return step.Kind, step.Number, step.Reason
	case latest == nil:
		return "none", 0, ""
	}
	return "due", latest.Number, ""
}

// sides returns the review files, the questions and the trace of a raft: main's copy, then the highest layer's, then this checkout's.
func (r *reader) sides(id string, a at) (map[string]string, error) {
	out := r.folder(a.dir, sideRe.MatchString)
	maps.Copy(out, r.onLayers[id])
	entries, err := os.ReadDir(r.at(a.dir))
	if os.IsNotExist(err) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() || !sideRe.MatchString(e.Name()) && (e.Name() != id+".md" || !r.onTopLayer(id)) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(r.at(a.dir), e.Name()))
		if err != nil {
			return nil, err
		}
		out[e.Name()] = string(raw)
	}
	return out, nil
}

// onTopLayer says whether this checkout is the raft's top layer: only there does its copy of the raft's document count, since the main
// copy would shadow a ruling committed on the layer.
func (r *reader) onTopLayer(raft string) bool {
	if r.held() != raft {
		return false
	}
	layer, ok := guardutil.ParseLayer(r.branch())
	if !ok {
		return true // a raft worktree with no layer branch: nothing says it is below the top
	}
	order := r.order[raft]
	top, okTop := topOf(r.tips[raft], order)
	if !okTop {
		return true
	}
	if len(order) > 0 {
		curIdx := slices.Index(order, layer.Issue)
		topIdx := slices.Index(order, top.layer.Issue)
		if curIdx >= 0 && topIdx >= 0 {
			return curIdx >= topIdx
		}
	}
	return layer.Position >= top.layer.Position
}

func (r *reader) branch() string {
	if r.hotBranchS {
		return r.hotBranch
	}
	out, _ := r.git("branch", "--show-current")
	return strings.TrimSpace(out)
}

func (r *reader) effectiveStatusFor(front map[string]string, state, docPath, id string) (string, string) {
	if r.hotStatus != nil {
		if pair, ok := r.hotStatus[id]; ok {
			return pair[0], pair[1]
		}
	}
	eff, stamp, _ := stateutil.EffectiveStatusOverlayFor(front, state, r.docBlobs[docPath], r.busRecs, id)
	return eff, stamp
}

// held is the raft this checkout is in, "" for none.
func (r *reader) held() string {
	if layer, ok := guardutil.ParseLayer(r.branch()); ok {
		return layer.Raft
	}
	if m := raftTreeRe.FindStringSubmatch(filepath.ToSlash(r.env.RepoRoot)); m != nil {
		return m[1]
	}
	return ""
}

// author is this checkout's "Name <email>", "" when either is not set.
func (r *reader) author() string {
	name, _ := r.git("config", "--get", "user.name")
	email, _ := r.git("config", "--get", "user.email")
	name, email = strings.TrimSpace(name), strings.TrimSpace(email)
	if name == "" || email == "" {
		return ""
	}
	return fmt.Sprintf("%s <%s>", name, email)
}

// raftFact makes the facts of one raft.
func (r *reader) raftFact(id string) (RaftFact, error) {
	a := r.byID[id]
	text := r.docs[a.path]
	front := cli.LenientFront(text)
	sides, err := r.sides(id, a)
	if err != nil {
		return RaftFact{}, err
	}
	effStatus, effStamp := r.effectiveStatusFor(front, a.state, a.path, id)
	fact := RaftFact{
		ID: id, Slug: front["slug"], Title: cmp.Or(front["title"], id), Where: a.state, Status: effStatus, Root: a.root(),
		DocPath: a.path, Stamp: effStamp, Kind: front["type"], Tributary: front["tributary"], Single: front["single"] == "true", DesignReady: front["design"] == "ready", DepsMet: true,
	}
	listed := frontmatter.IDList(front["issues"])
	docs := make(map[string]string, len(listed))
	specs := make([]query.OrderMember, 0, len(listed))
	addedFacts := make([]added.Fact, 0, len(listed))
	for _, member := range listed {
		m, ok := r.byID[member]
		docs[member] = r.docs[m.path]
		if ok && docs[member] == "" { // a done member is not read above
			if raw, err := os.ReadFile(r.at(m.path)); err == nil {
				docs[member] = string(raw)
			}
		}
		mf := cli.LenientFront(docs[member])
		waits := mf["waits"]
		approved := ok && r.inTree[m.dir+"/"+query.ApprovalFile]
		landed := r.landed(member)
		addedFacts = append(addedFacts, added.Fact{
			ID:       member,
			Landed:   landed,
			Waits:    waits,
			Before:   mf["before"],
			Approved: approved,
		})
		if added.IsWaiting(addedFacts[len(addedFacts)-1]) {
			if fact.Waiting == nil {
				fact.Waiting = make(map[string]string)
			}
			fact.Waiting[member] = mf["found"]
		}
		if waits == "" {
			specs = append(specs, query.OrderMember{ID: member, DependsOn: frontmatter.IDList(mf["depends_on"])})
		}
	}
	baseOrder := make([]string, 0, len(specs))
	for _, sp := range specs {
		baseOrder = append(baseOrder, sp.ID)
	}
	if ordered, err := query.OrderMembers(id, trackerfmt.OrderSection(text), specs); err == nil && len(ordered) > 0 {
		baseOrder = ordered
	}
	fact.Issues = added.Place(baseOrder, addedFacts)
	if r.order == nil {
		r.order = make(map[string][]string)
	}
	r.order[id] = fact.Issues
	blocker, below := added.Blocker(fact.Issues, addedFacts)
	landingIssues := landingPrefix(fact.Issues, blocker, below)
	var layers []guardutil.ModelsLayer
	if a.state == "active" {
		layers, err = guardutil.WalkLayersAt(a.dir, func(rel string) (string, bool) { return r.docs[rel], r.docs[rel] != "" }, func(string) bool { return false })
		if err != nil {
			fact.RoundsProblem = err.Error()
		}
	}
	var levels []string
	for _, member := range fact.Issues {
		mf := cli.LenientFront(docs[member])
		if mf["waits"] != "approval" {
			fact.DesignReady = fact.DesignReady && mf["design"] == "ready"
		}
		for _, dep := range frontmatter.IDList(mf["depends_on"]) {
			if slices.Contains(fact.Issues, dep) {
				continue
			}
			if !slices.Contains(fact.Outside, dep) {
				fact.Outside = append(fact.Outside, dep)
			}
			fact.DepsMet = fact.DepsMet && r.landed(dep)
		}
		if level, err := query.ParseRiskLevel(mf["risk"]); err == nil {
			levels = append(levels, level)
		} else if fact.RoundsProblem == "" {
			fact.RoundsProblem = fmt.Sprintf("%s: %s", member, err)
		}
	}
	fact.Level = query.HighestLevel(levels)
	fact.CodeMax = guardutil.RoundsOf(layers).Code[fact.Level]
	if r.profile != nil {
		fact.CodeMax = r.profile.ReviewRounds
	}
	fact.FinalMax = fact.CodeMax
	qText, hasQ := sides["questions.md"]
	if hasQ && questions.IsUnanswered(qText) {
		fact.Questions = true
		fact.QuestionsPath = a.dir + "/questions.md"
	} else if a.state != "done" && r.mainRoot != "" {
		if qPath := firstUnansweredDispatchQuestion(r.mainRoot, id); qPath != "" {
			fact.Questions = true
			fact.QuestionsPath = qPath
		}
	}
	fact.Marked = front["layers"] == "reviewed" || cli.LenientFront(sides[id+".md"])["layers"] == "reviewed"
	minRound := 1
	var onMain []int
	if fact.Marked {
		onMain = guardutil.Rounds(r.ctx, r.env.RepoRoot, r.env.Environ, originMain, a.dir, "final-review-")
		minRound = completion.NextRound(onMain, nil)
	}
	landingSides := sides
	if minRound > 1 {
		landingSides = make(map[string]string, len(sides))
		for name, text := range sides {
			if rest, ok := strings.CutPrefix(name, "final-review-"); ok {
				if digits, md := strings.CutSuffix(rest, ".md"); md {
					if n, nerr := strconv.Atoi(digits); nerr == nil && n < minRound {
						continue
					}
				}
			}
			if rest, ok := strings.CutPrefix(name, "final-refute-"); ok {
				if digits, md := strings.CutSuffix(rest, ".md"); md {
					if n, nerr := strconv.Atoi(digits); nerr == nil && n < minRound {
						continue
					}
				}
			}
			landingSides[name] = text
		}
	}
	fact.FinalMax = 0
	if fact.CodeMax > 0 {
		fact.FinalMax = fact.CodeMax + (minRound - 1)
	}
	fact.FinalReview, fact.FinalRound, fact.FinalNote = reviewState(landingSides, cmp.Or(sides[id+".md"], text), r.isBacklog, fact.FinalMax, r.answerChecks(id, fact.Issues, landingIssues))
	fact.TraceName = "trace.md"
	if fact.Marked {
		local := guardutil.Rounds(r.ctx, r.env.RepoRoot, r.env.Environ, "", a.dir, "trace-")
		if len(local) == 0 {
			for name := range sides {
				if rest, ok := strings.CutPrefix(name, "trace-"); ok {
					if digits, md := strings.CutSuffix(rest, ".md"); md {
						if n, nerr := strconv.Atoi(digits); nerr == nil && n > 0 {
							local = append(local, n)
						}
					}
				}
			}
		}
		curName := fmt.Sprintf("trace-%03d.md", minRound)
		if sides[curName] != "" {
			fact.TraceName = curName
			fact.Trace = true
		} else if len(local) > 0 && slices.Contains(local, minRound) {
			fact.TraceName = curName
			fact.Trace = true
		} else if len(onMain) == 0 && sides["trace.md"] != "" {
			fact.TraceName = "trace.md"
			fact.Trace = true
		} else {
			fact.TraceName = curName
			fact.Trace = false
		}
	} else {
		fact.Trace = sides["trace.md"] != ""
	}
	fact.TraceOK = fact.Trace && fact.FinalReview == "approved"
	if r.profile != nil && r.profile.ReviewRounds == 0 {
		fact.Trace = true
		fact.TraceOK = fact.FinalReview == "approved"
	}

	h, readied := r.holders[id]
	fact.Holder, fact.Since, fact.Lands, fact.Optimistic = h.who, h.when, h.lands, h.optimistic
	fact.Host = h.host
	fact.LocalHost = guardutil.HostName(r.env.Environ)
	ons := h.ons
	if len(ons) == 0 && h.on != "" {
		ons = []string{h.on}
	}
	fact.Ons = slices.Clone(ons)
	var unlanded []string
	for _, onID := range ons {
		if !r.landed(onID) {
			unlanded = append(unlanded, onID)
		}
	}
	fact.UnlandedOn = unlanded
	if len(unlanded) > 0 {
		fact.On = unlanded[0]
		fact.OnLanded = false
	} else if len(ons) > 0 {
		fact.On = ons[0]
		fact.OnLanded = true
	}
	finals := deliveryutil.EasyReviewTexts(landingSides)
	base := r.main
	tips := r.tips[id]
	if a.state == "active" {
		if readied && len(fact.UnlandedOn) > 0 { // a raft built on unlanded raft(s) sits on its base commit, not on main
			base = r.baseOf(id)
		}
		raftStoreItem := store.Item{ID: id, Dir: a.dir, Doc: a.path, Root: a.root()}
		fact.Layers = r.layerFacts(raftStoreItem, fact.Marked, fact.Issues, tips, base)
		if len(landingIssues) > 0 {
			landingLayers := make([]LayerFact, 0, len(landingIssues))
			for _, lf := range fact.Layers {
				if slices.Contains(landingIssues, lf.Issue) {
					landingLayers = append(landingLayers, lf)
				}
			}
			fact.Stacked = r.stacked(landingIssues, landingLayers, tips, base, len(fact.UnlandedOn) == 0) && r.unlandedBasesStacked(fact.UnlandedOn, tips)
		} else {
			fact.Stacked = r.stacked(fact.Issues, fact.Layers, tips, base, len(fact.UnlandedOn) == 0) && r.unlandedBasesStacked(fact.UnlandedOn, tips)
		}
		fact.RestackStopped = r.restackStopped(id)
		if _, isClosing, cerr := trackerfmt.ParseCloses(text); cerr != nil {
			fact.ClosesProblem = fmt.Sprintf("%s: invalid Closes: line: %s", id, cerr.Error())
		} else if isClosing {
			diffs, _, derr := deliveryutil.LoadClosesDiffs(r.ctx, r.env.RepoRoot, r.env.Environ, text)
			if derr != nil {
				fact.ClosesProblem = fmt.Sprintf("%s: failed to load Closes: diffs: %s", id, derr.Error())
			} else {
				fact.ClosesDiffs = diffs
			}
		}
	}
	// only a raft whose document says `light: true` is ever light, and only an active one is judged
	marked := front["light"] == "true" || cli.LenientFront(sides[id+".md"])["light"] == "true"
	light := false
	if marked {
		fact.LightWhy = "it is not active"
		if a.state == "active" {
			top, _ := topOf(tips, landingIssues)
			in := deliveryutil.LightGitInput{Single: front["single"] == "true", Base: base, Tip: top.sha, Finals: finals}
			for _, member := range landingIssues {
				m := r.byID[member]
				in.Members = append(in.Members, store.Item{ID: member, Dir: m.dir, Doc: m.path, Root: m.root()})
			}
			fact.LightWhy = deliveryutil.LightGitReason(r.ctx, r.env.RepoRoot, r.env.Environ, in)
		}
		light = fact.LightWhy == ""
	}
	fact.Light = &light
	// a final review may raise the raft's tickets (Level: <ticket> <level>, a bare line for a raft of one)
	ordered := make(map[string]string, len(fact.Issues))
	for _, member := range fact.Issues {
		ordered[member] = docs[member]
	}
	known, noted := deliveryutil.MemberLevels(ordered)
	fact.Raised, fact.LevelProblem = stateutil.RaisedBy(finals, known, noted)
	currentModes := make(map[string]string, len(fact.Issues))
	var invalidModes []string
	for _, member := range fact.Issues {
		mf := cli.LenientFront(docs[member])
		mode, merr := trackerfmt.ResolveApprovalMode(mf["approval"], mf["risk"], mf["type"], r.preCodeOff)
		if merr != nil {
			invalidModes = append(invalidModes, fmt.Sprintf("%s: %s", member, merr))
			continue
		}
		currentModes[member] = mode
	}
	if len(invalidModes) > 0 {
		fact.ApprovalProblem = strings.Join(invalidModes, "; ")
	} else if len(currentModes) > 0 {
		fact.ApprovalRaised, fact.ApprovalProblem = trackerfmt.ApprovalRaisedBy(finals, currentModes)
	}
	if a.state != "done" {
		why := r.blockFor(id, nil)
		fact.Block = &why
	}
	return fact, nil
}

// baseOf returns the commit of a raft's base branch, a local one first, or origin/main's when it has none.
func (r *reader) baseOf(id string) string {
	base := r.main
	for _, row := range r.refs {
		if row.name == id+"/base" {
			return row.sha
		}
		if row.name == "origin/"+id+"/base" {
			base = row.sha
		}
	}
	return base
}

// blockFor returns why `ready <raft>` would refuse it, "" when it would accept. onMembers are the tickets of the raft it would be built
// on, taken as done.
func (r *reader) blockFor(id string, onMembers []string) string {
	a := r.byID[id]
	text := r.docs[a.path]
	front := cli.LenientFront(text)
	effStatus, _ := r.effectiveStatusFor(front, a.state, a.path, id)
	raftQ := r.inTree[a.dir+"/questions.md"]
	if raftQ {
		qText, _, _ := r.read(a.dir + "/questions.md")
		raftQ = questions.IsUnanswered(qText)
	}
	raft := deliveryutil.ReadyRaft{ID: id, Where: a.state, Status: effStatus, Dir: a.dir, Design: front["design"], Doc: text,
		Grouped: front["grouped"], Questions: raftQ, PreCodeApprovalOff: r.preCodeOff,
		UnapprovedGuesses: r.profile != nil && r.profile.UnapprovedGuesses, HarvestOn: r.harvestOn}
	if raft.Where != "backlog" || raft.Status != "prepared" {
		why, _ := deliveryutil.ReadyCheckReason(raft)
		return why
	}
	landed := make(map[string]bool)
	var members []string
	for _, member := range sortedKeys(r.byID) {
		if store.IsIssueID(member) && cli.LenientFront(r.docs[r.byID[member].path])["raft"] == id {
			if r.byID[member].state == "done" {
				landed[member] = true
				continue
			}
			members = append(members, member)
		}
	}
	for _, member := range members {
		m := r.byID[member]
		doc := r.docs[m.path]
		mf := cli.LenientFront(doc)
		files := r.design(member, m)
		specs := deliveryutil.ReadyCheckSpecs(files, r.promoted[m.dir])
		var deps []deliveryutil.ReadyDep
		for _, dep := range frontmatter.IDList(mf["depends_on"]) {
			state := cmp.Or(r.byID[dep].state, "missing")
			if slices.Contains(members, dep) {
				state = "member"
			}
			deps = append(deps, deliveryutil.ReadyDep{ID: dep, State: state})
		}
		approval, has := files[approvalFile]
		raft.Members = append(raft.Members, deliveryutil.ReadyMember{ID: member, Design: mf["design"], Doc: doc, Deps: deps, Files: files, Specs: specs,
			Approval: approval, HasApproval: has, ApprovalFile: m.dir + "/" + approvalFile,
			IdeaUnrecaptured: deliveryutil.ReadyIdeaUnrecaptured(r.ctx, r.env.RepoRoot, r.env.Environ, member, doc, files, specs, originMain)})
	}
	raft.Files = r.folder(a.dir, func(rel string) bool {
		return rel == "check.sh" || rel == "harvest.md" || strings.HasPrefix(rel, "design-") && stateutil.IsDesignFile(rel, id)
	})
	// the record first, as `zn ready` judges it: a member redesigned since z-raft grouped it is named for what z-raft must redo, ahead of
	// its stale approval
	if why := deliveryutil.ReadyCheckRecordWithWaiver(id, raft.Grouped, raft.Members, raft.Files, r.profile != nil && r.profile.ReviewRounds == 0); why != "" {
		return why
	}
	raft.Listed = frontmatter.IDList(front["issues"])
	raft.Loaded = true
	raft.PreCodeApprovalOff = r.preCodeOff
	raft.HarvestOn = r.harvestOn
	raft.Light = front["light"] == "true"
	raft.OnMembers = onMembers
	raft.Landed = landed
	if why, _ := deliveryutil.ReadyCheckReason(raft); why != "" {
		return why
	}
	if _, isClosing, cerr := trackerfmt.ParseCloses(text); cerr != nil || isClosing {
		if verr := deliveryutil.ValidateClosingRaft(r.ctx, r.env.RepoRoot, r.env.Environ, id, text, members, originMain, trace.IsSourcePath); verr != nil {
			return verr.Error()
		}
	}
	return ""
}

// memberCopy is an active member as a layer's tree has it.
type memberCopy struct {
	files       map[string]string
	parts       map[string]string // nil when the contract cannot be built
	designParts map[string]string // nil when the 5-section design-rework contract cannot be built
	err         error
}

func (r *reader) memberAt(ref, root, id string) memberCopy {
	dir := root + "/issues/active/" + id
	dest := r.reg.PromotedDir(root, id)
	listed, _ := r.git("ls-tree", "-r", "--name-only", ref, "--", dir, dest)
	paths := restack.Lines(listed)
	specs := make([]string, 0, len(paths))
	for _, path := range paths {
		specs = append(specs, ref+":"+path)
	}
	c := memberCopy{files: make(map[string]string)}
	got, err := guardutil.BatchBlobs(r.ctx, r.env.RepoRoot, r.env.Environ, specs)
	if err != nil {
		c.err = err
		return c
	}
	promoted := make(map[string]string)
	for _, path := range paths {
		if rel, ok := strings.CutPrefix(path, dir+"/"); ok {
			c.files[rel] = got[ref+":"+path]
		} else if strings.HasSuffix(path, ".spec.luau") {
			promoted[path[len(dest)+1:]] = got[ref+":"+path]
		}
	}
	checkSpecs := deliveryutil.ReadyCheckSpecs(c.files, promoted)
	c.parts, c.err = query.BuildContract(c.files[id+".md"], c.files["check.sh"], checkSpecs, c.files[query.GuessesFile])
	if c.err != nil {
		c.parts = nil
	} else {
		c.designParts, _ = query.BuildDesignReworkContract(c.files[id+".md"], c.files["check.sh"], checkSpecs, c.files[query.GuessesFile])
	}
	return c
}

// standing returns in a few words why the copy's approval does not hold, "" when it does.
func (c memberCopy) standing() string {
	if c.err != nil {
		return c.err.Error()
	}
	text, ok := c.files[approvalFile]
	if !ok {
		return "no approval"
	}
	rows, err := query.ParseApproval(text)
	if err != nil {
		return "approval.md does not parse: " + err.Error()
	}
	if changed := query.ChangedParts(rows[len(rows)-1], c.parts); len(changed) > 0 {
		return "changed: " + strings.Join(changed, ", ")
	}
	return ""
}

// reworkedSince says in a few words that an approval is older than a rework, "" when it is not.
func (c memberCopy) reworkedSince(rework string, designReady bool, layerState, patch string) string {
	entries, err := guardutil.ParseRework(rework)
	if err != nil {
		return fmt.Sprintf("%s does not parse: %s", guardutil.ReworkFile, err)
	}
	hash := ""
	if c.parts != nil {
		hash = query.HashContract(c.parts)
	}
	designHash := ""
	if c.designParts != nil {
		designHash = query.HashContract(c.designParts)
	}
	st := stateutil.EvalReworkState(entries, designReady, hash, c.parts != nil, designHash, c.designParts != nil, layerState, patch, stateutil.LastApprovalWhen(c.files[approvalFile]))
	if !st.HasSince {
		return ""
	}
	return fmt.Sprintf("reworked since approval (W%d)", st.Since)
}

// rework returns an issue's rework.md on origin/main, the only place it is published to.
func (r *reader) rework(id string) string { return r.docs[r.byID[id].dir+"/"+guardutil.ReworkFile] }

// activeApprovals fills in the pre-code approvals, the open code reworks and, once the final review is approved, the approvals that do
// not hold in the tree that would land.
func (r *reader) activeApprovals(fact *RaftFact) {
	tips := r.tips[fact.ID]
	landingIssues := fact.Issues
	if len(fact.Waiting) > 0 {
		addedFacts := make([]added.Fact, 0, len(fact.Issues))
		for _, mid := range fact.Issues {
			_, isW := fact.Waiting[mid]
			waits := ""
			if isW {
				waits = "approval"
			}
			addedFacts = append(addedFacts, added.Fact{
				ID:       mid,
				Landed:   r.landed(mid),
				Waits:    waits,
				Approved: false,
			})
		}
		blocker, below := added.Blocker(fact.Issues, addedFacts)
		if blocker != "" && below != "" {
			landingIssues = landingPrefix(fact.Issues, blocker, below)
		}
	}
	top, built := topOf(tips, landingIssues)
	ref := originMain
	if built {
		ref = top.sha
	}
	memberModes := make(map[string]string, len(landingIssues))
	modeList := make([]string, 0, len(landingIssues))
	anyExplicit := len(fact.ApprovalRaised) > 0
	copies := make(map[string]memberCopy, len(landingIssues))
	for _, id := range landingIssues {
		c := r.memberAt(ref, fact.Root, id)
		copies[id] = c
		originDoc := r.docs[r.byID[id].path]
		ofm := cli.LenientFront(originDoc)
		branchDoc := originDoc
		if d := c.files[id+".md"]; d != "" {
			branchDoc = d
		}
		bmf := cli.LenientFront(branchDoc)
		if ofm["approval"] != "" || bmf["approval"] != "" {
			anyExplicit = true
		}
		originMode, omErr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], r.preCodeOff)
		localMode, lmErr := trackerfmt.ResolveApprovalMode(bmf["approval"], bmf["risk"], bmf["type"], r.preCodeOff)
		if omErr != nil {
			fact.Unapproved = append(fact.Unapproved, fmt.Sprintf("%s (%s on origin/main)", id, omErr))
			modeList = append(modeList, ofm["approval"])
			continue
		}
		if lmErr != nil {
			fact.Unapproved = append(fact.Unapproved, fmt.Sprintf("%s (%s)", id, lmErr))
			modeList = append(modeList, bmf["approval"])
			continue
		}
		mode := trackerfmt.EffectiveApprovalFloor(originMode, localMode)
		if raised, ok := fact.ApprovalRaised[id]; ok {
			mode = trackerfmt.EffectiveApprovalFloor(mode, raised)
		}
		memberModes[id] = mode
		modeList = append(modeList, mode)
	}
	raftMode := trackerfmt.StrictestApproval(modeList)

	for i, id := range fact.Issues {
		if r.landed(id) {
			continue
		}
		layer := layerAt(*fact, i+1, id)
		front := cli.LenientFront(r.docs[r.byID[id].path])
		rework := r.rework(id)
		layerBuilt := layer != nil && trackerfmt.IsBuiltLayer(layer.OnlyStart, layer.Commits)
		if layer == nil || (!layer.Finished && !layerBuilt) {
			c := copies[id]
			_, hasApp := c.files[approvalFile]
			if !anyExplicit && !r.preCodeOff {
				if level, err := query.ParseRiskLevel(front["risk"]); err == nil && level == "easy" {
					continue
				}
			} else if raftMode != "pre-code" && raftMode != "both" {
				if !hasApp && rework == "" {
					continue
				}
				if hasApp {
					if st := c.standing(); st != "" && (r.profile == nil || !r.profile.UnapprovedGuesses || c.err != nil || strings.HasPrefix(st, "approval.md does not parse")) {
						if fact.PreCodeUnapproved == nil {
							fact.PreCodeUnapproved = make(map[string]string)
						}
						fact.PreCodeUnapproved[id] = st
					}
				} else if c.err != nil {
					if fact.PreCodeUnapproved == nil {
						fact.PreCodeUnapproved = make(map[string]string)
					}
					fact.PreCodeUnapproved[id] = c.err.Error()
				} else if rework != "" {
					if rwWhy := c.reworkedSince(rework, front["design"] == "ready", "backlog", ""); rwWhy != "" && (r.profile == nil || !r.profile.UnapprovedGuesses || !parses(rework)) {
						if fact.PreCodeUnapproved == nil {
							fact.PreCodeUnapproved = make(map[string]string)
						}
						fact.PreCodeUnapproved[id] = rwWhy
					}
				}
				continue
			}
			if r.preCodeOff && !hasApp && rework == "" && raftMode != "pre-code" && raftMode != "both" {
				if c.err != nil {
					if fact.PreCodeUnapproved == nil {
						fact.PreCodeUnapproved = make(map[string]string)
					}
					fact.PreCodeUnapproved[id] = c.err.Error()
				}
				continue
			}
			why := ""
			if raftMode == "pre-code" || raftMode == "both" || !r.preCodeOff || hasApp || c.err != nil {
				why = c.standing()
			}
			if rework != "" && (why == "" || !parses(rework)) {
				why = c.reworkedSince(rework, front["design"] == "ready", "backlog", "")
			}
			syntaxErr := c.err != nil || strings.HasPrefix(why, "approval.md does not parse") || (rework != "" && !parses(rework))
			if why != "" && (r.profile == nil || !r.profile.UnapprovedGuesses || syntaxErr) {
				if fact.PreCodeUnapproved == nil {
					fact.PreCodeUnapproved = make(map[string]string)
				}
				fact.PreCodeUnapproved[id] = why
			}
			continue
		}
		entries, err := guardutil.ParseRework(rework)
		if !layer.Finished || rework == "" || err != nil {
			continue
		}
		patch, _, _ := guardutil.FinishPatchID(r.ctx, r.env.RepoRoot, r.env.Environ, fact.ID, id, shasOf(tips))
		approval := ""
		if built {
			approval, _ = r.git("show", fmt.Sprintf("%s:%s/issues/active/%s/%s", top.sha, fact.Root, id, approvalFile))
		}
		if st := stateutil.EvalReworkState(entries, true, "", true, "", true, "finished", patch, stateutil.LastApprovalWhen(approval)); st.Open {
			if fact.CodeRework == nil {
				fact.CodeRework = make(map[string]CodeRework)
			}
			fact.CodeRework[id] = CodeRework{Summary: stateutil.FormatReworkOpenList(st.OpenEntries), Layer: layer.Name}
		}
	}
	if built && fact.FinalReview != "approved" {
		allFinished := len(fact.Issues) > 0
		for i, id := range fact.Issues {
			if r.landed(id) {
				continue
			}
			layer := layerAt(*fact, i+1, id)
			if layer == nil || !layer.Finished {
				allFinished = false
				break
			}
		}
		if allFinished {
			for _, id := range fact.Issues {
				if r.landed(id) {
					continue
				}
				c := copies[id]
				v, guessCount, appState, _, rwSince := r.evalMemberApproval(fact.ID, id, c, r.rework(id), tips, raftMode, fact.Lands)
				if guessCount == 0 {
					continue
				}
				if appState == "none" || appState == "guesses" || appState == "stale" || appState == "bad" || rwSince != nil {
					if v.State != "clear" {
						fact.GuessUnapproved = append(fact.GuessUnapproved, fmt.Sprintf("%s (%s)", id, v.Why))
					}
				}
			}
		}
	}
	if fact.FinalReview != "approved" || !built {
		return
	}
	var adaptedIDs map[string]bool
	var postApprovalIDs map[string]bool
	if tr, terr := store.OpenTracker(r.env.RepoRoot); terr != nil {
		fact.AcceptanceProblem = fmt.Sprintf("acceptance check failed: %s", terr)
	} else {
		if raftEntry, okR := r.byID[fact.ID]; okR {
			raftItem := store.Item{ID: fact.ID, Kind: store.KindRaft, State: store.StateActive, Root: fact.Root, Dir: raftEntry.dir, Doc: raftEntry.path}
			bindItems := make([]store.Item, 0, len(landingIssues))
			for _, id := range landingIssues {
				if e, okE := r.byID[id]; okE {
					bindItems = append(bindItems, store.Item{ID: id, Kind: store.KindIssue, State: store.StateActive, Root: e.root(), Dir: e.dir, Doc: e.path})
				}
			}
			minRound := 1
			if fact.Marked {
				onMain := guardutil.Rounds(r.ctx, r.env.RepoRoot, r.env.Environ, originMain, raftEntry.dir, "final-review-")
				minRound = completion.NextRound(onMain, nil)
			}
			baseRef := ""
			if len(fact.UnlandedOn) > 0 {
				baseRef = r.baseOf(fact.ID)
			}
			if accRes, _, aerr := query.CheckRaftAcceptance(r.ctx, r.env.RepoRoot, r.env.Environ, tr, raftItem, bindItems, baseRef, top.sha, minRound); aerr != nil {
				fact.AcceptanceProblem = fmt.Sprintf("acceptance check failed: %s", aerr)
			} else {
				if len(accRes.Problems) > 0 {
					fact.AcceptanceProblem = strings.Join(accRes.Problems, "; ")
				}
				if len(accRes.Reports) > 0 {
					adaptedIDs = make(map[string]bool, len(accRes.Reports))
					for _, rep := range accRes.Reports {
						adaptedIDs[rep.Change.IssueID] = true
					}
				}
				if len(accRes.ApprovalProblems) > 0 {
					postApprovalIDs = make(map[string]bool, len(accRes.ApprovalProblems))
					for _, prob := range accRes.ApprovalProblems {
						id, _, _ := strings.Cut(prob, ":")
						postApprovalIDs[strings.TrimSpace(id)] = true
						if r.profile == nil || !r.profile.UnapprovedGuesses {
							fact.Unapproved = append(fact.Unapproved, prob)
						}
					}
				}
			}
		}
	}
	legacy := !anyExplicit && !r.preCodeOff && !fact.Lands
	for _, id := range landingIssues {
		rework := r.rework(id)
		c := copies[id]
		if legacy {
			if rework == "" {
				if _, approved := c.files[approvalFile]; !approved {
					if adaptedIDs[id] && !postApprovalIDs[id] && (r.profile == nil || !r.profile.UnapprovedGuesses) {
						fact.Unapproved = append(fact.Unapproved, fmt.Sprintf("%s (acceptance adaptation requires approval)", id))
					}
					continue
				}
			}
			why := ""
			if c.err != nil {
				why = c.err.Error()
			} else if _, approved := c.files[approvalFile]; approved && c.parts != nil {
				why = c.standing()
			}
			if why == "" && rework != "" {
				state, patch, _, _ := guardutil.LayerReworkState(r.ctx, r.env.RepoRoot, r.env.Environ, fact.ID, id, shasOf(tips))
				why = c.reworkedSince(rework, cli.LenientFront(c.files[id+".md"])["design"] == "ready", cmp.Or(state, "backlog"), patch)
			}
			legacySyntaxErr := c.err != nil || strings.HasPrefix(why, "approval.md does not parse") || (rework != "" && !parses(rework))
			if why != "" && (r.profile == nil || !r.profile.UnapprovedGuesses || legacySyntaxErr) {
				fact.Unapproved = append(fact.Unapproved, fmt.Sprintf("%s (%s)", id, why))
			}
			continue
		}
		v, _, appState, rwOpen, _ := r.evalMemberApproval(fact.ID, id, c, rework, tips, raftMode, fact.Lands)
		if v.State != "clear" {
			if r.profile == nil || !r.profile.UnapprovedGuesses || rwOpen || appState == "bad" || c.err != nil {
				fact.Unapproved = append(fact.Unapproved, fmt.Sprintf("%s (%s)", id, v.Why))
			}
		} else if c.err != nil {
			fact.Unapproved = append(fact.Unapproved, fmt.Sprintf("%s (%s)", id, c.err.Error()))
		}
	}
	fact.Dispatched = cli.EnvLookup(r.env.Environ, "ZN_DISPATCH") != ""
	fact.AgentCanFinishDone = r.profile != nil && r.profile.AgentCanFinishDone()
	fact.HumanOnlyMerge = r.profile != nil && r.profile.Merge.Who == "human"
	if fact.TraceOK {
		s := r.stagedOf(*fact, r.byID[fact.ID].dir, tips, landingIssues)
		fact.Staged = &s
	}
}

func (r *reader) evalMemberApproval(raftID, id string, c memberCopy, rework string, tips map[int]tip, raftMode string, lands bool) (v trackerfmt.ApprovalWaitVerdict, guessCount int, appState string, rwOpen bool, rwSince *int) {
	appText, hasApp := c.files[approvalFile]
	appState = "none"
	var changed []string
	hash := ""
	if c.parts != nil {
		hash = query.HashContract(c.parts)
	}
	if hasApp {
		rows, perr := query.ParseApproval(appText)
		if perr != nil {
			appState = "bad"
		} else if c.parts != nil {
			changed = query.ChangedParts(rows[len(rows)-1], c.parts)
			switch {
			case len(changed) == 0:
				appState = "holds"
			case len(changed) == 1 && changed[0] == "guesses":
				appState = "guesses"
			default:
				appState = "stale"
			}
		}
	}
	if gt := c.files[query.GuessesFile]; gt != "" {
		if parsed, gerr := query.ParseGuesses(gt); gerr == nil {
			guessCount = trackerfmt.CountActiveGuesses(parsed)
		}
	}
	if rework != "" {
		if entries, perr := guardutil.ParseRework(rework); perr == nil {
			state, patch, _, _ := guardutil.LayerReworkState(r.ctx, r.env.RepoRoot, r.env.Environ, raftID, id, shasOf(tips))
			designHash := ""
			if c.designParts != nil {
				designHash = query.HashContract(c.designParts)
			}
			st := stateutil.EvalReworkState(entries, cli.LenientFront(c.files[id+".md"])["design"] == "ready", hash, c.parts != nil, designHash, c.designParts != nil, cmp.Or(state, "backlog"), patch, stateutil.LastApprovalWhen(appText))
			rwOpen = st.Open
			if st.HasSince {
				s := st.Since
				rwSince = &s
			}
		}
	}
	postCodeApproved := hash != "" && trackerfmt.HasPostCodeApproval(c.files["provenance.md"], hash)
	v = trackerfmt.EvalApprovalWaiting(trackerfmt.ApprovalWaitInput{
		Stage:            "built",
		Mode:             raftMode,
		Approval:         appState,
		Changed:          changed,
		Guesses:          guessCount,
		Lands:            lands,
		ReworkOpen:       rwOpen,
		ReworkSince:      rwSince,
		PostCodeApproved: postCodeApproved,
	})
	return v, guessCount, appState, rwOpen, rwSince
}

func (r *reader) stagedOf(fact RaftFact, raftDir string, tips map[int]tip, order ...[]string) bool {
	top, ok := topOf(tips, order...)
	if !ok {
		return false
	}
	hasOrigin := cli.HasOrigin(r.ctx, r.env.RepoRoot, r.env.Environ)
	pubRef := "refs/heads/" + top.layer.Name
	if hasOrigin {
		pubRef = "refs/remotes/origin/" + top.layer.Name
	}
	pubSHA, ok := r.git("rev-parse", "--verify", "--quiet", pubRef)
	pubSHA = strings.TrimSpace(pubSHA)
	if !ok || pubSHA == "" {
		return false
	}
	rawStaged, ok := r.git("show", pubSHA+":"+raftDir+"/"+stageproof.File)
	if !ok {
		return false
	}
	proof, err := stageproof.Parse(rawStaged)
	if err != nil {
		return false
	}
	lsTreeText, ok := r.git("ls-tree", "-r", "-z", "--full-tree", pubSHA)
	if !ok || lsTreeText == "" {
		return false
	}
	memberDirs, err := guardutil.StagedMemberDirs(r.ctx, r.env.RepoRoot, r.env.Environ, pubSHA, lsTreeText, fact.Root, fact.ID)
	if err != nil {
		return false
	}
	treeHash, err := stageproof.NonApprovalTreeHash(lsTreeText, raftDir, memberDirs)
	if err != nil {
		return false
	}
	mainSHA, ok := r.git("rev-parse", "--verify", "--quiet", "refs/remotes/origin/main")
	if !ok || strings.TrimSpace(mainSHA) == "" {
		mainSHA, ok = r.git("rev-parse", "--verify", "--quiet", "refs/heads/main")
	}
	mainSHA = strings.TrimSpace(mainSHA)
	if !ok || mainSHA == "" {
		return false
	}
	requiredGate := deliveryutil.EffectiveDoneGate(r.env.Environ, r.profile)
	return stageproof.Matches(proof, fact.ID, treeHash, mainSHA, requiredGate)
}

func parses(rework string) bool {
	_, err := guardutil.ParseRework(rework)
	return err == nil
}

// issueFact makes the facts of one issue that is not done.
func (r *reader) issueFact(id string) IssueFact {
	a := r.byID[id]
	body := r.docs[a.path]
	front := cli.LenientFront(body)
	_, added := front["waits"]
	_, sized := stateutil.ParseSize(front["size"])
	level, _ := query.ParseRiskLevel(front["risk"])
	effStatus, _ := r.effectiveStatusFor(front, a.state, a.path, id)
	iType := front["type"]
	if iType == "" && len(id) > 0 {
		iType, _ = store.TypeForPrefix(id[:1])
	}
	projName := ""
	if p, ok := r.reg.ProjectOf(a.root()); ok {
		projName = p.Name
	}
	fact := IssueFact{
		ID: id, Root: a.root(), DocPath: a.path, Status: effStatus, Raft: front["raft"], DesignReady: front["design"] == "ready",
		Sized: sized, Deps: frontmatter.IDList(front["depends_on"]), Added: added, Level: level, Tributary: front["tributary"],
		Type: iType, Project: projName, Cohort: front["cohort"], Touched: trackerfmt.TouchedModules(body), Solo: front["solo"] == "true",
		IdeaState: front["idea"],
	}
	fact.Mine = fact.Status == "preparing" && r.mainRoot != "" && guardutil.IsDir(filepath.Join(r.mainRoot, ".worktree", "prep-"+front["slug"]))
	fact.LightWhy = "it is in a raft"
	if fact.Raft == "" {
		if fact.Status == "new" {
			review := r.docs[a.dir+"/"+ideaReview]
			if r.profile == nil || r.profile.ReviewRounds != 0 {
				fact.DraftBlock = stateutil.IdeaDesignRefusal(body, review, review != "", id)
			}
		}
		if fact.Status == "prepared" && fact.DesignReady {
			// readied alone when `ready <issue>` accepts it, its dependencies taken as done: the one decision, so the walk never answers
			// ready for what ready refuses
			v := deliveryutil.CheckSingleReady(r.ctx, r.env.RepoRoot, r.env.Environ, id, r.names, r.read, deliveryutil.SingleReadyOpts{
				OnMembers:       fact.Deps,
				PreCodeKnown:    true,
				PreCodeOff:      r.preCodeOff,
				EffectiveStatus: fact.Status,
				GroupedByKnown:  true,
				GroupedBy:       r.groupedByFor(id),
			})
			fact.ReadyWhy, fact.GroupedBy, fact.DesignReviewed = v.Why, v.GroupedBy, v.Reviewed
			fact.Light = v.Why == "" && v.Light
			fact.LightWhy = cmp.Or(v.LightWhy, v.Why)
		} else {
			fact.LightWhy = fmt.Sprintf("its risk is %s, or it is not prepared and designed", cmp.Or(level, "bad"))
		}
	}
	if a.state == "backlog" {
		fact.ReworkOpen = r.reworkOpen(id, a, body, fact)
	}
	if r.inTree[a.dir+"/questions.md"] {
		qText, _, _ := r.read(a.dir + "/questions.md")
		if questions.IsUnanswered(qText) {
			fact.Questions = true
			fact.QuestionsPath = a.dir + "/questions.md"
		}
	}
	if !fact.Questions && a.state != "done" && r.mainRoot != "" {
		if qPath := firstUnansweredDispatchQuestion(r.mainRoot, id); qPath != "" {
			fact.Questions = true
			fact.QuestionsPath = qPath
		}
	}
	return fact
}

func firstUnansweredDispatchQuestion(mainRoot, id string) string {
	if mainRoot == "" || id == "" {
		return ""
	}
	dir := filepath.Join(spendutil.DispatchHomeAt(mainRoot), id)
	for _, full := range questions.DispatchQuestionPaths(dir) {
		if questions.HasUnansweredFile(full) {
			if rel, err := filepath.Rel(mainRoot, full); err == nil {
				return filepath.ToSlash(rel)
			}
			return filepath.ToSlash(full)
		}
	}
	return ""
}

// groupedByFor returns the first non-done raft ID whose issues: list contains id, computing the map once per reader.
func (r *reader) groupedByFor(id string) string {
	if !r.groupedByLoaded {
		r.groupedByLoaded = true
		r.groupedBy = make(map[string]string)
		for _, p := range r.names {
			pid, a, ok := slotOf(p)
			if !ok || !store.IsRaftID(pid) || a.state == "done" {
				continue
			}
			rt, rok, rerr := r.read(p)
			if rerr != nil || !rok {
				continue
			}
			for _, mid := range frontmatter.IDList(cli.LenientFront(rt)["issues"]) {
				if _, exists := r.groupedBy[mid]; !exists {
					r.groupedBy[mid] = pid
				}
			}
		}
	}
	return r.groupedBy[id]
}

// read returns a file of origin/main, from what is loaded when it is.
func (r *reader) read(path string) (string, bool, error) {
	if !r.inTree[path] {
		return "", false, nil
	}
	if err := r.fetch([]string{path}); err != nil {
		return "", false, err
	}
	return r.docs[path], r.docs[path] != "", nil
}

func (r *reader) reworkOpen(id string, a at, body string, fact IssueFact) *ReworkOpen {
	text := r.rework(id)
	entries, err := guardutil.ParseRework(text)
	if text == "" || err != nil {
		return nil
	}
	files := r.design(id, a)
	files[id+".md"] = body
	parts, err := query.PartsOf(id, files, r.promoted[a.dir])
	hash := ""
	if err == nil && parts != nil {
		hash = query.HashContract(parts)
	}
	designHash, hasDesignHash := "", false
	if err == nil {
		if dParts, derr := query.DesignReworkPartsOf(id, files, r.promoted[a.dir]); derr == nil {
			designHash, hasDesignHash = query.HashContract(dParts), true
		}
	}
	st := stateutil.EvalReworkState(entries, fact.DesignReady, hash, err == nil && parts != nil, designHash, hasDesignHash, "backlog", "", stateutil.LastApprovalWhen(files[approvalFile]))
	if !st.Open {
		return nil
	}
	open := &ReworkOpen{Summary: stateutil.FormatReworkOpenList(st.OpenEntries), NeedsIdea: st.NeedsIdea, IdeaRecaptured: true, MaxIdeaN: st.MaxIdeaN}
	if st.NeedsIdea {
		open.IdeaRecaptured, _, _ = stateutil.IdeaRecaptured(r.ctx, r.env.RepoRoot, r.env.Environ, id, entries, fact.DesignReady, hash, true, originMain)
	}
	var notes []string
	for _, e := range st.OpenEntries {
		if !st.NeedsIdea || e.Stage == "idea" {
			notes = append(notes, e.Owner)
		}
	}
	open.OwnerNotes = strings.Join(notes, "; ")
	guesses, has := files[query.GuessesFile]
	for _, e := range entries {
		if e.Guess != "none" && !stateutil.GuessesHas(guesses, has, e.Guess) && !slices.Contains(open.MissingGuesses, e.Guess) {
			open.MissingGuesses = append(open.MissingGuesses, e.Guess)
		}
	}
	if len(open.MissingGuesses) > 0 && fact.Raft != "" {
		for _, row := range r.refs {
			if layer, ok := guardutil.ParseLayer(row.name); ok && layer.Raft == fact.Raft && layer.Issue == id {
				open.LayerHint = layer.Name
				break
			}
		}
	}
	return open
}

// Collect reads the facts work decides on: from origin/main, the layer branches, this checkout and its worktrees. A done raft is read
// only when it is asked for.
func Collect(ctx context.Context, env guardutil.Env, asked string) (Input, error) {
	r, err := newReader(ctx, env)
	if err != nil {
		return Input{}, err
	}
	if off, set := deliveryutil.PreCodeEnvOverride(env.Environ); set {
		r.preCodeOff = off
	} else {
		sf, warn := host.ReadOriginSettings(ctx, env.RepoRoot, env.Environ)
		if warn != "" && env.Stderr != nil {
			fmt.Fprintln(env.Stderr, warn)
		}
		r.preCodeOff = sf.PreCodeApproval == host.SwitchOff
	}
	if prof, perr := workprofile.FromEnv(ctx, env.RepoRoot, env.Environ); perr != nil {
		return Input{}, perr
	} else {
		r.profile = prof
	}
	r.harvestOn = deliveryutil.HarvestOn(ctx, env.RepoRoot, env.Environ)
	in := Input{Asked: asked, Held: r.held(), Author: r.author()}
	if r.profile != nil {
		req := r.profile.RaftRequired
		in.RaftRequired = &req
	}
	if r.main == "" {
		return in, nil
	}
	var keep []string
	for _, id := range sortedKeys(r.byID) {
		if store.IsRaftID(id) && (!r.landed(id) || id == asked) {
			keep = append(keep, id)
		}
	}
	if err := r.load(keep); err != nil {
		return Input{}, err
	}
	r.readHolders()
	for _, id := range keep {
		if r.docs[r.byID[id].path] == "" {
			continue
		}
		fact, err := r.raftFact(id)
		if err != nil {
			return Input{}, err
		}
		if !r.deadSingle(fact) {
			in.Rafts = append(in.Rafts, fact)
		}
	}
	in.Issues = []IssueFact{}
	for _, id := range sortedKeys(r.byID) {
		if store.IsIssueID(id) && !r.landed(id) && r.docs[r.byID[id].path] != "" {
			in.Issues = append(in.Issues, r.issueFact(id))
		}
	}
	for i := range in.Rafts {
		fact := &in.Rafts[i]
		if fact.Where == "backlog" && fact.Status == "prepared" && !fact.DepsMet {
			// what ready --on would say
			if bases, _ := basesFor(*fact, in.Rafts, in.Issues); len(bases) > 0 {
				var union []string
				for _, bID := range bases {
					if b := find(in.Rafts, bID); b != nil {
						union = append(union, b.Issues...)
					}
				}
				why := r.blockFor(fact.ID, union)
				fact.BlockOn = &why
			}
		}
		if fact.Where == "active" {
			r.activeApprovals(fact)
		}
	}
	in.KeeperProblem = r.keeperProblem
	in.ClaimOf = r.rememberedRaft
	in.Session = guardutil.SessionID(env.RepoRoot, guardutil.EnvMap(env.Environ))
	in.Carriers, err = Carriers(r.mainRoot)
	if herr := applyStackHolds(ctx, env, &in); herr != nil {
		return in, herr
	}
	applyBudgetBlocks(ctx, env, &in)
	loadPlans(ctx, env, r.reg, &in)
	taken, terr := r.takenCoupledRaftSlugs()
	if terr != nil {
		return Input{}, terr
	}
	in.TakenRaftSlugs = taken
	return in, err
}

// takenCoupledRaftSlugs collects every coupled-* raft slug on origin/main across all roots
// and lifecycle states (including done/ and retired/) in one git grep plus one batch blob read.
func (r *reader) takenCoupledRaftSlugs() (map[string]bool, error) {
	taken := make(map[string]bool)
	roots := r.reg.Roots()
	if len(roots) == 0 {
		return taken, nil
	}
	pathspecs := make([]string, 0, len(roots))
	for _, root := range roots {
		pathspecs = append(pathspecs, root+"/rafts/")
	}
	args := append([]string{"grep", "-l", "-E", "^slug:[[:space:]]*coupled-", originMain, "--"}, pathspecs...)
	out, errOut, code, gerr := cli.GitRun(r.ctx, r.env.RepoRoot, r.env.Environ, args...)
	if code != 0 && code != 1 {
		msg := strings.TrimSpace(errOut)
		if msg == "" && gerr != nil {
			msg = gerr.Error()
		}
		return nil, fmt.Errorf("work: coupled raft slug lookup failed (git grep exit %d): %s", code, msg)
	}
	if code == 1 || strings.TrimSpace(out) == "" {
		return taken, nil
	}
	var paths []string
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		rel, ok := strings.CutPrefix(line, originMain+":")
		if !ok {
			continue
		}
		if _, _, ok := stateutil.ItemDocPath(rel, roots, "rafts", store.IsRaftID); !ok {
			continue
		}
		paths = append(paths, rel)
	}
	if len(paths) == 0 {
		return taken, nil
	}
	if err := r.fetch(paths); err != nil {
		return nil, err
	}
	for _, p := range paths {
		if slug := strings.TrimSpace(cli.LenientFront(r.docs[p])["slug"]); slug != "" {
			taken[slug] = true
		}
	}
	return taken, nil
}

// loadPlans reads <root>/plans/*.toml from origin/main via gitx.SessionReader when available,
// falling back to gitx.RunEnv / guardutil.BatchBlobs when no session is active.
func loadPlans(ctx context.Context, env guardutil.Env, reg projects.Registry, in *Input) {
	roots := reg.Roots()
	if len(roots) == 0 {
		return
	}
	sr := gitx.SessionReader(ctx, gitx.ReaderOptions{Dir: env.RepoRoot, Env: env.Environ})
	if sr != nil {
		for _, root := range roots {
			entries, ok, err := sr.Walk(originMain + ":" + root + "/" + tributaryplan.PlansDir)
			if err != nil || !ok {
				continue
			}
			for _, ent := range entries {
				if ent.Type != "blob" || !strings.HasSuffix(ent.Path, ".toml") {
					continue
				}
				rel := root + "/" + tributaryplan.PlansDir + "/" + ent.Path
				pRoot, trib, validPath := tributaryplan.ParsePlanPath(rel, roots)
				if !validPath {
					continue
				}
				obj, rok, rerr := sr.Read(originMain + ":" + rel)
				if rerr != nil {
					recordPlanError(in, pRoot, trib, fmt.Errorf("%s: %w", rel, rerr))
					continue
				}
				if !rok {
					continue
				}
				recordPlanText(in, pRoot, trib, rel, string(obj.Data))
			}
		}
		return
	}
	var specs []string
	type planRef struct{ root, trib, rel string }
	bySpec := make(map[string]planRef)
	for _, root := range roots {
		dirRel := root + "/" + tributaryplan.PlansDir
		out, _, err := gitx.RunEnv(ctx, env.RepoRoot, env.Environ, nil, "ls-tree", "-r", "--name-only", originMain, "--", dirRel)
		if err != nil {
			continue
		}
		for _, rel := range restack.Lines(out) {
			if !strings.HasSuffix(rel, ".toml") {
				continue
			}
			pRoot, trib, validPath := tributaryplan.ParsePlanPath(rel, roots)
			if !validPath {
				continue
			}
			spec := originMain + ":" + rel
			specs = append(specs, spec)
			bySpec[spec] = planRef{root: pRoot, trib: trib, rel: rel}
		}
	}
	if len(specs) == 0 {
		return
	}
	got, err := guardutil.BatchBlobs(ctx, env.RepoRoot, env.Environ, specs)
	if err != nil {
		for _, spec := range specs {
			ref := bySpec[spec]
			recordPlanError(in, ref.root, ref.trib, fmt.Errorf("%s: %w", ref.rel, err))
		}
		return
	}
	for _, spec := range specs {
		ref := bySpec[spec]
		text, ok := got[spec]
		if !ok {
			continue
		}
		recordPlanText(in, ref.root, ref.trib, ref.rel, text)
	}
}

func recordPlanError(in *Input, root, trib string, err error) {
	if in.PlanErrors == nil {
		in.PlanErrors = make(map[string]error)
	}
	in.PlanErrors[PlanKey(root, trib)] = err
}

func recordPlanText(in *Input, root, trib, rel, text string) {
	parsed, err := tributaryplan.Parse(text)
	if err != nil {
		recordPlanError(in, root, trib, fmt.Errorf("%s: %w", rel, err))
		return
	}
	if in.Plans == nil {
		in.Plans = make(map[string][]string)
	}
	in.Plans[PlanKey(root, trib)] = parsed.Order
}

func applyStackHolds(ctx context.Context, env guardutil.Env, in *Input) error {
	hasActive := false
	present := make(map[string]bool, len(in.Rafts))
	for _, rf := range in.Rafts {
		present[rf.ID] = true
		if rf.Where == "active" {
			hasActive = true
		}
	}
	if !hasActive {
		return nil
	}
	nodes := make([]optstack.Node, 0, len(in.Rafts))
	for _, rf := range in.Rafts {
		nodes = append(nodes, optstack.Node{
			ID:            rf.ID,
			Tributary:     rf.Tributary,
			Where:         rf.Where,
			On:            rf.On,
			Optimistic:    rf.Optimistic,
			HasOpenRework: raftHasOpenRework(rf, in.Issues),
			Issues:        rf.Issues,
		})
	}
	for _, rf := range in.Rafts {
		if rf.On != "" && rf.OnLanded && !present[rf.On] {
			present[rf.On] = true
			nodes = append(nodes, optstack.Node{ID: rf.On, Where: "done"})
		}
	}
	persisted, _, herr := stateutil.NewBus(env).ReadStackHoldsAll(ctx)
	if herr != nil {
		return fmt.Errorf("read stack holds: %w", herr)
	}
	holds := optstack.EffectiveHolds(nodes, persisted)
	for i := range in.Rafts {
		if in.Rafts[i].Where == "active" {
			if h, held := holds[in.Rafts[i].ID]; held {
				in.Rafts[i].StackHold = optstack.FormatHold(h)
			}
		}
	}
	return nil
}

func applyBudgetBlocks(ctx context.Context, env guardutil.Env, in *Input) {
	cfg, err := budget.ReadOriginConfig(ctx, env.RepoRoot, env.Environ, originMain)
	if err != nil {
		msg := "budget config error: " + err.Error()
		for i := range in.Rafts {
			if in.Rafts[i].Where == "backlog" {
				in.Rafts[i].BudgetWhy = msg
			}
		}
		for i := range in.Issues {
			if in.Issues[i].Raft == "" && in.Issues[i].Status != "closed" && in.Issues[i].Status != "active" {
				in.Issues[i].BudgetWhy = msg
			}
		}
		return
	}
	if !cfg.Present {
		return
	}
	rows, lerr := budget.ReadLedger(ctx, env.RepoRoot, env.Environ, false)
	if lerr != nil {
		msg := "budget ledger error: " + lerr.Error() + " (origin/main:" + budget.ConfigPath + ")"
		for i := range in.Rafts {
			if in.Rafts[i].Where == "backlog" {
				in.Rafts[i].BudgetWhy = msg
			}
		}
		for i := range in.Issues {
			if in.Issues[i].Raft == "" && in.Issues[i].Status != "closed" && in.Issues[i].Status != "active" {
				in.Issues[i].BudgetWhy = msg
			}
		}
		return
	}
	now := time.Now().UTC()
	issueTrib := make(map[string]string, len(in.Issues))
	for i := range in.Issues {
		t := in.Issues[i].Tributary
		if t == "" {
			t = "unsorted"
		}
		issueTrib[in.Issues[i].ID] = t
		if in.Issues[i].Raft == "" && in.Issues[i].Status != "closed" && in.Issues[i].Status != "active" {
			if blocked, reason, _ := budget.CheckStart(cfg, rows, []string{t}, now); blocked {
				in.Issues[i].BudgetWhy = "budget wall: " + reason
			}
		}
	}
	for i := range in.Rafts {
		if in.Rafts[i].Where != "backlog" {
			continue
		}
		primary := in.Rafts[i].Tributary
		if primary == "" {
			primary = "unsorted"
		}
		var memberTribs []string
		for _, mid := range in.Rafts[i].Issues {
			memberTribs = append(memberTribs, issueTrib[mid])
		}
		themes := query.TributaryThemesOf(primary, memberTribs)
		if blocked, reason, _ := budget.CheckStart(cfg, rows, themes, now); blocked {
			in.Rafts[i].BudgetWhy = "budget wall: " + reason
		}
	}
}

// deadSingle says whether a single raft was emptied by a raise: nothing offers or fixes it. One with another problem stays visible.
func (r *reader) deadSingle(fact RaftFact) bool {
	front := cli.LenientFront(r.docs[r.byID[fact.ID].path])
	return fact.Where == "backlog" && (front["light"] == "true" || front["single"] == "true") && len(frontmatter.IDList(front["issues"])) == 0 &&
		blocked(fact) == fact.ID+" has no member issues"
}

func (r *reader) keeperProblem(raft RaftFact) string {
	item, err := r.tracker.Find(raft.ID)
	if err != nil {
		return ""
	}
	if item == nil {
		return raft.ID + " is not in this tree"
	}
	if _, err := deliveryutil.OrderedMembers(r.env.RepoRoot, r.tracker, *item); err != nil {
		return err.Error()
	}
	return ""
}
