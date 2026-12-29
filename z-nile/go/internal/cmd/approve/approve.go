package approve

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	"znile/internal/cmd/deliveryutil"
	"znile/internal/cmd/explain"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/explainer"
	"znile/internal/fsx"
	"znile/internal/publish"
	"znile/internal/store"
	"znile/internal/trackerfmt"
	"znile/internal/workprofile"
)

const (
	usageSingle    = "usage: approve <issue-id> [--check|--publish|--dry-run]"
	provenanceFile = "provenance.md"
	scratchPlace   = "a worktree of origin/main"
)

var scratchRe = regexp.MustCompile(`/\.worktree/\.approve-[^/]+$`)

// ApprovedPublishProblem is why an `approved` row may not be published beside its approval.md, nil when it may: exactly one such row is
// appended for an issue, and it names the person and the design of the one approval row appended with it. An approval.md that did not
// parse on origin/main is replaced by one row.
func ApprovedPublishProblem(oldProv string, hasOldProv bool, newProv, id, oldApproval string, hasOldApproval bool, newApproval string) error {
	if !store.IsIssueID(id) {
		return fmt.Errorf("%s is not an issue: only an issue is approved", id)
	}
	if reason := stateutil.ProvenancePublishProblem(oldProv, hasOldProv, newProv, id, []string{"approved"}); reason != "" {
		return errors.New(reason)
	}
	rows, err := stateutil.ParseProvenance(newProv)
	if err != nil {
		return err
	}
	before := 0
	if hasOldProv {
		old, err := stateutil.ParseProvenance(oldProv)
		if err != nil {
			return err
		}
		before = len(old)
	}
	if len(rows)-before != 1 {
		return errors.New("an approved publish appends exactly one approved row")
	}
	now, err := query.ParseApproval(newApproval)
	if err != nil {
		return fmt.Errorf("approval.md does not parse: %w", err)
	}
	var was []query.ApprovalRow
	if hasOldApproval {
		if parsed, err := query.ParseApproval(oldApproval); err == nil {
			was = parsed
		}
	}
	if len(now)-len(was) != 1 {
		if len(was) > 0 {
			return errors.New("approval.md must append exactly one row beside provenance.md")
		}
		return errors.New("approval.md must hold exactly one row when adding or replacing approval.md beside provenance.md")
	}
	for n, r := range was {
		if !sameApproval(r, now[n]) {
			return fmt.Errorf("approval.md row %d differs from origin/main: rows are only appended", n+1)
		}
	}
	row, newest := rows[len(rows)-1], now[len(now)-1]
	if actor := stateutil.ProvenanceHuman(newest.Who); row.Actor != actor || !stateutil.IsLiveActor(row.Actor) {
		return fmt.Errorf("the approved row's actor (%s) does not match %s in approval.md", row.Actor, actor)
	}
	if detail := approvedDetail(newest.Hash); !approvedDetailMatches(row.Detail, detail) {
		return fmt.Errorf("the approved row's detail (%s) does not match %s in approval.md", row.Detail, detail)
	}
	return nil
}

func approvedDetailMatches(got, want string) bool {
	if got == want {
		return true
	}
	if prof, ok := strings.CutPrefix(got, want+"; profile="); ok {
		return workprofile.ValidName(prof)
	}
	return false
}

func stampProfile(env []string, detail string) string {
	profile, _ := workprofile.RawFromEnv(env)
	return workprofile.StampProvenanceDetail(detail, profile)
}

func sameApproval(a, b query.ApprovalRow) bool {
	return a.When == b.When && a.Who == b.Who && a.Hash == b.Hash
}

func approvedDetail(hash string) string { return fmt.Sprintf("design=%.12s", hash) }

func approvedDetailFor(hash string, built bool) string {
	if built {
		return trackerfmt.PostCodeApprovedDetail(hash)
	}
	return approvedDetail(hash)
}

// single is the form with one or more issue ids: record their approval where their design is and make it count, or say what is so.
func (c *command) single(pos []string, opts map[string][]string) (int, error) {
	usage := usageSingle
	if len(pos) > 1 {
		usage = usageBatch
	}
	if k := unknown(opts, "--check", "--publish", "--dry-run"); k != "" {
		return 0, stateutil.CLIFailf("%s (unknown option %s)", usage, k)
	}
	modes := 0
	for _, f := range []string{"--check", "--publish", "--dry-run"} {
		if has(opts, f) {
			modes++
		}
	}
	if len(pos) == 0 || modes > 1 {
		return 0, stateutil.CLIFail(usage)
	}
	if has(opts, "--dry-run") {
		for _, arg := range pos {
			if !store.IsIssueID(arg) {
				return 0, stateutil.CLIFailf("approve: %s is not an issue id", arg)
			}
		}
		return c.dryRun(dedupeIDs(pos))
	}
	if len(pos) > 1 {
		for _, arg := range pos {
			if !store.IsIssueID(arg) {
				return 0, stateutil.CLIFailf("approve: %s is not an issue id", arg)
			}
		}
		ids := dedupeIDs(pos)
		if len(ids) > 1 {
			if has(opts, "--check") {
				return c.checkBatch(ids)
			}
			return c.batch(ids, has(opts, "--publish"))
		}
		pos = ids
	}
	id := pos[0]
	if has(opts, "--check") {
		return 0, c.check(id)
	}
	if err := c.refuseAgent(id, "zn approve "+id); err != nil {
		return 0, err
	}
	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	publishOnly := has(opts, "--publish")
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) && cli.EnvLookup(c.env.Environ, "ZN_APPROVE_IN") != top {
		return c.place(id, top, publishOnly)
	}
	return c.here(id, top, publishOnly)
}

