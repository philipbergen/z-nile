package approve

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/gitx"
	"znile/internal/projects"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const originMain = "origin/main"

// Copy is one copy of an issue: a worktree's checkout, or a commit (origin/main, a merge base).
type Copy struct {
	Ready             bool   // design: ready
	Slug              string // "" when the document has none
	State             string // the last approval row against this copy's contract: "none" | "changed" | "holds" | "bad"
	Hash              string // the contract's hash, when HasHash
	HasHash           bool   // false when the contract cannot be built
	DesignHash        string // the 5-section design-rework hash, when HasDesignHash
	HasDesignHash     bool   // false when the 5-section design-rework contract cannot be built
	Active            bool   // the copy is in its root's issues/active/
	Raft              string
	Waits             string
	Guesses           int
	HasGuesses        bool
	Changed           []string          // the contract parts that differ from the last approval row
	PartHashes        map[string]string // the hash of each contract part
	Risk              string
	ApprovalWhen      string   // the time of the newest approval row
	Reworked          bool     // a rework is open or newer than the approval, so that approving again records on the same hash
	ProvText          string   // raw provenance.md text when present
	NeedsPostCode     bool     // true when collapsed mode is both on a built active layer without a newest stage=post-code row
	PostApprovalEdits []string // adapted non-.spec.luau acceptance/ paths edited after approval.md
}

// Seen is a worktree the command may act in: the one on the issue's prep branch, its raft's when the issue is active, the one the
// command runs in, and the command's own detached one of origin/main.
type Seen struct {
	Name        string // as printed: .worktree/<name>
	Path        string
	Here        bool
	Prep        bool
	Raft        bool
	Scratch     bool
	Copy        Copy
	Base        string // the contract's hash where this worktree left origin/main; "" when the issue was not ready there
	Landed      bool   // origin/main held this contract at some commit since the worktree left it
	Pushed      bool   // its branch is on origin at this commit
	Pending     bool   // not a worktree: refs/zn/pending-approve/<id>, an approval of origin/main's design not yet published
	OriginLayer bool   // not a worktree: refs/remotes/origin/<topLayer> for an active raft with no local worktree
	LayerRef    string // full remote-tracking ref, e.g. refs/remotes/origin/R0001/1/c0001
}

// Choice is the place to act in.
type Choice struct {
	Kind   string // "worktree" | "main" | "pending-main" | "origin-layer" | "approved" | "pushed"
	Path   string // the worktree for "worktree", or the remote-tracking ref for "origin-layer"
	Name   string // as printed
	Record bool   // a new approval is recorded there; false: the one it holds is only published or pushed
}

// Tree is one line of `git worktree list`; Branch is "" for a detached one.
type Tree struct {
	Path   string
	Branch string
}

func (c Copy) holds() bool {
	return c.State == "holds" && !c.Reworked && !c.NeedsPostCode && len(c.PostApprovalEdits) == 0
}

// own reports whether a worktree's design is its own: not origin/main's, nor the one it branched from, nor one origin/main held since.
// A checkout that is only behind main, or whose prep merged, holds a text main had and is nobody's design to approve.
func own(main *Copy, w Seen) bool {
	if !w.Copy.Ready || !w.Copy.HasHash {
		return false
	}
	if main != nil && main.Ready && main.HasHash && main.Hash == w.Copy.Hash {
		return false
	}
	return w.Base != w.Copy.Hash && !w.Landed
}

// forMain reports whether a worktree holds an approval of the very design origin/main holds unapproved: it is published as it is.
func forMain(main *Copy, w Seen) bool {
	return main != nil && main.Ready && !main.holds() && w.Copy.Ready && w.Copy.holds() && w.Copy.HasHash && main.HasHash && w.Copy.Hash == main.Hash
}

func firstOf(list []Seen, record bool) *Choice {
	rank := func(w Seen) int {
		switch {
		case w.Here:
			return 3
		case w.Prep:
			return 2
		case w.Raft:
			return 1
		}
		return 0
	}
	best := list[0]
	for _, w := range list[1:] {
		if rank(w) > rank(best) {
			best = w
		}
	}
	return &Choice{Kind: "worktree", Path: best.Path, Name: best.Name, Record: record}
}

// chooseActive is the place of an issue in active/: its raft's worktree, else its active origin layer branch.
func chooseActive(id string, main *Copy, seen []Seen, publishOnly bool) (*Choice, string) {
	if at := slices.IndexFunc(seen, func(w Seen) bool { return w.Raft }); at >= 0 {
		w := seen[at]
		switch {
		case w.Copy.holds() && main != nil && main.holds() && w.Copy.Hash == main.Hash:
			return &Choice{Kind: "approved", Name: originMain}, ""
		case w.Copy.holds() && !w.Pushed:
			return &Choice{Kind: "worktree", Path: w.Path, Name: w.Name}, ""
		case w.Copy.holds():
			return &Choice{Kind: "pushed", Name: w.Name}, ""
		case publishOnly:
			return nil, fmt.Sprintf("%s has no recorded approval to publish. Run zn approve %s.", id, id)
		case !w.Copy.Ready:
			return nil, fmt.Sprintf("%s: nothing to approve: its copy in %s is not design: ready", id, w.Name)
		}
		return &Choice{Kind: "worktree", Path: w.Path, Name: w.Name, Record: true}, ""
	}
	if at := slices.IndexFunc(seen, func(w Seen) bool { return w.OriginLayer }); at >= 0 {
		w := seen[at]
		switch {
		case w.Copy.holds():
			if main != nil && main.holds() && w.Copy.Hash == main.Hash {
				return &Choice{Kind: "approved", Name: originMain}, ""
			}
			return &Choice{Kind: "pushed", Name: w.Name}, ""
		case publishOnly:
			return nil, fmt.Sprintf("%s has no recorded approval to publish. Run zn approve %s.", id, id)
		case !w.Copy.Ready:
			return nil, fmt.Sprintf("%s: nothing to approve: its copy in %s is not design: ready", id, w.Name)
		}
		return &Choice{Kind: "origin-layer", Path: w.LayerRef, Name: w.Name, Record: true}, ""
	}
	if main != nil && main.holds() {
		return &Choice{Kind: "approved", Name: originMain}, ""
	}
	if main != nil && main.Active && main.Ready && main.Waits == "approval" {
		return &Choice{Kind: "main", Name: originMain, Record: true}, ""
	}
	return nil, fmt.Sprintf("%s is active in %s, and no worktree of %s is on this machine (and no origin layer branch exists): run zn worktree %s, then zn approve %s", id, main.Raft, main.Raft, main.Raft, id)
}

