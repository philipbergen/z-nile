package approve

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/explain"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/explainer"
	"znile/internal/fsx"
	"znile/internal/gitx"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const (
	maxInlineCommitIDs = 8
	maxBatchWorkers    = 8
	usageBatch         = "usage: approve <issue-id>... [--check|--publish|--dry-run]"
)

// besidePair captures one issue's approval.md snapshot for ApprovedPublishProblem inside ValidateProvenance.
type besidePair struct {
	was     string
	hasWas  bool
	now     string
	waiting bool
}

// dedupeIDs returns unique IDs in first-seen order without mutating the input slice.
func dedupeIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// formatApproveMessage formats single- or multi-ID approval commit messages while keeping the "tracker: approve" subject prefix.
func formatApproveMessage(ids []string) string {
	switch {
	case len(ids) == 0:
		return "tracker: approve"
	case len(ids) == 1:
		return "tracker: approve " + ids[0]
	case len(ids) <= maxInlineCommitIDs:
		return "tracker: approve " + strings.Join(ids, " ")
	default:
		return "tracker: approve " + strconv.Itoa(len(ids)) + " issues\n\n" + strings.Join(ids, "\n")
	}
}

// batchWorkerCount returns the bounded worker count for n items.
func batchWorkerCount(n int) int {
	if n <= 0 {
		return 0
	}
	if n == 1 {
		return 1
	}
	return min(n, max(runtime.GOMAXPROCS(0), 2), maxBatchWorkers)
}

func runBounded(n int, fn func(i int)) {
	workers := batchWorkerCount(n)
	if workers <= 0 {
		return
	}
	if workers == 1 {
		for i := range n {
			fn(i)
		}
		return
	}
	jobs := make(chan int, n)
	for i := range n {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			for i := range jobs {
				fn(i)
			}
		}()
	}
	wg.Wait()
}

type checkResult struct {
	line  string
	extra []string
	err   error
}

// checkBatch checks multiple issues' approvals in parallel and emits output in deterministic first-seen input order.
func (c *command) checkBatch(ids []string) (int, error) {
	tracker, err := store.OpenTracker(c.env.RepoRoot)
	if err != nil {
		return 0, err
	}
	results := make([]checkResult, len(ids))
	runBounded(len(ids), func(i int) {
		results[i].line, results[i].extra, results[i].err = c.checkOne(tracker, ids[i])
	})
	failed := false
	for _, res := range results {
		for _, ex := range res.extra {
			c.say("%s", ex)
		}
		if res.err != nil {
			failed = true
			c.warn("approve: %s", res.err)
			continue
		}
		c.say("%s", res.line)
	}
	if failed {
		return 1, nil
	}
	return 0, nil
}

type mainBatchItem struct {
	id          string
	work        *work
	newest      query.ApprovalRow
	matched     *stateutil.ProvenanceRow
	approvalTxt string // populated for newly recorded "main" tickets (used by keepPending)
	recordTxt   string // populated for newly recorded "main" tickets (used by keepPending)
	hash        string
	replaces    bool
	isNewMain   bool // true for choice.Kind == "main"
	isPending   bool // true for choice.Kind == "pending-main"
	doc         string
	page        string
	html        string
	hasPage     bool
	touched     []string
	dir         string
	promotedDir string
	mainBaseSHA string
}

type approvePlan struct {
	id      string
	main    *Copy
	seen    []Seen
	choice  *Choice
	err     error
	mainIt  *mainBatchItem
	wtDir   string
	wtRec   bool // true when choice.Kind == "worktree" && choice.Record
	layerTo string
}

// batch approves or publishes multiple deduplicated issue IDs with one guard check, single fetches, bounded parallel validation,
// sequential explainer confirmation in first-seen input order (when !publishOnly), and one commit/push per destination.
func (c *command) batch(ids []string, publishOnly bool) (int, error) {
	return c.batchWith(ids, publishOnly, !publishOnly)
}

// batchPreconfirmed approves multiple already-confirmed ticket IDs (digest or raft checkpoint callers)
// without opening explainer pages or emitting per-ticket [y/N] prompts.
func (c *command) batchPreconfirmed(ids []string) (int, error) {
	return c.batchWith(ids, false, false)
}