// place finds where the issue's design is and acts there: in this checkout, in another worktree, or in a detached worktree of origin/main
// made for it and removed after.
func (c *command) place(id, top string, publishOnly bool) (int, error) {
	c.fetchMain()
	r, err := newReader(c.ctx, c.env)
	if err != nil {
		return 0, err
	}
	if mainAt, _ := r.atRev(originMain, id); r.needsOriginFetch() || (mainAt != nil && mainAt.Active) {
		_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin") // active rafts' layers; the last known ones are judged without
		if r, err = newReader(c.ctx, c.env); err != nil {
			return 0, err
		}
	}
	main, seen, err := r.load(id)
	if err != nil {
		return 0, err
	}
	entries, _, err := stateutil.ReadOriginRework(c.ctx, c.env.RepoRoot, c.env.Environ, id, originMain)
	if err != nil {
		return 0, err
	}
	if len(entries) > 0 {
		if err := c.markReworked(id, entries, main, seen); err != nil {
			return 0, err
		}
	}
	if refused := c.stagedOnly(id, r, main); refused != "" {
		return 0, stateutil.CLIFail(refused)
	}
	choice, refused := Choose(id, main, seen, publishOnly)
	if choice == nil {
		return 0, stateutil.CLIFail(refused)
	}
	switch choice.Kind {
	case "approved":
		c.say("%s is already approved on origin/main", id)
		return 0, nil
	case "pushed":
		c.sayPushed(id, main, seen, choice)
		return 0, nil
	case "main":
		// worktree-free (f0618): recorded from origin/main's own files and published, no .worktree/.approve-<id>
		return 0, c.approveMainPlumbing(id, r, main)
	case "pending-main":
		return 0, c.publishPending(id, r)
	case "origin-layer":
		return 0, c.approveOriginLayer(id, r, strings.TrimPrefix(choice.Path, "refs/remotes/origin/"))
	}
	target := choice.Path
	verb := "approving in"
	if !choice.Record {
		verb = "publishing from"
	}
	c.say("%s: %s %s", id, verb, choice.Name)
	if target == top {
		return c.here(id, top, !choice.Record)
	}
	there := &command{ctx: c.ctx, env: c.within(target, "ZN_APPROVE_IN", target), opts: c.opts, ownerWantHash: c.ownerWantHash, ownerMode: c.ownerMode}
	code := there.exit(there.here(id, target, !choice.Record))
	c.ownerLanded = there.ownerLanded
	c.ownerRaft = there.ownerRaft
	c.ownerDoneCode = there.ownerDoneCode
	detached := !slices.ContainsFunc(r.trees, func(t Tree) bool { return t.Path == target && t.Branch != "" })
	if code == 0 && target == r.scratch(id) && detached {
		if _, words, ok := stateutil.TryGit(c.ctx, c.env, "worktree", "remove", target); !ok {
			c.warn("%s: %s could not be removed (%s); it is no longer needed", id, target, words)
		}
	}
	return code, nil
}