// Choose returns the place an approval of id is recorded or published in, or the refusal. main is origin/main's copy, nil when it has
// none; publishOnly is `--publish`, the retry of a recorded approval.
func Choose(id string, main *Copy, seen []Seen, publishOnly bool) (*Choice, string) {
	if (main != nil && main.Active) || slices.ContainsFunc(seen, func(w Seen) bool { return w.OriginLayer }) {
		return chooseActive(id, main, seen, publishOnly)
	}
	var waiting, recorded, pushed []Seen
	var pending *Choice
	for _, w := range seen {
		if w.Pending {
			// a recorded approval of the very design origin/main holds unapproved: published as it is (f0618)
			if forMain(main, w) {
				pending = &Choice{Kind: "pending-main", Name: w.Name}
			}
			continue
		}
		mine := own(main, w)
		switch {
		case mine && !w.Copy.holds():
			waiting = append(waiting, w)
		case forMain(main, w), mine && !w.Pushed:
			recorded = append(recorded, w)
		case mine:
			pushed = append(pushed, w)
		}
	}
	switch {
	case !publishOnly && len(waiting) > 0:
		return firstOf(waiting, true), ""
	case pending != nil:
		return pending, ""
	case len(recorded) > 0:
		return firstOf(recorded, false), ""
	case len(pushed) > 0:
		// what a worktree's pull request brings replaces main's older design, which is not approved behind it
		return &Choice{Kind: "pushed", Name: firstOf(pushed, false).Name}, ""
	case !publishOnly && main != nil && main.Ready && !main.holds():
		return &Choice{Kind: "main", Name: originMain, Record: true}, ""
	case main != nil && main.Ready && main.holds():
		return &Choice{Kind: "approved", Name: originMain}, ""
	case publishOnly:
		return nil, fmt.Sprintf("%s has no recorded approval to publish. Run zn approve %s.", id, id)
	case main != nil && !main.Ready:
		return nil, fmt.Sprintf("%s: nothing to approve: it is not design: ready on origin/main, and the worktree of its prep branch (prep-%s) holds no design: ready of its own.", id, main.Slug)
	}
	return nil, fmt.Sprintf("%s: nothing to approve: it is not on origin/main, and no worktree of its prep branch holds a design: ready of its own.", id)
}

// CopyOf judges one copy from its texts. parts is nil when the contract cannot be built; a nil approval or guesses is a file that is
// not there.
func CopyOf(doc string, parts map[string]string, approval, guesses *string, active bool) Copy {
	front := cli.LenientFront(doc)
	c := Copy{Ready: front["design"] == "ready", Slug: front["slug"], State: "none", Active: active, Raft: front["raft"], Waits: front["waits"], Risk: front["risk"]}
	if parts != nil {
		c.Hash, c.HasHash, c.PartHashes = query.HashContract(parts), true, query.PartHashes(parts)
	}
	if guesses != nil {
		c.HasGuesses = true
		if list, err := query.ParseGuesses(*guesses); err == nil {
			c.Guesses = query.CountActiveGuesses(list)
		}
	}
	if approval == nil {
		return c
	}
	rows, err := query.ParseApproval(*approval)
	if err != nil {
		c.State = "bad"
		return c
	}
	last := rows[len(rows)-1]
	c.ApprovalWhen, c.Changed, c.State = last.When, []string{"design"}, "changed"
	if parts != nil {
		c.Changed = query.ChangedParts(last, parts)
	}
	if len(c.Changed) == 0 {
		c.State = "holds"
	}
	return c
}

// revTree is what one commit holds: its projects and the paths of its files, sorted.
type revTree struct {
	reg   projects.Registry
	paths []string
}

type accSummaryKey struct {
	repoRoot string
	tipRef   string
	issueID  string
}

type cachedAccSummary struct {
	sum     trackerfmt.AcceptanceGateResult
	revName string
	err     error
}

// reader reads copies of issues from commits and worktrees. It remembers what a revision held, so a new one is made after anything that
// moves a ref.
type reader struct {
	mu                 sync.Mutex
	ctx                context.Context
	env                guardutil.Env
	top                string // the checkout the command runs in, as git names it
	trees              []Tree // the main checkout first, which is never a place
	revs               map[string]*revTree
	regs               map[string]projects.Registry
	blobs              map[string]string      // <rev>:<path> -> text
	subtrees           map[[2]string][]string // {tree OID, subPath} -> sorted repo-relative paths under subtree
	shortRevs          map[[2]string]string   // {dir, rev} -> short sha
	accSummaries       map[accSummaryKey]cachedAccSummary
	same               map[[3]string]bool // sameCommit's answers, which are the same for every issue
	preCodeOff         bool
	originLayersLoaded bool
	originLayers       map[string]guardutil.Layer
	modes              map[string]string
	snap               *store.Snapshot
	tracker            *store.Tracker
}

func gitLines(out string) []string {
	return strings.FieldsFunc(out, func(r rune) bool { return r == '\n' })
}