func (c *command) batchWith(ids []string, publishOnly, confirm bool) (int, error) {
	hint := "zn approve " + strings.Join(ids, " ")
	if publishOnly {
		hint += " --publish"
	}
	if err := c.refuseAgent(strings.Join(ids, " "), hint); err != nil {
		return 0, err
	}
	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	if !cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) || cli.EnvLookup(c.env.Environ, "ZN_APPROVE_IN") == top {
		return c.hereBatch(ids, top, publishOnly, confirm)
	}

	c.fetchMain()
	r, err := newReader(c.ctx, c.env)
	if err != nil {
		return 0, err
	}
	if err := r.prefetch(originMain, ids); err != nil {
		return 0, err
	}
	needOrigin := r.needsOriginFetch()
	if !needOrigin {
		for _, id := range ids {
			if mainAt, _ := r.atRev(originMain, id); mainAt != nil && mainAt.Active {
				needOrigin = true
				break
			}
		}
	}
	if needOrigin {
		_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin")
		if r, err = newReader(c.ctx, c.env); err != nil {
			return 0, err
		}
		if err := r.prefetch(originMain, ids); err != nil {
			return 0, err
		}
	}
	r.loadOriginLayers()
	mainBaseSHA, _, _ := stateutil.TryGit(c.ctx, c.env, "rev-parse", "--verify", originMain+"^{commit}")

	who := ""
	if !publishOnly {
		who, err = (&work{command: c, id: ids[0]}).who()
		if err != nil {
			return 0, err
		}
	}

	// Open tracker once if any ticket may need LayerReworkState.
	var tracker *store.Tracker
	var trackerMu sync.Mutex
	getTracker := func() (*store.Tracker, error) {
		trackerMu.Lock()
		defer trackerMu.Unlock()
		if tracker != nil {
			return tracker, nil
		}
		t, terr := store.OpenTracker(c.env.RepoRoot)
		if terr != nil {
			return nil, terr
		}
		tracker = t
		return tracker, nil
	}

	plans := make([]approvePlan, len(ids))
	runBounded(len(ids), func(i int) {
		id := ids[i]
		p := approvePlan{id: id}
		main, seen, err := r.load(id)
		if err != nil {
			p.err = err
			plans[i] = p
			return
		}
		entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
		if err != nil {
			p.err = err
			plans[i] = p
			return
		}
		if len(entries) > 0 {
			layerState, patch := "backlog", ""
			if main != nil && main.Active && main.Raft != "" {
				tr, terr := getTracker()
				if terr != nil {
					p.err = terr
					plans[i] = p
					return
				}
				layerState, patch = deliveryutil.LayerReworkState(c.ctx, c.env, tr, main.Raft, id)
			}
			mark := func(copied *Copy) {
				if copied.Active {
					markReworked(entries, copied, layerState, patch)
				} else {
					markReworked(entries, copied, "backlog", "")
				}
			}
			if main != nil {
				mark(main)
			}
			for n := range seen {
				mark(&seen[n].Copy)
			}
		}
		if refused := c.stagedOnly(id, r, main); refused != "" {
			p.err = stateutil.CLIFail(refused)
			plans[i] = p
			return
		}
		choice, refused := Choose(id, main, seen, publishOnly)
		if choice == nil {
			p.err = stateutil.CLIFail(refused)
			plans[i] = p
			return
		}
		p.main, p.seen, p.choice = main, seen, choice
		switch choice.Kind {
		case "main":
			it, err := c.prepareMainItem(id, r, main, who, mainBaseSHA)
			if err != nil {
				p.err = err
			} else {
				p.mainIt = it
			}
		case "pending-main":
			it, err := c.preparePendingItem(id, r)
			if err != nil {
				p.err = err
			} else {
				p.mainIt = it
			}
		case "origin-layer":
			p.layerTo = strings.TrimPrefix(choice.Path, "refs/remotes/origin/")
		case "worktree":
			p.wtDir = choice.Path
			p.wtRec = choice.Record
		}
		plans[i] = p
	})

	errs := make(map[string]error)
	mainByID := make(map[string]*mainBatchItem)
	layerOrder := []string{}
	layerGroups := make(map[string][]approvePlan)
	wtOrder := []string{}
	wtGroups := make(map[string][]approvePlan)

	for _, p := range plans {
		if p.err != nil {
			errs[p.id] = p.err
			continue
		}
		switch p.choice.Kind {
		case "approved":
			c.say("%s is already approved on origin/main", p.id)
		case "pushed":
			c.sayPushed(p.id, p.main, p.seen, p.choice)
		case "main":
			if confirm {
				if err := validateExplainerHTML(p.mainIt.work, p.mainIt.html, p.mainIt.page, p.mainIt.hash, p.mainIt.touched, p.mainIt.hasPage); err != nil {
					errs[p.id] = err
					continue
				}
			}
			mainByID[p.id] = p.mainIt
		case "pending-main":
			mainByID[p.id] = p.mainIt
		case "origin-layer":
			if _, exists := layerGroups[p.layerTo]; !exists {
				layerOrder = append(layerOrder, p.layerTo)
			}
			layerGroups[p.layerTo] = append(layerGroups[p.layerTo], p)
		case "worktree":
			if _, exists := wtGroups[p.wtDir]; !exists {
				wtOrder = append(wtOrder, p.wtDir)
			}
			wtGroups[p.wtDir] = append(wtGroups[p.wtDir], p)
		}
	}

	// Phase 1: Prepare every worktree and origin/<layer> group without writing or prompting.
	type wtGroupState struct {
		wtDir      string
		there      *command
		tracker    *store.Tracker
		pubOnlyIDs []string
		prepared   []wtPendingWrite
		confirmed  []wtPendingWrite
	}
	wtStates := make(map[string]*wtGroupState, len(wtOrder))
	wtPreparedByID := make(map[string]struct {
		state *wtGroupState
		write wtPendingWrite
	})
	for _, wtDir := range wtOrder {
		group := wtGroups[wtDir]
		there := &command{ctx: c.ctx, env: c.within(wtDir, "ZN_APPROVE_IN", wtDir), opts: c.opts, wantHashes: c.wantHashes}
		if wtDir == top {
			there = c
		}
		var recIDs, pubOnlyIDs []string
		for _, p := range group {
			if p.wtRec {
				recIDs = append(recIDs, p.id)
			} else {
				pubOnlyIDs = append(pubOnlyIDs, p.id)
			}
		}
		if err := cli.RefuseInMainCheckout(there.ctx, there.env.RepoRoot, there.env.Environ, "approve", "", ""); err != nil {
			clifail := stateutil.CLIFail(err.Error())
			for _, p := range group {
				errs[p.id] = clifail
			}
			continue
		}
		tr, terr := store.OpenTracker(there.env.RepoRoot)
		if terr != nil {
			for _, p := range group {
				errs[p.id] = terr
			}
			continue
		}
		st := &wtGroupState{wtDir: wtDir, there: there, tracker: tr, pubOnlyIDs: pubOnlyIDs}
		st.prepared = there.prepareWorktreeBatch(recIDs, tr, who, confirm, errs)
		wtStates[wtDir] = st
		for _, wr := range st.prepared {
			wtPreparedByID[wr.w.id] = struct {
				state *wtGroupState
				write wtPendingWrite
			}{state: st, write: wr}
		}
	}

	layerStates := make(map[string]*originLayerBatchState, len(layerOrder))
	layerPreparedByID := make(map[string]struct {
		state *originLayerBatchState
		write originLayerWrite
	})
	for _, layerName := range layerOrder {
		st := c.prepareOriginLayerBatch(layerGroups[layerName], r, layerName, who, confirm, errs)
		if st == nil {
			continue
		}
		layerStates[layerName] = st
		for _, wr := range st.writes {
			layerPreparedByID[wr.plan.id] = struct {
				state *originLayerBatchState
				write originLayerWrite
			}{state: st, write: wr}
		}
	}

	// Phase 2: Confirm sequentially in first-seen input order across all destinations.
	var mainItems []*mainBatchItem
	for _, id := range ids {
		if _, failed := errs[id]; failed {
			continue
		}
		if it, ok := mainByID[id]; ok {
			if confirm && it.isNewMain {
				if err := it.work.confirmExplainerHTML(it.html, it.page, it.hash, it.touched, it.hasPage); err != nil {
					errs[id] = err
					continue
				}
			}
			mainItems = append(mainItems, it)
			continue
		}
		if entry, ok := wtPreparedByID[id]; ok {
			if confirm {
				if !entry.state.there.confirmWorktreeWrite(entry.write, entry.state.tracker, errs) {
					continue
				}
			}
			entry.state.confirmed = append(entry.state.confirmed, entry.write)
			continue
		}
		if entry, ok := layerPreparedByID[id]; ok {
			if confirm {
				for _, line := range entry.write.accSummary {
					c.say("%s", line)
				}
				if err := entry.write.work.confirmExplainerHTML(entry.write.html, entry.write.page, entry.write.hash, entry.write.touched, entry.write.hasPage); err != nil {
					errs[id] = err
					continue
				}
			}
			entry.state.confirmed = append(entry.state.confirmed, entry.write)
		}
	}

	// Phase 3: Commit and push once per destination.
	for _, wtDir := range wtOrder {
		st, ok := wtStates[wtDir]
		if !ok {
			continue
		}
		for _, p := range wtGroups[wtDir] {
			if _, failed := errs[p.id]; failed {
				continue
			}
			if p.wtRec {
				c.say("%s: approving in %s", p.id, p.choice.Name)
			} else {
				c.say("%s: publishing from %s", p.id, p.choice.Name)
			}
		}
		recorded := st.there.commitWorktreeBatch(st.confirmed, st.tracker, !confirm, errs)
		checkPub := append(append([]string(nil), recorded...), st.pubOnlyIDs...)
		if len(checkPub) == 0 {
			continue
		}
		wtMain, branchPush, activePush := st.there.classifyWorktreePublish(checkPub, wtDir, st.tracker, r, errs)
		mainItems = append(mainItems, wtMain...)
		if len(branchPush) > 0 {
			st.there.pushWorktreeBranchesBatch(branchPush, errs)
		}
		if len(activePush) > 0 {
			st.there.pushActiveLayersBatch(activePush, errs)
		}
	}

	// Publish all origin/main items (new main, pending-main, matching worktree) in one atomic commit.
	if len(mainItems) > 0 {
		c.publishMainBatch(mainItems, r, errs)
	}

	// Process each origin/<layerName> destination in one commit + one non-forced push.
	for _, layerName := range layerOrder {
		if st, ok := layerStates[layerName]; ok {
			c.commitOriginLayerBatch(st, r, confirm, errs)
		}
	}

	// Report any partial failures in deterministic input order.
	failed := false
	for _, id := range ids {
		if e, ok := errs[id]; ok {
			failed = true
			c.warn("approve: %s", e)
		}
	}
	if failed {
		return 1, nil
	}
	return 0, nil
}

// hereBatch records approvals locally in top in one commit, and (when origin exists) splits publishing
// across origin/main vs local branch pushes.
func (c *command) hereBatch(ids []string, top string, publishOnly, confirm bool) (int, error) {
	if err := cli.RefuseInMainCheckout(c.ctx, c.env.RepoRoot, c.env.Environ, "approve", "", ""); err != nil {
		return 0, stateutil.CLIFail(err.Error())
	}
	tr, err := store.OpenTracker(c.env.RepoRoot)
	if err != nil {
		return 0, err
	}
	errs := make(map[string]error)
	var validIDs []string
	if !publishOnly {
		who, err := (&work{command: c, id: ids[0]}).who()
		if err != nil {
			return 0, err
		}
		if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
			_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "--quiet", "origin")
		}
		prepared := c.prepareWorktreeBatch(ids, tr, who, confirm, errs)
		var confirmed []wtPendingWrite
		for _, wr := range prepared {
			if confirm {
				if !c.confirmWorktreeWrite(wr, tr, errs) {
					continue
				}
			}
			confirmed = append(confirmed, wr)
		}
		validIDs = c.commitWorktreeBatch(confirmed, tr, !confirm, errs)
		if !cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
			failed := false
			for _, id := range ids {
				if e, ok := errs[id]; ok {
					failed = true
					c.warn("approve: %s", e)
				}
			}
			if failed {
				return 1, nil
			}
			return 0, nil
		}
	} else {
		validIDs = ids
	}

	if len(validIDs) > 0 {
		r, rerr := newReader(c.ctx, c.env)
		if rerr != nil {
			return 0, rerr
		}
		mainItems, branchPush, activePush := c.classifyWorktreePublish(validIDs, top, tr, r, errs)
		if len(mainItems) > 0 {
			c.publishMainBatch(mainItems, r, errs)
		}
		if len(branchPush) > 0 {
			c.pushWorktreeBranchesBatch(branchPush, errs)
		}
		if len(activePush) > 0 {
			c.pushActiveLayersBatch(activePush, errs)
		}
	}

	failed := false
	for _, id := range ids {
		if e, ok := errs[id]; ok {
			failed = true
			c.warn("approve: %s", e)
		}
	}
	if failed {
		return 1, nil
	}
	return 0, nil
}