// markReworked marks the copies whose approval predates a rework, so that the place is not skipped as already approved.
func (c *command) markReworked(id string, entries []stateutil.ReworkEntry, main *Copy, seen []Seen) error {
	layerState, patch := "backlog", ""
	if main != nil && main.Active && main.Raft != "" {
		tracker, err := store.OpenTracker(c.env.RepoRoot)
		if err != nil {
			return err
		}
		layerState, patch = deliveryutil.LayerReworkState(c.ctx, c.env, tracker, main.Raft, id)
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
	return nil
}

func (c *command) sayPushed(id string, main *Copy, seen []Seen, choice *Choice) {
	raft := ""
	if main != nil && main.Active {
		raft = main.Raft
	}
	isOrigin := slices.ContainsFunc(seen, func(w Seen) bool { return w.Name == choice.Name && w.OriginLayer })
	if raft == "" {
		for _, w := range seen {
			if w.Name == choice.Name && (w.OriginLayer || w.Raft) && w.Copy.Raft != "" {
				raft = w.Copy.Raft
				break
			}
		}
	}
	if (main != nil && main.Active) || isOrigin {
		if raft == "" {
			raft = "its raft"
		}
		c.say("%s is approved in %s: it lands with %s", id, choice.Name, raft)
		return
	}
	older := ""
	if main != nil && main.Ready && main.State != "holds" {
		older = "; origin/main's older design stays unapproved: that pull request replaces it"
	}
	c.say("%s is approved in %s: it counts when its pull request merges%s", id, choice.Name, older)
}

// work is an issue in the checkout the command acts in.
type work struct {
	*command
	id      string
	top     string
	where   string // as the messages name the checkout
	item    store.Item
	tracker *store.Tracker
	path    string // its approval.md
	rec     string // its provenance.md
}

func (w *work) abs(rel string) string {
	return filepath.Join(w.env.RepoRoot, filepath.FromSlash(rel))
}

func (c *command) open(id, top string) (*work, error) {
	tracker, err := store.OpenTracker(c.env.RepoRoot)
	if err != nil {
		return nil, err
	}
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

// here records an approval in this checkout, unless publishOnly, and makes it count.
func (c *command) here(id, top string, publishOnly bool) (int, error) {
	if err := cli.RefuseInMainCheckout(c.ctx, c.env.RepoRoot, c.env.Environ, "approve", "", ""); err != nil {
		return 0, stateutil.CLIFail(err.Error())
	}
	w, err := c.open(id, top)
	if err != nil {
		return 0, err
	}
	if !publishOnly {
		if err := w.record(); err != nil {
			return 0, err
		}
		if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
			if err := w.count(); err != nil {
				return 0, err
			}
		}
	} else {
		if err := w.count(); err != nil {
			return 0, err
		}
	}
	if w.item.State == store.StateActive {
		if front, ferr := readFront(w.env.RepoRoot, w.item.Doc); ferr == nil && front["raft"] != "" {
			raftID := front["raft"]
			if c.ownerMode {
				c.ownerRaft = raftID
				c.ownerLanded = false
				c.ownerDoneCode = 0
				lf := CollectLandFact(c.ctx, c.env, c.env.RepoRoot, raftID, false)
				nonApprovalReady, notReadyWhy := nonApprovalReadyOf(lf)
				st := deliveryutil.ReadStagedStatus(c.ctx, c.env, c.env.RepoRoot, raftID, nonApprovalReady, notReadyWhy)
				if st.State == "staged" && st.Ready {
					landed, code := MaybeAutoLand(c.ctx, c.env, c.env.RepoRoot, raftID, c.opts.RunDone)
					c.ownerLanded = landed
					c.ownerDoneCode = code
				}
			} else {
				if _, code := MaybeAutoLand(c.ctx, c.env, c.env.RepoRoot, raftID, c.opts.RunDone); code != 0 {
					return code, nil
				}
			}
		}
	}
	return 0, nil
}

// checkOne evaluates one issue's approval and rework state, returning its status line and any adaptation summary lines on pass.
func (c *command) checkOne(tracker *store.Tracker, id string) (string, []string, error) {
	item, err := tracker.Get(id)
	if err != nil {
		return "", nil, err
	}
	w := &work{command: c, id: id, item: *item, tracker: tracker, path: item.Dir + "/" + query.ApprovalFile, rec: item.Dir + "/" + provenanceFile}
	var extra []string
	var approvalProblems []string
	if item.State == store.StateActive {
		sum, revName, serr := query.CollectAcceptanceSummary(c.ctx, c.env.RepoRoot, c.env.Environ, tracker, *item, "", "HEAD", 0)
		if serr != nil {
			return "", extra, stateutil.CLIFailf("%s: acceptance check failed: %s", id, serr)
		}
		extra = trackerfmt.FormatAcceptanceSummary(sum, revName)
		approvalProblems = sum.ApprovalProblems
	}
	verdict, err := query.CheckApproval(c.env.RepoRoot, tracker.Registry, *item)
	if err != nil {
		return "", extra, stateutil.CLIFailf("%s: %s", id, err)
	}
	switch verdict.State {
	case "none":
		return "", extra, stateutil.CLIFailf("%s has no approval; approving first needs the issue's explainer page (zn explain %s).", id, id)
	case "bad":
		return "", extra, stateutil.CLIFailf("%s: %s does not parse: %s", id, w.path, verdict.Err)
	case "changed":
		return "", extra, stateutil.CLIFailf("%s's contract changed since approval: %s. Run zn approve %s again.", id, strings.Join(verdict.Changed, ", "), id)
	}
	if len(approvalProblems) > 0 {
		return "", extra, stateutil.CLIFailf("%s: %s", id, strings.Join(approvalProblems, "; "))
	}
	if err := w.refuseReworked(verdict.Row.When); err != nil {
		return "", extra, err
	}
	if w.item.State == store.StateActive {
		if r, rerr := newReader(c.ctx, c.env); rerr == nil {
			docRaw, _ := os.ReadFile(w.abs(w.item.Doc))
			raft := cli.LenientFront(string(docRaw))["raft"]
			mode := r.collapsedRaftMode(w.tracker, raft, id, string(docRaw))
			built := r.isBuiltLayerRef(raft, id)
			if mode == "both" && built {
				provRaw, _ := optionalFile(w.abs(w.rec))
				provText := ""
				if provRaw != nil {
					provText = *provRaw
				}
				if !trackerfmt.HasPostCodeApproval(provText, verdict.Row.Hash) {
					return "", extra, stateutil.CLIFailf("%s: awaiting post-code approval (both)", id)
				}
			}
		}
	}
	return fmt.Sprintf("%s approved %s at %s by %s", id, verdict.Row.Hash, verdict.Row.When, verdict.Row.Who), extra, nil
}

// check says whether the latest approval still matches the design of this checkout, and which part changed.
func (c *command) check(id string) error {
	tracker, err := store.OpenTracker(c.env.RepoRoot)
	if err != nil {
		return err
	}
	line, extra, err := c.checkOne(tracker, id)
	for _, ex := range extra {
		c.say("%s", ex)
	}
	if err != nil {
		return err
	}
	c.say("%s", line)
	return nil
}

func (w *work) refuseOpenRework(st stateutil.ReworkState, after string) error {
	if !st.Open {
		return nil
	}
	return stateutil.CLIFailf("%s: rework W%d (%s) is still open%s", w.id, st.OpenEntry.N, st.OpenEntry.Stage, after)
}

// refuseReworked refuses an approval made at when that a rework has overtaken.
func (w *work) refuseReworked(when string) error {
	st, err := deliveryutil.ReworkStateFor(w.ctx, w.env, w.tracker, w.item, when)
	if err != nil {
		return err
	}
	if err := w.refuseOpenRework(st, ""); err != nil {
		return err
	}
	if st.HasSince {
		return stateutil.CLIFailf("%s: reworked since approval (W%d). Run zn approve %s again.", w.id, st.Since, w.id)
	}
	return nil
}

// dirty is the first line git reports of changes to paths, "" when there are none.
func (w *work) dirty(paths ...string) (string, error) {
	out, err := stateutil.MustGit(w.ctx, w.env, append([]string{"status", "--porcelain", "--"}, paths...)...)
	line, _, _ := strings.Cut(out, "\n")
	return line, err
}

// who is the person recorded: git's user, and the walkthrough whose ruling is applied.
func (w *work) who() (string, error) {
	name, _, _ := stateutil.TryGit(w.ctx, w.env, "config", "--get", "user.name")
	who := strings.TrimSpace(strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(name))
	if who == "" {
		return "", stateutil.CLIFail("approve needs a git identity (git config user.name)")
	}
	run := cli.EnvLookup(w.env.Environ, "ZN_APPROVE_RUN")
	if run == "" {
		return who, nil
	}
	if !ValidRun(run) {
		return "", stateutil.CLIFailf("%s: ZN_APPROVE_RUN is not a run id (YYYYMMDDTHHMMSSZ-xxxx)", w.id)
	}
	return fmt.Sprintf("%s (walkthrough %s)", who, run), nil
}

// readyToApprove refuses a design with something left to rule on.
func (w *work) readyToApprove(doc string) error {
	return w.readyToApproveWith(doc, true)
}

// readyToApproveWith refuses a design with something left to rule on; fetch controls whether origin is fetched for guessesKept.
func (w *work) readyToApproveWith(doc string, fetch bool) error {
	openGap := func() (string, error) { return stateutil.DesignOpen(w.env.RepoRoot, w.item) }
	return approvable(w.id, doc, openGap, []func() (string, error){
		func() (string, error) { return deliveryutil.GuessedGap(w.env.RepoRoot, w.tracker, w.item) },
		func() (string, error) { return w.guessesKeptWith(fetch) },
	}, func() bool { return guardutil.IsFile(w.abs(w.item.Dir + "/check.sh")) })
}

// guessesKept names a guess this checkout dropped that origin/main or its own branch's remote still holds.
func (w *work) guessesKept() (string, error) {
	return w.guessesKeptWith(true)
}

// guessesKeptWith names a guess this checkout dropped that origin/main or its own branch's remote still holds.
func (w *work) guessesKeptWith(fetch bool) (string, error) {
	if fetch && cli.HasOrigin(w.ctx, w.env.RepoRoot, w.env.Environ) {
		_, _, _ = stateutil.TryGit(w.ctx, w.env, "fetch", "--quiet", "origin") // the guesses last known to be pushed are judged without
	}
	refs := []string{originMain}
	branch, err := stateutil.MustGit(w.ctx, w.env, "branch", "--show-current")
	if err != nil {
		return "", err
	}
	if branch != "" {
		refs = append(refs, "origin/"+branch)
	}
	return deliveryutil.GuessesKept(w.ctx, w.env, w.item, refs)
}

// approvable is every refusal of a design before an approval of it is recorded, shared by the worktree path
// (readyToApprove) and the origin/main one (approveMainPlumbing) so the two cannot drift (R0340 final-review-001 F9):
// the design is ready, no open-list bullet waits, each of gaps names nothing (in order; a gap is a refusal), and the
// issue has a check.sh.
func approvable(id, doc string, openGap func() (string, error), gaps []func() (string, error), hasCheck func() bool) error {
	if cli.LenientFront(doc)["design"] != "ready" {
		return stateutil.CLIFailf("%s is not design: ready", id)
	}
	if openGap == nil {
		return stateutil.CLIFailf("%s: open-list check missing", id)
	}
	gap, err := openGap()
	if err != nil {
		return err
	}
	if gap != "" {
		return stateutil.CLIFailf("%s: %s", id, gap)
	}
	// a guessed bullet does not wait: approving is the person's ruling on every guess the contract covers
	if pending := stateutil.OpenWaiting(doc); len(pending) > 0 {
		return stateutil.CLIFailf("%s has an unruled open-list bullet (%s): rule each under ## Open to the human, then zn approve %s", id, strings.Join(pending, ", "), id)
	}
	for _, gap := range gaps {
		said, err := gap()
		if err != nil {
			return err
		}
		if said != "" {
			return stateutil.CLIFail(said)
		}
	}
	if !hasCheck() {
		return stateutil.CLIFailf("%s has no check.sh", id)
	}
	return nil
}

// nextApproval is the approval row recorded now over the contract parts, after the latest rework, and approval.md's
// text with it appended to rows.
func nextApproval(id string, rows []query.ApprovalRow, who string, parts map[string]string, latestRework string) (query.ApprovalRow, string, error) {
	when := stateutil.AfterISO(time.Now().UTC().Format(isoStamp), latestRework)
	row := query.ApprovalRow{When: when, Who: who, Hash: query.HashContract(parts), Parts: query.PartHashes(parts)}
	text, err := query.RenderApproval(append(rows, row))
	if err != nil {
		return row, "", stateutil.CLIFailf("%s: %s", id, err)
	}
	return row, text, nil
}

// rightBranch refuses a checkout whose commit nothing would push: a detached one in someone's worktree, and for an active issue anything
// but its raft's top layer with a clean tree.
func (w *work) rightBranch(raft string) error {
	branch, _, _ := stateutil.TryGit(w.ctx, w.env, "symbolic-ref", "--short", "-q", "HEAD")
	if branch == "" && w.where != scratchPlace && cli.HasOrigin(w.ctx, w.env.RepoRoot, w.env.Environ) {
		return stateutil.CLIFailf("%s: %s is on no branch (a rebase or another operation may be in progress): nothing recorded", w.id, w.top)
	}
	if w.item.State != store.StateActive {
		return nil
	}
	topName := raft + "'s top layer"
	layers := guardutil.LayersOf(w.ctx, w.env.RepoRoot, w.env.Environ, raft)
	if top, ok := guardutil.OrderedTopLayer(w.ctx, w.env.RepoRoot, w.env.Environ, nil, raft, layers); ok {
		topName = top.Name
	}
	if branch != topName {
		on := branch
		if on == "" {
			on = "no branch"
		}
		return stateutil.CLIFailf("%s is active in %s: run zn approve %s on %s, its top layer; the raft's worktree is on %s", w.id, raft, w.id, topName, on)
	}
	if status, _, ok := stateutil.TryGit(w.ctx, w.env, "status", "--porcelain"); !ok || status != "" {
		return stateutil.CLIFailf("%s is active in %s: %s has uncommitted changes; commit them, then zn approve %s", w.id, raft, w.where, w.id)
	}
	return nil
}

// record writes one row in the issue's approval.md and the matching one in its provenance, and commits both. Everything that can refuse
// comes before the first write.
func (w *work) record() error {
	doc, err := os.ReadFile(w.abs(w.item.Doc))
	if err != nil {
		return err
	}
	raft := cli.LenientFront(string(doc))["raft"]
	if err := w.readyToApprove(string(doc)); err != nil {
		return err
	}
	who, err := w.who()
	if err != nil {
		return err
	}
	parts, paths, err := query.CollectContract(w.env.RepoRoot, w.tracker.Registry, w.item)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", w.id, err)
	}
	if w.ownerWantHash != "" {
		if live := query.HashContract(parts); live != w.ownerWantHash {
			return stateutil.CLIFailf("%s: hash mismatch (expected %s, current %s)", w.id, w.ownerWantHash, live)
		}
	}
	line, err := w.dirty(paths...)
	if err != nil {
		return err
	}
	if line != "" {
		return stateutil.CLIFailf("%s: commit the contract first (%s), then zn approve %s", w.id, line, w.id)
	}
	if err := w.rightBranch(raft); err != nil {
		return err
	}
	page, hash, problems, err := explain.CheckItem(w.env.RepoRoot, w.tracker, w.item)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", w.id, err)
	}
	if len(problems) > 0 {
		for _, p := range problems {
			w.warn("%s", p)
		}
		return stateutil.CLIFailf("%s: the explainer page does not hold: %s", w.id, strings.Join(problems, "; "))
	}
	if pageDirty, perr := w.dirty(page); perr != nil {
		return perr
	} else if pageDirty != "" {
		return stateutil.CLIFailf("%s: commit %s first (%s), then zn approve %s", w.id, page, pageDirty, w.id)
	}
	if w.item.State == store.StateActive {
		if sum, revName, serr := query.CollectAcceptanceSummary(w.ctx, w.env.RepoRoot, w.env.Environ, w.tracker, w.item, "", "HEAD", 0); serr == nil {
			for _, ex := range trackerfmt.FormatAcceptanceSummary(sum, revName) {
				w.say("%s", ex)
			}
		}
	}
	headBefore, herr := stateutil.MustGit(w.ctx, w.env, "rev-parse", "--verify", "HEAD")
	if herr != nil {
		return stateutil.CLIFailf("%s: could not read HEAD before confirmation: %s", w.id, herr)
	}
	pageAbs := w.abs(page)
	if err := w.confirmExplainer(pageAbs, hash); err != nil {
		return err
	}
	headAfter, herr := stateutil.MustGit(w.ctx, w.env, "rev-parse", "--verify", "HEAD")
	if herr != nil {
		return stateutil.CLIFailf("%s: could not verify HEAD after confirmation: %s", w.id, herr)
	}
	if headAfter != headBefore {
		return stateutil.CLIFailf("%s: HEAD changed while the page was open (was %.12s, now %.12s): nothing recorded", w.id, headBefore, headAfter)
	}
	reParts, _, rerr := query.CollectContract(w.env.RepoRoot, w.tracker.Registry, w.item)
	if rerr != nil {
		return stateutil.CLIFailf("%s: %s", w.id, rerr)
	}
	dirtyPaths := append(append([]string(nil), paths...), page)
	if w.item.State == store.StateActive {
		dirtyPaths = append(dirtyPaths, w.item.Dir+"/acceptance")
	}
	dirtyAfter, derr := w.dirty(dirtyPaths...)
	if derr != nil {
		return derr
	}
	if reHash := query.HashContract(reParts); reHash != hash || dirtyAfter != "" {
		return stateutil.CLIFailf("%s: the contract changed while the page was open (was %.12s, now %.12s): nothing recorded", w.id, hash, reHash)
	}
	current, err := optionalFile(w.abs(w.path))
	if err != nil {
		return err
	}
	var rows []query.ApprovalRow
	replaces := false
	if current != nil {
		if rows, err = query.ParseApproval(*current); err != nil {
			if w.where != scratchPlace {
				return stateutil.CLIFailf("%s: %s does not parse: %s", w.id, w.path, err)
			}
			rows, replaces = nil, true // its rows cannot be read, so none is lost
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
			return err
		}
		if len(entries) > 0 {
			latestRework = entries[len(entries)-1].When
			st, err := deliveryutil.ReworkStateFor(w.ctx, w.env, w.tracker, w.item, lastWhen)
			if err != nil {
				return err
			}
			if err := w.refuseOpenRework(st, ": finish the rework before approving"); err != nil {
				return err
			}
		}
	}
	row, text, err := nextApproval(w.id, rows, who, parts, latestRework)
	if err != nil {
		return err
	}
	when, hash := row.When, row.Hash
	if line, err = w.dirty(w.rec); err != nil {
		return err
	}
	if line != "" {
		return stateutil.CLIFailf("%s: commit %s first, then zn approve %s", w.id, w.rec, w.id)
	}
	prov, err := optionalFile(w.abs(w.rec))
	if err != nil {
		return err
	}
	was := ""
	if prov != nil {
		was = *prov
	}
	minute := when[:10] + " " + when[11:16]
	detail := approvedDetail(hash)
	if w.item.State == store.StateActive {
		if r, rerr := newReader(w.ctx, w.env); rerr == nil && r.isBuiltLayerRef(raft, w.id) {
			detail = approvedDetailFor(hash, true)
		}
	}
	detail = stampProfile(w.env.Environ, detail)
	record, err := stateutil.RecordProvenance(was, prov != nil, w.id, "approved", stateutil.ProvenanceHuman(who), detail, minute)
	if err != nil {
		return stateutil.CLIFailf("%s: %s", w.id, err)
	}
	if replaces {
		w.say("%s: origin/main's %s does not parse: this approval replaces it", w.id, w.path)
	}
	for _, f := range [][2]string{{w.path, text}, {w.rec, record}} {
		if err := fsx.ReplaceFile(w.abs(f[0]), []byte(f[1]), 0o644); err != nil {
			return err
		}
	}
	if _, err := stateutil.MustGit(w.ctx, w.env, "add", "--", w.path, w.rec); err != nil {
		return err
	}
	if _, err := stateutil.MustGit(w.ctx, w.env, "commit", "-q", "-m", "tracker: approve "+w.id, "--", w.path, w.rec); err != nil {
		return err
	}
	stateutil.LiveEmit(w.ctx, w.env, "approved", stateutil.LiveFields{Unit: w.id, Raft: raft})
	w.say("approved %s %s in %s", w.id, hash, w.where)
	return nil
}