func newReader(ctx context.Context, env guardutil.Env) (*reader, error) {
	r := &reader{
		ctx:          ctx,
		env:          env,
		revs:         make(map[string]*revTree),
		regs:         make(map[string]projects.Registry),
		blobs:        make(map[string]string),
		subtrees:     make(map[[2]string][]string),
		shortRevs:    make(map[[2]string]string),
		accSummaries: make(map[accSummaryKey]cachedAccSummary),
		same:         make(map[[3]string]bool),
		modes:        make(map[string]string),
		snap:         store.SnapshotFrom(ctx),
	}
	preOff, warn := deliveryutil.PreCodeApprovalOff(ctx, env.RepoRoot, env.Environ)
	if warn != "" && env.Stderr != nil {
		fmt.Fprintln(env.Stderr, warn)
	}
	r.preCodeOff = preOff
	top, err := stateutil.MustGit(ctx, env, "rev-parse", "--show-toplevel")
	if err != nil {
		return nil, err
	}
	r.top = top
	list, err := stateutil.MustGit(ctx, env, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	for _, w := range gitx.ParseWorktreeList(list) {
		r.trees = append(r.trees, Tree{Path: w.Path, Branch: w.Branch})
	}
	if len(r.trees) == 0 {
		return nil, fmt.Errorf("git worktree list named no checkout")
	}
	return r, nil
}

func (r *reader) mainRoot() string { return r.trees[0].Path }

// scratch is the command's own worktree of origin/main: a name ./zn worktree cannot make, so no person's is in the way.
func (r *reader) scratch(id string) string {
	return filepath.Join(r.mainRoot(), ".worktree", ".approve-"+id)
}

func (r *reader) git(args ...string) (string, bool) { return r.gitIn(r.env.RepoRoot, args...) }

func (r *reader) gitIn(dir string, args ...string) (string, bool) {
	out, _, code, err := cli.GitRun(r.ctx, dir, r.env.Environ, args...)
	return out, err == nil && code == 0
}

// at returns what rev holds, nil when it is no commit with a registry of projects.
func (r *reader) at(rev string) *revTree {
	r.mu.Lock()
	if t, ok := r.revs[rev]; ok {
		r.mu.Unlock()
		return t
	}
	r.mu.Unlock()
	reg, err := projects.AtEnv(r.ctx, r.env.RepoRoot, r.env.Environ, rev)
	var t *revTree
	if err == nil {
		if listed, ok := r.git("ls-tree", "-r", "-z", "--name-only", "--full-tree", rev); ok {
			t = &revTree{reg: reg, paths: strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00")}
			slices.Sort(t.paths)
		}
	}
	r.mu.Lock()
	if existing, ok := r.revs[rev]; ok && existing != nil {
		r.mu.Unlock()
		return existing
	}
	r.revs[rev] = t
	r.mu.Unlock()
	return t
}

func (t *revTree) under(dir string) []string {
	from, _ := slices.BinarySearch(t.paths, dir+"/")
	to := from
	for to < len(t.paths) && strings.HasPrefix(t.paths[to], dir+"/") {
		to++
	}
	return t.paths[from:to]
}

// folder is where a commit holds an issue and the files its copy is judged on.
type folder struct {
	dir      string
	promoted string // where its promoted specs are, "" while it has its own
	files    []string
}

func (t *revTree) folderOf(id string) *folder {
	for _, root := range t.reg.Roots() {
		for _, state := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			dir := store.DirFor(store.KindIssue, state, id, root)
			var files []string
			hasDoc, hasSpec := false, false
			for _, p := range t.under(dir) {
				rel := p[len(dir)+1:]
				spec := strings.HasPrefix(rel, "acceptance/")
				if spec || deliveryutil.IsDesignRoundFile(rel) || slices.Contains([]string{id + ".md", "check.sh", query.ApprovalFile, query.GuessesFile}, rel) {
					files = append(files, p)
				}
				hasDoc = hasDoc || rel == id+".md"
				hasSpec = hasSpec || spec && strings.HasSuffix(rel, ".spec.luau")
			}
			if !hasDoc {
				continue
			}
			f := &folder{dir: dir, files: files}
			if !hasSpec {
				f.promoted = t.reg.PromotedDir(root, id)
				for _, p := range t.under(f.promoted) {
					if strings.HasSuffix(p, ".spec.luau") {
						f.files = append(f.files, p)
					}
				}
			}
			return f
		}
	}
	return nil
}

// fetch reads the texts of paths at rev that were not read yet, in one git process.
func (r *reader) fetch(rev string, paths []string) error {
	var specs []string
	seen := make(map[string]struct{}, len(paths))
	r.mu.Lock()
	for _, p := range paths {
		key := rev + ":" + p
		if _, dup := seen[key]; dup {
			continue
		}
		if _, ok := r.blobs[key]; !ok {
			seen[key] = struct{}{}
			specs = append(specs, key)
		}
	}
	r.mu.Unlock()
	if len(specs) == 0 {
		return nil
	}
	got, err := guardutil.BatchBlobs(r.ctx, r.env.RepoRoot, r.env.Environ, specs)
	if err != nil {
		return err
	}
	for _, s := range specs {
		if _, ok := got[s]; !ok {
			return fmt.Errorf("git cannot read %s", s)
		}
	}
	r.mu.Lock()
	for _, s := range specs {
		r.blobs[s] = got[s]
	}
	r.mu.Unlock()
	return nil
}

// copyBlobs returns cached blob texts for paths at rev keyed by path.
func (r *reader) copyBlobs(rev string, paths []string) map[string]string {
	out := make(map[string]string, len(paths))
	r.mu.Lock()
	for _, p := range paths {
		out[p] = r.blobs[rev+":"+p]
	}
	r.mu.Unlock()
	return out
}

// listSubtree returns sorted repo-relative paths under rev:subPath, cached by resolved tree OID.
// Returns nil when the subtree does not exist or the ref cannot be resolved.
func (r *reader) listSubtree(rev, subPath string) []string {
	subPath = strings.Trim(subPath, "/")
	if subPath == "" {
		return nil
	}
	spec := rev + ":" + subPath
	var oid string
	if gr := gitx.ReaderFor(r.ctx, gitx.ReaderOptions{Dir: r.env.RepoRoot, Env: r.env.Environ}); gr != nil {
		var typ string
		var found bool
		var err error
		oid, typ, _, found, err = gr.Info(spec)
		if err != nil || !found || typ != "tree" {
			return nil
		}
	} else {
		out, ok := r.git("rev-parse", "--verify", "-q", spec)
		if !ok {
			return nil
		}
		oid = strings.TrimSpace(out)
		if oid == "" {
			return nil
		}
	}
	key := [2]string{oid, subPath}
	r.mu.Lock()
	if cached, ok := r.subtrees[key]; ok {
		r.mu.Unlock()
		return cached
	}
	r.mu.Unlock()
	listed, ok := r.git("ls-tree", "-r", "-z", "--name-only", spec)
	if !ok {
		return nil
	}
	prefix := subPath + "/"
	var paths []string
	for _, rel := range strings.Split(strings.TrimSuffix(listed, "\x00"), "\x00") {
		if rel != "" {
			paths = append(paths, prefix+rel)
		}
	}
	slices.Sort(paths)
	r.mu.Lock()
	r.subtrees[key] = paths
	r.mu.Unlock()
	return paths
}

// revShort returns the memoized short SHA of rev in dir, or "?" if git cannot resolve it.
func (r *reader) revShort(dir, rev string) string {
	key := [2]string{dir, rev}
	r.mu.Lock()
	if cached, ok := r.shortRevs[key]; ok {
		r.mu.Unlock()
		return cached
	}
	r.mu.Unlock()
	out, ok := r.gitIn(dir, "rev-parse", "--short", rev)
	short := "?"
	if ok {
		short = strings.TrimSpace(out)
	}
	r.mu.Lock()
	r.shortRevs[key] = short
	r.mu.Unlock()
	return short
}

// collectAcceptanceSummary memoizes query.CollectAcceptanceSummary per {repoRoot, tipRef, issueID}.
func (r *reader) collectAcceptanceSummary(repoRoot string, tracker *store.Tracker, item store.Item, tipRef string) (trackerfmt.AcceptanceGateResult, string, error) {
	key := accSummaryKey{repoRoot: repoRoot, tipRef: tipRef, issueID: item.ID}
	r.mu.Lock()
	if cached, ok := r.accSummaries[key]; ok {
		r.mu.Unlock()
		return cached.sum, cached.revName, cached.err
	}
	r.mu.Unlock()
	sum, revName, err := query.CollectAcceptanceSummary(r.ctx, repoRoot, r.env.Environ, tracker, item, "", tipRef, 0)
	r.mu.Lock()
	r.accSummaries[key] = cachedAccSummary{sum: sum, revName: revName, err: err}
	r.mu.Unlock()
	return sum, revName, err
}

// text returns a file as rev holds it without walking the full commit tree.
func (r *reader) text(rev, path string) (text string, ok bool, err error) {
	key := rev + ":" + path
	r.mu.Lock()
	if cached, hit := r.blobs[key]; hit {
		r.mu.Unlock()
		return cached, true, nil
	}
	r.mu.Unlock()
	if objs, found, used := gitx.ReadObjects(r.ctx, r.env.RepoRoot, r.env.Environ, []string{key}); used {
		if !found[0] || objs[0].Type != "blob" {
			return "", false, nil
		}
		text = string(objs[0].Data)
		r.mu.Lock()
		r.blobs[key] = text
		r.mu.Unlock()
		return text, true, nil
	}
	out, okShow := r.git("show", key)
	if !okShow {
		return "", false, nil
	}
	r.mu.Lock()
	r.blobs[key] = out
	r.mu.Unlock()
	return out, true, nil
}

// registryAt caches projects.AtEnv per rev.
func (r *reader) registryAt(rev string) (projects.Registry, bool) {
	r.mu.Lock()
	if reg, ok := r.regs[rev]; ok {
		r.mu.Unlock()
		return reg, true
	}
	r.mu.Unlock()
	reg, err := projects.AtEnv(r.ctx, r.env.RepoRoot, r.env.Environ, rev)
	if err != nil {
		return projects.Registry{}, false
	}
	r.mu.Lock()
	r.regs[rev] = reg
	r.mu.Unlock()
	return reg, true
}

// folderAt locates id's folder and contract files at rev using subtree lookups instead of a full-tree walk.
func (r *reader) folderAt(rev, id string) *folder {
	reg, ok := r.registryAt(rev)
	if !ok {
		return nil
	}
	for _, root := range reg.Roots() {
		for _, state := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			dir := store.DirFor(store.KindIssue, state, id, root)
			sub := r.listSubtree(rev, dir)
			if len(sub) == 0 {
				continue
			}
			var files []string
			hasDoc, hasSpec := false, false
			for _, p := range sub {
				rel, ok := strings.CutPrefix(p, dir+"/")
				if !ok {
					continue
				}
				spec := strings.HasPrefix(rel, "acceptance/")
				if spec || deliveryutil.IsDesignRoundFile(rel) || slices.Contains([]string{id + ".md", "check.sh", query.ApprovalFile, query.GuessesFile}, rel) {
					files = append(files, p)
				}
				hasDoc = hasDoc || rel == id+".md"
				hasSpec = hasSpec || spec && strings.HasSuffix(rel, ".spec.luau")
			}
			if !hasDoc {
				continue
			}
			f := &folder{dir: dir, files: files}
			if !hasSpec {
				f.promoted = reg.PromotedDir(root, id)
				for _, p := range r.listSubtree(rev, f.promoted) {
					if strings.HasSuffix(p, ".spec.luau") {
						f.files = append(f.files, p)
					}
				}
			}
			return f
		}
	}
	return nil
}