func (c *command) openWith(id, top string, tracker *store.Tracker) (*work, error) {
	item, err := tracker.Get(id)
	if err != nil {
		return nil, err
	}
	w := &work{command: c, id: id, top: top, where: top, item: *item, tracker: tracker}
	w.path, w.rec = item.Dir+"/"+query.ApprovalFile, item.Dir+"/"+provenanceFile
	if cli.EnvLookup(c.env.Environ, "ZN_APPROVE_IN") == top && scratchRe.MatchString(top) {
		w.where = scratchPlace
	}
	return w, nil
}

type wtPendingWrite struct {
	w             *work
	raft          string
	hash          string
	text          string
	record        string
	replaces      bool
	page          string
	pageAbs       string
	contractPaths []string
	headBefore    string
}

// checkWantHash verifies that hash matches c.wantHashes[id] when set.
func (c *command) checkWantHash(id, hash string) error {
	if want, ok := c.wantHashes[id]; ok && want != "" && hash != want {
		return stateutil.CLIFailf("%s: contract changed during confirmation (was %.12s, now %.12s): re-run zn approve", id, want, hash)
	}
	return nil
}

// prepareWorktreeBatch validates each ticket in ids (including explainer checks and dirty page checks when confirm is true)
// without writing files, prompting, or committing.
func (c *command) prepareWorktreeBatch(ids []string, tracker *store.Tracker, who string, confirm bool, errs map[string]error) []wtPendingWrite {
	var writes []wtPendingWrite
	for _, id := range ids {
		w, err := c.openWith(id, c.env.RepoRoot, tracker)
		if err != nil {
			errs[id] = err
			continue
		}
		doc, err := os.ReadFile(w.abs(w.item.Doc))
		if err != nil {
			errs[id] = err
			continue
		}
		raft := cli.LenientFront(string(doc))["raft"]
		if err := w.readyToApproveWith(string(doc), false); err != nil {
			errs[id] = err
			continue
		}
		parts, paths, err := query.CollectContract(w.env.RepoRoot, w.tracker.Registry, w.item)
		if err != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", w.id, err)
			continue
		}
		if err := c.checkWantHash(w.id, query.HashContract(parts)); err != nil {
			errs[id] = err
			continue
		}
		line, err := w.dirty(paths...)
		if err != nil {
			errs[id] = err
			continue
		}
		if line != "" {
			errs[id] = stateutil.CLIFailf("%s: commit the contract first (%s), then zn approve %s", w.id, line, w.id)
			continue
		}
		if err := w.rightBranch(raft); err != nil {
			errs[id] = err
			continue
		}
		var page, pageAbs, headBefore string
		if confirm {
			var pageHash string
			var problems []string
			page, pageHash, problems, err = explain.CheckItem(w.env.RepoRoot, w.tracker, w.item)
			if err != nil {
				errs[id] = stateutil.CLIFailf("%s: %s", w.id, err)
				continue
			}
			if len(problems) > 0 {
				for _, p := range problems {
					w.warn("%s", p)
				}
				errs[id] = stateutil.CLIFailf("%s: the explainer page does not hold: %s", w.id, strings.Join(problems, "; "))
				continue
			}
			if pageDirty, perr := w.dirty(page); perr != nil {
				errs[id] = perr
				continue
			} else if pageDirty != "" {
				errs[id] = stateutil.CLIFailf("%s: commit %s first (%s), then zn approve %s", w.id, page, pageDirty, w.id)
				continue
			}
			headBefore, err = stateutil.MustGit(w.ctx, w.env, "rev-parse", "--verify", "HEAD")
			if err != nil {
				errs[id] = stateutil.CLIFailf("%s: could not read HEAD before confirmation: %s", w.id, err)
				continue
			}
			pageAbs = w.abs(page)
			_ = pageHash
		}
		current, err := optionalFile(w.abs(w.path))
		if err != nil {
			errs[id] = err
			continue
		}
		var rows []query.ApprovalRow
		replaces := false
		if current != nil {
			if rows, err = query.ParseApproval(*current); err != nil {
				if w.where != scratchPlace {
					errs[id] = stateutil.CLIFailf("%s: %s does not parse: %s", w.id, w.path, err)
					continue
				}
				rows, replaces = nil, true
			}
		}
		lastWhen := ""
		if len(rows) > 0 {
			lastWhen = rows[len(rows)-1].When
		}
		latestRework := ""
		if cli.HasOrigin(w.ctx, w.env.RepoRoot, w.env.Environ) {
			entries, _, err := stateutil.ReadOriginRework(w.ctx, w.env.RepoRoot, w.env.Environ, w.id, originMain)
			if err != nil {
				errs[id] = err
				continue
			}
			if len(entries) > 0 {
				latestRework = entries[len(entries)-1].When
				st, err := deliveryutil.ReworkStateFor(w.ctx, w.env, w.tracker, w.item, lastWhen)
				if err != nil {
					errs[id] = err
					continue
				}
				if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
					errs[id] = err
					continue
				}
			}
		}
		row, text, err := nextApproval(w.id, rows, who, parts, latestRework)
		if err != nil {
			errs[id] = err
			continue
		}
		if line, err = w.dirty(w.rec); err != nil {
			errs[id] = err
			continue
		}
		if line != "" {
			errs[id] = stateutil.CLIFailf("%s: commit %s first, then zn approve %s", w.id, w.rec, w.id)
			continue
		}
		prov, err := optionalFile(w.abs(w.rec))
		if err != nil {
			errs[id] = err
			continue
		}
		was := ""
		if prov != nil {
			was = *prov
		}
		minute := row.When[:10] + " " + row.When[11:16]
		detail := approvedDetail(row.Hash)
		if w.item.State == store.StateActive {
			if r, rerr := newReader(c.ctx, c.env); rerr == nil && r.isBuiltLayerRef(raft, w.id) {
				detail = approvedDetailFor(row.Hash, true)
			}
		}
		detail = stampProfile(c.env.Environ, detail)
		record, err := stateutil.RecordProvenance(was, prov != nil, w.id, "approved", stateutil.ProvenanceHuman(who), detail, minute)
		if err != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", w.id, err)
			continue
		}
		writes = append(writes, wtPendingWrite{
			w:             w,
			raft:          raft,
			hash:          row.Hash,
			text:          text,
			record:        record,
			replaces:      replaces,
			page:          page,
			pageAbs:       pageAbs,
			contractPaths: paths,
			headBefore:    headBefore,
		})
	}
	return writes
}

// confirmWorktreeWrite opens wr's explainer page, prompts [y/N], and verifies HEAD, contract hash,
// and dirty paths did not drift while the page was open.
func (c *command) confirmWorktreeWrite(wr wtPendingWrite, tracker *store.Tracker, errs map[string]error) bool {
	if wr.w.item.State == store.StateActive {
		if sum, revName, serr := query.CollectAcceptanceSummary(c.ctx, c.env.RepoRoot, c.env.Environ, tracker, wr.w.item, "", "HEAD", 0); serr == nil {
			for _, line := range trackerfmt.FormatAcceptanceSummary(sum, revName) {
				wr.w.say("%s", line)
			}
		}
	}
	if err := wr.w.confirmExplainer(wr.pageAbs, wr.hash); err != nil {
		errs[wr.w.id] = err
		return false
	}
	headAfter, herr := stateutil.MustGit(wr.w.ctx, wr.w.env, "rev-parse", "--verify", "HEAD")
	if herr != nil {
		errs[wr.w.id] = stateutil.CLIFailf("%s: could not verify HEAD after confirmation: %s", wr.w.id, herr)
		return false
	}
	if headAfter != wr.headBefore {
		errs[wr.w.id] = stateutil.CLIFailf("%s: HEAD changed while the page was open (was %.12s, now %.12s): nothing recorded", wr.w.id, wr.headBefore, headAfter)
		return false
	}
	reParts, _, rerr := query.CollectContract(wr.w.env.RepoRoot, wr.w.tracker.Registry, wr.w.item)
	if rerr != nil {
		errs[wr.w.id] = stateutil.CLIFailf("%s: %s", wr.w.id, rerr)
		return false
	}
	dirtyPaths := append(append([]string(nil), wr.contractPaths...), wr.page)
	if wr.w.item.State == store.StateActive {
		dirtyPaths = append(dirtyPaths, wr.w.item.Dir+"/acceptance")
	}
	dirtyAfter, derr := wr.w.dirty(dirtyPaths...)
	if derr != nil {
		errs[wr.w.id] = derr
		return false
	}
	if reHash := query.HashContract(reParts); reHash != wr.hash || dirtyAfter != "" {
		errs[wr.w.id] = stateutil.CLIFailf("%s: the contract changed while the page was open (was %.12s, now %.12s): nothing recorded", wr.w.id, wr.hash, reHash)
		return false
	}
	return true
}

