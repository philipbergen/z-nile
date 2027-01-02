package board

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/escalation"
	"znile/internal/projects"
	"znile/internal/questions"
	"znile/internal/statebus"
	"znile/internal/store"
	"znile/internal/tributaryplan"
)

// rawItem is one item folder as it was read.
type rawItem struct {
	id              string
	state           string // backlog, active or done, from the directory
	project         string
	front           map[string]string
	rawDoc          string
	body            string
	dir             string          // relative to the checkout
	asks            bool            // it holds questions.md
	blockedQuestion string          // first 200 runes of escalation.md's Question
	ideaReview      string          // text of idea-review-001.md when read
	hasIdeaReview   bool            // true when idea-review-001.md exists
	spend           []spendutil.Row // of its spend.md + spend.d + bus filtered by life
	committedSpend  []spendutil.Row // of its spend.md + spend.d alone (unfiltered)
	noSpend         bool            // its spend.md does not parse
}

// retiredRaft is a raft folded into another, its keeper.
type retiredRaft struct {
	id     string
	dir    string
	keeper string
}

// reader reads the tracker of one checkout.
type reader struct {
	ctx      context.Context
	dir      string
	env      []string
	problems []string
	projects []Project
	rafts    []rawItem
	issues   []rawItem
	allIss   []rawItem // all scanned issues, including closed, for store.Snapshot
	retired  []retiredRaft
	dropped  []livefacts.Dropped
	defined  map[string][]query.Tributary // by project name
	broken   map[string]bool              // projects whose tributaries.toml does not read
	plans    map[string]map[string][]string
	busRecs  map[string]statebus.StatusRecord
	busSpend map[string][]spendutil.Row
}