// prefetch reads the files of many issues at rev at once without walking the full commit tree.
func (r *reader) prefetch(rev string, ids []string) error {
	var paths []string
	for _, id := range ids {
		if f := r.folderAt(rev, id); f != nil {
			paths = append(paths, f.files...)
		}
	}
	return r.fetch(rev, paths)
}

// atRev is the issue as a commit holds it, nil when it has none.
func (r *reader) atRev(rev, id string) (*Copy, error) {
	f := r.folderAt(rev, id)
	if f == nil {
		return nil, nil
	}
	if err := r.fetch(rev, f.files); err != nil {
		return nil, err
	}
	raw := r.copyBlobs(rev, f.files)
	files, promoted := make(map[string]string), make(map[string]string)
	for _, p := range f.files {
		if rel, ok := strings.CutPrefix(p, f.dir+"/"); ok {
			files[rel] = raw[p]
		} else {
			promoted[strings.TrimPrefix(p, f.promoted+"/")] = raw[p]
		}
	}
	optional := func(name string) *string {
		if text, ok := files[name]; ok {
			return &text
		}
		return nil
	}
	doc := files[id+".md"]
	parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		parts = nil // a spec's name that cannot be hashed: the copy has no contract
	}
	c := CopyOf(doc, parts, optional(query.ApprovalFile), optional(query.GuessesFile), strings.Contains(f.dir, "/issues/active/"))
	if parts != nil {
		if dParts, derr := query.BuildDesignReworkContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile]); derr == nil {
			c.DesignHash, c.HasDesignHash = query.HashContract(dParts), true
		}
	}
	if prov, ok := files[provenanceFile]; ok {
		c.ProvText = prov
	}
	return &c, nil
}