// commitWorktreeBatch writes all confirmed approval.md/provenance.md files and commits them in a single commit
// using formatApproveMessage.
func (c *command) commitWorktreeBatch(writes []wtPendingWrite, tracker *store.Tracker, emitActiveSummary bool, errs map[string]error) []string {
	if len(writes) == 0 {
		return nil
	}
	var addPaths []string
	var writeIDs []string
	for _, wr := range writes {
		if wr.replaces {
			c.say("%s: origin/main's %s does not parse: this approval replaces it", wr.w.id, wr.w.path)
		}
		for _, f := range [][2]string{{wr.w.path, wr.text}, {wr.w.rec, wr.record}} {
			if err := fsx.ReplaceFile(wr.w.abs(f[0]), []byte(f[1]), 0o644); err != nil {
				for _, prev := range writes {
					errs[prev.w.id] = err
				}
				return nil
			}
		}
		addPaths = append(addPaths, wr.w.path, wr.w.rec)
		writeIDs = append(writeIDs, wr.w.id)
	}
	addArgs := append([]string{"add", "--"}, addPaths...)
	if _, err := stateutil.MustGit(c.ctx, c.env, addArgs...); err != nil {
		for _, wr := range writes {
			errs[wr.w.id] = err
		}
		return nil
	}
	commitArgs := append([]string{"commit", "-q", "-m", formatApproveMessage(writeIDs), "--"}, addPaths...)
	if _, err := stateutil.MustGit(c.ctx, c.env, commitArgs...); err != nil {
		for _, wr := range writes {
			errs[wr.w.id] = err
		}
		return nil
	}
	for _, wr := range writes {
		stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: wr.w.id, Raft: wr.raft})
		if emitActiveSummary && wr.w.item.State == store.StateActive {
			if sum, revName, serr := query.CollectAcceptanceSummary(c.ctx, c.env.RepoRoot, c.env.Environ, tracker, wr.w.item, "", "HEAD", 0); serr == nil {
				for _, line := range trackerfmt.FormatAcceptanceSummary(sum, revName) {
					c.say("%s", line)
				}
			}
		}
		c.say("approved %s %s in %s", wr.w.id, wr.hash, wr.w.where)
	}
	return writeIDs
}

// pushWorktreeBranchesBatch pushes the current branch once if it is pushable for any ticket in items.
func (c *command) pushWorktreeBranchesBatch(items []*work, errs map[string]error) {
	if !stateutil.Publishing(c.ctx, c.env.RepoRoot, c.env.Environ, c.env.Stderr) {
		for _, w := range items {
			errs[w.id] = w.notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
		}
		return
	}
	branch, _, _ := stateutil.TryGit(c.ctx, c.env, "symbolic-ref", "--short", "-q", "HEAD")
	if branch == "" {
		for _, w := range items {
			errs[w.id] = w.notYet("%s is on no branch, so there is nothing to push", w.top)
		}
		return
	}
	if layer, ok := guardutil.ParseLayer(branch); ok {
		if _, words, ok := stateutil.TryGit(c.ctx, c.env, "push", "-q", "origin", "HEAD:refs/heads/"+branch); !ok {
			for _, w := range items {
				errs[w.id] = w.notYet("git push origin %s failed: %s", branch, words)
			}
			return
		}
		noteLayerPush(c.ctx, c.env, "HEAD", branch)
		for _, w := range items {
			c.say("It lands with %s: pushed to %s, nothing to publish.", layer.Raft, branch)
			_ = w
		}
		return
	}
	_, _, known := stateutil.TryGit(c.ctx, c.env, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+branch)
	pushable := known
	if !pushable {
		for _, w := range items {
			if branch == "prep-"+w.item.Slug {
				pushable = true
				break
			}
		}
	}
	if !pushable {
		for _, w := range items {
			c.say("%s: approved in %s; %s is not on origin, so nothing is pushed: it counts when this design reaches origin/main", w.id, w.where, branch)
		}
		return
	}
	if _, words, ok := stateutil.TryGit(c.ctx, c.env, "push", "-q", "origin", "HEAD:refs/heads/"+branch); !ok {
		for _, w := range items {
			errs[w.id] = w.notYet("git push origin %s failed: %s", branch, words)
		}
		return
	}
	c.say("pushed %s: the approval counts when its pull request merges", branch)
}

// pushActiveLayersBatch groups active issues by their raft's top layer and pushes each layer once.
func (c *command) pushActiveLayersBatch(items []*work, errs map[string]error) {
	type layerEntry struct {
		w    *work
		raft string
		ref  string
		here bool
	}
	order := []string{}
	groups := make(map[string][]layerEntry)
	for _, w := range items {
		front, err := readFront(c.env.RepoRoot, w.item.Doc)
		if err != nil {
			errs[w.id] = err
			continue
		}
		raft := front["raft"]
		layers := guardutil.LayersOf(c.ctx, c.env.RepoRoot, c.env.Environ, raft)
		top, okTop := guardutil.OrderedTopLayer(c.ctx, c.env.RepoRoot, c.env.Environ, nil, raft, layers)
		if !okTop {
			errs[w.id] = stateutil.CLIFailf("%s is active in %s, which has no layer: nothing to push", w.id, raft)
			continue
		}
		name := top.Name
		ref := "refs/heads/" + name
		_, _, onHere := stateutil.TryGit(c.ctx, c.env, "rev-parse", "-q", "--verify", ref)
		if !onHere {
			ref = "refs/remotes/origin/" + name
		}
		approval, _, ok := stateutil.TryGit(c.ctx, c.env, "show", ref+":"+w.path)
		if !ok {
			errs[w.id] = stateutil.CLIFailf("%s has no approval on %s. Run zn approve %s first.", w.id, name, w.id)
			continue
		}
		if err := w.refuseReworked(stateutil.LastApprovalWhen(approval + "\n")); err != nil {
			errs[w.id] = err
			continue
		}
		if _, exists := groups[name]; !exists {
			order = append(order, name)
		}
		groups[name] = append(groups[name], layerEntry{w: w, raft: raft, ref: ref, here: onHere})
	}
	if len(order) == 0 {
		return
	}
	if !stateutil.Publishing(c.ctx, c.env.RepoRoot, c.env.Environ, c.env.Stderr) {
		for _, name := range order {
			for _, e := range groups[name] {
				errs[e.w.id] = e.w.notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
			}
		}
		return
	}
	for _, name := range order {
		entries := groups[name]
		var pushRef string
		for _, e := range entries {
			if e.here {
				pushRef = e.ref
				break
			}
		}
		if pushRef != "" {
			if _, words, ok := stateutil.TryGit(c.ctx, c.env, "push", "-q", "origin", pushRef+":refs/heads/"+name); !ok {
				for _, e := range entries {
					errs[e.w.id] = e.w.notYet("git push origin %s failed: %s", name, words)
				}
				continue
			}
			noteLayerPush(c.ctx, c.env, pushRef, name)
		}
		for _, e := range entries {
			c.say("It lands with %s: pushed to %s, nothing to publish.", e.raft, name)
		}
	}
}

// validateExplainerHTML validates html against hash and touched modules, warning on each problem.
func validateExplainerHTML(w *work, html, page, hash string, touched []string, hasPage bool) error {
	var problems []string
	if !hasPage {
		problems = []string{explainer.MissingProblem(page, hash)}
	} else {
		problems = explainer.Check(html, page, hash, touched)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			w.warn("%s", p)
		}
		return stateutil.CLIFailf("%s: the explainer page does not hold: %s", w.id, strings.Join(problems, "; "))
	}
	return nil
}