func gitBlobSHA1(data []byte) string {
	h := sha1.New()
	_, _ = h.Write([]byte("blob " + strconv.Itoa(len(data)) + "\x00"))
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

func (r *reader) abs(rel string) string {
	return filepath.Join(r.dir, filepath.FromSlash(rel))
}

func (r *reader) problem(format string, args ...any) {
	r.problems = append(r.problems, fmt.Sprintf(format, args...))
}

// names returns what a folder of the checkout holds, nothing when there is no such folder.
func (r *reader) names(rel string) ([]string, error) {
	entries, err := os.ReadDir(r.abs(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out, nil
}

// bodyOf returns a document after its frontmatter, without leading blank lines; one without frontmatter is all body.
func bodyOf(text string) string {
	if !strings.HasPrefix(text, "---\n") {
		return text
	}
	end := strings.Index(text[3:], "\n---")
	if end < 0 {
		return text
	}
	rest := text[3+end+1:]
	nl := strings.IndexByte(rest, '\n')
	if nl < 0 {
		return ""
	}
	return strings.TrimLeft(rest[nl:], "\n")
}

// item reads the item folder dir, false when it holds no document of its own.
func (r *reader) item(dir, id string) (rawItem, bool, error) {
	doc := dir + "/" + id + ".md"
	if !guardutil.IsFile(r.abs(doc)) {
		return rawItem{}, false, nil
	}
	raw, err := os.ReadFile(r.abs(doc))
	if err != nil {
		return rawItem{}, false, err
	}
	rawText := string(raw)
	fm := cli.LenientFront(rawText)
	bq := ""
	notePath := dir + "/" + escalation.FileName
	if guardutil.IsFile(r.abs(notePath)) {
		if nRaw, nerr := os.ReadFile(r.abs(notePath)); nerr == nil {
			if note, perr := escalation.Parse(string(nRaw)); perr == nil {
				bq = escalation.CardQuestion(note)
			} else if st, ok := cli.ParseStatus(fm["status"]); ok && st == "blocked" {
				r.problem("%s: %s", notePath, perr)
			}
		}
	}
	return rawItem{
		id:              id,
		front:           fm,
		rawDoc:          rawText,
		body:            bodyOf(rawText),
		dir:             dir,
		asks:            questions.HasUnansweredFile(r.abs(dir + "/questions.md")),
		blockedQuestion: bq,
	}, true, nil
}

// scan reads every item folder of one kind (issues or rafts) of a project.
func (r *reader) scan(p Project, kind string, isID func(string) bool) ([]rawItem, error) {
	out := []rawItem{}
	for _, state := range []string{"backlog", "active", "done"} {
		folder := p.Root + "/" + kind
		if state != "backlog" {
			folder += "/" + state
		}
		names, err := r.names(folder)
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			if !isID(name) {
				continue
			}
			item, ok, err := r.item(folder+"/"+name, name)
			if err != nil {
				return nil, err
			}
			if ok {
				item.state, item.project = state, p.Name
				if r.busRecs != nil {
					if _, exists := r.busRecs[item.id]; exists {
						blob := gitBlobSHA1([]byte(item.rawDoc))
						_, stamp, applied := stateutil.EffectiveStatusOverlayFor(item.front, state, blob, r.busRecs, item.id)
						if applied && stamp != "" {
							item.front["status"] = stamp
						}
					}
				}
				out = append(out, item)
			}
		}
	}
	return out, nil
}

func (r *reader) drop(item rawItem, kind, state, project string) {
	r.dropped = append(r.dropped, livefacts.Dropped{
		ID:        item.id,
		Kind:      kind,
		State:     state,
		Title:     item.front["title"],
		Project:   project,
		Tributary: item.front["tributary"],
	})
}

// readRetired reads the rafts of a project that were folded into another.
func (r *reader) readRetired(p Project) error {
	folder := p.Root + "/rafts/retired"
	names, err := r.names(folder)
	if err != nil {
		return err
	}
	for _, name := range names {
		if !store.IsRaftID(name) {
			continue
		}
		item, ok, err := r.item(folder+"/"+name, name)
		if err != nil {
			return err
		}
		if ok {
			r.retired = append(r.retired, retiredRaft{id: name, dir: item.dir, keeper: item.front["retired"]})
			r.drop(item, "raft", "retired", p.Name)
		}
	}
	return nil
}

// readTributaries reads a project's tributary definitions; what is wrong with the file is a problem of the board.
func (r *reader) readTributaries(p Project) error {
	path := p.Root + "/" + query.TributariesFile
	raw, err := os.ReadFile(r.abs(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	list, err := query.ParseTributaries(string(raw))
	if err != nil {
		r.problem("%s: %s", path, err)
		r.broken[p.Name] = true
		return nil
	}
	for _, msg := range query.CheckTributaries(list) {
		r.problem("%s: %s", path, msg)
	}
	r.defined[p.Name] = list
	return nil
}

// readPlans reads a project's <root>/plans/*.toml files; malformed files record a board problem and leave an empty order.
func (r *reader) readPlans(p Project) error {
	dir := p.Root + "/" + tributaryplan.PlansDir
	names, err := r.names(dir)
	if err != nil {
		return err
	}
	roots := []string{p.Root}
	for _, name := range names {
		if !strings.HasSuffix(name, ".toml") {
			continue
		}
		rel := dir + "/" + name
		_, trib, ok := tributaryplan.ParsePlanPath(rel, roots)
		if !ok {
			r.problem("%s: invalid plan filename (expected <tributary>.toml with lowercase hyphenated non-reserved name)", rel)
			continue
		}
		raw, rerr := os.ReadFile(r.abs(rel))
		if rerr != nil {
			r.problem("%s: %s", rel, rerr)
			continue
		}
		parsed, perr := tributaryplan.Parse(string(raw))
		if perr != nil {
			r.problem("%s: %s", rel, perr)
			continue
		}
		if r.plans[p.Name] == nil {
			r.plans[p.Name] = make(map[string][]string)
		}
		r.plans[p.Name][trib] = parsed.Order
	}
	return nil
}

// readSpend reads an issue's spend.md and spend.d/* plus refs/zn/state/spend rows filtered by its current life.
func (r *reader) readSpend(i *rawItem) error {
	path := i.dir + "/spend.md"
	var base []spendutil.Row
	if guardutil.IsFile(r.abs(path)) {
		raw, err := os.ReadFile(r.abs(path))
		if err != nil {
			return err
		}
		ledger, err := spendutil.ParseLedger(string(raw))
		if err != nil {
			r.problem("%s does not parse: %s", path, err)
			i.noSpend = true
			return nil
		}
		base = append(base, ledger.Rows...)
	}
	absDir := r.abs(i.dir)
	measured, merr := spendutil.ReadMeasured(absDir)
	if merr != nil {
		msg := strings.ReplaceAll(merr.Error(), filepath.ToSlash(absDir), filepath.ToSlash(i.dir))
		r.problem("%s", msg)
		i.noSpend = true
		return nil
	}
	committed := append(base, measured...)
	i.committedSpend = committed
	lifeCut := strings.TrimSpace(i.front["created"])
	if len(lifeCut) >= 10 {
		lifeCut = lifeCut[:10]
	} else {
		lifeCut = ""
	}
	i.spend = spendutil.UnionRows(committed, r.busSpend[i.id], lifeCut)
	return nil
}

// read reads every project of the checkout's registry. A closed issue and a retired raft are kept out of the items and listed in
// dropped.
func (r *reader) read() error {
	r.busRecs, _ = stateutil.ReadStatusOverlay(r.ctx, r.dir, r.env, true, false)
	r.busSpend, _ = spendutil.ReadAllBusSpend(r.ctx, r.dir, r.env, true)
	reg, err := projects.Load(r.dir)
	if err != nil {
		return err
	}
	for _, p := range reg.Projects {
		project := Project{Name: p.Name, Root: p.Root}
		r.projects = append(r.projects, project)
		rafts, err := r.scan(project, "rafts", store.IsRaftID)
		if err != nil {
			return err
		}
		r.rafts = append(r.rafts, rafts...)
		issues, err := r.scan(project, "issues", store.IsIssueID)
		if err != nil {
			return err
		}
		for _, i := range issues {
			r.allIss = append(r.allIss, i)
			if cli.IsClosed(i.front) {
				r.drop(i, "issue", "closed", project.Name)
				continue
			}
			if err := r.readSpend(&i); err != nil {
				return err
			}
			if i.state == "backlog" && i.front["raft"] == "" {
				revPath := r.abs(i.dir + "/idea-review-001.md")
				if revRaw, rerr := os.ReadFile(revPath); rerr == nil {
					i.ideaReview = string(revRaw)
					i.hasIdeaReview = true
				}
			}
			r.issues = append(r.issues, i)
		}
		if err := r.readRetired(project); err != nil {
			return err
		}
		if err := r.readTributaries(project); err != nil {
			return err
		}
		if err := r.readPlans(project); err != nil {
			return err
		}
	}
	byID := func(a, b rawItem) int { return strings.Compare(a.id, b.id) }
	slices.SortStableFunc(r.rafts, byID)
	slices.SortStableFunc(r.issues, byID)
	slices.SortStableFunc(r.dropped, func(a, b livefacts.Dropped) int { return strings.Compare(a.ID, b.ID) })
	return nil
}

// tributaryOf returns the tributary an item's own line places it in; a line that names no defined one is a problem, and places it in
// `unsorted`.
func (r *reader) tributaryOf(i rawItem) string {
	declared := i.front["tributary"]
	if msg := query.CheckTributaryUnit(r.defined[i.project], i.id, declared); msg != "" {
		if !r.broken[i.project] { // a file that does not read is named once, not once per unit
			r.problem("%s/%s.md: %s", i.dir, i.id, msg)
		}
		return query.TributaryUnsorted
	}
	return query.TributaryNameOf(declared, i.state == "done")
}

// reviewFiles returns the paths of what an item folder holds.
func (r *reader) reviewFiles(dir string) ([]string, error) {
	names, err := r.names(dir)
	for i := range names {
		names[i] = dir + "/" + names[i]
	}
	return names, err
}

var (
	isoDayRe   = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	grepMetaRe = regexp.MustCompile(`[.\[\]*^$\\]`)
)

// claimedOn returns the day (from git) the item's `preparing-...` stamp was written: that of the newest commit that added the line
// `status: <stamp>` itself, following the document when it moved; "" when git cannot say.
func (r *reader) claimedOn(i rawItem) string {
	stamp := i.front["status"]
	if stamp == "" {
		return ""
	}
	out := gitText(r.ctx, r.abs(i.dir), r.env, "log", "--follow", "-1", "--format=%cs",
		"-G^status: "+grepMetaRe.ReplaceAllString(stamp, `\$0`)+"$", "--", i.id+".md")
	return isoDayRe.FindString(out)
}

// provItems returns the items whose provenance is read. An issue whose ledger does not parse is left out: `who` refuses it too.
func (r *reader) provItems() []provItem {
	items := []provItem{}
	for _, i := range r.issues {
		if i.noSpend {
			continue
		}
		rows := spendutil.UnionRows(i.committedSpend, r.busSpend[i.id], "")
		refs := make([]stateutil.SpendRef, 0, len(rows))
		for _, row := range rows {
			refs = append(refs, stateutil.SpendRef{
				When:  row.When,
				Phase: row.Phase,
				Model: row.Model,
			})
		}
		items = append(items, provItem{id: i.id, dir: i.dir, spend: refs})
	}
	for _, raft := range r.rafts {
		items = append(items, provItem{id: raft.id, raft: true, dir: raft.dir})
	}
	return items
}

// snapshot builds an immutable store.Snapshot from the already-read issues and rafts without touching disk.
func (r *reader) snapshot() *store.Snapshot {
	snap := &store.Snapshot{
		BaseDir:       r.dir,
		Issues:        make([]store.Item, 0, len(r.allIss)),
		Rafts:         make([]store.Item, 0, len(r.rafts)),
		Docs:          make(map[string]string, len(r.allIss)+len(r.rafts)),
		Front:         make(map[string]map[string]string, len(r.allIss)+len(r.rafts)),
		MembersByRaft: make(map[string][]store.Item),
		ByID:          make(map[string]store.Item, len(r.allIss)+len(r.rafts)),
	}
	rootByProj := make(map[string]string, len(r.projects))
	for _, p := range r.projects {
		rootByProj[p.Name] = p.Root
	}
	stateOf := func(s string) store.State {
		switch s {
		case "active":
			return store.StateActive
		case "done":
			return store.StateDone
		default:
			return store.StateBacklog
		}
	}
	for _, i := range r.allIss {
		slug := i.front["slug"]
		if slug == "" {
			continue
		}
		doc := i.dir + "/" + i.id + ".md"
		it := store.Item{
			ID:    i.id,
			Kind:  store.KindIssue,
			State: stateOf(i.state),
			Dir:   i.dir,
			Doc:   doc,
			Slug:  slug,
			Root:  rootByProj[i.project],
		}
		snap.Issues = append(snap.Issues, it)
		snap.ByID[it.ID] = it
		snap.Docs[doc] = i.rawDoc
		snap.Front[it.ID] = i.front
		if raft := i.front["raft"]; raft != "" {
			snap.MembersByRaft[raft] = append(snap.MembersByRaft[raft], it)
		}
	}
	for _, rf := range r.rafts {
		slug := rf.front["slug"]
		if slug == "" {
			continue
		}
		doc := rf.dir + "/" + rf.id + ".md"
		it := store.Item{
			ID:    rf.id,
			Kind:  store.KindRaft,
			State: stateOf(rf.state),
			Dir:   rf.dir,
			Doc:   doc,
			Slug:  slug,
			Root:  rootByProj[rf.project],
		}
		snap.Rafts = append(snap.Rafts, it)
		snap.ByID[it.ID] = it
		snap.Docs[doc] = rf.rawDoc
		snap.Front[it.ID] = rf.front
	}
	slices.SortFunc(snap.Issues, func(a, b store.Item) int { return strings.Compare(a.ID, b.ID) })
	slices.SortFunc(snap.Rafts, func(a, b store.Item) int { return strings.Compare(a.ID, b.ID) })
	for k := range snap.MembersByRaft {
		list := snap.MembersByRaft[k]
		slices.SortFunc(list, func(a, b store.Item) int { return strings.Compare(a.ID, b.ID) })
	}
	return snap
}
