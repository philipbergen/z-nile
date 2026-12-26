package approve

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/cli"
	cmddone "znile/internal/cmd/done"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/stateutil"
	"znile/internal/optstack"
	"znile/internal/stageproof"
	"znile/internal/store"
	"znile/internal/trackerfmt"
)

const choseClip = 80 // bytes of a guess's choice shown before the question

// unappliedRulings are the rulings nothing was done with, each once. Of one ticket's changes the one to its code comes first: an idea or
// a design change stops its raft, and then its code can no longer be ruled on.
func unappliedRulings(run RunRecord) []Ruling {
	type key struct{ ticket, guess, action string }
	seen := make(map[key]bool)
	var left []Ruling
	for _, r := range run.Rulings {
		k := key{r.Ticket, r.Guess, r.Action}
		if seen[k] || slices.ContainsFunc(run.Applied, func(a Applied) bool { return a.answers(r) }) {
			continue
		}
		seen[k] = true
		left = append(left, r)
	}
	changes := make(map[string][]Ruling)
	for _, r := range left {
		if r.Action == "change" {
			changes[r.Ticket] = append(changes[r.Ticket], r)
		}
	}
	var out []Ruling
	for _, r := range left {
		if r.Action != "change" {
			out = append(out, r)
			continue
		}
		of := changes[r.Ticket]
		delete(changes, r.Ticket)
		slices.SortStableFunc(of, func(a, b Ruling) int {
			switch {
			case a.Stage == "code" && b.Stage != "code":
				return -1
			case a.Stage != "code" && b.Stage == "code":
				return 1
			}
			return 0
		})
		out = append(out, of...)
	}
	return out
}

// tally counts what an apply did.
type tally struct{ recorded, already, reworked, waiting, refused int }

// applier applies the rulings of one run.
type applier struct {
	*command
	run          string
	root         string // the main checkout
	top          string // the checkout the command runs in
	done         []Applied
	queue        []QueueRow
	reworked     map[string]bool // tickets reworked in this pass
	touchedRafts []string        // active rafts with at least one recorded approval in this pass
	tally        tally
}