// inTree is the issue as the checkout at root holds it, committed or not; nil when it has none. why says why its contract cannot be
// built.
func inTree(root, id string) (c *Copy, why, err error) {
	if !guardutil.IsFile(filepath.Join(root, filepath.FromSlash(projects.File))) {
		return nil, nil, nil
	}
	reg, err := projects.Load(root)
	if err != nil {
		return nil, nil, nil // a checkout whose registry does not read is no place
	}
	for _, trackerRoot := range reg.Roots() {
		for _, state := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			dir := store.DirFor(store.KindIssue, state, id, trackerRoot)
			item := store.Item{ID: id, Kind: store.KindIssue, State: state, Dir: dir, Doc: dir + "/" + id + ".md", Root: trackerRoot}
			doc, err := optionalFile(filepath.Join(root, filepath.FromSlash(item.Doc)))
			if err != nil {
				return nil, nil, err
			}
			if doc == nil {
				continue
			}
			approval, err := optionalFile(filepath.Join(root, filepath.FromSlash(dir), query.ApprovalFile))
			if err != nil {
				return nil, nil, err
			}
			guesses, err := optionalFile(filepath.Join(root, filepath.FromSlash(dir), query.GuessesFile))
			if err != nil {
				return nil, nil, err
			}
			parts, designParts, _, why := query.CollectContracts(root, reg, item)
			copied := CopyOf(*doc, parts, approval, guesses, state == store.StateActive)
			if why == nil && designParts != nil {
				copied.DesignHash, copied.HasDesignHash = query.HashContract(designParts), true
			}
			if prov, perr := optionalFile(filepath.Join(root, filepath.FromSlash(dir), provenanceFile)); perr == nil && prov != nil {
				copied.ProvText = *prov
			}
			return &copied, why, nil
		}
	}
	return nil, nil, nil
}

func optionalFile(path string) (*string, error) {
	if !guardutil.IsFile(path) {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	text := string(raw)
	return &text, nil
}

// held reports whether origin/main held the contract hash at a commit after base that changed the issue's folder.
func (r *reader) held(base, id, hash string) (bool, error) {
	t := r.at(originMain)
	if t == nil {
		return false, nil
	}
	args := []string{"log", "--format=%H", base + ".." + originMain, "--"}
	for _, root := range t.reg.Roots() {
		for _, state := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
			args = append(args, store.DirFor(store.KindIssue, state, id, root))
		}
	}
	out, _ := r.git(args...)
	for _, sha := range gitLines(out) {
		at, err := r.atRev(sha, id)
		if err != nil {
			return false, err
		}
		if at != nil && at.Ready && at.HasHash && at.Hash == hash {
			return true, nil
		}
	}
	return false, nil
}

// topLayer is the name of a raft's top layer and a ref that reads it (the local branch, else origin's), "" when it has none.
func (r *reader) topLayer(raft string) (name, ref string) {
	layers := guardutil.LayersOf(r.ctx, r.env.RepoRoot, r.env.Environ, raft)
	top, okTop := guardutil.OrderedTopLayer(r.ctx, r.env.RepoRoot, r.env.Environ, nil, raft, layers)
	if !okTop {
		return "", ""
	}
	name = top.Name
	if _, ok := r.git("rev-parse", "-q", "--verify", "refs/heads/"+name); ok {
		return name, name
	}
	return name, "origin/" + name
}

// raftActiveOnMainAt reports whether raft has an active document at mainRev under any registered root.
func (r *reader) raftActiveOnMainAt(mainRev, raft string) bool {
	if !store.IsRaftID(raft) {
		return false
	}
	t := r.at(mainRev)
	if t == nil {
		return false
	}
	for _, root := range t.reg.Roots() {
		docPath := store.DirFor(store.KindRaft, store.StateActive, raft, root) + "/" + raft + ".md"
		if _, found := slices.BinarySearch(t.paths, docPath); found {
			return true
		}
	}
	return false
}

// raftActiveOnMain reports whether raft is active on origin/main.
func (r *reader) raftActiveOnMain(raft string) bool {
	return r.raftActiveOnMainAt(originMain, raft)
}

// originActiveRafts maps every active raft ID on origin/main to its tracker root.
func (r *reader) originActiveRafts() map[string]string {
	out := make(map[string]string)
	reg, ok := r.registryAt(originMain)
	if !ok {
		return out
	}
	for _, root := range reg.Roots() {
		prefix := root + "/rafts/active/"
		for _, p := range r.listSubtree(originMain, root+"/rafts/active") {
			rel, ok := strings.CutPrefix(p, prefix)
			if !ok {
				continue
			}
			raft, file, ok := strings.Cut(rel, "/")
			if ok && store.IsRaftID(raft) && file == raft+".md" {
				out[raft] = root
			}
		}
	}
	return out
}

// isBuiltLayerRef reports whether issueID's layer in raftID has commits beyond tracker: start/approve.
func (r *reader) isBuiltLayerRef(raftID, issueID string) bool {
	if raftID == "" || issueID == "" {
		return false
	}
	layers := guardutil.OrderedLayers(r.ctx, r.env.RepoRoot, r.env.Environ, nil, raftID, guardutil.LayersOf(r.ctx, r.env.RepoRoot, r.env.Environ, raftID))
	idx := slices.IndexFunc(layers, func(l guardutil.Layer) bool { return l.Issue == issueID })
	if idx < 0 {
		return false
	}
	tip, ok := guardutil.LayerTip(r.ctx, r.env.RepoRoot, r.env.Environ, layers[idx])
	if !ok || tip == "" {
		return false
	}
	base := ""
	if idx > 0 {
		base, _ = guardutil.LayerTip(r.ctx, r.env.RepoRoot, r.env.Environ, layers[idx-1])
	}
	if base == "" {
		if tracker, err := store.OpenTracker(r.env.RepoRoot); err == nil {
			if b, _, berr := guardutil.RaftBase(r.ctx, r.env.RepoRoot, r.env.Environ, tracker, raftID); berr == nil {
				base = b
			}
		}
	}
	if base == "" {
		base = originMain
	}
	logged, okLog := r.git("log", "--format=%s", base+".."+tip)
	if !okLog {
		return false
	}
	var subjects []string
	for _, line := range strings.Split(logged, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			subjects = append(subjects, line)
		}
	}
	onlyStart := len(subjects) > 0 && !slices.ContainsFunc(subjects, func(s string) bool {
		return !strings.HasPrefix(s, "tracker: start") && !strings.HasPrefix(s, "tracker: approve")
	})
	return trackerfmt.IsBuiltLayer(onlyStart, len(subjects))
}