// prepareMainItem validates and renders one origin/main ticket's approval and provenance without writing to git.
// Explainer validation runs sequentially in the caller loop after runBounded so c.env.Stderr warnings never race.
func (c *command) prepareMainItem(id string, r *reader, main *Copy, who, mainBaseSHA string) (*mainBatchItem, error) {
	f, files, promoted, err := r.originFiles(id)
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s", id, err)
	}
	w := c.mainWork(id, f, mainPlace)
	doc := files[id+".md"]
	guessed := func() (string, error) {
		return stateutil.GuessedProblem(id, doc, id, func(other string) (string, bool) {
			if !store.IsIssueID(other) {
				return "", false
			}
			t := r.at(originMain)
			if t == nil {
				return "", false
			}
			of := t.folderOf(other)
			if of == nil {
				return "", false
			}
			text, ok, err := r.text(originMain, of.dir+"/"+query.GuessesFile)
			return text, ok && err == nil
		}), nil
	}
	openGap := func() (string, error) { return deliveryutil.DesignOpenFiles(files, doc), nil }
	hasCheck := func() bool { _, ok := files["check.sh"]; return ok }
	if err := approvable(id, doc, openGap, []func() (string, error){guessed}, hasCheck); err != nil {
		return nil, err
	}
	parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s", id, err)
	}
	if err := c.checkWantHash(id, query.HashContract(parts)); err != nil {
		return nil, err
	}
	var rows []query.ApprovalRow
	replaces := false
	if was, ok := files[query.ApprovalFile]; ok {
		if rows, err = query.ParseApproval(was); err != nil {
			rows, replaces = nil, true
		}
	}
	lastWhen := ""
	if len(rows) > 0 {
		lastWhen = rows[len(rows)-1].When
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return nil, err
	}
	latestRework := ""
	if len(entries) > 0 {
		latestRework = entries[len(entries)-1].When
		st := stateutil.EvalReworkState(entries, main.Ready, main.Hash, main.HasHash, main.DesignHash, main.HasDesignHash, "backlog", "", lastWhen)
		if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
			return nil, err
		}
	}
	newest, approvalText, err := nextApproval(id, rows, who, parts, latestRework)
	if err != nil {
		return nil, err
	}
	page := explainer.PagePath(f.dir)
	html, hasPage, err := r.text(originMain, page)
	if err != nil {
		return nil, err
	}
	touched := query.TouchedModules(doc)
	provWas, provOK, err := r.text(originMain, w.rec)
	if err != nil {
		return nil, err
	}
	minute := newest.When[:10] + " " + newest.When[11:16]
	detail := stampProfile(c.env.Environ, approvedDetail(newest.Hash))
	matched := &stateutil.ProvenanceRow{When: minute, Event: "approved", Actor: stateutil.ProvenanceHuman(who), Detail: detail}
	record, err := stateutil.RecordProvenance(provWas, provOK, id, "approved", matched.Actor, matched.Detail, minute)
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s", id, err)
	}
	return &mainBatchItem{
		id:          id,
		work:        w,
		newest:      newest,
		matched:     matched,
		approvalTxt: approvalText,
		recordTxt:   record,
		hash:        newest.Hash,
		replaces:    replaces,
		isNewMain:   true,
		doc:         doc,
		page:        page,
		html:        html,
		hasPage:     hasPage,
		touched:     touched,
		dir:         f.dir,
		promotedDir: f.promoted,
		mainBaseSHA: mainBaseSHA,
	}, nil
}

// preparePendingItem validates and loads one refs/zn/pending-approve/<id> item without writing to git.
func (c *command) preparePendingItem(id string, r *reader) (*mainBatchItem, error) {
	ref := pendingRef(id)
	f, files, promoted, err := r.originFiles(id)
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s", id, err)
	}
	w := c.mainWork(id, f, mainPlace)
	text, ok, err := r.text(ref, w.path)
	if err != nil || !ok {
		return nil, stateutil.CLIFailf("%s has no recorded approval to publish. Run zn approve %s.", id, id)
	}
	rows, err := query.ParseApproval(text)
	if err != nil || len(rows) == 0 {
		return nil, stateutil.CLIFailf("%s: %s in %s does not parse", id, w.path, ref)
	}
	newest := rows[len(rows)-1]
	if err := c.checkWantHash(id, newest.Hash); err != nil {
		return nil, err
	}
	var matched *stateutil.ProvenanceRow
	if prov, ok, _ := r.text(ref, w.rec); ok {
		if list, err := stateutil.ParseProvenance(prov); err == nil {
			actor, detail := stateutil.ProvenanceHuman(newest.Who), approvedDetail(newest.Hash)
			for i := len(list) - 1; i >= 0; i-- {
				if list[i].Event == "approved" && list[i].Actor == actor && approvedDetailMatches(list[i].Detail, detail) {
					row := list[i]
					matched = &row
					break
				}
			}
		}
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return nil, err
	}
	if len(entries) > 0 {
		designHash, hasDesignHash := "", false
		if dParts, derr := query.DesignReworkPartsOf(id, files, promoted); derr == nil {
			designHash, hasDesignHash = query.HashContract(dParts), true
		}
		st := stateutil.EvalReworkState(entries, true, newest.Hash, true, designHash, hasDesignHash, "backlog", "", newest.When)
		if st.Open {
			return nil, stateutil.CLIFailf("%s: rework W%d (%s) is still open", id, st.OpenEntry.N, st.OpenEntry.Stage)
		}
		if st.HasSince {
			return nil, stateutil.CLIFailf("%s: reworked since approval (W%d). Run zn approve %s again.", id, st.Since, id)
		}
	}
	return &mainBatchItem{
		id:        id,
		work:      w,
		newest:    newest,
		matched:   matched,
		hash:      newest.Hash,
		isPending: true,
	}, nil
}

// mainContractHashFromSnap recomputes an origin/main item's contract hash from a publish.Snapshot
// without performing any additional git fetch, and reports whether the document bytes themselves changed.
// Note: publish.Snapshot.Paths only lists tracker roots (never tests/acceptance/), so promoted specs
// are read from r at snap.Base when it.promotedDir is set.
func mainContractHashFromSnap(snap publish.Snapshot, r *reader, it *mainBatchItem) (hash string, ok bool, docChanged bool, err error) {
	reFiles := map[string]string{}
	rePromoted := map[string]string{}
	docPath := it.dir + "/" + it.id + ".md"
	doc, exists, err := snap.Read(docPath)
	if err != nil {
		return "", false, false, err
	}
	if !exists {
		return "", false, true, nil
	}
	docChanged = doc != it.doc
	reFiles[it.id+".md"] = doc
	if ck, exists, rerr := snap.Read(it.dir + "/check.sh"); rerr != nil {
		return "", false, false, rerr
	} else if exists {
		reFiles["check.sh"] = ck
	}
	if g, exists, rerr := snap.Read(it.dir + "/" + query.GuessesFile); rerr != nil {
		return "", false, false, rerr
	} else if exists {
		reFiles[query.GuessesFile] = g
	}
	accPrefix := it.dir + "/acceptance/"
	for _, p := range snap.Paths {
		if rel, matched := strings.CutPrefix(p, accPrefix); matched {
			txt, exists, rerr := snap.Read(p)
			if rerr != nil {
				return "", false, false, rerr
			}
			if exists {
				reFiles["acceptance/"+rel] = txt
			}
		}
	}
	if it.promotedDir != "" && r != nil {
		if _, _, promoted, ferr := r.refFiles(snap.Base, it.id); ferr != nil {
			return "", false, false, ferr
		} else {
			rePromoted = promoted
		}
	}
	reParts, err := query.BuildContract(reFiles[it.id+".md"], reFiles["check.sh"], deliveryutil.ReadyCheckSpecs(reFiles, rePromoted), reFiles[query.GuessesFile])
	if err != nil {
		return "", true, docChanged, err
	}
	return query.HashContract(reParts), true, docChanged, nil
}