// apply works out, for each ruling, what is true now, shows it and asks. It records only for a `y`, only for a ticket that waits now, and
// only on the design that was walked. shown is the queue the walk just built; a later --apply reads the folder's.
func (c *command) apply(run, root string, shown []QueueRow) (int, error) {
	if err := c.refuseAgent(run, "zn approve --apply "+run); err != nil {
		return 0, err
	}
	if root == "" {
		var err error
		if root, err = cli.MainRoot(c.ctx, c.env.RepoRoot, c.env.Environ); err != nil {
			return 0, err
		}
	}
	found, err := ReadRun(root, run)
	if err != nil {
		return 0, stateutil.CLIFailf("approve --apply: %s", err)
	}
	if shown == nil {
		shown = found.Queue
	}
	top, err := stateutil.MustGit(c.ctx, c.env, "rev-parse", "--show-toplevel")
	if err != nil {
		return 0, err
	}
	if cli.HasOrigin(c.ctx, c.env.RepoRoot, c.env.Environ) {
		c.fetchMain()
		if qr, qerr := newReader(c.ctx, c.env); qerr == nil && qr.needsOriginFetch() {
			_, _, _ = stateutil.TryGit(c.ctx, c.env, "fetch", "-q", "origin")
		}
	}
	a := &applier{command: c, run: run, root: root, top: top, done: found.Applied, queue: shown, reworked: make(map[string]bool)}
	todo := unappliedRulings(*found)
	if len(todo) == 0 {
		c.say("%s: no rulings waiting to be applied", run)
		return 0, nil
	}
	for _, r := range todo {
		if err := a.one(r); err != nil {
			return 0, err
		}
	}
	t := a.tally
	c.say("%s: %d approved, %d already approved, %d reworked, %d left waiting, %d refused", run, t.recorded, t.already, t.reworked, t.waiting, t.refused)
	if len(a.touchedRafts) > 0 {
		units := make([]DepUnit, 0, len(a.touchedRafts))
		for _, rid := range a.touchedRafts {
			var waits []string
			if on := guardutil.ReadyRecordOf(c.ctx, c.env.RepoRoot, c.env.Environ, rid).On; on != "" {
				waits = []string{on}
			}
			units = append(units, DepUnit{ID: rid, WaitsOn: waits})
		}
		bands, _ := DepGraphBands(units)
		ordered := slices.Clone(a.touchedRafts)
		slices.SortFunc(ordered, func(x, y string) int {
			if bands[x] != bands[y] {
				if bands[x] < bands[y] {
					return -1
				}
				return 1
			}
			return strings.Compare(x, y)
		})
		runDone := c.opts.RunDone
		if runDone == nil {
			runDone = cmddone.Run
		}
		for _, raftID := range ordered {
			wtDir := filepath.Join(a.root, ".worktree", raftID)
			if !guardutil.IsDir(wtDir) {
				continue
			}
			if cli.HasOrigin(c.ctx, wtDir, c.env.Environ) {
				_, _, _ = stateutil.TryGit(c.ctx, c.within(wtDir), "fetch", "-q", "origin")
			}
			dec := stageproof.Decide(CollectLandFact(c.ctx, c.env, wtDir, raftID, false))
			if !dec.Land {
				continue
			}
			c.say("All approvals hold for %s; running zn done %s", raftID, raftID)
			doneEnv := c.within(wtDir, "ZN_APPROVE_NO_DONE", "")
			if code := runDone(c.ctx, doneEnv, []string{raftID}); code != 0 {
				c.warn("%s: zn done %s failed (%d); approvals remain recorded in applied.tsv. Fix it, then run zn done %s", raftID, raftID, code, raftID)
				return code, nil
			}
		}
	}
	if t.refused > 0 {
		return 1, nil
	}
	return 0, nil
}

func (a *applier) refuse(format string, args ...any) {
	a.warn(format, args...)
	a.tally.refused++
}

// mark writes what was done with a ruling, so that a later --apply does not ask for it again.
func (a *applier) mark(r Ruling, outcome string) error {
	row := Applied{Ticket: r.Ticket, Guess: r.Guess, Outcome: outcome, When: time.Now().UTC().Format(isoStamp)}
	if err := AddApplied(a.root, a.run, row); err != nil {
		return stateutil.CLIFailf("%s: %s, but the run could not be marked: %s", r.Ticket, outcome, err)
	}
	return nil
}

// subject is the ticket of one ruling as it is now.
type subject struct {
	item   store.Item
	raft   string
	title  string
	queued QueueRow
	now    *standing
	reader *reader
}