// collapsedRaftMode computes the effective collapsed approval mode across all open members of raftID,
// folding in origin/main floor and final-review Approval: raises. Active rafts read member docs and
// final-review-*.md from .worktree/<raftID> when present, else origin/<topLayer>, falling back to r.env.RepoRoot.
func (r *reader) collapsedRaftMode(tracker *store.Tracker, raftID, issueID string, fallbackDoc string) string {
	cacheKey := raftID
	if cacheKey == "" {
		cacheKey = "\x00" + issueID
	}
	r.mu.Lock()
	if cached, ok := r.modes[cacheKey]; ok {
		r.mu.Unlock()
		return cached
	}
	r.mu.Unlock()
	mode := r.computeCollapsedRaftMode(tracker, raftID, issueID, fallbackDoc)
	r.mu.Lock()
	r.modes[cacheKey] = mode
	r.mu.Unlock()
	return mode
}

func (r *reader) computeCollapsedRaftMode(tracker *store.Tracker, raftID, issueID string, fallbackDoc string) string {
	if tracker != nil && r.snap != nil {
		tracker = tracker.WithSnapshot(r.snap)
	}
	memberIDs := []string{}
	memberDocs := map[string]string{}
	originDocs := map[string]string{}
	wtDir := ""
	if raftID != "" && len(r.trees) > 0 && r.hasRaftWorktree(raftID) {
		wtDir = filepath.Join(r.mainRoot(), ".worktree", raftID)
	}
	topName, topRef := "", ""
	if raftID != "" {
		topName, topRef = r.originTopLayer(raftID)
	}
	readBase := r.env.RepoRoot
	if wtDir != "" {
		readBase = wtDir
	}
	if raftID != "" {
		if tracker != nil {
			if members, err := tracker.Members(raftID); err == nil {
				for _, m := range members {
					memberIDs = append(memberIDs, m.ID)
					if wtDir != "" {
						if raw, rerr := os.ReadFile(filepath.Join(wtDir, filepath.FromSlash(m.Doc))); rerr == nil {
							memberDocs[m.ID] = string(raw)
						}
					} else if topName != "" {
						if txt, okT, _ := r.text(topRef, m.Doc); okT {
							memberDocs[m.ID] = txt
						}
					}
					if _, ok := memberDocs[m.ID]; !ok {
						if r.snap != nil {
							if raw, okS := r.snap.Docs[m.Doc]; okS {
								memberDocs[m.ID] = raw
							}
						}
					}
					if _, ok := memberDocs[m.ID]; !ok {
						if raw, rerr := os.ReadFile(filepath.Join(r.env.RepoRoot, filepath.FromSlash(m.Doc))); rerr == nil {
							memberDocs[m.ID] = string(raw)
						}
					}
					if orig, ok, _ := r.text(originMain, m.Doc); ok {
						originDocs[m.ID] = orig
					}
				}
			}
		}
		if len(memberIDs) == 0 && topName != "" {
			if root, ok := r.originActiveRafts()[raftID]; ok {
				prefix := root + "/issues/active/"
				for _, p := range r.listSubtree(topRef, root+"/issues/active") {
					rel, okP := strings.CutPrefix(p, prefix)
					if !okP {
						continue
					}
					mid, file, okF := strings.Cut(rel, "/")
					if !okF || !store.IsIssueID(mid) || file != mid+".md" {
						continue
					}
					if txt, okT, _ := r.text(topRef, p); okT && cli.LenientFront(txt)["raft"] == raftID {
						memberIDs = append(memberIDs, mid)
						memberDocs[mid] = txt
						if orig, okO, _ := r.text(originMain, p); okO {
							originDocs[mid] = orig
						}
					}
				}
			}
		}
	}
	if len(memberIDs) == 0 {
		memberIDs = []string{issueID}
		memberDocs[issueID] = fallbackDoc
		if tracker != nil {
			if item, err := tracker.Find(issueID); err == nil && item != nil {
				if orig, ok, _ := r.text(originMain, item.Doc); ok {
					originDocs[issueID] = orig
				}
			}
		}
	}
	floorModes := make(map[string]string, len(memberIDs))
	modeList := make([]string, 0, len(memberIDs))
	for _, mid := range memberIDs {
		bmf := cli.LenientFront(memberDocs[mid])
		ofm := cli.LenientFront(originDocs[mid])
		om, omErr := trackerfmt.ResolveApprovalMode(ofm["approval"], ofm["risk"], ofm["type"], r.preCodeOff)
		if omErr != nil {
			return ofm["approval"]
		}
		lm, lmErr := trackerfmt.ResolveApprovalMode(bmf["approval"], bmf["risk"], bmf["type"], r.preCodeOff)
		if lmErr != nil {
			return bmf["approval"]
		}
		floorModes[mid] = trackerfmt.EffectiveApprovalFloor(om, lm)
	}
	if raftID != "" {
		var finals []string
		raftDir := ""
		if tracker != nil {
			if raft, err := tracker.Find(raftID); err == nil && raft != nil {
				raftDir = raft.Dir
			}
		}
		if raftDir == "" {
			if root, ok := r.originActiveRafts()[raftID]; ok {
				raftDir = root + "/rafts/active/" + raftID
			}
		}
		if raftDir != "" {
			if ents, rerr := os.ReadDir(filepath.Join(readBase, filepath.FromSlash(raftDir))); rerr == nil {
				for _, e := range ents {
					if !e.IsDir() && strings.HasPrefix(e.Name(), "final-review-") && strings.HasSuffix(e.Name(), ".md") {
						if raw, ferr := os.ReadFile(filepath.Join(readBase, filepath.FromSlash(raftDir), e.Name())); ferr == nil {
							finals = append(finals, string(raw))
						}
					}
				}
			}
			if len(finals) == 0 && topName != "" {
				for _, p := range r.listSubtree(topRef, raftDir) {
					base := filepath.Base(p)
					if strings.HasPrefix(base, "final-review-") && strings.HasSuffix(base, ".md") {
						if txt, okT, _ := r.text(topRef, p); okT {
							finals = append(finals, txt)
						}
					}
				}
			}
			if len(finals) > 0 {
				if raises, prob := trackerfmt.ApprovalRaisedBy(finals, floorModes); prob == "" {
					for mid, raised := range raises {
						floorModes[mid] = trackerfmt.EffectiveApprovalFloor(floorModes[mid], raised)
					}
				}
			}
		}
	}
	for _, mid := range memberIDs {
		modeList = append(modeList, floorModes[mid])
	}
	return trackerfmt.StrictestApproval(modeList)
}