// publishMainBatch publishes all eligible origin/main tickets in one atomic stateutil.PublishCommit call,
// validating each ticket individually via ApprovedPublishProblem and a fresh per-attempt besidePair map.
func (c *command) publishMainBatch(items []*mainBatchItem, r *reader, errs map[string]error) {
	ready := slices.Clone(items)
	if len(ready) == 0 {
		return
	}
	if !stateutil.Publishing(c.ctx, c.env.RepoRoot, c.env.Environ, c.env.Stderr) {
		for _, it := range ready {
			if it.isNewMain {
				if it.replaces {
					c.say("%s: origin/main's %s does not parse: this approval replaces it", it.id, it.work.path)
				}
				c.say("%s: approving in %s", it.id, originMain)
				stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: it.id})
				c.say("approved %s %s on origin/main's design", it.id, it.hash)
			} else if it.isPending {
				c.say("%s: publishing from %s", it.id, pendingRef(it.id))
			}
			why := it.work.notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
			if it.isNewMain {
				errs[it.id] = c.keepPending(it.work, it.approvalTxt, it.recordTxt, why)
			} else {
				errs[it.id] = why
			}
		}
		return
	}
	if err := stateutil.RefuseStale(c.ctx, c.env.RepoRoot, c.env.Environ, true); err != nil {
		for _, it := range ready {
			if it.isNewMain {
				if it.replaces {
					c.say("%s: origin/main's %s does not parse: this approval replaces it", it.id, it.work.path)
				}
				c.say("%s: approving in %s", it.id, originMain)
				stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: it.id})
				c.say("approved %s %s on origin/main's design", it.id, it.hash)
			} else if it.isPending {
				c.say("%s: publishing from %s", it.id, pendingRef(it.id))
			}
			why := it.work.notYet("%s", err)
			if it.isNewMain {
				errs[it.id] = c.keepPending(it.work, it.approvalTxt, it.recordTxt, why)
			} else {
				errs[it.id] = why
			}
		}
		return
	}

	var beside map[string]besidePair
	var writeIDs []string
	var drifted map[string]error
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		beside = make(map[string]besidePair, len(ready))
		drifted = make(map[string]error)
		writeIDs = nil
		var changes []publish.Change
		for _, it := range ready {
			if it.isNewMain && it.mainBaseSHA != "" && snap.Base != it.mainBaseSHA {
				reHash, ok, docChanged, herr := mainContractHashFromSnap(snap, r, it)
				if herr != nil {
					return nil, herr
				}
				if !ok || reHash != it.hash || docChanged {
					drifted[it.id] = stateutil.CLIFailf("%s: the contract changed while the page was open (was %.12s, now %.12s): nothing recorded", it.id, it.hash, reHash)
					continue
				}
			}
			was, ok, err := snap.Read(it.work.path)
			if err != nil {
				return nil, err
			}
			if lastIs(was, it.newest) {
				continue
			}
			rows, err := query.ParseApproval(was)
			if err != nil {
				rows = nil
			}
			text, err := query.RenderApproval(append(rows, it.newest))
			if err != nil {
				return nil, err
			}
			waiting := false
			docPath := strings.TrimSuffix(it.work.path, query.ApprovalFile) + it.id + ".md"
			if docText, hasDoc, derr := snap.Read(docPath); derr == nil && hasDoc {
				waiting = cli.LenientFront(docText)["waits"] == "approval"
			}
			beside[it.id] = besidePair{was: was, hasWas: ok, now: text, waiting: waiting}
			changes = append(changes, publish.Change{Path: it.work.path, Content: text})
			writeIDs = append(writeIDs, it.id)
			if it.matched == nil {
				continue
			}
			recWas, recOK, err := snap.Read(it.work.rec)
			if err != nil {
				return nil, err
			}
			rec, err := stateutil.RecordProvenance(recWas, recOK, it.id, "approved", it.matched.Actor, it.matched.Detail, it.matched.When)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", it.work.rec, err)
			}
			changes = append(changes, publish.Change{Path: it.work.rec, Content: rec})
		}
		return changes, nil
	}
	guard := stateutil.GuardOptions(nil)
	guard.ValidateProvenance = func(_, id, existing string, hasExisting bool, content string, active bool) error {
		b, ok := beside[id]
		if (active && (!ok || !b.waiting)) || !ok || b.now == "" {
			return errors.New("an approved row is published only for a backlog issue, beside its approval.md")
		}
		return ApprovedPublishProblem(existing, hasExisting, content, id, b.was, b.hasWas, b.now)
	}
	message := func() string { return formatApproveMessage(writeIDs) }
	if _, err := stateutil.PublishCommit(c.ctx, c.env, build, message, publish.Options{Guard: guard, Env: c.env.Environ}); err != nil {
		for _, it := range ready {
			if derr, isDrifted := drifted[it.id]; isDrifted {
				errs[it.id] = derr
				continue
			}
			if it.isNewMain {
				if it.replaces {
					c.say("%s: origin/main's %s does not parse: this approval replaces it", it.id, it.work.path)
				}
				c.say("%s: approving in %s", it.id, originMain)
				stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: it.id})
				c.say("approved %s %s on origin/main's design", it.id, it.hash)
			} else if it.isPending {
				c.say("%s: publishing from %s", it.id, pendingRef(it.id))
			}
			why := it.work.notYet("%s", err)
			if it.isNewMain {
				errs[it.id] = c.keepPending(it.work, it.approvalTxt, it.recordTxt, why)
			} else {
				errs[it.id] = why
			}
		}
		return
	}
	for _, it := range ready {
		if derr, isDrifted := drifted[it.id]; isDrifted {
			errs[it.id] = derr
			continue
		}
		if it.isNewMain {
			if _, ok := r.git("rev-parse", "-q", "--verify", pendingRef(it.id)); ok {
				if _, words, ok := stateutil.TryGit(c.ctx, c.env, "update-ref", "-d", pendingRef(it.id)); !ok {
					c.warn("%s: %s could not be removed (%s); it is no longer needed", it.id, pendingRef(it.id), words)
				}
			}
			if it.replaces {
				c.say("%s: origin/main's %s does not parse: this approval replaces it", it.id, it.work.path)
			}
			c.say("%s: approving in %s", it.id, originMain)
			stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: it.id})
			c.say("approved %s %s on origin/main's design", it.id, it.hash)
		} else if it.isPending {
			ref := pendingRef(it.id)
			c.say("%s: publishing from %s", it.id, ref)
			if _, words, ok := stateutil.TryGit(c.ctx, c.env, "update-ref", "-d", ref); !ok {
				c.warn("%s: %s could not be removed (%s); it is no longer needed", it.id, ref, words)
			}
		}
		c.say("published %s to origin/main: it counts now", it.id)
	}
	if len(writeIDs) > 0 {
		c.afterPublish(strings.Join(writeIDs, ", "))
	}
}

type originLayerWrite struct {
	plan         approvePlan
	work         *work
	hash         string
	raft         string
	approvalPath string
	approvalText string
	provPath     string
	provText     string
	accSummary   []string
	page         string
	html         string
	hasPage      bool
	touched      []string
	rows         []query.ApprovalRow
	latestRework string
	parts        map[string]string
}

type originLayerBatchState struct {
	layerName      string
	layer          guardutil.Layer
	who            string
	initialBaseSHA string
	mainSHA        string
	writes         []originLayerWrite
	confirmed      []originLayerWrite
}