// look reads a ruling's ticket again: an earlier ruling of the same pass may have moved it. nil: refused, and said why.
func (a *applier) look(r Ruling) (*subject, error) {
	at := slices.IndexFunc(a.queue, func(q QueueRow) bool { return q.ID == r.Ticket })
	if at < 0 {
		a.refuse("%s: not in the queue of %s; skipped", r.Ticket, a.run)
		return nil, nil
	}
	reader, err := newReader(a.ctx, a.env)
	if err != nil {
		return nil, err
	}
	tracker, err := store.OpenTracker(a.env.RepoRoot)
	if err != nil {
		return nil, err
	}
	item, err := tracker.Find(r.Ticket)
	if err != nil {
		return nil, err
	}
	var resolvedItem store.Item
	var front map[string]string
	if item != nil && item.State == store.StateActive {
		resolvedItem = *item
		front, err = readFront(a.env.RepoRoot, item.Doc)
		if err != nil {
			return nil, err
		}
	} else if origItem, origFront, _, found, ferr := reader.findOriginActiveItem(r.Ticket); ferr != nil {
		return nil, ferr
	} else if found {
		resolvedItem = origItem
		front = origFront
	} else if item == nil {
		a.refuse("%s: not recorded: it is not an open ticket in this checkout", r.Ticket)
		return nil, nil
	} else {
		resolvedItem = *item
		front, err = readFront(a.env.RepoRoot, item.Doc)
		if err != nil {
			return nil, err
		}
	}
	s := &subject{item: resolvedItem, raft: front["raft"], queued: a.queue[at], reader: reader}
	lands := s.raft != "" && guardutil.ReadyRecordOf(a.ctx, a.env.RepoRoot, a.env.Environ, s.raft).Lands
	built := resolvedItem.State == store.StateActive && s.reader.isBuiltLayerRef(s.raft, r.Ticket)
	docRaw := ""
	if b, rerr := readFront(a.env.RepoRoot, resolvedItem.Doc); rerr == nil && b != nil {
		docRaw = "approval: " + b["approval"] + "\nrisk: " + b["risk"] + "\ntype: " + b["type"] + "\n"
	}
	unitMode := s.reader.collapsedRaftMode(tracker, s.raft, r.Ticket, "---\n"+docRaw+"---\n")
	if s.now, err = s.reader.standingOfMode(tracker, resolvedItem, lands, built, unitMode); err != nil {
		return nil, err
	}
	if s.now == nil {
		a.refuse("%s: not recorded: no design of it was found", r.Ticket)
		return nil, nil
	}
	if s.raft != "" && (resolvedItem.State == store.StateActive || s.now.copy.Active) {
		_, holds, herr := stateutil.ReadEffectiveHoldsWithOpts(a.ctx, a.env, tracker, false, cli.HasOrigin(a.ctx, a.env.RepoRoot, a.env.Environ), false)
		if herr != nil {
			return nil, herr
		}
		if h, held := holds[s.raft]; held {
			s.now.fact.StackHold = optstack.FormatHold(h)
			s.now.verdict = WaitingOf(s.now.fact)
		}
	}
	doc, _, err := s.reader.read(s.now, resolvedItem.Doc)
	if err != nil {
		return nil, err
	}
	s.title = titleOf(doc)
	return s, nil
}

// walked reports whether the design is the one that was walked; changed names what differs.
func (s *subject) walked() (same bool, changed string) {
	if s.queued.Hash != "-" && s.now.copy.HasHash && s.now.copy.Hash == s.queued.Hash {
		return true, ""
	}
	was, err := query.DecodePartHashes(s.queued.Parts)
	if err != nil {
		was = nil // the walk had no contract: every part is new
	}
	if parts := query.DifferentParts(was, s.now.copy.PartHashes); len(parts) > 0 {
		return false, strings.Join(parts, ", ")
	}
	return false, "the design"
}

func (a *applier) one(r Ruling) error {
	if store.IsRaftID(r.Ticket) {
		return a.applyRaftApprove(r)
	}
	s, err := a.look(r)
	if err != nil || s == nil {
		return err
	}
	if r.Action == "change" {
		return a.change(r, s)
	}
	return a.approve(r, s)
}