func (w *work) notYet(format string, args ...any) error {
	return stateutil.CLIFailf("%s: approved in %s, but it does not count yet: %s. Retry: zn approve %s --publish", w.id, w.where, fmt.Sprintf(format, args...), w.id)
}

func (w *work) publishing() error {
	if !stateutil.Publishing(w.ctx, w.env.RepoRoot, w.env.Environ, w.env.Stderr) {
		return w.notYet("publishing is off (PICKMAN_PUBLISH=0, or inside a check)")
	}
	return nil
}

// noteLayerPush records refs/zn/pushed/<branch> when branch is a layer branch and from resolves to a SHA.
func noteLayerPush(ctx context.Context, env guardutil.Env, from, branch string) {
	if _, ok := guardutil.ParseLayer(branch); !ok {
		return
	}
	if sha, ok := guardutil.SHAOf(ctx, env.RepoRoot, env.Environ, from); ok {
		deliveryutil.NotePushed(ctx, env, branch, sha)
	}
}

// push pushes a branch by its own name, never forced: one that moved on origin refuses, and the record stays for the retry.
func (w *work) push(from, branch string) error {
	if _, words, ok := stateutil.TryGit(w.ctx, w.env, "push", "-q", "origin", from+":refs/heads/"+branch); !ok {
		return w.notYet("git push origin %s failed: %s", branch, words)
	}
	noteLayerPush(w.ctx, w.env, from, branch)
	return nil
}