// prepareOriginLayerBatch fetches origin/<layerName> once, validates all candidate tickets without prompting
// (including explainer.html when confirm is true), and reads each ticket's explainer.html from baseSHA.
func (c *command) prepareOriginLayerBatch(plans []approvePlan, r *reader, layerName, who string, confirm bool, errs map[string]error) *originLayerBatchState {
	if len(plans) == 0 {
		return nil
	}
	layer, ok := guardutil.ParseLayer(layerName)
	if !ok {
		for _, p := range plans {
			errs[p.id] = stateutil.CLIFailf("%s: %s is not a valid layer branch", p.id, layerName)
		}
		return nil
	}
	if !stateutil.Publishing(c.ctx, c.env.RepoRoot, c.env.Environ, c.env.Stderr) {
		for _, p := range plans {
			errs[p.id] = stateutil.CLIFailf("%s: cannot approve on origin/%s: publishing is off (PICKMAN_PUBLISH=0, or inside a check)", p.id, layerName)
		}
		return nil
	}
	if _, words, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "refs/heads/"+layerName+":refs/remotes/origin/"+layerName); !ok {
		rem := stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words)
		for _, p := range plans {
			errs[p.id] = stateutil.CLIFailf("%s: origin/%s could not be fetched: %s", p.id, layerName, rem)
		}
		return nil
	}
	baseSHA, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", "refs/remotes/origin/"+layerName+"^{commit}")
	if err != nil {
		for _, p := range plans {
			errs[p.id] = stateutil.CLIFailf("%s: %s", p.id, err)
		}
		return nil
	}
	mainSHA, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", originMain+"^{commit}")
	if err != nil {
		for _, p := range plans {
			errs[p.id] = stateutil.CLIFailf("%s: %s", p.id, err)
		}
		return nil
	}
	st := &originLayerBatchState{
		layerName:      layerName,
		layer:          layer,
		who:            who,
		initialBaseSHA: baseSHA,
		mainSHA:        mainSHA,
	}
	for _, p := range plans {
		id := p.id
		f, files, promoted, err := r.refFiles(baseSHA, id)
		if err != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", id, err)
			continue
		}
		doc := files[id+".md"]
		raft := cli.LenientFront(doc)["raft"]
		if !strings.Contains(f.dir, "/issues/active/") || raft != layer.Raft || !r.raftActiveOnMainAt(mainSHA, raft) {
			errs[id] = stateutil.CLIFailf("%s: %s is not active on origin/main: refusing to approve on origin/%s", id, layer.Raft, layerName)
			continue
		}
		root := ""
		if t := r.at(baseSHA); t != nil {
			root = rootOfDir(f.dir, t.reg.Roots())
		}
		w := c.originLayerWork(id, f, layerName, root)
		if rawGuesses, ok := files[query.GuessesFile]; ok {
			if _, err := query.ParseGuesses(rawGuesses); err != nil {
				errs[id] = stateutil.CLIFailf("%s: %s/%s: %s", id, f.dir, query.GuessesFile, err)
				continue
			}
		}
		parts, err := query.BuildContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
		if err != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", id, err)
			continue
		}
		hash := query.HashContract(parts)
		if err := c.checkWantHash(id, hash); err != nil {
			errs[id] = err
			continue
		}
		var rows []query.ApprovalRow
		if was, ok := files[query.ApprovalFile]; ok {
			rows, err = query.ParseApproval(was)
			if err != nil {
				errs[id] = stateutil.CLIFailf("%s: %s does not parse: %s", id, w.path, err)
				continue
			}
		}
		lastWhen := ""
		if len(rows) > 0 {
			lastWhen = rows[len(rows)-1].When
		}
		entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, mainSHA)
		if err != nil {
			errs[id] = err
			continue
		}
		latestRework := ""
		reworkedSince := false
		if len(entries) > 0 {
			latestRework = entries[len(entries)-1].When
			layerState, patch, _, lerr := guardutil.LayerReworkState(c.ctx, c.env.RepoRoot, c.env.Environ, raft, id, map[int]string{layer.Position: baseSHA})
			if lerr != nil {
				errs[id] = lerr
				continue
			}
			designHash, hasDesignHash := "", false
			if dParts, derr := query.BuildDesignReworkContract(doc, files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile]); derr == nil {
				designHash, hasDesignHash = query.HashContract(dParts), true
			}
			stRework := stateutil.EvalReworkState(entries, cli.LenientFront(doc)["design"] == "ready", hash, true, designHash, hasDesignHash, layerState, patch, lastWhen)
			if err := w.refuseOpenRework(stRework, ": finish the rework before approving"); err != nil {
				errs[id] = err
				continue
			}
			reworkedSince = stRework.HasSince
		}
		needsPostCode := false
		var accSummary []string
		var postApprovalEdits []string
		tr, terr := store.OpenTracker(c.env.RepoRoot)
		if terr != nil {
			errs[id] = stateutil.CLIFailf("%s: acceptance check failed: %s", id, terr)
			continue
		}
		if r.isBuiltLayerRef(raft, id) && r.collapsedRaftMode(tr, raft, id, doc) == "both" {
			provTxt, _, _ := r.text(baseSHA, w.rec)
			needsPostCode = !trackerfmt.HasPostCodeApproval(provTxt, hash)
		}
		sum, revName, aerr := query.CollectAcceptanceSummary(c.ctx, c.env.RepoRoot, c.env.Environ, tr, w.item, "", baseSHA, 0)
		if aerr != nil {
			errs[id] = stateutil.CLIFailf("%s: acceptance check failed: %s", id, aerr)
			continue
		}
		accSummary = trackerfmt.FormatAcceptanceSummary(sum, revName)
		for _, rep := range sum.Reports {
			if rep.NeedsReapproval {
				postApprovalEdits = append(postApprovalEdits, rep.Change.RelPath)
			}
		}
		if len(rows) > 0 && len(query.ChangedParts(rows[len(rows)-1], parts)) == 0 && !reworkedSince && !needsPostCode && len(postApprovalEdits) == 0 {
			for _, line := range accSummary {
				c.say("%s", line)
			}
			c.say("%s is already approved on origin/%s", id, layerName)
			continue
		}
		guessed := func() (string, error) {
			return stateutil.GuessedProblem(id, doc, id, func(other string) (string, bool) {
				if !store.IsIssueID(other) {
					return "", false
				}
				for _, rev := range []string{baseSHA, mainSHA} {
					t := r.at(rev)
					if t == nil {
						continue
					}
					of := t.folderOf(other)
					if of == nil {
						continue
					}
					text, ok, err := r.text(rev, of.dir+"/"+query.GuessesFile)
					if ok && err == nil {
						return text, true
					}
				}
				return "", false
			}), nil
		}
		kept := func() (string, error) {
			t := r.at(mainSHA)
			if t == nil {
				return "", nil
			}
			layerGuesses, hasLayerGuesses := files[query.GuessesFile]
			for _, root := range t.reg.Roots() {
				for _, s := range []store.State{store.StateBacklog, store.StateActive, store.StateDone} {
					at := store.DirFor(store.KindIssue, s, id, root) + "/" + query.GuessesFile
					mainGuesses, ok, err := r.text(mainSHA, at)
					if err != nil {
						return "", err
					}
					if ok {
						if prob := deliveryutil.GuessesDroppedProblem(id, mainGuesses, layerGuesses, hasLayerGuesses); prob != "" {
							return prob, nil
						}
					}
				}
			}
			return "", nil
		}
		openGap := func() (string, error) { return deliveryutil.DesignOpenFiles(files, doc), nil }
		hasCheck := func() bool { _, ok := files["check.sh"]; return ok }
		if err := approvable(id, doc, openGap, []func() (string, error){guessed, kept}, hasCheck); err != nil {
			errs[id] = err
			continue
		}
		newest, approvalText, err := nextApproval(id, rows, who, parts, latestRework)
		if err != nil {
			errs[id] = err
			continue
		}
		provWas, provOK, err := r.text(baseSHA, w.rec)
		if err != nil {
			errs[id] = err
			continue
		}
		page := explainer.PagePath(f.dir)
		html, hasPage, err := r.text(baseSHA, page)
		if err != nil {
			errs[id] = err
			continue
		}
		touched := query.TouchedModules(doc)
		if confirm {
			if err := validateExplainerHTML(w, html, page, newest.Hash, touched, hasPage); err != nil {
				errs[id] = err
				continue
			}
		}
		minute := newest.When[:10] + " " + newest.When[11:16]
		detail := approvedDetail(newest.Hash)
		if r.isBuiltLayerRef(layer.Raft, id) {
			detail = approvedDetailFor(newest.Hash, true)
		}
		detail = stampProfile(c.env.Environ, detail)
		matched := &stateutil.ProvenanceRow{When: minute, Event: "approved", Actor: stateutil.ProvenanceHuman(who), Detail: detail}
		record, err := stateutil.RecordProvenance(provWas, provOK, id, "approved", matched.Actor, matched.Detail, minute)
		if err != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", id, err)
			continue
		}
		st.writes = append(st.writes, originLayerWrite{
			plan:         p,
			work:         w,
			hash:         newest.Hash,
			raft:         raft,
			approvalPath: w.path,
			approvalText: approvalText,
			provPath:     w.rec,
			provText:     record,
			accSummary:   accSummary,
			page:         page,
			html:         html,
			hasPage:      hasPage,
			touched:      touched,
			rows:         rows,
			latestRework: latestRework,
			parts:        parts,
		})
	}
	return st
}

// approveOriginLayerBatch prepares and commits approvals on origin/<layerName> without interactive explainer prompts.
// Interactive multi-ID batch approval calls prepareOriginLayerBatch, confirms sequentially in input order, then calls commitOriginLayerBatch.
func (c *command) approveOriginLayerBatch(plans []approvePlan, r *reader, layerName, who string, errs map[string]error) {
	st := c.prepareOriginLayerBatch(plans, r, layerName, who, false, errs)
	if st == nil {
		return
	}
	st.confirmed = slices.Clone(st.writes)
	c.commitOriginLayerBatch(st, r, false, errs)
}

// refreshOriginLayerWrites re-reads each ticket in remaining at baseSHA, fails closed on any git/parse/build error,
// verifies contract hash and sequestered files against initialHashes and st.initialBaseSHA, and regenerates
// approvalText and provText from baseSHA so concurrent non-contract rows are never overwritten.
func (c *command) refreshOriginLayerWrites(st *originLayerBatchState, r *reader, remaining []originLayerWrite, initialHashes map[string]string, baseSHA, verb string, errs map[string]error) []originLayerWrite {
	var refreshed []originLayerWrite
	for _, wr := range remaining {
		id := wr.plan.id
		f, reFiles, rePromoted, ferr := r.refFiles(baseSHA, id)
		if ferr != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", id, ferr)
			continue
		}
		reParts, perr := query.BuildContract(reFiles[id+".md"], reFiles["check.sh"], deliveryutil.ReadyCheckSpecs(reFiles, rePromoted), reFiles[query.GuessesFile])
		if perr != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", id, perr)
			continue
		}
		reHash := query.HashContract(reParts)
		if reHash != initialHashes[id] {
			if verb == "while the page was open" {
				errs[id] = stateutil.CLIFailf("%s: the contract changed %s (was %.12s, now %.12s): nothing recorded", id, verb, initialHashes[id], reHash)
			} else {
				errs[id] = stateutil.CLIFailf("%s: origin/%s moved and its contract changed (was %.12s, now %.12s): re-run zn approve %s", id, st.layerName, initialHashes[id], reHash, id)
			}
			continue
		}
		if baseSHA != st.initialBaseSHA {
			if err := checkSequesteredUnchanged(c.ctx, c.env, id, st.initialBaseSHA, baseSHA, verb); err != nil {
				errs[id] = err
				continue
			}
		}
		var rows []query.ApprovalRow
		if was, ok := reFiles[query.ApprovalFile]; ok {
			var err error
			rows, err = query.ParseApproval(was)
			if err != nil {
				errs[id] = stateutil.CLIFailf("%s: %s/%s does not parse: %s", id, f.dir, query.ApprovalFile, err)
				continue
			}
		}
		newest, approvalText, nerr := nextApproval(id, rows, st.who, reParts, wr.latestRework)
		if nerr != nil {
			errs[id] = nerr
			continue
		}
		provWas, provOK, perr := r.text(baseSHA, wr.provPath)
		if perr != nil {
			errs[id] = perr
			continue
		}
		minute := newest.When[:10] + " " + newest.When[11:16]
		detail := approvedDetail(newest.Hash)
		if r.isBuiltLayerRef(st.layer.Raft, id) {
			detail = approvedDetailFor(newest.Hash, true)
		}
		detail = stampProfile(c.env.Environ, detail)
		matched := &stateutil.ProvenanceRow{When: minute, Event: "approved", Actor: stateutil.ProvenanceHuman(st.who), Detail: detail}
		record, rerr := stateutil.RecordProvenance(provWas, provOK, id, "approved", matched.Actor, matched.Detail, minute)
		if rerr != nil {
			errs[id] = stateutil.CLIFailf("%s: %s", id, rerr)
			continue
		}
		wr.hash = newest.Hash
		wr.approvalText = approvalText
		wr.provText = record
		refreshed = append(refreshed, wr)
	}
	return refreshed
}