func (a *applier) applyRaftApprove(r Ruling) error {
	if r.Action != "approve" {
		a.refuse("%s: raft ruling must be approve, got %s", r.Ticket, r.Action)
		return nil
	}
	tracker, err := store.OpenTracker(a.env.RepoRoot)
	if err != nil {
		return err
	}
	reader, err := newReader(a.ctx, a.env)
	if err != nil {
		return err
	}
	unitOf := map[string]string{}
	if list, uerr := universe(a.env.RepoRoot, tracker); uerr == nil {
		for _, tk := range list {
			if tk.unit != "" && tk.unit != tk.item.ID {
				unitOf[tk.item.ID] = tk.unit
			}
		}
	}
	for rid, rRoot := range reader.originActiveRafts() {
		if name, ref := reader.originTopLayer(rid); name != "" {
			if t := reader.at(ref); t != nil {
				prefix := rRoot + "/issues/active/"
				for _, p := range t.under(rRoot + "/issues/active") {
					if rel, ok := strings.CutPrefix(p, prefix); ok {
						if mid, file, okF := strings.Cut(rel, "/"); okF && store.IsIssueID(mid) && file == mid+".md" {
							if txt, okT, _ := reader.text(ref, p); okT && cli.LenientFront(txt)["raft"] == rid {
								unitOf[mid] = rid
							}
						}
					}
				}
			}
		}
	}
	var memberIDs []string
	var subjects []*subject
	for _, q := range a.queue {
		if q.State != "waits" || unitOf[q.ID] != r.Ticket {
			continue
		}
		mr := Ruling{Ticket: q.ID, Guess: "-", Action: "approve", Stage: "-", Note: "-", Lesson: "-", Ask: "-", Into: "-"}
		s, err := a.look(mr)
		if err != nil {
			return err
		}
		if s == nil {
			return nil
		}
		if s.now.verdict.State != "waits" {
			a.refuse("%s: not recorded: member %s does not wait for approval now (%s)", r.Ticket, q.ID, s.now.verdict.Why)
			return nil
		}
		if same, changed := s.walked(); !same {
			a.refuse("%s: not recorded: member %s contract changed since the walkthrough %s (%s)", r.Ticket, q.ID, a.run, changed)
			return nil
		}
		memberIDs = append(memberIDs, q.ID)
		subjects = append(subjects, s)
	}
	if len(memberIDs) == 0 {
		a.refuse("%s: no waiting members found in queue %s", r.Ticket, a.run)
		return nil
	}
	a.say("%s: raft checkpoint covering %d member(s): %s", r.Ticket, len(memberIDs), strings.Join(memberIDs, ", "))
	for _, s := range subjects {
		if lines := acceptanceLinesForStanding(a.ctx, a.env, s); len(lines) > 0 {
			for _, line := range lines {
				a.say("  %s: %s", s.item.ID, line)
			}
		}
	}
	if !a.confirm("Approve raft %s (%s)?", r.Ticket, strings.Join(memberIDs, ", ")) {
		a.tally.waiting++
		a.say("%s: nothing recorded; the ruling waits for a later zn approve --apply %s", r.Ticket, a.run)
		return nil
	}
	batchCmd := &command{ctx: a.ctx, env: a.within(a.top, "ZN_APPROVE_RUN", a.run, "ZN_APPROVE_NO_DONE", "1"), opts: a.opts}
	if code := batchCmd.exit(batchCmd.batch(memberIDs, false)); code != 0 {
		a.refuse("%s: batch approve failed (%d); nothing is marked applied: fix it, then zn approve --apply %s", r.Ticket, code, a.run)
		return nil
	}
	a.tally.recorded++
	for _, s := range subjects {
		if s.item.State == store.StateActive || s.now.copy.Active {
			if !slices.Contains(a.touchedRafts, r.Ticket) {
				a.touchedRafts = append(a.touchedRafts, r.Ticket)
			}
			break
		}
	}
	return a.mark(r, "recorded")
}

// continuing reports whether a ticket no longer waits only because an earlier change ruling of this run already sent it back.
func (a *applier) continuing(r Ruling, s *subject) bool {
	if a.reworked[r.Ticket] {
		return true
	}
	if !slices.ContainsFunc(a.done, func(d Applied) bool { return d.Ticket == r.Ticket && d.Outcome == "reworked" }) {
		return false
	}
	return slices.ContainsFunc(s.now.rework, func(e stateutil.ReworkEntry) bool {
		if e.Stage == "code" {
			return e.Run == a.run && s.now.copy.Hash == s.queued.Hash
		}
		if e.Stage == "design" {
			return e.Run == a.run && s.now.copy.HasDesignHash && e.Rejected == s.now.copy.DesignHash && s.now.copy.Hash == s.queued.Hash
		}
		return e.Run == a.run && e.Rejected == s.queued.Hash
	})
}