// count makes a recorded approval count: published to origin/main when the design there is the one approved, else pushed on the branch
// whose pull request carries it. An active issue's goes with its raft's top layer.
func (w *work) count() error {
	if w.item.State == store.StateActive {
		return w.countActive()
	}
	local, err := optionalFile(w.abs(w.path))
	if err != nil {
		return err
	}
	if local == nil {
		return stateutil.CLIFailf("%s has no approval in %s. Run zn approve %s first.", w.id, w.where, w.id)
	}
	if err := w.publishing(); err != nil {
		return err
	}
	r, err := newReader(w.ctx, w.env)
	if err != nil {
		return err
	}
	// a draft on origin/main is not the design that was approved, whatever its text
	doc, ok, err := r.text(originMain, w.item.Doc)
	if err != nil {
		return err
	}
	if !ok || cli.LenientFront(doc)["design"] != "ready" {
		return w.pushBranch()
	}
	parts, err := w.partsOnMain()
	if err != nil {
		return err
	}
	if deliveryutil.ApprovalReasonOf(w.id, w.path, parts, *local, true, true) != "" {
		// the approval is not of main's design: it is of this branch's own, which its pull request carries
		if mine := deliveryutil.ApprovalRefusal(w.env.RepoRoot, w.tracker.Registry, w.item, true); mine != "" {
			return stateutil.CLIFail(mine)
		}
		return w.pushBranch()
	}
	rows, err := query.ParseApproval(*local)
	if err != nil {
		return stateutil.CLIFailf("%s: %s does not parse: %s", w.id, w.path, err)
	}
	newest := rows[len(rows)-1]
	onMain, _, err := r.text(originMain, w.path)
	if err != nil {
		return err
	}
	if lastIs(onMain, newest) {
		w.say("%s is already approved on origin/main", w.id)
		return nil
	}
	if err := w.refuseReworked(newest.When); err != nil {
		return err
	}
	w.warnPageNotOnMain(r)
	return w.publish(newest)
}

