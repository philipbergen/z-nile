package approve

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/approvallessons"
	"znile/internal/approvalrules"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/lessons"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/explainer"
	"znile/internal/frontmatter"
	"znile/internal/optstack"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const (
	ghLimit   = 20 * time.Second
	markClip  = 300 // bytes of a line that marks a guess
	markCount = 5
)

var (
	reviewNameRe = regexp.MustCompile(`^(.*review.*-\d{3})\.md$`)
	memberRe     = regexp.MustCompile(`[A-Za-z0-9_-]+`)
)

// standing is what is true of one ticket now: the copy an approval would record, where it is, and whether it waits.
type standing struct {
	copy      Copy
	place     string
	where     string // the worktree when the design is there, "" for origin/main or an origin layer ref
	originRef string // refs/remotes/origin/<topLayer> when read from an origin layer branch
	fact      Fact
	verdict   Verdict
	rework    []stateutil.ReworkEntry
}

// originRework reads an issue's rework.md, which is published only to origin/main, from its backlog or its active folder.
func (r *reader) originRework(item store.Item) ([]stateutil.ReworkEntry, error) {
	other := store.StateActive
	if item.State == store.StateActive {
		other = store.StateBacklog
	}
	for _, dir := range []string{item.Dir, store.DirFor(store.KindIssue, other, item.ID, item.Root)} {
		text, ok, err := r.text(originMain, dir+"/"+stateutil.ReworkFile)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		entries, err := stateutil.ParseRework(text)
		if err != nil {
			return nil, stateutil.CLIFailf("%s: %s on origin/main does not parse: %s", item.ID, stateutil.ReworkFile, err)
		}
		return entries, nil
	}
	return nil, nil
}

// standingOf works out where a ticket's design is and whether it waits; nil when no copy of it was found. built: its own layer exists.
func (r *reader) standingOf(tracker *store.Tracker, item store.Item, lands, built bool) (*standing, error) {
	return r.standingOfMode(tracker, item, lands, built, "")
}

func (r *reader) standingOfMode(tracker *store.Tracker, item store.Item, lands, built bool, unitMode string) (*standing, error) {
	main, seen, err := r.load(item.ID)
	if err != nil {
		return nil, err
	}
	entries, err := r.originRework(item)
	if err != nil {
		return nil, err
	}
	layerState, patch := "backlog", ""
	if len(entries) > 0 {
		if main != nil && main.Active && main.Raft != "" {
			layerState, patch = deliveryutil.LayerReworkState(r.ctx, r.env, tracker, main.Raft, item.ID)
		}
		if main != nil {
			markReworked(entries, main, layerState, patch)
		}
		for n := range seen {
			markReworked(entries, &seen[n].Copy, layerState, patch)
		}
	}
	s := &standing{place: originMain, rework: entries}
	copied, approved, pending := main, false, false
	if choice, _ := Choose(item.ID, main, seen, false); choice != nil {
		switch choice.Kind {
		case "pending-main":
			pending = true
		case "worktree":
			at := slices.IndexFunc(seen, func(w Seen) bool { return w.Path == choice.Path })
			copied, s.place, s.where = &seen[at].Copy, choice.Name, choice.Path
		case "origin-layer":
			at := slices.IndexFunc(seen, func(w Seen) bool { return w.LayerRef == choice.Path })
			copied, s.place, s.originRef = &seen[at].Copy, choice.Name, choice.Path
		case "approved", "pushed":
			approved, s.place = true, choice.Name
			if choice.Kind == "pushed" {
				if at := slices.IndexFunc(seen, func(w Seen) bool { return w.OriginLayer && w.Name == choice.Name }); at >= 0 {
					copied, s.originRef = &seen[at].Copy, seen[at].LayerRef
				}
			}
		}
	} else if !slices.ContainsFunc(seen, func(w Seen) bool { return w.Raft }) {
		if at := slices.IndexFunc(seen, func(w Seen) bool { return w.OriginLayer }); at >= 0 {
			copied, s.place, s.originRef = &seen[at].Copy, seen[at].Name, seen[at].LayerRef
		}
	}
	if copied == nil {
		return nil, nil
	}
	c := *copied
	s.copy = c
	level, _ := query.ParseRiskLevel(c.Risk) // an unknown risk is judged as normal
	postCodeApproved := c.HasHash && trackerfmt.HasPostCodeApproval(c.ProvText, c.Hash)
	s.fact = Fact{
		Stage:            "designed",
		Approval:         "none",
		Changed:          c.Changed,
		Guesses:          c.Guesses,
		Lands:            lands,
		PreCode:          level != "easy" && !r.preCodeOff,
		Mode:             unitMode,
		PostCodeApproved: postCodeApproved,
	}
	if unitMode == "both" && built && !postCodeApproved {
		c.NeedsPostCode = true
		s.copy = c
		approved = false
	}
	switch {
	case !c.Ready:
		s.fact.Stage = "draft"
	case built:
		s.fact.Stage = "built"
	}
	switch {
	case approved || c.State == "holds":
		s.fact.Approval = "holds"
	case c.State == "bad":
		s.fact.Approval = "bad"
	case c.State == "changed" && len(c.Changed) == 1 && c.Changed[0] == "guesses":
		s.fact.Approval = "guesses"
	case c.State == "changed":
		s.fact.Approval = "stale"
	}
	if approved {
		s.fact.Changed = nil
	}
	if len(c.PostApprovalEdits) > 0 {
		approved = false
		if s.fact.Approval != "bad" {
			s.fact.Approval = "stale"
		}
		merged := slices.Clone(s.fact.Changed)
		for _, p := range c.PostApprovalEdits {
			if !slices.Contains(merged, p) {
				merged = append(merged, p)
			}
		}
		s.fact.Changed = merged
	}
	if len(entries) > 0 {
		st := stateutil.EvalReworkState(entries, c.Ready, c.Hash, c.HasHash, c.DesignHash, c.HasDesignHash, layerState, patch, c.ApprovalWhen)
		s.fact.ReworkOpen = st.Open
		if st.HasSince {
			s.fact.ReworkSince = &st.Since
		}
	}
	s.verdict = WaitingOf(s.fact)
	if pending && s.verdict.State == "waits" {
		// recorded on origin/main's design, kept in refs/zn/pending-approve/<id>: only the publish is left (f0618)
		s.verdict.Why = fmt.Sprintf("approved, not published (zn approve %s --publish)", item.ID)
	}
	return s, nil
}