// change sends a ticket back to the stage the owner named.
func (a *applier) change(r Ruling, s *subject) error {
	if !a.continuing(r, s) {
		if s.now.verdict.State != "waits" {
			a.refuse("%s: not reworked: it does not wait for approval now (%s); zn approve --walk %s shows what is open", r.Ticket, s.now.verdict.Why, r.Ticket)
			return nil
		}
		if same, changed := s.walked(); !same {
			a.refuse("%s: not reworked: its contract changed since the walkthrough %s (%s). Walk it again: zn approve --walk %s", r.Ticket, a.run, changed, r.Ticket)
			return nil
		}
	}
	raft := s.raft
	if raft == "" {
		raft = s.now.copy.Raft
	}
	stop, its := "zn stop <R-id>", "its raft"
	if raft != "" {
		stop, its = "zn stop "+raft, raft
	}
	effect := fmt.Sprintf("%s moves to %s rework", r.Ticket, r.Stage)
	if (s.item.State == store.StateActive || s.now.copy.Active) && r.Stage != "code" {
		if a.top != a.root {
			a.refuse("%s: not reworked: active %s rework must run from the main checkout (run zn approve --apply %s from the main checkout, or %s first)", r.Ticket, r.Stage, a.run, stop)
			return nil
		}
		effect = fmt.Sprintf("%s goes back to the backlog (%s runs first), then %s", its, stop, effect)
	}
	guess := r.Guess
	if guess == "-" {
		guess = "none"
	}
	a.say(`%s: %s; change ruling (%s, guess %s): "%s"; effect: %s`, r.Ticket, s.title, r.Stage, guess, r.Note, effect)
	if !a.confirm("Rework %s (%s) at %s stage?", r.Ticket, s.title, r.Stage) {
		a.tally.waiting++
		a.say("%s: nothing changed; the ruling waits for a later zn approve --apply %s", r.Ticket, a.run)
		return nil
	}
	args := []string{r.Ticket, "--stage", r.Stage, "--guess", guess, "--note", r.Note}
	if r.Lesson != "-" && r.Ask != "-" {
		args = append(args, "--lesson", r.Lesson, "--ask", r.Ask)
	}
	if r.Into != "-" {
		args = append(args, "--into", r.Into)
	}
	if code := a.opts.RunRework(a.ctx, a.within(a.top, "ZN_APPROVE_RUN", a.run), args); code != 0 {
		a.refuse("%s: zn rework %s failed (%d); nothing is marked applied: fix it, then zn approve --apply %s", r.Ticket, r.Ticket, code, a.run)
		return nil
	}
	a.reworked[r.Ticket] = true
	a.tally.reworked++
	return a.mark(r, "reworked")
}