// lastIs reports whether row is the last one of an approval.md: the publish it would be retried for landed.
func lastIs(text string, row query.ApprovalRow) bool {
	rows, err := query.ParseApproval(text)
	return err == nil && sameApproval(rows[len(rows)-1], row)
}

// partsOnMain is the issue's contract as origin/main holds it.
func (w *work) partsOnMain() (map[string]string, error) {
	files, err := stateutil.OriginFolderFiles(w.ctx, w.env.RepoRoot, w.env.Environ, w.item.Dir)
	if err != nil {
		return nil, err
	}
	promoted, err := stateutil.OriginFolderFiles(w.ctx, w.env.RepoRoot, w.env.Environ, w.tracker.Registry.PromotedDir(w.item.Root, w.id))
	if err != nil {
		return nil, err
	}
	parts, err := query.BuildContract(files[w.id+".md"], files["check.sh"], deliveryutil.ReadyCheckSpecs(files, promoted), files[query.GuessesFile])
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s", w.id, err)
	}
	return parts, nil
}

// approvedRow is the row of this checkout's provenance that records newest, nil when it has none.
func (w *work) approvedRow(newest query.ApprovalRow) (*stateutil.ProvenanceRow, error) {
	text, err := optionalFile(w.abs(w.rec))
	if err != nil || text == nil {
		return nil, err
	}
	rows, err := stateutil.ParseProvenance(*text)
	if err != nil {
		return nil, stateutil.CLIFailf("%s: %s", w.rec, err)
	}
	actor, detail := stateutil.ProvenanceHuman(newest.Who), approvedDetail(newest.Hash)
	for _, r := range slices.Backward(rows) {
		if r.Event == "approved" && r.Actor == actor && approvedDetailMatches(r.Detail, detail) {
			return &r, nil
		}
	}
	return nil, nil
}