// commitOriginLayerBatch performs one TOCTOU re-fetch (when confirm is true), then builds one plumbing commit
// and pushes non-forced to origin/<layerName>, retrying non-fast-forward rejections without re-prompting.
func (c *command) commitOriginLayerBatch(st *originLayerBatchState, r *reader, confirm bool, errs map[string]error) {
	if st == nil || len(st.confirmed) == 0 {
		return
	}
	layerName := st.layerName
	layer := st.layer
	remaining := slices.Clone(st.confirmed)
	initialBaseSHA := st.initialBaseSHA
	baseSHA := st.initialBaseSHA
	initialHashes := make(map[string]string, len(remaining))
	for _, wr := range remaining {
		initialHashes[wr.plan.id] = wr.hash
	}

	if confirm {
		if _, _, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "refs/heads/"+layerName+":refs/remotes/origin/"+layerName); ok {
			if reSHA, rerr := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", "refs/remotes/origin/"+layerName+"^{commit}"); rerr == nil && reSHA != initialBaseSHA {
				remaining = c.refreshOriginLayerWrites(st, r, remaining, initialHashes, reSHA, "while the page was open", errs)
				baseSHA = reSHA
			}
		}
		if len(remaining) == 0 {
			return
		}
	}

	for attempt := 1; attempt <= originLayerMaxTries && len(remaining) > 0; attempt++ {
		if attempt > 1 {
			if _, words, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "refs/heads/"+layerName+":refs/remotes/origin/"+layerName); !ok {
				rem := stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words)
				for _, wr := range remaining {
					errs[wr.plan.id] = stateutil.CLIFailf("%s: origin/%s could not be fetched: %s", wr.plan.id, layerName, rem)
				}
				return
			}
			if _, words, ok := stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin", "main"); !ok {
				rem := stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words)
				for _, wr := range remaining {
					errs[wr.plan.id] = stateutil.CLIFailf("%s: origin/main could not be fetched on retry: %s", wr.plan.id, rem)
				}
				return
			}
			if err := c.originStillTopLayer(remaining[0].plan.id, layer.Raft, layerName); err != nil {
				for _, wr := range remaining {
					errs[wr.plan.id] = err
				}
				return
			}
			var err error
			baseSHA, err = stateutil.MustGit(c.ctx, c.env, "rev-parse", "--verify", "refs/remotes/origin/"+layerName+"^{commit}")
			if err != nil {
				for _, wr := range remaining {
					errs[wr.plan.id] = stateutil.CLIFailf("%s: %s", wr.plan.id, err)
				}
				return
			}
			remaining = c.refreshOriginLayerWrites(st, r, remaining, initialHashes, baseSHA, "on retry", errs)
			if len(remaining) == 0 {
				return
			}
		}

		changes := make([]gitx.TreeChange, 0, len(remaining)*2)
		writeIDs := make([]string, 0, len(remaining))
		for _, wr := range remaining {
			changes = append(changes,
				gitx.TreeChange{Path: wr.approvalPath, Content: []byte(wr.approvalText), Mode: "100644"},
				gitx.TreeChange{Path: wr.provPath, Content: []byte(wr.provText), Mode: "100644"},
			)
			writeIDs = append(writeIDs, wr.plan.id)
		}
		candidate, err := gitx.PlumbingCommit(c.ctx, c.env.RepoRoot, changes, gitx.CommitOptions{
			Parent:  baseSHA,
			Message: formatApproveMessage(writeIDs),
			Env:     c.env.Environ,
		})
		if err != nil {
			for _, wr := range remaining {
				errs[wr.plan.id] = stateutil.CLIFailf("%s: could not build approval commit for origin/%s: %s", wr.plan.id, layerName, err)
			}
			return
		}
		if _, words, ok := stateutil.TryGit(c.ctx, c.env, "push", "-q", "origin", candidate+":refs/heads/"+layerName); ok {
			if tracking, _, tok := stateutil.TryGit(c.ctx, c.env, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+layerName); !tok || tracking != candidate {
				if uerr := gitx.UpdateRefEnv(c.ctx, c.env.RepoRoot, c.env.Environ, "refs/remotes/origin/"+layerName, candidate, baseSHA); uerr != nil {
					c.warn("%s: origin/%s tracking ref was not updated: %v", strings.Join(writeIDs, ", "), layerName, uerr)
				}
			}
			for _, wr := range remaining {
				stateutil.LiveEmit(c.ctx, c.env, "approved", stateutil.LiveFields{Unit: wr.plan.id, Raft: wr.raft})
				if !confirm {
					for _, line := range wr.accSummary {
						c.say("%s", line)
					}
				}
				c.say("approved %s %s on origin/%s", wr.plan.id, wr.hash, layerName)
				c.say("It lands with %s: pushed to origin/%s, nothing to publish.", wr.raft, layerName)
			}
			deliveryutil.NotePushed(c.ctx, c.env, layerName, candidate)
			return
		} else if !isNonFastForward(words) {
			rem := stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words)
			for _, wr := range remaining {
				errs[wr.plan.id] = stateutil.CLIFailf("%s: failed to push approval to origin/%s: %s", wr.plan.id, layerName, rem)
			}
			return
		} else if attempt == originLayerMaxTries {
			rem := stateutil.RemoteWords(c.ctx, c.env.RepoRoot, c.env.Environ, words)
			for _, wr := range remaining {
				errs[wr.plan.id] = stateutil.CLIFailf("%s: push to origin/%s rejected as non-fast-forward after %d tries: %s", wr.plan.id, layerName, originLayerMaxTries, rem)
			}
			return
		}
	}
}

// classifyWorktreePublish partitions recorded/publish-only worktree tickets into origin/main
// publishes, non-main branch pushes, and active raft layer pushes (shared by batch and hereBatch).
func (c *command) classifyWorktreePublish(ids []string, top string, tr *store.Tracker, r *reader, errs map[string]error) (mainItems []*mainBatchItem, branchPush []*work, activePush []*work) {
	for _, id := range ids {
		w, werr := c.openWith(id, top, tr)
		if werr != nil {
			errs[id] = werr
			continue
		}
		if w.item.State == store.StateActive {
			activePush = append(activePush, w)
			continue
		}
		local, lerr := optionalFile(w.abs(w.path))
		if lerr != nil {
			errs[id] = lerr
			continue
		}
		if local == nil {
			errs[id] = stateutil.CLIFailf("%s has no approval in %s. Run zn approve %s first.", w.id, w.where, w.id)
			continue
		}
		doc, ok, derr := r.text(originMain, w.item.Doc)
		if derr != nil {
			errs[id] = derr
			continue
		}
		if !ok || cli.LenientFront(doc)["design"] != "ready" {
			branchPush = append(branchPush, w)
			continue
		}
		parts, perr := w.partsOnMain()
		if perr != nil {
			errs[id] = perr
			continue
		}
		if deliveryutil.ApprovalReasonOf(w.id, w.path, parts, *local, true, true) != "" {
			if mine := deliveryutil.ApprovalRefusal(w.env.RepoRoot, w.tracker.Registry, w.item, true); mine != "" {
				errs[id] = stateutil.CLIFail(mine)
				continue
			}
			branchPush = append(branchPush, w)
			continue
		}
		rows, perr := query.ParseApproval(*local)
		if perr != nil {
			errs[id] = stateutil.CLIFailf("%s: %s does not parse: %s", w.id, w.path, perr)
			continue
		}
		newest := rows[len(rows)-1]
		if err := c.checkWantHash(id, newest.Hash); err != nil {
			errs[id] = err
			continue
		}
		onMain, _, merr := r.text(originMain, w.path)
		if merr != nil {
			errs[id] = merr
			continue
		}
		if lastIs(onMain, newest) {
			c.say("%s is already approved on origin/main", w.id)
			continue
		}
		if err := w.refuseReworked(newest.When); err != nil {
			errs[id] = err
			continue
		}
		matched, merr := w.approvedRow(newest)
		if merr != nil {
			errs[id] = merr
			continue
		}
		mainItems = append(mainItems, &mainBatchItem{id: w.id, work: w, newest: newest, matched: matched})
	}
	return mainItems, branchPush, activePush
}