// read returns a file as the place the approval records holds it.
func (r *reader) read(s *standing, rel string) (text string, ok bool, err error) {
	if s.originRef != "" {
		return r.text(s.originRef, rel)
	}
	if s.where == "" {
		return r.text(originMain, rel)
	}
	got, err := optionalFile(filepath.Join(s.where, filepath.FromSlash(rel)))
	if got == nil || err != nil {
		return "", false, err
	}
	return *got, true, nil
}

func (r *reader) guessesAt(s *standing, dir string) ([]query.Guess, error) {
	text, ok, err := r.read(s, dir+"/"+query.GuessesFile)
	if err != nil || !ok {
		return nil, err
	}
	list, err := query.ParseGuesses(text)
	if err != nil {
		return nil, nil // its verdict already counts none, as the contract does
	}
	return query.ActiveGuesses(list), nil
}

// revision is the short commit of the place.
func (r *reader) revision(s *standing) string {
	switch {
	case s.originRef != "":
		return r.revShort(r.env.RepoRoot, s.originRef)
	case s.where != "":
		return r.revShort(s.where, "HEAD")
	default:
		return r.revShort(r.env.RepoRoot, originMain)
	}
}

func titleOf(doc string) string {
	if title, ok := cli.LenientFront(doc)["title"]; ok {
		return title
	}
	return "?"
}

// ticket is an open ticket of the checkout: its unit (its raft, else itself) and the units it waits on.
type ticket struct {
	item  store.Item
	front map[string]string
	unit  string
	deps  []string
}

func readFront(dir, doc string) (map[string]string, error) {
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(doc)))
	if err != nil {
		return nil, err
	}
	return cli.LenientFront(string(raw)), nil
}

func readFrontCached(dir string, tracker *store.Tracker, id, doc string) (map[string]string, error) {
	if tracker != nil && id != "" {
		if fm, ok := tracker.FrontMap(id); ok {
			return fm, nil
		}
	}
	if tracker != nil {
		if fm, err := tracker.ReadFront(doc); err == nil {
			return fm.Fields, nil
		}
	}
	return readFront(dir, doc)
}

// universe is every open ticket of the checkout at dir.
func universe(dir string, tracker *store.Tracker) ([]ticket, error) {
	items, err := tracker.All(store.KindIssue)
	if err != nil {
		return nil, err
	}
	var list []ticket
	unitOf := make(map[string]string)
	for _, item := range items {
		front, err := readFrontCached(dir, tracker, item.ID, item.Doc)
		if err != nil {
			return nil, err
		}
		if item.State == store.StateDone || cli.IsClosed(front) {
			continue
		}
		unit := cmp.Or(front["raft"], item.ID)
		unitOf[item.ID] = unit
		list = append(list, ticket{item: item, front: front, unit: unit})
	}
	for n := range list {
		t := &list[n]
		for _, dep := range frontmatter.IDList(t.front["depends_on"]) {
			unit := unitOf[dep]
			if strings.HasPrefix(dep, "R") {
				unit = dep
			}
			if unit != "" && unit != t.unit && !slices.Contains(t.deps, unit) {
				t.deps = append(t.deps, unit)
			}
		}
	}
	return list, nil
}

// closure is start and the units it waits on, directly or not.
func closure(start string, list []ticket) map[string]bool {
	seen := map[string]bool{start: true}
	for queue := []string{start}; len(queue) > 0; queue = queue[1:] {
		for _, t := range list {
			if t.unit != queue[0] {
				continue
			}
			for _, d := range t.deps {
				if !seen[d] {
					seen[d] = true
					queue = append(queue, d)
				}
			}
		}
	}
	return seen
}