// publish appends the approval to origin/main's own files, read again by each attempt, so that a row another machine added meanwhile is
// kept.
func (w *work) publish(newest query.ApprovalRow) error {
	matched, err := w.approvedRow(newest)
	if err != nil {
		return err
	}
	return w.publishWith(newest, matched)
}

// publishWith appends newest, and its provenance row matched (nil: none), to origin/main's own files.
func (w *work) publishWith(newest query.ApprovalRow, matched *stateutil.ProvenanceRow) error {
	if err := stateutil.RefuseStale(w.ctx, w.env.RepoRoot, w.env.Environ, true); err != nil {
		return err
	}
	var beside struct {
		was     string
		hasWas  bool
		now     string
		waiting bool
	}
	build := func(snap publish.Snapshot) ([]publish.Change, error) {
		docPath := strings.TrimSuffix(w.path, query.ApprovalFile) + w.id + ".md"
		if docText, hasDoc, derr := snap.Read(docPath); derr == nil && hasDoc {
			beside.waiting = cli.LenientFront(docText)["waits"] == "approval"
		}
		was, ok, err := snap.Read(w.path)
		if err != nil {
			return nil, err
		}
		if lastIs(was, newest) {
			return nil, nil
		}
		rows, err := query.ParseApproval(was)
		if err != nil {
			rows = nil // no file, or one whose rows cannot be read: this approval is its first
		}
		text, err := query.RenderApproval(append(rows, newest))
		if err != nil {
			return nil, err
		}
		beside.was, beside.hasWas, beside.now = was, ok, text
		changes := []publish.Change{{Path: w.path, Content: text}}
		if matched == nil {
			return changes, nil
		}
		recWas, recOK, err := snap.Read(w.rec)
		if err != nil {
			return nil, err
		}
		rec, err := stateutil.RecordProvenance(recWas, recOK, w.id, "approved", matched.Actor, matched.Detail, matched.When)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", w.rec, err)
		}
		return append(changes, publish.Change{Path: w.rec, Content: rec}), nil
	}
	guard := stateutil.GuardOptions(nil)
	guard.ValidateProvenance = func(_, id, existing string, hasExisting bool, content string, active bool) error {
		if (active && !beside.waiting) || beside.now == "" {
			return errors.New("an approved row is published only for a backlog issue, beside its approval.md")
		}
		return ApprovedPublishProblem(existing, hasExisting, content, id, beside.was, beside.hasWas, beside.now)
	}
	message := func() string { return "tracker: approve " + w.id }
	if _, err := stateutil.PublishCommit(w.ctx, w.env, build, message, publish.Options{Guard: guard, Env: w.env.Environ}); err != nil {
		return w.notYet("%s", err)
	}
	w.say("published %s to origin/main: it counts now", w.id)
	return nil
}