// hasRaftWorktree reports whether a local .worktree/<raft> directory exists in git's worktree list.
func (r *reader) hasRaftWorktree(raft string) bool {
	if raft == "" {
		return false
	}
	want := filepath.Join(r.mainRoot(), ".worktree", raft)
	for _, tree := range r.trees[1:] {
		if tree.Path == want && guardutil.IsDir(tree.Path) {
			return true
		}
	}
	return false
}

// needsOriginFetch reports whether any active raft on origin/main lacks a local worktree.
func (r *reader) needsOriginFetch() bool {
	for raft := range r.originActiveRafts() {
		if !r.hasRaftWorktree(raft) {
			return true
		}
	}
	return false
}

func (r *reader) openTracker() (*store.Tracker, error) {
	r.mu.Lock()
	tr := r.tracker
	snap := r.snap
	r.mu.Unlock()
	if tr != nil {
		if snap != nil {
			return tr.WithSnapshot(snap), nil
		}
		return tr, nil
	}
	opened, err := store.OpenTracker(r.env.RepoRoot)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	if r.tracker == nil {
		r.tracker = opened
	}
	tr = r.tracker
	snap = r.snap
	r.mu.Unlock()
	if snap != nil {
		return tr.WithSnapshot(snap), nil
	}
	return tr, nil
}

// loadOriginLayers loads refs/remotes/origin layer refs once so parallel workers can read them without redundant for-each-ref calls.
func (r *reader) loadOriginLayers() {
	r.mu.Lock()
	if r.originLayersLoaded {
		r.mu.Unlock()
		return
	}
	r.mu.Unlock()
	byRaft := make(map[string][]guardutil.Layer)
	if out, ok := r.git("for-each-ref", "--format=%(refname)", "refs/remotes/origin"); ok {
		for _, line := range gitLines(out) {
			short, ok := strings.CutPrefix(line, "refs/remotes/origin/")
			if !ok {
				continue
			}
			l, ok := guardutil.ParseLayer(short)
			if !ok {
				continue
			}
			byRaft[l.Raft] = append(byRaft[l.Raft], l)
		}
	}
	layers := make(map[string]guardutil.Layer, len(byRaft))
	tr, _ := store.OpenTracker(r.env.RepoRoot)
	for raft, list := range byRaft {
		if tr != nil {
			if top, ok := guardutil.OrderedTopLayer(r.ctx, r.env.RepoRoot, r.env.Environ, tr, raft, list); ok {
				layers[raft] = top
				continue
			}
		}
		best := list[0]
		for _, l := range list[1:] {
			if l.Position > best.Position || (l.Position == best.Position && l.Name > best.Name) {
				best = l
			}
		}
		layers[raft] = best
	}
	r.mu.Lock()
	if !r.originLayersLoaded {
		r.originLayers = layers
		r.originLayersLoaded = true
	}
	r.mu.Unlock()
}

// originTopLayer returns the highest-position layer of raft from refs/remotes/origin, using full %(refname).
func (r *reader) originTopLayer(raft string) (name, ref string) {
	r.loadOriginLayers()
	r.mu.Lock()
	l, ok := r.originLayers[raft]
	r.mu.Unlock()
	if !ok {
		return "", ""
	}
	return l.Name, "refs/remotes/origin/" + l.Name
}

// findOriginActiveItem searches active origin-layer branches (with no local worktree) for active issue id.
func (r *reader) findOriginActiveItem(id string) (store.Item, map[string]string, string, bool, error) {
	if !store.IsIssueID(id) {
		return store.Item{}, nil, "", false, nil
	}
	active := r.originActiveRafts()
	for _, raft := range guardutil.SortedKeys(active) {
		if r.hasRaftWorktree(raft) {
			continue
		}
		name, ref := r.originTopLayer(raft)
		if name == "" {
			continue
		}
		root := active[raft]
		dir := store.DirFor(store.KindIssue, store.StateActive, id, root)
		docPath := dir + "/" + id + ".md"
		text, ok, err := r.text(ref, docPath)
		if err != nil {
			return store.Item{}, nil, "", false, err
		}
		if !ok {
			continue
		}
		front := cli.LenientFront(text)
		if front["raft"] != raft || cli.IsClosed(front) {
			continue
		}
		item := store.Item{ID: id, Kind: store.KindIssue, State: store.StateActive, Dir: dir, Doc: docPath, Root: root}
		return item, front, ref, true, nil
	}
	return store.Item{}, nil, "", false, nil
}

func (r *reader) sameCommit(dir, remote, local string) bool {
	key := [3]string{dir, remote, local}
	r.mu.Lock()
	same, asked := r.same[key]
	r.mu.Unlock()
	if !asked {
		theirs, ok := r.gitIn(dir, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+remote)
		if ok {
			mine, ok := r.gitIn(dir, "rev-parse", local)
			same = ok && mine == theirs
		}
		r.mu.Lock()
		r.same[key] = same
		r.mu.Unlock()
	}
	return same
}