// byDependsThenID orders a raft's members by the depth of their depends_on, then by id: what is used when its Order section cannot be
// read.
func byDependsThenID(dir string, members []store.Item) ([]store.Item, error) {
	deps := make(map[string][]string, len(members))
	for _, m := range members {
		front, err := readFront(dir, m.Doc)
		if err != nil {
			return nil, err
		}
		for _, d := range frontmatter.IDList(front["depends_on"]) {
			if d != m.ID && slices.ContainsFunc(members, func(o store.Item) bool { return o.ID == d }) {
				deps[m.ID] = append(deps[m.ID], d)
			}
		}
	}
	depth := make(map[string]int, len(members))
	trail := make(map[string]bool)
	var depthOf func(id string) int
	depthOf = func(id string) int {
		if depth[id] > 0 {
			return depth[id]
		}
		if trail[id] {
			return 1
		}
		trail[id] = true
		best := 1
		for _, d := range deps[id] {
			best = max(best, depthOf(d)+1)
		}
		delete(trail, id)
		depth[id] = best
		return best
	}
	out := slices.Clone(members)
	slices.SortFunc(out, func(a, b store.Item) int {
		return cmp.Or(cmp.Compare(depthOf(a.ID), depthOf(b.ID)), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// prOf is the pull request of a layer branch, "" when GitHub is not the origin or `gh` finds none.
func (r *reader) prOf(branch string) string {
	url, ok := r.git("config", "--get", "remote.origin.url")
	if !ok || !strings.Contains(url, "github.com") {
		return ""
	}
	ctx, cancel := context.WithTimeout(r.ctx, ghLimit)
	defer cancel()
	cmd, err := stateutil.CommandInEnv(ctx, r.env.RepoRoot, r.env.Environ, "gh", "pr", "view", branch, "--json", "url", "-q", ".url")
	if err != nil {
		return ""
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// reviewsOf are the review files of a ticket's folder in this checkout, each with its verdict.
func reviewsOf(dir string) ([]livefacts.ReviewFact, error) {
	if !guardutil.IsDir(dir) {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []livefacts.ReviewFact
	for _, e := range entries {
		m := reviewNameRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, livefacts.ReviewFact{Name: m[1], Verdict: cmp.Or(query.VerdictOf(string(raw)), "none")})
	}
	return out, nil
}

// projectName returns the registry name for a tracker root, falling back to root when unlisted.
func projectName(reg projects.Registry, root string) string {
	if p, ok := reg.ProjectOf(root); ok && p.Name != "" {
		return p.Name
	}
	return root
}

// themesOf are the tributaries of each tracker root, in file order. A file that does not parse defines none: the board names its problem.
func themesOf(dir string, reg projects.Registry, roots []string) ([]livefacts.ThemeDef, error) {
	var out []livefacts.ThemeDef
	for _, root := range roots {
		text, err := optionalFile(filepath.Join(dir, filepath.FromSlash(root), query.TributariesFile))
		if err != nil {
			return nil, err
		}
		if text == nil {
			continue
		}
		defs, err := query.ParseTributaries(*text)
		if err != nil {
			continue
		}
		proj := projectName(reg, root)
		for _, d := range defs {
			out = append(out, livefacts.ThemeDef{Project: proj, Name: d.Name, Purpose: d.Purpose})
		}
	}
	return out, nil
}

// SpendTotalsReader reads what a ticket has spent from its folder; ok is false when nothing can be read.
type SpendTotalsReader func(itemDir string) (tokens int, minutes float64, ok bool)

func defaultSpendTotals(itemDir string) (tokens int, minutes float64, ok bool) {
	rows, err := spendutil.RowsIn(itemDir)
	if err != nil {
		return 0, 0, false
	}
	totals := spendutil.SumLedger(rows)
	return int(totals.Tokens), totals.Minutes, true
}

// gathered is what waits in a scope, the bottom of a stack first, and what is still being worked after it.
type gathered struct {
	rows    []QueueRow
	entries []BriefEntry
	notes   []string
	waits   int
	working int
	drafts  int
	facts   []livefacts.ApprovalEntry
	themes  []livefacts.ThemeDef
	digest  approvalrules.DigestPlan
}

// unitLayers is what gather knows of a raft: the position of each member, its layers, and whether it lands only when approved.
type unitLayers struct {
	raft   store.Item
	front  map[string]string
	at     map[string]int
	layers []guardutil.Layer
	lands  bool
}

func (u *unitLayers) layerOf(id string) string {
	for _, l := range u.layers {
		if l.Issue == id {
			return l.Name
		}
	}
	return ""
}

// gatherer reads one scope of the checkout.
type gatherer struct {
	*reader
	tracker         *store.Tracker
	spend           SpendTotalsReader
	anyPlace        bool // do not refuse a checkout whose copy is not the one an approval records
	templates       map[string]bool
	units           map[string]*unitLayers
	ruledLoaded     bool
	ruledAll        []lessons.Lesson
	ruledSources    map[string][]string
	approvalLoaded  bool
	approvalHistory []approvallessons.TicketHistory
	out             gathered
}

func newGatherer(ctx context.Context, env guardutil.Env, spend SpendTotalsReader) (*gatherer, error) {
	r, err := newReader(ctx, env)
	if err != nil {
		return nil, err
	}
	tracker, err := store.OpenTracker(env.RepoRoot)
	if err != nil {
		return nil, err
	}
	if r.snap != nil {
		tracker = tracker.WithSnapshot(r.snap)
	}
	r.tracker = tracker
	if spend == nil {
		busSpend, _ := spendutil.ReadAllBusSpend(ctx, env.RepoRoot, env.Environ, true)
		spend = func(itemDir string) (tokens int, minutes float64, ok bool) {
			rows, err := spendutil.RowsIn(itemDir)
			if err != nil {
				return 0, 0, false
			}
			id := filepath.Base(itemDir)
			lifeCut := spendutil.ItemLifeCut(filepath.Join(itemDir, id+".md"))
			rows = spendutil.UnionRows(rows, busSpend[id], lifeCut)
			totals := spendutil.SumLedger(rows)
			return int(totals.Tokens), totals.Minutes, true
		}
	}
	return &gatherer{reader: r, tracker: tracker, spend: spend, units: make(map[string]*unitLayers)}, nil
}

// loadTemplates reads the comments of the issue and raft templates as origin/main holds them, never as a ticket's own worktree does, so
// that a ticket cannot define what is hidden from the approver.
func (g *gatherer) loadTemplates() error {
	var texts []string
	for _, rel := range []string{"z-nile/templates/issue/doc.md", "z-nile/templates/raft/doc.md"} {
		text, ok, err := g.text(originMain, rel)
		if err != nil {
			return err
		}
		if ok {
			texts = append(texts, text)
		}
	}
	g.templates = livefacts.TemplateComments(texts)
	return nil
}

// loadUnit reads the layers of t's raft, once. The raft's ticket order is its layer order.
func (g *gatherer) loadUnit(t ticket) error {
	return g.loadUnitWithReady(t, nil)
}

func (g *gatherer) loadUnitWithReady(t ticket, readyRecs map[string]guardutil.ReadyRecord) error {
	if t.unit == t.item.ID || g.units[t.unit] != nil {
		return nil
	}
	landsOf := func() bool {
		if readyRecs != nil {
			return readyRecs[t.unit].Lands
		}
		return guardutil.ReadyRecordOf(g.ctx, g.env.RepoRoot, g.env.Environ, t.unit).Lands
	}
	raft, err := g.tracker.Find(t.unit)
	if err != nil {
		return err
	}
	if raft == nil || raft.State != store.StateActive {
		if raftRoot, ok := g.originActiveRafts()[t.unit]; ok {
			dir := store.DirFor(store.KindRaft, store.StateActive, t.unit, raftRoot)
			docPath := dir + "/" + t.unit + ".md"
			if text, found, rerr := g.text(originMain, docPath); rerr != nil {
				return rerr
			} else if found {
				u := &unitLayers{
					raft:   store.Item{ID: t.unit, Kind: store.KindRaft, State: store.StateActive, Dir: dir, Doc: docPath, Root: raftRoot},
					front:  cli.LenientFront(text),
					at:     make(map[string]int),
					layers: guardutil.OrderedLayers(g.ctx, g.env.RepoRoot, g.env.Environ, g.tracker, t.unit, guardutil.LayersOf(g.ctx, g.env.RepoRoot, g.env.Environ, t.unit)),
					lands:  landsOf(),
				}
				for i, l := range u.layers {
					u.at[l.Issue] = i + 1
				}
				if len(u.layers) == 0 {
					n := 0
					for _, member := range memberRe.FindAllString(u.front["issues"], -1) {
						if store.IsIssueID(member) {
							n++
							u.at[member] = n
						}
					}
				}
				g.units[t.unit] = u
				return nil
			}
		}
	}
	if raft == nil {
		return nil
	}
	u := &unitLayers{raft: *raft, at: make(map[string]int)}
	g.units[t.unit] = u
	if u.front, err = readFront(g.env.RepoRoot, raft.Doc); err != nil {
		return err
	}
	members, err := deliveryutil.OrderedMembers(g.env.RepoRoot, g.tracker, *raft)
	if err != nil {
		g.out.notes = append(g.out.notes, fmt.Sprintf("%s's Order section is inconsistent (%s): its tickets are ordered by depends_on, then by id", t.unit, err))
		if members, err = g.tracker.Members(t.unit); err != nil {
			return err
		}
		if members, err = byDependsThenID(g.env.RepoRoot, members); err != nil {
			return err
		}
	}
	for n, m := range members {
		u.at[m.ID] = n + 1
	}
	u.layers = guardutil.OrderedLayers(g.ctx, g.env.RepoRoot, g.env.Environ, g.tracker, t.unit, guardutil.LayersOf(g.ctx, g.env.RepoRoot, g.env.Environ, t.unit))
	u.lands = landsOf()
	return nil
}

// pick returns the open tickets of scope: a raft and what it waits on, one ticket, a tributary and what it waits on, or the project at root ("" for every project).
func pick(scope, root string, list []ticket) ([]ticket, error) {
	scopeKind := "project"
	switch {
	case store.IsRaftID(scope):
		scopeKind = "raft"
	case store.IsIssueID(scope):
		scopeKind = "issue"
	case scope != "":
		scopeKind = "tributary"
	}
	return pickScoped(scope, scopeKind, root, list, nil)
}

func pickScoped(scope, scopeKind, root string, list []ticket, raftTributary map[string]string) ([]ticket, error) {
	var in func(ticket) bool
	none := ""
	switch scopeKind {
	case "raft":
		units := closure(scope, list)
		in = func(t ticket) bool { return units[t.unit] }
		if !slices.ContainsFunc(list, func(t ticket) bool { return t.unit == scope }) {
			return nil, stateutil.CLIFailf("approve %s: no open ticket belongs to %s in this checkout", scope, scope)
		}
	case "issue":
		in = func(t ticket) bool { return t.item.ID == scope }
		none = fmt.Sprintf("approve --walk %s: %s is not an open ticket in this checkout", scope, scope)
	case "tributary":
		units := make(map[string]bool)
		for _, t := range list {
			if root != "" && t.item.Root != root {
				continue
			}
			var match bool
			if t.unit == t.item.ID {
				match = query.TributaryNameOf(t.front["tributary"], false) == scope
			} else {
				themes := query.TributaryThemesOf(raftTributary[t.unit], []string{t.front["tributary"]})
				if len(themes) == 1 && themes[0] == "" {
					match = query.TributaryNameOf("", false) == scope
				} else {
					match = slices.Contains(themes, scope)
				}
			}
			if match {
				for u := range closure(t.unit, list) {
					units[u] = true
				}
			}
		}
		in = func(t ticket) bool { return units[t.unit] }
	default:
		in = func(t ticket) bool { return root == "" || t.item.Root == root }
	}
	var picked []ticket
	for _, t := range list {
		if in(t) {
			picked = append(picked, t)
		}
	}
	if len(picked) == 0 && none != "" {
		return nil, stateutil.CLIFail(none)
	}
	return picked, nil
}

// checkPlace refuses when this checkout's copy of a waiting ticket is not the copy the approval records, so that the owner is never
// shown one design while another is approved.
func (g *gatherer) checkPlace(id string, s *standing) error {
	if g.anyPlace || s.originRef != "" {
		return nil
	}
	mine, why, err := inTree(g.top, id)
	if err != nil || mine == nil {
		return err
	}
	if !mine.HasHash {
		return stateutil.CLIFailf("%s: this checkout's copy of the contract cannot be built: %v", id, why)
	}
	if mine.Hash != s.copy.Hash {
		way := "walk from " + s.place
		if s.where == "" {
			way = "run zn sync, or " + way
		}
		return stateutil.CLIFailf("%s: this checkout's copy differs from %s: %s", id, s.place, way)
	}
	return nil
}

// addOriginActiveTickets upserts active issues discovered on origin/<topLayer> for active rafts with no local worktree.
func (g *gatherer) addOriginActiveTickets(list []ticket, scope, root string) ([]ticket, error) {
	active := g.originActiveRafts()
	if len(active) == 0 {
		return list, nil
	}
	idxByID := make(map[string]int, len(list))
	for i, t := range list {
		idxByID[t.item.ID] = i
	}
	changed := false
	for _, raft := range guardutil.SortedKeys(active) {
		raftRoot := active[raft]
		if scope == "" && root != "" && raftRoot != root {
			continue
		}
		if g.hasRaftWorktree(raft) {
			continue
		}
		name, ref := g.originTopLayer(raft)
		if name == "" {
			continue
		}
		prefix := raftRoot + "/issues/active/"
		for _, p := range g.listSubtree(ref, raftRoot+"/issues/active") {
			rel, ok := strings.CutPrefix(p, prefix)
			if !ok {
				continue
			}
			id, file, ok := strings.Cut(rel, "/")
			if !ok || !store.IsIssueID(id) || file != id+".md" {
				continue
			}
			text, found, err := g.text(ref, p)
			if err != nil {
				return nil, err
			}
			if !found {
				continue
			}
			front := cli.LenientFront(text)
			if front["raft"] != raft || cli.IsClosed(front) {
				continue
			}
			dir := store.DirFor(store.KindIssue, store.StateActive, id, raftRoot)
			tk := ticket{
				item:  store.Item{ID: id, Kind: store.KindIssue, State: store.StateActive, Dir: dir, Doc: p, Root: raftRoot},
				front: front,
				unit:  raft,
			}
			if idx, exists := idxByID[id]; exists {
				list[idx] = tk
			} else {
				idxByID[id] = len(list)
				list = append(list, tk)
			}
			changed = true
		}
	}
	if !changed {
		return list, nil
	}
	unitOf := make(map[string]string, len(list))
	for _, tk := range list {
		unitOf[tk.item.ID] = tk.unit
	}
	for n := range list {
		tk := &list[n]
		tk.deps = nil
		for _, dep := range frontmatter.IDList(tk.front["depends_on"]) {
			unit := unitOf[dep]
			if strings.HasPrefix(dep, "R") {
				unit = dep
			}
			if unit != "" && unit != tk.unit && !slices.Contains(tk.deps, unit) {
				tk.deps = append(tk.deps, unit)
			}
		}
	}
	return list, nil
}

// readyWaits returns every unique non-empty base raft ID recorded on rec, excluding self.
func readyWaits(rec guardutil.ReadyRecord, self string) []string {
	src := rec.Ons
	if len(src) == 0 && rec.On != "" {
		src = []string{rec.On}
	}
	var out []string
	for _, b := range src {
		if b == "" || b == self || slices.Contains(out, b) {
			continue
		}
		out = append(out, b)
	}
	return out
}

// gather reads what waits in scope; root is the project an empty scope means, "" for every project.
func (g *gatherer) gather(scope, root string) (*gathered, error) {
	scopeKind := "project"
	switch {
	case store.IsRaftID(scope):
		scopeKind = "raft"
	case store.IsIssueID(scope):
		scopeKind = "issue"
	case scope != "":
		scopeKind = "tributary"
	}
	return g.gatherScoped(scope, scopeKind, root)
}

func (g *gatherer) gatherScoped(scope, scopeKind, root string) (*gathered, error) {
	if g.snap == nil {
		if snap, serr := g.tracker.Snapshot(); serr == nil {
			g.snap = snap
			g.tracker = g.tracker.WithSnapshot(snap)
			g.reader.snap = snap
		}
	}
	list, err := universe(g.env.RepoRoot, g.tracker)
	if err != nil {
		return nil, err
	}
	originScope := scope
	if scopeKind == "tributary" {
		originScope = ""
	}
	if list, err = g.addOriginActiveTickets(list, originScope, root); err != nil {
		return nil, err
	}
	readyRecs := guardutil.ReadyRecordsAll(g.ctx, g.env.RepoRoot, g.env.Environ)
	for i := range list {
		if rec, ok := readyRecs[list[i].unit]; ok {
			for _, base := range readyWaits(rec, list[i].unit) {
				if !slices.Contains(list[i].deps, base) {
					list[i].deps = append(list[i].deps, base)
				}
			}
		}
	}
	_, stackHolds, herr := stateutil.ReadEffectiveHoldsWithOpts(g.ctx, g.env, g.tracker, false, false, false)
	if herr != nil {
		return nil, herr
	}
	var raftTributary map[string]string
	if scopeKind == "tributary" {
		raftTributary = make(map[string]string)
		for _, t := range list {
			if t.unit == t.item.ID {
				continue
			}
			if _, seen := raftTributary[t.unit]; seen {
				continue
			}
			if err := g.loadUnitWithReady(t, readyRecs); err != nil {
				return nil, err
			}
			if u := g.units[t.unit]; u != nil {
				raftTributary[t.unit] = u.front["tributary"]
			}
		}
	}
	picked, err := pickScoped(scope, scopeKind, root, list, raftTributary)
	if err != nil {
		return nil, err
	}
	if err := g.loadTemplates(); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(picked))
	byID := make(map[string]ticket, len(picked))
	var roots []string
	for _, t := range picked {
		ids = append(ids, t.item.ID)
		byID[t.item.ID] = t
		if !slices.Contains(roots, t.item.Root) {
			roots = append(roots, t.item.Root)
		}
		if err := g.loadUnitWithReady(t, readyRecs); err != nil {
			return nil, err
		}
	}
	if err := g.prefetch(originMain, ids); err != nil {
		return nil, err
	}
	standings := make(map[string]*standing, len(picked))
	unitModes := make(map[string]string)
	for _, t := range picked {
		if _, done := unitModes[t.unit]; done {
			continue
		}
		if t.unit == t.item.ID {
			var docText string
			if g.snap != nil {
				docText = g.snap.Docs[t.item.Doc]
			} else {
				docRaw, _ := os.ReadFile(filepath.Join(g.env.RepoRoot, filepath.FromSlash(t.item.Doc)))
				docText = string(docRaw)
			}
			unitModes[t.unit] = g.collapsedRaftMode(g.tracker, "", t.item.ID, docText)
		} else {
			unitModes[t.unit] = g.collapsedRaftMode(g.tracker, t.unit, t.item.ID, "")
		}
	}
	var placed []Placed
	var working []string
	for _, t := range picked {
		id, layer, lands, built := t.item.ID, 1, false, false
		if u := g.units[t.unit]; u != nil {
			layer, lands = cmp.Or(u.at[id], 1), u.lands
			built = t.item.State == store.StateActive && g.isBuiltLayerRef(t.unit, id)
		}
		s, err := g.standingOfMode(g.tracker, t.item, lands, built, unitModes[t.unit])
		if err != nil {
			return nil, err
		}
		if s == nil {
			continue
		}
		if t.item.State == store.StateActive {
			if h, held := stackHolds[t.unit]; held {
				s.fact.StackHold = optstack.FormatHold(h)
				s.verdict = WaitingOf(s.fact)
			}
		}
		standings[id] = s
		switch {
		case s.verdict.State == "waits":
			if err := g.checkPlace(id, s); err != nil {
				return nil, err
			}
			placed = append(placed, Placed{ID: id, Unit: t.unit, Layer: layer})
		case s.verdict.State == "working" && s.fact.Stage == "draft":
			g.out.drafts++
		case s.verdict.State == "working":
			working = append(working, id)
		}
	}
	slices.Sort(working)
	g.out.waits, g.out.working = len(placed), len(working)
	bands, _ := DepGraphBands(unitsOf(picked)) // a cycle's units come last
	rulesByRoot := make(map[string]approvalrules.RulesFile, len(roots))
	rulesErrByRoot := make(map[string]error, len(roots))
	for _, r := range roots {
		rf, _, lerr := loadRulesFromOrigin(g.ctx, g.env, r)
		rulesByRoot[r] = rf
		rulesErrByRoot[r] = lerr
		if lerr != nil && g.env.Stderr != nil {
			fmt.Fprintf(g.env.Stderr, "%s/%s: %v (failing closed to high-risk)\n", r, approvalrules.FileName, lerr)
		}
	}
	candsByRoot := make(map[string][]approvalrules.DigestCandidate, len(roots))
	for _, id := range append(WaitingOrder(placed, bands), working...) {
		tk := byID[id]
		st := standings[id]
		doc, err := g.add(tk, st)
		if err != nil {
			return nil, err
		}
		if st.verdict.State == "waits" {
			front := cli.LenientFront(doc)
			raftID := cmp.Or(front["raft"], tk.front["raft"])
			hash := cmp.Or(st.copy.Hash, "-")
			cand := buildDigestCandidate(g.reader, st, tk.item, raftID, g.reader.mainRoot(), doc, front, hash)
			candsByRoot[tk.item.Root] = append(candsByRoot[tk.item.Root], cand)
		}
	}
	for _, r := range roots {
		group := candsByRoot[r]
		if len(group) == 0 {
			continue
		}
		rf := rulesByRoot[r]
		if rulesErrByRoot[r] != nil {
			rf = approvalrules.RulesFile{Version: approvalrules.SchemaVersion}
		}
		plan := approvalrules.BuildDigest(group, rf)
		g.out.digest.Covered = append(g.out.digest.Covered, plan.Covered...)
		g.out.digest.Individual = append(g.out.digest.Individual, plan.Individual...)
	}
	slices.SortFunc(g.out.digest.Covered, func(a, b approvalrules.DigestItem) int {
		return strings.Compare(a.ID, b.ID)
	})
	if g.out.themes, err = themesOf(g.env.RepoRoot, g.tracker.Registry, roots); err != nil {
		return nil, err
	}
	return &g.out, nil
}

// unitsOf are the units of the picked tickets and, of what they wait on, the units in the same scope.
func unitsOf(picked []ticket) []DepUnit {
	at := make(map[string]int)
	var units []DepUnit
	for _, t := range picked {
		if _, ok := at[t.unit]; !ok {
			at[t.unit] = len(units)
			units = append(units, DepUnit{ID: t.unit})
		}
	}
	for _, t := range picked {
		for _, d := range t.deps {
			if _, ok := at[d]; ok {
				units[at[t.unit]].WaitsOn = append(units[at[t.unit]].WaitsOn, d)
			}
		}
	}
	return units
}

// tributaryLines are the tributary lines a unit belongs to: the raft's own, the ticket's and each member's, as the themes overview
// counts them.
func (g *gatherer) tributaryLines(t ticket) ([]string, error) {
	u := g.units[t.unit]
	if u == nil {
		return []string{"", t.front["tributary"]}, nil
	}
	lines := []string{u.front["tributary"], t.front["tributary"]}
	for _, member := range memberRe.FindAllString(u.front["issues"], -1) {
		if !store.IsIssueID(member) {
			continue
		}
		m, err := g.tracker.Find(member)
		if err != nil {
			return nil, err
		}
		if m == nil {
			continue
		}
		front, err := readFrontCached(g.env.RepoRoot, g.tracker, m.ID, m.Doc)
		if err != nil {
			return nil, err
		}
		lines = append(lines, front["tributary"])
	}
	return lines, nil
}

// add puts a ticket in the queue, the brief and the facts the app shows, and returns its document text.
func (g *gatherer) add(t ticket, s *standing) (string, error) {
	id := t.item.ID
	doc, ok, err := g.read(s, t.item.Doc)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", stateutil.CLIFailf("%s: its document %s is not at %s: run zn sync, or walk from %s", id, t.item.Doc, s.place, s.place)
	}
	guesses, err := g.guessesAt(s, t.item.Dir)
	if err != nil {
		return "", err
	}
	hash, parts := cmp.Or(s.copy.Hash, "-"), "-"
	if cell, err := query.EncodePartHashes(s.copy.PartHashes); err == nil {
		parts = cell // a contract that cannot be built has none
	}
	g.out.rows = append(g.out.rows, QueueRow{
		ID: id, Place: s.place, Hash: hash, State: s.verdict.State, Parts: parts, Why: s.verdict.Why,
	})
	entry := BriefEntry{
		ID: id, Title: titleOf(doc), Unit: t.unit, State: s.verdict.State, Why: s.verdict.Why, Stage: s.fact.Stage, Doc: t.item.Doc,
		Place: s.place, Rev: g.revision(s), Hash: hash,
		Problem:  strings.TrimSpace(query.ContractSection(doc, "Problem")),
		Solution: strings.TrimSpace(query.ContractSection(doc, "Solution")),
		Mode:     s.fact.Mode,
	}
	fact := livefacts.ApprovalEntry{
		Project: projectName(g.tracker.Registry, t.item.Root), Hash: hash, ID: id, Title: entry.Title, Unit: t.unit, UnitTitle: entry.Title,
		State: s.verdict.State, Why: s.verdict.Why, Place: s.place, Sections: livefacts.Sections(doc, g.templates),
	}
	if s.verdict.State == "waits" {
		page := explainer.PagePath(t.item.Dir)
		htmlText, hasPage, _ := g.read(s, page)
		if !hasPage {
			v := explainer.View{Valid: false, Problems: []string{explainer.MissingProblem(page, hash)}}
			fact.Explainer = &v
		} else {
			v := explainer.Extract(page, htmlText, hash, query.TouchedModules(doc))
			fact.Explainer = &v
		}
		if t.item.State == store.StateActive && t.unit != t.item.ID {
			nonReady, why := false, "raft has no local worktree"
			wtDir := ""
			if s.where != "" {
				wtDir = s.where
				lf := CollectLandFact(g.ctx, g.env, wtDir, t.unit, false)
				nonReady, why = nonApprovalReadyOf(lf)
			}
			stCtx := g.ctx
			if wtDir == "" && g.snap != nil {
				stCtx = store.WithSnapshot(g.ctx, g.snap)
			}
			st := deliveryutil.ReadStagedStatus(stCtx, g.env, wtDir, t.unit, nonReady, why)
			fact.Staged = &st
		}
	}
	var openQuery []string
	for _, w := range guesses {
		entry.Guesses = append(entry.Guesses, fmt.Sprintf("%s (%s, %s): %s Chose: %s Why: %s", w.ID, w.Step, w.When, w.Open, w.Chose, w.Why))
		fact.Guesses = append(fact.Guesses, livefacts.GuessFact{ID: w.ID, Step: w.Step, When: w.When, Open: w.Open, Chose: w.Chose, Why: w.Why})
		openQuery = append(openQuery, w.Open)
	}
	if len(openQuery) > 0 {
		if !g.ruledLoaded {
			g.ruledLoaded = true
			if all, sources, merr := lessons.LoadRuled(g.env.RepoRoot); merr == nil {
				g.ruledAll = all
				g.ruledSources = sources
			}
		}
		for _, l := range lessons.MatchRuled(g.ruledAll, g.ruledSources, strings.Join(openQuery, " "), 3) {
			label := l.Check
			if label == "" {
				label = l.Title
			}
			entry.RuledLessons = append(entry.RuledLessons, fmt.Sprintf("%s: %s", l.ID, label))
		}
	}
	if _, ok, _ := g.read(s, t.item.Dir+"/mockup/index.html"); ok {
		entry.Mockup = t.item.Dir + "/mockup/index.html"
	}
	for _, line := range strings.Split(doc, "\n") {
		if len(entry.Places) < markCount && strings.Contains(line, "Guess (prep)") {
			entry.Places = append(entry.Places, livefacts.ClipAt(line, markClip))
		}
	}
	for _, e := range s.rework {
		entry.Rework = append(entry.Rework, stateutil.FormatReworkSummary(e))
	}
	if (t.item.State == store.StateActive || s.copy.Active) && (s.where != "" || s.originRef != "") {
		accRoot := s.where
		tipRef := "HEAD"
		if s.originRef != "" {
			accRoot = g.env.RepoRoot
			tipRef = s.originRef
		} else if s.copy.Active && s.copy.Raft != "" {
			if _, topRef := g.reader.topLayer(s.copy.Raft); topRef != "" {
				tipRef = topRef
			}
		}
		accItem := t.item
		if s.copy.Active && accItem.State != store.StateActive && accItem.Root != "" {
			dir := store.DirFor(store.KindIssue, store.StateActive, accItem.ID, accItem.Root)
			accItem = store.Item{ID: accItem.ID, Kind: store.KindIssue, State: store.StateActive, Dir: dir, Doc: dir + "/" + accItem.ID + ".md", Root: accItem.Root}
		}
		if sum, revName, serr := g.reader.collectAcceptanceSummary(accRoot, g.tracker, accItem, tipRef); serr == nil {
			entry.AcceptanceAdaptations = trackerfmt.FormatAcceptanceSummary(sum, revName)
		}
	}
	raftTributary := ""
	if u := g.units[t.unit]; u != nil {
		raftTributary = u.front["tributary"]
		raftDoc, found, err := g.read(s, u.raft.Doc)
		if err != nil {
			return "", err
		}
		if !found && s.originRef != "" {
			if raftDoc, _, err = g.text(originMain, u.raft.Doc); err != nil {
				return "", err
			}
		}
		fact.UnitTitle = titleOf(raftDoc)
		if s.fact.Stage == "built" {
			entry.Layer = u.layerOf(id)
			entry.PR = g.prOf(entry.Layer)
			fact.Branch, fact.PR = entry.Layer, entry.PR
		}
	}
	if s.originRef != "" && entry.Layer == "" {
		entry.Layer = strings.TrimPrefix(s.originRef, "refs/remotes/origin/")
		fact.Branch = entry.Layer
	}
	fact.Tributary = livefacts.ThemeOf(raftTributary, t.front["tributary"])
	if s.verdict.State == "waits" {
		if !g.approvalLoaded {
			g.approvalLoaded = true
			recs, warns, aerr := approvallessons.LoadFromOrigin(g.ctx, g.env.RepoRoot, g.env.Environ, g.tracker.Registry)
			for _, w := range warns {
				if g.env.Stderr != nil {
					fmt.Fprintf(g.env.Stderr, "warning: %s\n", w)
				}
			}
			if aerr != nil {
				if g.env.Stderr != nil {
					fmt.Fprintf(g.env.Stderr, "warning: approval lessons: %v\n", aerr)
				}
			} else {
				g.approvalHistory = recs
			}
		}
		if len(g.approvalHistory) > 0 {
			target := approvallessons.TargetFromDoc(id, doc)
			target.Tributary = livefacts.ThemeOf(raftTributary, target.Tributary)
			patterns := approvallessons.Match(target, g.approvalHistory, approvallessons.MatchOptions{Limit: approvallessons.DefaultLimit})
			entry.ApprovalLessons = approvallessons.BriefLines(patterns)
		}
	}
	if fact.Lines, err = g.tributaryLines(t); err != nil {
		return "", err
	}
	dir := filepath.Join(g.env.RepoRoot, filepath.FromSlash(t.item.Dir))
	if fact.Reviews, err = reviewsOf(dir); err != nil {
		return "", err
	}
	if tokens, minutes, ok := g.spend(dir); ok {
		if n := int64(tokens); n > 0 {
			fact.Tokens = &n
		}
		if minutes > 0 {
			fact.Minutes = &minutes
		}
	}
	g.out.entries = append(g.out.entries, entry)
	g.out.facts = append(g.out.facts, fact)
	return doc, nil
}