// pushBranch pushes the branch the approval was recorded on, where its pull request carries it.
func (w *work) pushBranch() error {
	branch, _, _ := stateutil.TryGit(w.ctx, w.env, "symbolic-ref", "--short", "-q", "HEAD")
	if branch == "" {
		return w.notYet("%s is on no branch, so there is nothing to push", w.top)
	}
	if layer, ok := guardutil.ParseLayer(branch); ok {
		if err := w.push("HEAD", branch); err != nil {
			return err
		}
		w.say("It lands with %s: pushed to %s, nothing to publish.", layer.Raft, branch)
		return nil
	}
	// only the prep branch, or a branch already on origin, is pushed: no branch is made on origin for a prototype
	_, _, known := stateutil.TryGit(w.ctx, w.env, "rev-parse", "-q", "--verify", "refs/remotes/origin/"+branch)
	if branch != "prep-"+w.item.Slug && !known {
		if r, rerr := newReader(w.ctx, w.env); rerr == nil {
			w.warnPageNotOnMain(r)
		}
		w.say("%s: approved in %s; %s is not on origin, so nothing is pushed: it counts when this design reaches origin/main", w.id, w.where, branch)
		return nil
	}
	if err := w.push("HEAD", branch); err != nil {
		return err
	}
	w.say("pushed %s: the approval counts when its pull request merges", branch)
	return nil
}

// warnPageNotOnMain warns when this checkout's explainer page is missing from or differs on origin/main.
func (w *work) warnPageNotOnMain(r *reader) {
	page := explainer.PagePath(w.item.Dir)
	localRaw, err := os.ReadFile(w.abs(page))
	if err != nil {
		return
	}
	mainBody, hasMain, err := r.text(originMain, page)
	if err != nil {
		return
	}
	WarnPageNotOnMain(w.warn, page, string(localRaw), mainBody, hasMain)
}

// countActive pushes the raft's top layer by its own name, whatever the raft's worktree has checked out: an active issue's approval lands
// with its raft and is never published to main.
func (w *work) countActive() error {
	front, err := readFront(w.env.RepoRoot, w.item.Doc)
	if err != nil {
		return err
	}
	raft := front["raft"]
	layers := guardutil.LayersOf(w.ctx, w.env.RepoRoot, w.env.Environ, raft)
	top, okTop := guardutil.OrderedTopLayer(w.ctx, w.env.RepoRoot, w.env.Environ, nil, raft, layers)
	if !okTop {
		return stateutil.CLIFailf("%s is active in %s, which has no layer: nothing to push", w.id, raft)
	}
	name := top.Name
	ref := "refs/heads/" + name
	_, _, onHere := stateutil.TryGit(w.ctx, w.env, "rev-parse", "-q", "--verify", ref)
	if !onHere {
		ref = "refs/remotes/origin/" + name
	}
	approval, _, ok := stateutil.TryGit(w.ctx, w.env, "show", ref+":"+w.path)
	if !ok {
		return stateutil.CLIFailf("%s has no approval on %s. Run zn approve %s first.", w.id, name, w.id)
	}
	// an approval made before a rework is never pushed past it
	if err := w.refuseReworked(stateutil.LastApprovalWhen(approval + "\n")); err != nil {
		return err
	}
	if err := w.publishing(); err != nil {
		return err
	}
	if onHere { // a layer that is only on origin is already pushed
		if err := w.push(ref, name); err != nil {
			return err
		}
	}
	w.say("It lands with %s: pushed to %s, nothing to publish.", raft, name)
	return nil
}