// load returns origin/main's copy and the worktrees the command may act in.
func (r *reader) load(id string) (main *Copy, seen []Seen, err error) {
	if main, err = r.atRev(originMain, id); err != nil {
		return nil, nil, err
	}
	slug := ""
	if main != nil {
		slug = main.Slug
	}
	if slug == "" {
		mine, _, err := inTree(r.top, id)
		if err != nil {
			return nil, nil, err
		}
		if mine != nil {
			slug = mine.Slug
		}
	}
	raftTree := ""
	if main != nil && main.Active && main.Raft != "" {
		raftTree = filepath.Join(r.mainRoot(), ".worktree", main.Raft)
	}
	for _, tree := range r.trees[1:] {
		w := Seen{
			Path: tree.Path, Name: strings.TrimPrefix(tree.Path, r.mainRoot()+"/"),
			Here: tree.Path == r.top, Prep: slug != "" && tree.Branch == "prep-"+slug,
			Raft: raftTree != "" && tree.Path == raftTree, Scratch: tree.Path == r.scratch(id),
		}
		if !(w.Here || w.Prep || w.Raft || w.Scratch) || !guardutil.IsDir(tree.Path) {
			continue
		}
		// a raft's worktree is judged by the raft's top layer, the one an approval is recorded on, whatever it has checked out
		layer, ref := "", ""
		if w.Raft {
			layer, ref = r.topLayer(main.Raft)
		}
		var c *Copy
		if ref != "" {
			c, err = r.atRev(ref, id)
		} else {
			c, _, err = inTree(tree.Path, id)
		}
		if err != nil {
			return nil, nil, err
		}
		if c == nil {
			continue
		}
		w.Copy = *c
		if layer != "" {
			w.Pushed = r.sameCommit(tree.Path, layer, ref)
		} else if tree.Branch != "" {
			w.Pushed = r.sameCommit(tree.Path, tree.Branch, "HEAD")
		}
		if c.Ready && c.HasHash && !(main != nil && main.HasHash && main.Hash == c.Hash) {
			if err := r.sinceMain(&w, id); err != nil {
				return nil, nil, err
			}
		}
		seen = append(seen, w)
	}
	if main != nil && !main.Active {
		if _, ok := r.git("rev-parse", "-q", "--verify", pendingRef(id)); ok {
			c, err := r.atRev(pendingRef(id), id)
			if err != nil {
				return nil, nil, err
			}
			if c != nil {
				seen = append(seen, Seen{Name: pendingRef(id), Pending: true, Copy: *c})
			}
		}
	}
	if !slices.ContainsFunc(seen, func(w Seen) bool { return w.Raft }) {
		if main != nil && main.Active && main.Raft != "" && r.raftActiveOnMain(main.Raft) && !r.hasRaftWorktree(main.Raft) {
			if name, ref := r.originTopLayer(main.Raft); name != "" {
				c, err := r.atRev(ref, id)
				if err != nil {
					return nil, nil, err
				}
				if c != nil && c.Active && c.Raft == main.Raft {
					seen = append(seen, Seen{Name: "origin/" + name, OriginLayer: true, LayerRef: ref, Copy: *c, Pushed: true})
				}
			}
		} else if main == nil {
			if _, _, ref, found, err := r.findOriginActiveItem(id); err != nil {
				return nil, nil, err
			} else if found {
				c, err := r.atRev(ref, id)
				if err != nil {
					return nil, nil, err
				}
				if c != nil && c.Active {
					name := strings.TrimPrefix(ref, "refs/remotes/origin/")
					seen = append(seen, Seen{Name: "origin/" + name, OriginLayer: true, LayerRef: ref, Copy: *c, Pushed: true})
				}
			}
		}
	}
	if tracker, terr := r.openTracker(); terr == nil {
		markPostCode := func(c *Copy) {
			if c == nil || !c.Active || !c.HasHash || c.Raft == "" {
				return
			}
			if !r.isBuiltLayerRef(c.Raft, id) {
				return
			}
			mode := r.collapsedRaftMode(tracker, c.Raft, id, "")
			if mode == "both" && !trackerfmt.HasPostCodeApproval(c.ProvText, c.Hash) {
				c.NeedsPostCode = true
			}
		}
		markPostCode(main)
		for i := range seen {
			markPostCode(&seen[i].Copy)
		}
		markPostApproval := func(w *Seen) error {
			if w == nil || !w.Copy.Active || (!w.Raft && !w.OriginLayer) {
				return nil
			}
			repoRoot := r.env.RepoRoot
			tipRef := w.LayerRef
			if w.Raft {
				repoRoot = w.Path
				_, tipRef = r.topLayer(w.Copy.Raft)
				if tipRef == "" {
					tipRef = "HEAD"
				}
			}
			if tipRef == "" {
				return nil
			}
			var item store.Item
			var foundItem bool
			if found, ferr := tracker.Find(id); ferr == nil && found != nil && found.State == store.StateActive {
				item, foundItem = *found, true
			} else if w.OriginLayer {
				if origItem, _, _, okOrig, _ := r.findOriginActiveItem(id); okOrig {
					item, foundItem = origItem, true
				}
			}
			if !foundItem && tipRef != "" && tipRef != "HEAD" {
				if t := r.at(tipRef); t != nil {
					if f := t.folderOf(id); f != nil {
						root := ""
						for _, rt := range t.reg.Roots() {
							if strings.HasPrefix(f.dir, rt+"/") {
								root = rt
								break
							}
						}
						item = store.Item{ID: id, Kind: store.KindIssue, State: store.StateActive, Dir: f.dir, Doc: f.dir + "/" + id + ".md", Root: root}
						foundItem = true
					}
				}
			}
			if !foundItem && w.Raft {
				if found, ferr := tracker.Find(id); ferr == nil && found != nil && found.Root != "" {
					dir := store.DirFor(store.KindIssue, store.StateActive, id, found.Root)
					item = store.Item{ID: id, Kind: store.KindIssue, State: store.StateActive, Dir: dir, Doc: dir + "/" + id + ".md", Root: found.Root}
					foundItem = true
				}
			}
			if !foundItem {
				return nil
			}
			res, _, aerr := r.collectAcceptanceSummary(repoRoot, tracker, item, tipRef)
			if aerr != nil {
				return aerr
			}
			var edits []string
			for _, rep := range res.Reports {
				if rep.NeedsReapproval {
					edits = append(edits, rep.Change.RelPath)
				}
			}
			w.Copy.PostApprovalEdits = edits
			return nil
		}
		for i := range seen {
			if perr := markPostApproval(&seen[i]); perr != nil {
				return nil, nil, perr
			}
		}
	}
	return main, seen, nil
}

// sinceMain fills what a worktree's design was where it left origin/main, and whether origin/main held it since.
func (r *reader) sinceMain(w *Seen, id string) error {
	out, ok := r.gitIn(w.Path, "merge-base", originMain, "HEAD")
	if !ok {
		return nil
	}
	base := strings.TrimSpace(out)
	at, err := r.atRev(base, id)
	if err != nil {
		return err
	}
	if at != nil && at.Ready && at.HasHash {
		w.Base = at.Hash
	}
	if w.Base != w.Copy.Hash {
		w.Landed, err = r.held(base, id, w.Copy.Hash)
	}
	return err
}

func markReworked(entries []stateutil.ReworkEntry, c *Copy, layerState, patch string) {
	st := stateutil.EvalReworkState(entries, c.Ready, c.Hash, c.HasHash, c.DesignHash, c.HasDesignHash, layerState, patch, c.ApprovalWhen)
	if st.HasSince || st.Open {
		c.Reworked = true
	}
}