// approve records the owner's approval of a ticket.
func (a *applier) approve(r Ruling, s *subject) error {
	if s.now.verdict.State != "waits" {
		if s.now.verdict.State == "clear" && s.now.fact.Approval == "holds" {
			a.say("%s (%s): already approved; nothing to record", r.Ticket, s.title)
			a.tally.already++
			return a.mark(r, "already-approved")
		}
		a.refuse("%s: not recorded: it does not wait for approval now (%s); zn approve --walk %s shows what is open", r.Ticket, s.now.verdict.Why, r.Ticket)
		return nil
	}
	if s.now.fact.StackHold != "" && s.now.fact.Approval == "holds" {
		a.say("%s (%s): already approved, still held (%s)", r.Ticket, s.title, s.now.fact.StackHold)
		a.tally.already++
		return a.mark(r, "already-approved")
	}
	if same, changed := s.walked(); !same {
		a.refuse("%s: not recorded: its contract changed since the walkthrough %s (%s). Walk it again: zn approve --walk %s", r.Ticket, a.run, changed, r.Ticket)
		return nil
	}
	guesses, err := s.reader.guessesAt(s.now, s.item.Dir)
	if err != nil {
		return err
	}
	a.say("%s: %s; waits because: %s; %d guess(es); will be recorded in %s, unchanged since the walkthrough %s",
		r.Ticket, s.title, s.now.verdict.Why, len(guesses), s.now.place, runTime(a.run))
	a.say("  contract %.12s: the app shows the same; if they differ, answer n", s.queued.Hash)
	for _, g := range guesses[:min(len(guesses), markCount)] {
		a.say("  %s chose: %s", g.ID, clipWith(g.Chose, choseClip, "…"))
	}
	if more := len(guesses) - markCount; more > 0 {
		a.say("  and %d more: see %s/%s", more, RunDir(a.root, a.run), BriefFile)
	}
	for _, line := range acceptanceLinesForStanding(a.ctx, a.env, s) {
		a.say("  %s", line)
	}
	if !a.confirm("Approve %s (%s)?", r.Ticket, s.title) {
		a.tally.waiting++
		a.say("%s: nothing recorded; the ruling waits for a later zn approve --apply %s", r.Ticket, a.run)
		return nil
	}
	single := &command{ctx: a.ctx, env: a.within(a.top, "ZN_APPROVE_RUN", a.run, "ZN_APPROVE_NO_DONE", "1"), opts: a.opts}
	if code := single.exit(single.single([]string{r.Ticket}, nil)); code != 0 {
		a.refuse("%s: zn approve %s failed (%d); nothing is marked applied: fix it, then zn approve --apply %s", r.Ticket, r.Ticket, code, a.run)
		return nil
	}
	if s.now.fact.StackHold != "" {
		a.say("%s (%s): recorded approval; raft remains held (%s)", r.Ticket, s.title, s.now.fact.StackHold)
	}
	a.tally.recorded++
	if s.item.State == store.StateActive || s.now.copy.Active {
		rid := s.raft
		if rid == "" {
			rid = s.now.copy.Raft
		}
		if rid != "" && !slices.Contains(a.touchedRafts, rid) {
			a.touchedRafts = append(a.touchedRafts, rid)
		}
	}
	return a.mark(r, "recorded")
}

// clipWith cuts text at limit bytes, never inside a character, and ends a cut text with end.
func clipWith(text string, limit int, end string) string {
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && text[cut]&0xC0 == 0x80 {
		cut--
	}
	return text[:cut] + end
}

func acceptanceLinesForStanding(ctx context.Context, env guardutil.Env, s *subject) []string {
	if s == nil || s.now == nil || (s.item.State != store.StateActive && !s.now.copy.Active) || (s.now.where == "" && s.now.originRef == "") {
		return nil
	}
	accRoot := s.now.where
	tipRef := "HEAD"
	if s.now.originRef != "" {
		accRoot = env.RepoRoot
		tipRef = s.now.originRef
	} else if s.now.copy.Active && s.now.copy.Raft != "" && s.reader != nil {
		if _, topRef := s.reader.topLayer(s.now.copy.Raft); topRef != "" {
			tipRef = topRef
		}
	}
	tr, err := store.OpenTracker(accRoot)
	if err != nil {
		return nil
	}
	accItem := s.item
	if s.now.copy.Active && accItem.State != store.StateActive && accItem.Root != "" {
		dir := store.DirFor(store.KindIssue, store.StateActive, accItem.ID, accItem.Root)
		accItem = store.Item{ID: accItem.ID, Kind: store.KindIssue, State: store.StateActive, Dir: dir, Doc: dir + "/" + accItem.ID + ".md", Root: accItem.Root}
	}
	sum, revName, serr := query.CollectAcceptanceSummary(ctx, accRoot, env.Environ, tr, accItem, "", tipRef, 0)
	if serr != nil {
		return nil
	}
	return trackerfmt.FormatAcceptanceSummary(sum, revName)
}
