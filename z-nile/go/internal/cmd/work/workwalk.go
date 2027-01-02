package work

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/dispatch"
	"znile/internal/escalation"
	"znile/internal/optstack"
	"znile/internal/projects"
	"znile/internal/tributaryplan"
)

// Answer is what one unit of a walk asks for.
type Answer struct {
	Kind      string // act (a Decision), waits (on other units), owed (only the person can clear it)
	Decision  Decision
	Owed      []Owed
	On        []string
	Why       string
	Questions bool // the unit's owed item is its questions.md
}

// Walk is every unit a named one needs, each with its answer.
type Walk struct {
	Target   string
	Units    []board.DepUnit // the closure's units
	Closure  []string
	Answers  map[string]Answer
	Unblocks map[string]int // over the whole open graph: the number the board shows
	Order    []string       // the closure, most unblocking first
	Workable []string       // the units with an action nobody holds, in the order to take them
}

// OwedLine is an owed item as a line: the command or the path alone, then its note after " # ".
func OwedLine(o Owed) string {
	if o.Note == "" {
		return o.Command
	}
	return o.Command + " # " + o.Note
}

func act(d Decision) Answer { return Answer{Kind: "act", Decision: d, Why: d.Why} }

func owedBy(items []Owed, why string) Answer { return Answer{Kind: "owed", Owed: items, Why: why} }

func owedOne(command, note, why string) Answer { return owedBy([]Owed{{command, note}}, why) }

func waitsOn(on []string, why string) Answer { return Answer{Kind: "waits", On: on, Why: why} }

func treeRoot(root string) string {
	if root == "" {
		return ""
	}
	return root + "/"
}

func issueDoc(root, id string) string {
	return fmt.Sprintf("%sissues/%s/%s.md", treeRoot(root), id, id)
}

func raftPath(r RaftFact) string {
	if r.Where == "active" {
		return treeRoot(r.Root) + "rafts/active/" + r.ID
	}
	return treeRoot(r.Root) + "rafts/" + r.ID
}

func raftDoc(r RaftFact) string { return fmt.Sprintf("%s/%s.md", raftPath(r), r.ID) }

// nodesOf returns the facts as the dependency graph reads them.
func nodesOf(in *Input) ([]board.RaftNode, []board.IssueNode) {
	byRaft := make(map[string][]string)
	issues := make([]board.IssueNode, 0, len(in.Issues))
	for _, i := range in.Issues {
		// a closed ticket is finished, like a done one (the board's rule)
		issues = append(issues, board.IssueNode{ID: i.ID, Raft: i.Raft, Done: i.Status == "closed", DependsOn: i.Deps})
		if i.Raft != "" {
			byRaft[i.Raft] = append(byRaft[i.Raft], i.Deps...)
		}
	}
	rafts := make([]board.RaftNode, 0, len(in.Rafts))
	for _, r := range in.Rafts {
		deps := slices.Clone(r.Outside)
		for _, d := range byRaft[r.ID] {
			if !slices.Contains(r.Issues, d) && !slices.Contains(deps, d) {
				deps = append(deps, d)
			}
		}
		// a raft built on unlanded raft(s) waits on them, whatever its tickets say
		var after []string
		if r.Where == "active" {
			after = slices.Clone(unlandedOns(r))
		}
		rafts = append(rafts, board.RaftNode{ID: r.ID, Done: r.Where == "done", Issues: r.Issues, DependsOn: deps, After: after})
	}
	return rafts, issues
}

// Order returns ids in the order every unnamed pick uses: the units that unblock the most first, counted over the whole open graph,
// then the lowest id.
func Order(ids []string, in *Input) []string {
	return board.DepOrder(ids, board.DepUnblocks(depUnitsOf(in)))
}

// InTributary returns the open units a theme needs, sorted: each open unit that names it (no line is `unsorted`), and every open unit
// those wait on, wherever it lives. root, when not "", limits which units name the theme.
func InTributary(in *Input, name, root string) []string {
	units := depUnitsOf(in)
	ticketLine := make(map[string]string)
	for _, i := range in.Issues {
		ticketLine[i.ID] = i.Tributary
	}
	// a unit's own line; a raft also those its members name, so a rafted ticket stays reachable from its own theme
	themesOf := func(id, own string) []string {
		var set []string
		if own != "" {
			set = append(set, own)
		}
		if r := find(in.Rafts, id); r != nil {
			for _, m := range r.Issues {
				if line := ticketLine[m]; line != "" {
					set = append(set, line)
				}
			}
		}
		if len(set) == 0 {
			return []string{"unsorted"}
		}
		return set
	}
	out := make(map[string]bool)
	for _, u := range units {
		var ownRoot, own string
		if i := issueOf(in.Issues, u.ID); i != nil {
			ownRoot, own = i.Root, i.Tributary
		} else if r := find(in.Rafts, u.ID); r != nil {
			ownRoot, own = r.Root, r.Tributary
		} else {
			continue
		}
		if slices.Contains(themesOf(u.ID, own), name) && (root == "" || ownRoot == root) {
			for _, id := range board.DepClosure(units, u.ID) {
				out[id] = true
			}
		}
	}
	return sortedKeys(out)
}

// memberAnswer is the next step of an issue that is not design: ready, as a member of r (or of none). `draft` is refused for a raft's
// member, so a new one is fixed by unfolding it.
func memberAnswer(r *RaftFact, i IssueFact, all []IssueFact) Answer {
	if i.Status == "preparing" {
		if i.Mine {
			return act(issueDecision(i, "resume", all, nil))
		}
		return owedOne(fmt.Sprintf("zn status %s new", i.ID),
			i.ID+" is being designed and no prep worktree of this checkout remembers it: run from any worktree; safe only when no session is designing it",
			i.ID+" is being designed (preparing)")
	}
	if i.Status == "new" && i.DraftBlock != "" {
		command := issueDoc(i.Root, i.ID)
		if strings.Contains(i.DraftBlock, "no idea-review") {
			command = "zn idea " + i.ID
		}
		return owedOne(command, i.DraftBlock, i.ID+"'s idea needs the person")
	}
	rid := i.Raft
	if r != nil {
		rid = r.ID
	}
	return act(Decision{Raft: rid, Ticket: i.ID, Action: "fix", Why: fmt.Sprintf("%[1]s is %[2]s and not design: ready, and a member of %[3]s: draft is refused for a raft's member. Run zn unfold %[3]s %[1]s, design %[1]s in guess mode (z-design), then fold it again (z-raft). Merge the pull requests when they are green, then ask again.", i.ID, i.Status, rid)})
}

// closedDeps returns an owed item for each closed ticket a ticket still depends on.
func closedDeps(i IssueFact, all []IssueFact) []Owed {
	var out []Owed
	for _, d := range i.Deps {
		if dep := issueOf(all, d); dep != nil && dep.Status == "closed" {
			out = append(out, Owed{issueDoc(i.Root, i.ID), fmt.Sprintf("depends on %s, which was closed: remove the dependency or reopen it", d)})
		}
	}
	return out
}

var idAndReason = regexp.MustCompile(`(?s)^(\S+)\s*(.*)$`)

func approveNotes(r RaftFact) []Owed {
	var items []Owed
	for _, line := range r.Unapproved {
		id, reason := line, ""
		if m := idAndReason.FindStringSubmatch(line); m != nil {
			id = m[1]
			if m[2] != "" {
				reason = " " + m[2]
			}
		}
		items = append(items, Owed{"zn approve " + id, fmt.Sprintf("in %[1]s%[2]s; zn guesses %[1]s lists what to review", r.ID, reason)})
	}
	return items
}

var problemTicket = regexp.MustCompile(`^([fdc]\d{4}): `)

func fileOfRoundsProblem(r RaftFact) string {
	if m := problemTicket.FindStringSubmatch(r.RoundsProblem); m != nil {
		return issueDoc(r.Root, m[1])
	}
	return ".models.toml"
}

// claimFact returns the claim this checkout remembers for a preparing raft, or nil.
func claimFact(r RaftFact, in *Input) *ClaimFact {
	if in.ClaimOf != nil {
		return in.ClaimOf(r)
	}
	if !r.Mine {
		return nil
	}
	pr := r.PRState
	if pr == "" {
		pr = "none"
	}
	return &ClaimFact{Worktree: r.Worktree, PR: pr, Number: r.PRNumber}
}

// carrier returns the other live session that carries an item this checkout remembers claiming, or "".
func carrier(id string, in *Input) string {
	c, ok := in.Carriers[id]
	if !ok || c.Session == in.Session || c.Age > Stale {
		return ""
	}
	return c.Session
}

func heldNow(session, what string) Answer {
	return waitsOn(nil, fmt.Sprintf("held by %s: %s now", session, what))
}

// raftingWhy says what to do about a rafting claim this checkout remembers, by the state of its branch's pull request.
func raftingWhy(r RaftFact, claim ClaimFact) string {
	where := claim.Worktree
	if where == "" {
		where = "a worktree of this checkout"
	}
	n := ""
	if claim.Number != 0 {
		n = fmt.Sprintf(" #%d", claim.Number)
	}
	if claim.PR == "open" {
		return fmt.Sprintf("%[1]s is being rafted and this checkout's claim is in %[2]s, where its pull request%[3]s is open. Finish z-raft there: merge origin/main, run the carried zn status %[1]s prepared, commit, push, and merge the pull request when it is green, then ask again.", r.ID, where, n)
	}
	state := "No pull request was found for its branch."
	switch claim.PR {
	case "merged":
		state = fmt.Sprintf("Its pull request%s already merged without giving the claim back.", n)
	case "closed":
		state = fmt.Sprintf("Its pull request%s was closed without merging.", n)
	}
	return fmt.Sprintf("%[1]s is being rafted and this checkout's claim is in %[2]s. %[3]s From %[2]s run zn release %[1]s (it is this checkout's own claim, so no --force): it gives the claim back and the raft returns to prepared (new when its design is not ready); then ask again.", r.ID, where, state)
}

// emptyRaftAnswer answers a raft with no members: a keeper retires it, or a claim on it is given back first.
func emptyRaftAnswer(r RaftFact, in *Input) Answer {
	if r.Status == "preparing" {
		return owedOne(fmt.Sprintf("zn release %s --force", r.ID),
			"an empty raft: run from any worktree; safe only when no session is rafting it and no open pull request carries its claim; it then shows as an empty raft to retire",
			r.ID+" is an empty raft that is being rafted")
	}
	// a keeper must be able to go back to prepared: its Order names only its members, and they are design: ready
	var keeper, nearest *RaftFact
	nearestProblem := ""
	for i := range in.Rafts {
		other := &in.Rafts[i]
		if other.ID == r.ID || other.Where != "backlog" || other.Root != r.Root || other.Kind != r.Kind || len(other.Issues) == 0 ||
			(other.Status != "prepared" && other.Status != "new") {
			continue
		}
		problem := ""
		if !other.DesignReady {
			problem = "its members are not all design: ready"
		} else if in.KeeperProblem != nil {
			problem = in.KeeperProblem(*other)
		}
		if problem != "" {
			if nearest == nil || other.ID < nearest.ID {
				nearest, nearestProblem = other, problem
			}
		} else if keeper == nil || other.ID < keeper.ID {
			keeper = other
		}
	}
	if keeper != nil {
		return act(Decision{Raft: r.ID, Action: "fix", Why: fmt.Sprintf("%[1]s is an empty raft. From a clean worktree run zn recombine %[2]s %[1]s: it claims %[2]s, and retires %[1]s (its folder moves to rafts/retired/ in that branch, carried by the rafting pull request). Then run zn status %[2]s prepared and commit what it carries before the next command, and merge the rafting pull request when it is green: %[2]s stays claimed until it merges, so one retirement per pull request (a second into %[2]s is refused until then). Then ask again.", r.ID, keeper.ID)})
	}
	or := ""
	if nearest != nil {
		or = fmt.Sprintf(", or fix the Order of %s (%s)", nearest.ID, nearestProblem)
	}
	return owedOne(raftDoc(r), "an empty raft with no raft to retire it into: delete its folder in a tracker pull request"+or, r.ID+" is an empty raft")
}

func activeRaftAnswer(r RaftFact, in *Input) Answer {
	doc := raftDoc(r)
	if r.RoundsProblem != "" {
		return owedOne(fileOfRoundsProblem(r), r.RoundsProblem, r.RoundsProblem)
	}
	d := ForRaft(r, nil)
	if d.Action == "none" {
		return owedOne(doc, d.Why, d.Why)
	}
	if d.Action != "wait" {
		return act(d)
	}
	if why, ok := r.PreCodeUnapproved[d.Ticket]; ok && d.Ticket != "" {
		return owedOne("zn approve "+d.Ticket, fmt.Sprintf("in %[1]s (%[2]s); zn guesses %[1]s lists what to review", r.ID, why), d.Why)
	}
	if isForeignHost(r) {
		return waitsOn(nil, d.Why)
	}
	if len(r.Unapproved) > 0 {
		return owedBy(approveNotes(r), d.Why)
	}
	if unlanded := unlandedOns(r); len(unlanded) > 0 {
		var present, missing []string
		for _, onID := range unlanded {
			if find(in.Rafts, onID) != nil {
				present = append(present, onID)
			} else {
				missing = append(missing, onID)
			}
		}
		if len(missing) > 0 {
			why := fmt.Sprintf("%s is built on %s, which has not landed and is not in the tracker", r.ID, strings.Join(missing, ", "))
			return owedOne(doc, why, why)
		}
		return waitsOn(present, d.Why)
	}
	return owedOne(doc, d.Why, d.Why)
}

func repairRaft(r RaftFact) Decision {
	return Decision{Raft: r.ID, Action: "fix", Why: fmt.Sprintf("ready refuses %s: %s. Repair it in guess mode (z-raft: a new coherence round, zn unfold and fold again, or the member's z-design), merge the pull request when it is green, then ask again.", r.ID, blocked(r))}
}

func readyOnBase(r RaftFact, bases []string) Decision {
	onFlags := "--on " + strings.Join(bases, " --on ")
	return Decision{Raft: r.ID, Action: "ready", OnBases: slices.Clone(bases), Why: fmt.Sprintf("%[1]s is prepared and depends on %[2]s, whose layers are finished. From the main checkout run zn ready %[1]s %[3]s, then ask again.", r.ID, strings.Join(bases, ", "), onFlags)}
}

func raftAnswer(r RaftFact, in *Input, waits []string) Answer {
	all := in.Issues
	doc := raftDoc(r)
	if len(r.Issues) == 0 {
		return emptyRaftAnswer(r, in)
	}
	if r.Where == "active" {
		return activeRaftAnswer(r, in)
	}
	if r.BudgetWhy != "" {
		return act(Decision{Raft: r.ID, Action: "none", Why: r.BudgetWhy})
	}
	if r.Blocked != "" || r.Status == "blocked" {
		reason := r.Blocked
		if reason == "" {
			reason = "blocked"
		}
		return owedOne(raftPath(r)+"/"+escalation.FileName, fmt.Sprintf("resolve with ./zn resolve %s <decision>", r.ID), fmt.Sprintf("%s is blocked (%s): a human resolves it with ./zn resolve", r.ID, reason))
	}
	if r.Questions {
		a := owedOne(raftPath(r)+"/questions.md", "answer each question in it", r.ID+" needs a human (questions.md)")
		a.Questions = true
		return a
	}
	if r.Status == "preparing" {
		claim := claimFact(r, in)
		if claim == nil {
			return owedOne(fmt.Sprintf("zn release %s --force", r.ID),
				"run from any worktree; safe only when no session is rafting it and no open pull request carries its claim",
				r.ID+" is being rafted (preparing) and this checkout cannot tell whose claim it is")
		}
		if holder := carrier(r.ID, in); holder != "" {
			return heldNow(holder, "it is rafting "+r.ID)
		}
		return act(Decision{Raft: r.ID, Action: "rafting", Why: raftingWhy(r, *claim)})
	}
	// a member with an open idea or design rework is redesigned in place, keeping its raft line
	for _, id := range r.Issues {
		if m := issueOf(all, id); m != nil && m.ReworkOpen != nil {
			if m.Status == "preparing" && !m.Mine && !needsCapture(m.ReworkOpen) {
				return memberAnswer(&r, *m, all)
			}
			return act(reworkDraftDecision(*m, all))
		}
	}
	undesignedMember := func() *IssueFact {
		for _, id := range r.Issues {
			if m := issueOf(all, id); m != nil && !m.DesignReady {
				return m
			}
		}
		return nil
	}
	if r.Status == "new" {
		if m := undesignedMember(); m != nil {
			return memberAnswer(&r, *m, all)
		}
		return owedOne(doc, "a new raft whose members are ready: z-raft decides what it is", r.ID+" is new")
	}
	var closed []Owed
	for _, id := range r.Issues {
		if m := issueOf(all, id); m != nil {
			closed = append(closed, closedDeps(*m, all)...)
		}
	}
	if len(closed) > 0 {
		return owedBy(closed, r.ID+" depends on a closed ticket")
	}
	if Claimable(r) {
		return act(ForRaft(r, nil))
	}
	if in.Issues != nil && Fixable(r, all) {
		return act(repairRaft(r))
	}
	if b := blocked(r); isApprovalBlock(b) {
		return owedBy([]Owed{approvalOwed(b, doc)}, b)
	}
	if r.Status == "prepared" && !r.DesignReady {
		if m := undesignedMember(); m != nil {
			return memberAnswer(&r, *m, all)
		}
	}
	multi := false
	if readyOn(r) {
		bases, why := basesFor(r, in.Rafts, all)
		if len(bases) > 0 {
			return act(readyOnBase(r, bases))
		}
		multi = strings.Contains(why, "at most 3")
	}
	if len(waits) > 0 {
		why := fmt.Sprintf("%s waits on %s", r.ID, strings.Join(waits, ", "))
		if multi {
			why += ": a raft is built on at most 3 rafts"
		}
		return waitsOn(waits, why)
	}
	why := ForRaft(r, nil).Why
	return owedOne(doc, why, why)
}

func issueAnswer(i IssueFact, in *Input, waits []string, closure map[string]bool) Answer {
	all := in.Issues
	doc := issueDoc(i.Root, i.ID)
	if i.Added {
		return owedOne(doc, "an added issue (waits:) is never picked by a worker: handle it by hand", i.ID+" is an added issue")
	}
	if i.Raft != "" && find(in.Rafts, i.Raft) == nil {
		return act(Decision{Ticket: i.ID, Action: "fix", Why: fmt.Sprintf("%[1]s says raft: %[2]s, which is retired or not in the tracker. Run zn unfold %[2]s %[1]s (it takes the ticket out of %[2]s), then ask again.", i.ID, i.Raft)})
	}
	if closed := closedDeps(i, all); len(closed) > 0 {
		return owedBy(closed, i.ID+" depends on a closed ticket")
	}
	if i.Status == "blocked" {
		return owedOne(treeRoot(i.Root)+"issues/"+i.ID+"/"+escalation.FileName, fmt.Sprintf("resolve with ./zn resolve %s <decision>", i.ID), fmt.Sprintf("%s is blocked: a human resolves it with ./zn resolve", i.ID))
	}
	if i.Questions {
		a := owedOne(treeRoot(i.Root)+"issues/"+i.ID+"/questions.md", "answer each question in it", i.ID+" needs a human (questions.md)")
		a.Questions = true
		return a
	}
	if i.Status == "preparing" && i.Mine {
		if holder := carrier(i.ID, in); holder != "" {
			return heldNow(holder, "it is designing "+i.ID)
		}
	}
	if i.ReworkOpen != nil {
		if i.Status == "preparing" && !i.Mine && !needsCapture(i.ReworkOpen) {
			return memberAnswer(nil, i, all)
		}
		return act(reworkDraftDecision(i, all))
	}
	if i.Status == "preparing" || (i.Status == "new" && i.DraftBlock != "" && !(i.Raft == "" && i.IdeaState == "queued")) {
		return memberAnswer(nil, i, all)
	}
	if i.Status == "prepared" && i.DesignReady && i.GroupedBy != "" {
		// a rafting claim is in flight: nothing to do to the ticket until its rafting pull request merges
		return waitsOn(nil, fmt.Sprintf("%s is being grouped by %s (z-raft): wait for its rafting pull request", i.ID, i.GroupedBy))
	}
	if closure != nil && i.Raft == "" && i.Status == "prepared" && i.DesignReady && i.ReworkOpen == nil && !i.Solo {
		if d, handled, _ := evalClusterCandidate(i, all, in.Rafts, 0, in, closure); handled && d.Action != "" {
			return act(d)
		}
	}
	action, why := issuePick(i, all, 1, true, in.Rafts)
	if action == "" && why == "" {
		action, why = issuePick(i, all, 2, true, in.Rafts)
	}
	if action != "" {
		return act(issueDecision(i, action, all, in.Rafts))
	}
	if len(waits) > 0 {
		return waitsOn(waits, fmt.Sprintf("%s waits on %s", i.ID, strings.Join(waits, ", ")))
	}
	if isApprovalBlock(why) {
		return owedBy([]Owed{approvalOwed(why, doc)}, why)
	}
	if why == "" {
		why = fmt.Sprintf("%s is %s", i.ID, i.Status)
	}
	return owedOne(doc, why, why)
}

// WalkOf answers every unit target needs, itself included. within, when not nil, is the closure to answer instead (a theme's units).
func WalkOf(in *Input, target string, within []string) Walk {
	units := depUnitsOf(in)
	ids := within
	if ids == nil {
		ids = board.DepClosure(units, target)
	}
	w := Walk{Target: target, Closure: ids, Answers: make(map[string]Answer, len(ids))}
	for _, u := range units {
		if slices.Contains(ids, u.ID) {
			w.Units = append(w.Units, u)
		}
	}
	_, cyclic := board.DepBands(units)
	cyclic = slices.DeleteFunc(cyclic, func(id string) bool { return !slices.Contains(ids, id) })
	var namedClosure map[string]bool
	if within == nil && issueOf(in.Issues, target) != nil && find(in.Rafts, target) == nil {
		if targetIss := issueOf(in.Issues, target); targetIss.Raft == "" {
			namedClosure = closureForIssue(in.Issues, in.Rafts, target)
		}
	}
	for _, u := range w.Units {
		r, i := find(in.Rafts, u.ID), issueOf(in.Issues, u.ID)
		switch {
		case slices.Contains(cyclic, u.ID):
			path := u.ID
			if r != nil {
				path = raftDoc(*r)
			} else if i != nil {
				path = issueDoc(i.Root, i.ID)
			}
			w.Answers[u.ID] = owedOne(path, fmt.Sprintf("on a dependency cycle with %s: break it in this document's depends_on", strings.Join(cyclic, ", ")), u.ID+" is on a dependency cycle")
		case r != nil:
			w.Answers[u.ID] = raftAnswer(*r, in, u.WaitsOn)
		case i != nil:
			w.Answers[u.ID] = issueAnswer(*i, in, u.WaitsOn, namedClosure)
		default:
			w.Answers[u.ID] = owedOne(u.ID, "is not in the tracker", u.ID+" is not in the tracker")
		}
	}
	w.Unblocks = board.DepUnblocks(units)
	for _, id := range ids {
		if w.Answers[id].Kind == "act" && in.Claims[id] == "" && in.lacking[id] == "" {
			w.Workable = append(w.Workable, id)
		}
	}
	w.Order = board.DepOrder(ids, w.Unblocks)
	w.Workable = board.DepOrder(w.Workable, w.Unblocks)
	return w
}

// OwedOf returns every owed item of the walk in its order, and how many units owe something.
func OwedOf(w Walk) (items []Owed, units int) {
	for _, id := range w.Order {
		if a := w.Answers[id]; a.Kind == "owed" {
			units++
			items = append(items, a.Owed...)
		}
	}
	return items, units
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// Stops are the words the Stops message starts with after the unit's id; the z-work skill matches them.
const Stops = "is not landed yet:"

// held returns "<id> is held by <worker>" per actable unit another worker holds, and lacked the waiting lines of those this CLI lacks.
func (w Walk) held(in *Input) (held, lacked []string) {
	for _, id := range w.Order {
		if w.Answers[id].Kind != "act" {
			continue
		}
		if holder, ok := in.Claims[id]; ok {
			held = append(held, fmt.Sprintf("%s is held by %s", id, holder))
		}
		if line, ok := in.lacking[id]; ok {
			lacked = append(lacked, line)
		}
	}
	return held, lacked
}

// stopsWhy is the Stops message: where the unit stands, each owed item as a pastable line, and how to resume.
func stopsWhy(unit string, w Walk, owed []Owed, owing int, in *Input) string {
	lines := []string{fmt.Sprintf("%s %s %s needed, %d can be worked now, %d wait for you", unit, Stops, plural(len(w.Closure), "unit"), len(w.Workable), owing)}
	for _, o := range owed {
		lines = append(lines, OwedLine(o))
	}
	held, lacked := w.held(in)
	lines = append(lines, held...)
	lines = append(lines, lacked...)
	return strings.Join(append(lines, fmt.Sprintf("Then run zn work %s again.", unit)), "\n")
}

// decideTarget delivers a named unit, or the theme whose units are within: the first workable unit of its closure, or the Stops message.
func decideTarget(in *Input, target string, within []string) Decision {
	var r *RaftFact
	if within == nil {
		r = find(in.Rafts, target)
	}
	w := WalkOf(in, target, within)
	blankFor := func(action, why string) Decision {
		d := blank(action, why, "")
		if r != nil {
			d.Raft = target
		} else if within == nil {
			d.Ticket = target
		}
		return d
	}
	docOf := func(id string) string {
		if own := find(in.Rafts, id); own != nil {
			return raftDoc(*own)
		}
		root := ""
		if i := issueOf(in.Issues, id); i != nil {
			root = i.Root
		}
		return issueDoc(root, id)
	}
	owed, owing := OwedOf(w)
	if len(w.Workable) > 0 {
		first := w.Workable[0]
		if in.Released < BlockedInARow {
			d := w.Answers[first].Decision
			if first != target && within == nil {
				d.Why = fmt.Sprintf("For %s: %s", target, d.Why)
			}
			return d
		}
		// the same unit was given back again and again: stop and show it
		unit, note := in.GivenBack, fmt.Sprintf("was given back twice: %s; look at its questions or design", in.GivenBack)
		if unit == "" {
			unit, note = first, fmt.Sprintf("the last unit this session gave back was given back twice (the walk last offered %s); look at its questions or design", first)
		}
		owed = append([]Owed{{docOf(unit), note}}, owed...)
		owing++
	}
	var holds []string
	for _, id := range w.Order {
		if a := w.Answers[id]; a.Kind == "waits" && len(a.On) == 0 {
			holds = append(holds, fmt.Sprintf("%s is %s", id, a.Why))
		}
	}
	if len(owed) == 0 {
		// the person owes nothing: a plain wait that names each holder, or what kind of worker takes the rest. What clears by itself
		// leads, so the worker asks again; only when nothing does, the answer starts with the stop's words.
		held, lacked := w.held(in)
		if len(lacked) > 0 {
			why := strings.Join(lacked, "; ")
			if clears := slices.Concat(held, holds); len(clears) > 0 {
				why = fmt.Sprintf("%s: ask again when it has finished; %s", strings.Join(clears, "; "), why)
			}
			return blankFor("wait", why)
		}
		if len(held) > 0 {
			return blankFor("wait", strings.Join(held, "; ")+": ask again when it has finished")
		}
		if len(holds) > 0 {
			lines := []string{fmt.Sprintf("%s %s %s needed, 0 can be worked now, 0 wait for you", target, Stops, plural(len(w.Closure), "unit"))}
			lines = append(append(lines, holds...), fmt.Sprintf("Then run zn work %s again.", target))
			d := blankFor("wait", strings.Join(lines, "\n"))
			d.Owed = []Owed{}
			return d
		}
		// nothing workable and nothing owed cannot be told from the facts: the unit's own document is what is left
		docUnit := target
		if within != nil && len(w.Order) > 0 {
			docUnit = w.Order[0]
		}
		owed = []Owed{{docOf(docUnit), "nothing can be worked and nothing is owed: read why here"}}
		owing = 1
	}
	action := "wait"
	if w.Answers[target].Questions && len(owed) == 1 {
		action = "end"
	}
	d := blankFor(action, stopsWhy(target, w, owed, owing, in))
	d.Owed = owed
	return d
}

func decideNamed(in *Input) Decision {
	r := find(in.Rafts, in.Asked)
	if r == nil {
		named := issueOf(in.Issues, in.Asked)
		if named == nil {
			return blank("none", in.Asked+" is not in the tracker", in.Asked)
		}
		if in.One {
			return ForIssue(*named, in)
		}
		// a named ticket is taken with every unfinished ticket it depends on; in a raft it is that raft's walk
		if named.Raft != "" && find(in.Rafts, named.Raft) != nil {
			inRaft := *in
			inRaft.Asked = named.Raft
			return Decide(inRaft)
		}
		// the ticket's own design is resumed first; a ticket a raft lists is no unit of its own
		if named.Status == "preparing" || len(WalkOf(in, named.ID, nil).Closure) == 0 {
			return ForIssue(*named, in)
		}
		return decideTarget(in, named.ID, nil)
	}
	if in.One || r.Where == "done" || (r.Questions && r.Where == "active") || (r.StackHold != "" && r.Where == "active") {
		return ForRaft(*r, in.Issues)
	}
	return decideTarget(in, r.ID, nil)
}

// resumed are the actions of a held raft that is still being built.
var resumed = []string{"implement", "rework", "finish", "restack", "review", "trace", "final-review", "stage"}

// lookupPlan returns the plan order for tributary under in.Scope (failing closed on malformed or ambiguous plans).
func lookupPlan(in Input, tributary string) ([]string, error) {
	if in.Scope != "" {
		k := PlanKey(in.Scope, tributary)
		if err := in.PlanErrors[k]; err != nil {
			return nil, err
		}
		return in.Plans[k], nil
	}
	suffix := ":" + tributary
	seen := make(map[string]bool)
	var keys []string
	for k := range in.Plans {
		if (k == tributary || strings.HasSuffix(k, suffix)) && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	for k := range in.PlanErrors {
		if (k == tributary || strings.HasSuffix(k, suffix)) && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	if len(keys) == 0 {
		return nil, nil
	}
	if len(keys) > 1 {
		return nil, fmt.Errorf("tributary %q has plans in multiple projects (%s); run from a project directory", tributary, strings.Join(keys, ", "))
	}
	k := keys[0]
	if err := in.PlanErrors[k]; err != nil {
		return nil, err
	}
	return in.Plans[k], nil
}

// PickTributaryUnit returns the first eligible unit in tributary ranked by tributaryplan.Rank, evaluating in.Capable directly.
func PickTributaryUnit(in Input, tributary string) (Decision, bool, error) {
	planIDs, err := lookupPlan(in, tributary)
	if err != nil {
		return Decision{}, false, err
	}
	theme := InTributary(&in, tributary, in.Scope)
	if len(theme) == 0 {
		return Decision{}, false, nil
	}
	units := depUnitsOf(&in)
	bands, cyclic := board.DepBands(units)
	unblocks := board.DepUnblocks(units)
	cyclicSet := make(map[string]bool, len(cyclic))
	for _, id := range cyclic {
		cyclicSet[id] = true
	}

	cands := make([]tributaryplan.Candidate, 0, len(theme))
	decisions := make(map[string]Decision, len(theme))

	capableOK := func(d Decision) bool {
		_, line := decisionLacks(in, d)
		return line == ""
	}

	for _, id := range theme {
		if bands[id] != 0 || cyclicSet[id] || in.Claims[id] != "" || in.lacking[id] != "" {
			continue
		}
		var (
			d    Decision
			elig bool
		)
		if r := find(in.Rafts, id); r != nil {
			switch r.Where {
			case "backlog":
				if Claimable(*r) {
					d, elig = ForRaft(*r, nil), true
				} else if in.Issues != nil && Fixable(*r, in.Issues) {
					d, elig = repairRaft(*r), true
				} else if m, _ := raftReworkPick(*r, in.Issues, 1, &in); m != nil && in.Claims[m.ID] == "" && in.lacking[m.ID] == "" {
					d, elig = reworkDraftDecision(*m, in.Issues), true
				}
			case "active":
				if r.Holder != "" && r.Holder == in.Author && Free(r.ID, &in) {
					act := ForRaft(*r, nil)
					if act.Action == "done" || slices.Contains(resumed, act.Action) {
						d, elig = act, true
					}
				}
			}
		} else if iss := issueOf(in.Issues, id); iss != nil && iss.Raft == "" {
			handled := false
			if !iss.Added && iss.BudgetWhy == "" && iss.Status == "prepared" && iss.DesignReady && iss.ReworkOpen == nil {
				cd, h, _ := evalClusterCandidate(*iss, in.Issues, in.Rafts, 1, &in, nil)
				handled = h
				if handled && cd.Action != "" {
					d, elig = cd, true
				}
			}
			if !handled {
				if action, _ := issuePick(*iss, in.Issues, 1, Free(iss.ID, &in), in.Rafts); action != "" {
					d, elig = issueDecision(*iss, action, in.Issues, in.Rafts), true
				}
			}
		}
		if !elig || !capableOK(d) {
			continue
		}
		cands = append(cands, tributaryplan.Candidate{
			ID:       id,
			Band:     bands[id],
			Unblocks: unblocks[id],
			Eligible: true,
		})
		decisions[id] = d
	}

	ranked := tributaryplan.Rank(cands, planIDs)
	if len(ranked) == 0 {
		return Decision{}, false, nil
	}
	return decisions[ranked[0]], true, nil
}

// decideOnce makes one pass over the facts.
func decideOnce(in *Input) Decision {
	if in.Asked != "" {
		return decideNamed(in)
	}
	if in.Paused {
		return blank("wait", "paused by owner", "")
	}
	if len(in.PausedUnits) > 0 {
		claims := make(map[string]string, len(in.Claims)+len(in.PausedUnits))
		for k, v := range in.Claims {
			claims[k] = v
		}
		for u, paused := range in.PausedUnits {
			if paused {
				if _, already := claims[u]; !already {
					claims[u] = "paused by owner"
				}
			}
		}
		in.Claims = claims
	}
	if in.Optimistic {
		return decideOptimistic(in)
	}
	if in.Released >= BlockedInARow {
		return blank("none", blockedWhy(), "")
	}
	// An unnamed session does not resume a raft this person already holds elsewhere: naming it is the resume.
	holds := HeldBy(in)
	visible, issues := Kept(in.Rafts, in.Scope), keptIssues(in.Issues, in.Scope)
	var theme []string
	prefix := ""
	if len(holds) > 0 {
		prefix = fmt.Sprintf("you hold %s: name one to resume it. ", strings.Join(holds, ", "))
	}
	if in.Tributary != "" {
		if _, err := lookupPlan(*in, in.Tributary); err != nil {
			return blank("wait", err.Error(), "")
		}
		// a theme at a time: the scope names the theme's own units, and what they need is wherever it is
		if theme = InTributary(in, in.Tributary, in.Scope); len(theme) == 0 {
			return blank("none", "nothing open in tributary "+in.Tributary, "")
		}
		if d, ok, err := PickTributaryUnit(*in, in.Tributary); err != nil {
			return blank("wait", err.Error(), "")
		} else if ok {
			if d.Raft != "" {
				if r := find(in.Rafts, d.Raft); r != nil && r.Where == "active" && r.Holder == in.Author {
					others := slices.DeleteFunc(slices.Clone(holds), func(id string) bool { return id == d.Raft })
					note := ""
					if len(others) > 0 {
						note = fmt.Sprintf("you hold %s: name one to resume it. ", strings.Join(others, ", "))
					}
					if d.Action != "done" {
						note += fmt.Sprintf("Resuming %s: you hold it and no live session carries it. ", d.Raft)
					}
					d.Why = note + d.Why
					return d
				}
			}
			if len(holds) > 0 && d.Action != "done" && !strings.Contains(d.Why, "you hold ") {
				d.Why = prefix + d.Why
			}
			return d
		}
		visible = slices.DeleteFunc(slices.Clone(in.Rafts), func(r RaftFact) bool { return !slices.Contains(theme, r.ID) })
		issues = slices.DeleteFunc(keptIssues(in.Issues, ""), func(i IssueFact) bool { return !slices.Contains(theme, i.ID) })
	}
	// a unit another worker holds, or this CLI cannot take a step of, is no candidate, but stays in the facts: its dependents still see
	// it as not landed
	taken := func(id string) bool {
		_, held := in.Claims[id]
		_, lacked := in.lacking[id]
		return held || lacked
	}
	visible = slices.DeleteFunc(slices.Clone(visible), func(r RaftFact) bool { return taken(r.ID) })
	issues = slices.DeleteFunc(slices.Clone(issues), func(i IssueFact) bool { return taken(i.ID) })
	p := picker{in: in, rafts: visible, issues: issues, holds: holds, prefix: prefix, taken: taken}
	// tier 1 (nothing unmet), furthest along first; tier 2 (something unmet) only when tier 1 has nothing
	for _, tier := range []int{1, 2} {
		if d, ok := p.pick(tier); ok {
			return d
		}
	}
	if theme != nil {
		// the theme has open units but none to offer: the walk of the whole theme says what is owed or who holds what
		return decideTarget(in, in.Tributary, theme)
	}
	reasons := whyNone(visible, in.Issues, in)
	if more := skippedIssues(issues, in.Issues, in); len(more) > 0 {
		if reasons == "no claimable raft" {
			reasons = strings.Join(more, "; ")
		} else {
			reasons += "; " + strings.Join(more, "; ")
		}
	}
	return blank("none", prefix+reasons, "")
}

// picker chooses an unnamed session's next unit.
type picker struct {
	in     *Input
	rafts  []RaftFact
	issues []IssueFact
	holds  []string
	prefix string
	taken  func(id string) bool
}

func (p picker) with(d Decision) (Decision, bool) {
	d.Why = p.prefix + d.Why
	return d, true
}

// resume returns a raft this author holds and no live session carries: one that only has to land before one still being built. One built
// on a raft that has not landed has something unmet, so it is resumed in tier 2.
func (p picker) resume(tier int) (Decision, bool) {
	for _, landing := range []bool{true, false} {
		var fitting []RaftFact
		for _, r := range p.rafts {
			if r.Where != "active" || r.Holder == "" || r.Holder != p.in.Author || !Free(r.ID, p.in) || (len(unlandedOns(r)) > 0) != (tier == 2) {
				continue
			}
			action := ForRaft(r, nil).Action
			if landing && action == "done" || !landing && slices.Contains(resumed, action) {
				fitting = append(fitting, r)
			}
		}
		mine := firstOf(fitting, p.in)
		if mine == nil {
			continue
		}
		d := ForRaft(*mine, nil)
		note := ""
		if others := slices.DeleteFunc(slices.Clone(p.holds), func(id string) bool { return id == mine.ID }); len(others) > 0 {
			note = fmt.Sprintf("you hold %s: name one to resume it. ", strings.Join(others, ", "))
		}
		d.Why = note + d.Why
		if !landing {
			d.Why = fmt.Sprintf("Resuming %s: you hold it and no live session carries it. %s", mine.ID, d.Why)
		}
		return d, true
	}
	return Decision{}, false
}

func (p picker) pick(tier int) (Decision, bool) {
	if d, ok := p.resume(tier); ok {
		return d, true
	}
	if tier == 1 {
		if r := nextClaimable(p.rafts, p.in); r != nil {
			return p.with(ForRaft(*r, nil))
		}
		var broken []RaftFact
		for _, r := range p.rafts {
			if p.in.Issues != nil && Fixable(r, p.in.Issues) {
				broken = append(broken, r)
			}
		}
		if r := firstOf(broken, p.in); r != nil {
			return p.with(repairRaft(*r))
		}
	} else {
		var on []RaftFact
		baseOf := make(map[string][]string)
		for _, r := range p.rafts {
			if !readyOn(r) {
				continue
			}
			if bases, _ := basesFor(r, p.in.Rafts, p.in.Issues); len(bases) > 0 {
				on = append(on, r)
				baseOf[r.ID] = bases
			}
		}
		if r := firstOf(on, p.in); r != nil {
			return p.with(readyOnBase(*r, baseOf[r.ID]))
		}
	}
	// a prepared issue to ready (or cluster to raft/design first), one ready refuses to repair, an open rework (a raft's member first),
	// a design of this checkout to resume, an issue to design
	for _, action := range []string{"ready", "fix", "rework-draft", "resume", "idea", "draft"} {
		if action == "ready" {
			if d, ok := p.clusterOrReady(tier); ok {
				return d, true
			}
			continue
		}
		if action == "rework-draft" {
			if d, ok := p.raftRework(tier); ok {
				return d, true
			}
		}
		if i := lowestIssue(p.issues, p.in.Issues, tier, action, p.in); i != nil {
			return p.with(issueDecision(*i, action, p.in.Issues, p.in.Rafts))
		}
	}
	return Decision{}, false
}

func (p picker) clusterOrReady(tier int) (Decision, bool) {
	ids := make([]string, 0, len(p.issues))
	for _, i := range p.issues {
		ids = append(ids, i.ID)
	}
	var groups []query.CoupledGroup
	var groupsBuilt bool
	for _, id := range Order(ids, p.in) {
		i := issueOf(p.issues, id)
		if i == nil {
			continue
		}
		if i.Raft == "" && !i.Added && i.BudgetWhy == "" && i.Status == "prepared" && i.DesignReady && i.ReworkOpen == nil {
			if !groupsBuilt {
				groupsBuilt = true
				allCI, allCR := clusterInputs(p.in.Issues, p.in.Rafts)
				groups = query.PartitionCoupledGroups(allCI, allCR)
			}
			if d, handled, _ := evalClusterCandidateWithGroups(*i, p.in.Issues, p.in.Rafts, tier, p.in, groups); handled {
				if d.Action != "" {
					return p.with(d)
				}
				continue
			}
		}
		if got, _ := issuePick(*i, p.in.Issues, tier, Free(i.ID, p.in), p.in.Rafts); got == "ready" {
			return p.with(issueDecision(*i, "ready", p.in.Issues, p.in.Rafts))
		}
	}
	return Decision{}, false
}

func (p picker) raftRework(tier int) (Decision, bool) {
	var rafts []RaftFact
	members := make(map[string]*IssueFact)
	for _, r := range p.rafts {
		if m, _ := raftReworkPick(r, p.in.Issues, tier, p.in); m != nil && !p.taken(m.ID) {
			rafts = append(rafts, r)
			members[r.ID] = m
		}
	}
	chosen := firstOf(rafts, p.in)
	if chosen == nil {
		return Decision{}, false
	}
	return p.with(reworkDraftDecision(*members[chosen.ID], p.in.Issues))
}

// ActivityOf returns the activity ("" for a mechanical action), the unit and the level a decision asks the worker to deliver.
func ActivityOf(in Input, d Decision) (activity, unit, level string) {
	unit = d.Raft
	if unit == "" {
		unit = d.Ticket
	}
	activity = activityOf[d.Action]
	var r *RaftFact
	if d.Raft != "" {
		r = find(in.Rafts, d.Raft)
	}
	var member *IssueFact
	if d.Ticket != "" {
		member = issueOf(in.Issues, d.Ticket)
	}
	fromMember := false
	switch {
	case d.Action == "fix" && d.Raft != "" && d.Ticket == "":
		activity = "raft" // ready refuses the raft: z-raft repairs it
	case d.Action == "fix" && d.Raft != "":
		activity = "design" // a member that is not design: ready is unfolded, designed and folded again
		fromMember = true
	case d.Action == "fix" && d.Ticket != "":
		activity = "design" // a raftless issue ready refuses is repaired in z-design
		fromMember = true
	case d.Action == "draft" && member != nil:
		fromMember = true
		if member.ReworkOpen != nil && needsCapture(member.ReworkOpen) {
			activity = "idea"
		}
	}
	// answering a review, or its ruling, is the writer's activity
	if r != nil && activity == "final-review" && slices.Contains([]string{"open", "malformed", "rule"}, r.FinalReview) {
		activity = "code"
	}
	if fromMember && member != nil {
		level = member.Level
	} else if r != nil {
		level = r.Level
	} else if i := issueOf(in.Issues, unit); i != nil {
		level = i.Level
	}
	if level == "" {
		level = "normal"
	}
	return activity, unit, level
}

// decisionLacks returns the unit and waiting line when in.Capable cannot deliver d (checking idea-challenge too for queued/unchallenged idea actions).
func decisionLacks(in Input, d Decision) (unit, line string) {
	activity, unit, level := ActivityOf(in, d)
	if in.Capable == nil || activity == "" {
		return unit, ""
	}
	turn := TurnIn(in, d, activity)
	need := in.Capable.Lacks(activity, level, turn)
	if need == "" && d.Action == "idea" {
		need = in.Capable.Lacks("idea-challenge", "normal", turn)
	}
	if need == "" {
		return unit, ""
	}
	return unit, fmt.Sprintf("%s%s: %s %s needs it and %s cannot deliver it", WaitingWords, need, unit, d.Action, in.Capable.CLI)
}

var raftID = regexp.MustCompile(`^R\d`)

// Decide returns the one next action. With a capability, a unit whose next activity this CLI lacks is taken out of the candidates (never
// out of the facts) and the pass is made again; when nothing is left, the answer is a wait that names what kind of worker the units wait
// for.
func Decide(in Input) Decision {
	if in.Capable == nil && !in.MechanicalOnly && !in.ExcludeGating {
		return decideOnce(&in)
	}
	lacking := make(map[string]string)
	gapOf := make(map[string]*guardutil.ConsentGap)
	isCLIGap := make(map[string]bool)
	var order []string
	in.lacking = lacking
	lackOf := func(d Decision) (unit, line string, cliGap bool, gap *guardutil.ConsentGap) {
		activity, unit, level := ActivityOf(in, d)
		if in.MechanicalOnly && !mechanicalActions[d.Action] {
			return unit, fmt.Sprintf("%s %s needs a model (--cli none runs only mechanical actions)", unit, d.Action), false, nil
		}
		if in.ExcludeGating && gatingActions[d.Action] {
			return unit, fmt.Sprintf("%s %s waits for a gating slot (gate_slots cap reached)", unit, d.Action), false, nil
		}
		if in.MechanicalOnly || in.Capable == nil || activity == "" {
			return unit, "", false, nil
		}
		turn := TurnIn(in, d, activity)
		gapAct, gapLevel := activity, level
		need := in.Capable.Lacks(activity, level, turn)
		if need == "" && d.Action == "idea" {
			need = in.Capable.Lacks("idea-challenge", "normal", turn)
			gapAct, gapLevel = "idea-challenge", "normal"
		}
		if need == "" {
			return unit, "", false, nil
		}
		var g *guardutil.ConsentGap
		if in.Capable.Gap != nil {
			g = in.Capable.Gap(gapAct, gapLevel, turn)
		}
		return unit, fmt.Sprintf("%s%s: %s %s needs it and %s cannot deliver it", WaitingWords, need, unit, d.Action, in.Capable.CLI), true, g
	}
	collectGaps := func(units []string) (bool, []guardutil.ConsentGap) {
		hasGap := false
		var out []guardutil.ConsentGap
		seen := make(map[string]bool)
		for _, u := range units {
			if isCLIGap[u] {
				hasGap = true
			}
			if g := gapOf[u]; g != nil {
				key := g.CLI + "\x00" + g.Kind + "\x00" + g.Needed
				if !seen[key] {
					seen[key] = true
					out = append(out, *g)
				}
			}
		}
		return hasGap, out
	}
	waitFor := func(unit, line string, hasGap bool, gaps []guardutil.ConsentGap) Decision {
		var d Decision
		if raftID.MatchString(unit) {
			d = blank("wait", line, unit)
		} else {
			d = Decision{Ticket: unit, Action: "wait", Why: line}
		}
		d.CLIGap = hasGap
		d.Gaps = gaps
		return d
	}
	d := decideOnce(&in)
	for range len(in.Rafts) + len(in.Issues) + 1 { // at most one mark per unit
		unit, line, cliGap, gap := lackOf(d)
		if _, marked := lacking[unit]; line == "" || marked {
			break
		}
		lacking[unit] = line
		isCLIGap[unit] = cliGap
		if gap != nil {
			gapOf[unit] = gap
		}
		order = append(order, unit)
		d = decideOnce(&in)
	}
	if unit, line, cliGap, gap := lackOf(d); line != "" {
		var gaps []guardutil.ConsentGap
		if gap != nil {
			gaps = []guardutil.ConsentGap{*gap}
		}
		// the pass took no notice of the mark (a named unit), or the bound was reached: the answer is the wait
		return waitFor(unit, line, cliGap, gaps)
	}
	if d.Action == "none" && len(order) > 0 {
		lines := make([]string, 0, len(order))
		for _, u := range order {
			lines = append(lines, lacking[u])
		}
		hasGap, gaps := collectGaps(order)
		return waitFor(order[0], strings.Join(lines, "; "), hasGap, gaps)
	}
	if d.Action == "wait" && len(order) > 0 {
		var hit []string
		for _, u := range order {
			if isCLIGap[u] && strings.Contains(d.Why, lacking[u]) {
				hit = append(hit, u)
			}
		}
		if len(hit) > 0 {
			d.CLIGap, d.Gaps = collectGaps(hit)
		}
	}
	return d
}

func raftAllFinished(r RaftFact) bool {
	if len(r.Issues) == 0 || len(r.Layers) < len(r.Issues) {
		return false
	}
	for i, iss := range r.Issues {
		l := layerAt(r, i+1, iss)
		if l == nil || !l.Finished {
			return false
		}
	}
	return true
}

func raftHasOpenRework(r RaftFact, issues []IssueFact) bool {
	if len(r.CodeRework) > 0 {
		return true
	}
	for _, mid := range r.Issues {
		if iss := issueOf(issues, mid); iss != nil && iss.ReworkOpen != nil {
			return true
		}
	}
	return false
}

func decideOptimistic(in *Input) Decision {
	trib := strings.TrimSpace(in.Tributary)
	if optstack.IsImplicitTributary(trib) {
		return blank("wait", fmt.Sprintf("optimistic tributary flow requires an explicit tributary (got %q)", in.Tributary), "")
	}
	if in.Released >= BlockedInARow {
		return blank("none", blockedWhy(), "")
	}
	planIDs, err := lookupPlan(*in, trib)
	if err != nil {
		return blank("wait", err.Error(), "")
	}
	scopedRafts := Kept(in.Rafts, in.Scope)
	scopedIssues := keptIssues(in.Issues, in.Scope)
	present := map[string]bool{}
	nodes := make([]optstack.Node, 0, len(scopedRafts))
	for _, r := range scopedRafts {
		present[r.ID] = true
		nodes = append(nodes, optstack.Node{
			ID:            r.ID,
			Tributary:     r.Tributary,
			Where:         r.Where,
			On:            r.On,
			Optimistic:    r.Optimistic,
			AllFinished:   r.Where == "active" && raftAllFinished(r),
			HasOpenRework: raftHasOpenRework(r, in.Issues),
			Issues:        r.Issues,
		})
	}
	for _, r := range scopedRafts {
		if r.On != "" && r.OnLanded && !present[r.On] {
			present[r.On] = true
			nodes = append(nodes, optstack.Node{ID: r.On, Where: "done"})
		}
	}

	tip := optstack.TributaryTip(nodes, trib)
	// Fork check runs FIRST before any per-raft action.
	if len(tip.Ambiguous) > 0 {
		return blank("wait", tip.Reason, tip.Ambiguous[0])
	}
	if tip.Tip == "" {
		plain := *in
		plain.Optimistic = false
		return decideOnce(&plain)
	}

	holds := optstack.EffectiveHolds(nodes, nil)

	// Collect active rafts in this tributary, ordered base-first by stack depth.
	var active []RaftFact
	for _, r := range scopedRafts {
		if r.Where == "active" && strings.TrimSpace(r.Tributary) == trib {
			active = append(active, r)
		}
	}
	slices.SortFunc(active, func(a, b RaftFact) int {
		da := len(optstack.Ancestors(nodes, a.ID))
		db := len(optstack.Ancestors(nodes, b.ID))
		if da != db {
			return da - db
		}
		return strings.Compare(a.ID, b.ID)
	})
	for _, r := range active {
		if r.StackHold != "" {
			continue
		}
		if _, held := holds[r.ID]; held {
			continue
		}
		d := ForRaft(r, in.Issues)
		// Skip stage on non-tip base rafts so advancing origin/main never loops re-staging beneath an upper raft.
		if d.Action == "stage" && r.ID != tip.Tip {
			continue
		}
		if d.Action != "wait" && d.Action != "none" && d.Action != "end" {
			if who := in.Claims[r.ID]; who != "" {
				return blank("wait", fmt.Sprintf("%s is held by %s", r.ID, who), r.ID)
			}
			return d
		}
	}

	chain := append([]string{tip.Tip}, optstack.Ancestors(nodes, tip.Tip)...)
	for _, aid := range chain {
		if rf := find(scopedRafts, aid); rf != nil && rf.StackHold != "" {
			return ForRaft(*rf, nil)
		}
		if h, held := holds[aid]; held {
			return blank("wait", optstack.FormatHold(h), aid)
		}
		if rf := find(scopedRafts, aid); rf != nil && raftHasOpenRework(*rf, in.Issues) {
			return blank("wait", fmt.Sprintf("%s has open rework: finish rework before stacking on %s", aid, tip.Tip), aid)
		}
	}
	tipRaft := find(scopedRafts, tip.Tip)
	if tipRaft == nil || !raftAllFinished(*tipRaft) {
		if tipRaft != nil {
			return ForRaft(*tipRaft, in.Issues)
		}
		return blank("wait", fmt.Sprintf("tip %s is not finished", tip.Tip), tip.Tip)
	}

	// Tip is unique, finished, unheld, and has no open rework: recommend optimistic ready on the next prepared unit.
	allowed := optstack.AncestorIssues(nodes, tip.Tip)
	depsOK := func(deps []string, own []string) bool {
		ownSet := map[string]bool{}
		for _, m := range own {
			ownSet[m] = true
		}
		for _, dep := range deps {
			if dep == "" || ownSet[dep] || allowed[dep] {
				continue
			}
			if iss := issueOf(in.Issues, dep); iss != nil {
				return false
			}
		}
		return true
	}

	raftSet := make(map[string]bool)
	var allCands []tributaryplan.Candidate
	units := depUnitsOf(in)
	bands, _ := board.DepBands(units)
	unblocks := board.DepUnblocks(units)
	for _, r := range scopedRafts {
		if r.Where != "backlog" || r.Status != "prepared" || !r.DesignReady || r.BudgetWhy != "" || len(r.Issues) == 0 || r.Questions {
			continue
		}
		if strings.TrimSpace(r.Tributary) != trib {
			continue
		}
		if b := blocked(r); b != "" {
			if r.BlockOn != nil {
				if *r.BlockOn != "" && !strings.Contains(*r.BlockOn, "it must be done first") {
					continue
				}
			} else if !strings.Contains(b, "it must be done first") {
				continue
			}
		}
		if _, held := in.Claims[r.ID]; held {
			continue
		}
		if _, lacked := in.lacking[r.ID]; lacked {
			continue
		}
		var extDeps []string
		extDeps = append(extDeps, r.Outside...)
		for _, mid := range r.Issues {
			if mi := issueOf(in.Issues, mid); mi != nil {
				extDeps = append(extDeps, mi.Deps...)
			}
		}
		if depsOK(extDeps, r.Issues) {
			raftSet[r.ID] = true
			allCands = append(allCands, tributaryplan.Candidate{ID: r.ID, Band: bands[r.ID], Unblocks: unblocks[r.ID], Eligible: true})
		}
	}

	for _, iss := range scopedIssues {
		if iss.Raft != "" || iss.Status != "prepared" || !iss.DesignReady || iss.BudgetWhy != "" || iss.GroupedBy != "" || iss.ReadyWhy != "" {
			continue
		}
		if strings.TrimSpace(iss.Tributary) != trib {
			continue
		}
		if _, held := in.Claims[iss.ID]; held {
			continue
		}
		if _, lacked := in.lacking[iss.ID]; lacked {
			continue
		}
		if depsOK(iss.Deps, []string{iss.ID}) {
			allCands = append(allCands, tributaryplan.Candidate{ID: iss.ID, Band: bands[iss.ID], Unblocks: unblocks[iss.ID], Eligible: true})
		}
	}
	if ranked := tributaryplan.Rank(allCands, planIDs); len(ranked) > 0 {
		nextID := ranked[0]
		if raftSet[nextID] {
			return Decision{
				Raft:   nextID,
				Action: "ready",
				Why:    fmt.Sprintf("%s is prepared; run zn ready %s --on %s --optimistic, then ask again.", nextID, nextID, tip.Tip),
			}
		}
		return Decision{
			Ticket: nextID,
			Action: "ready",
			Why:    fmt.Sprintf("%s is prepared; run zn ready %s --on %s --optimistic, then ask again.", nextID, nextID, tip.Tip),
		}
	}
	return blank("wait", fmt.Sprintf("waiting for approval/merge of tip %s in tributary %s (no next prepared unit)", tip.Tip, trib), tip.Tip)
}

// Report is what `work next` prints: the decision's line, and for an unnamed session each raft and issue it passed over.
func Report(in Input, d Decision, reg *projects.Registry) string {
	if d.Owed != nil {
		// a stop: the summary is the line, and each owed item is printed alone on its own line, pastable
		head, rest, _ := strings.Cut(d.Why, "\n")
		line := d
		line.Why = head
		if rest == "" {
			return Say(line)
		}
		return Say(line) + "\n" + rest
	}
	if in.Asked != "" || (d.Action != "none" && d.Action != "ready") || (d.Action == "none" && strings.Contains(d.Why, "in a row")) {
		return Say(d)
	}
	lines := []string{Say(d)}
	passed := Queue(in)
	if in.Tributary != "" {
		if d.Action == "none" {
			return Say(d)
		}
		theme := InTributary(&in, in.Tributary, in.Scope)
		passed = slices.DeleteFunc(passed, func(line string) bool {
			id, _, _ := strings.Cut(line, ":")
			return !slices.Contains(theme, id)
		})
	}
	if d.Action == "none" {
		hold := ""
		if holds := HeldBy(&in); len(holds) > 0 {
			hold = fmt.Sprintf("you hold %s: name one to resume it. ", strings.Join(holds, ", "))
		}
		place := ""
		if name := ScopeName(in.Scope, reg); name != "" {
			place = " in " + name
		}
		lines[0] = fmt.Sprintf("nothing to do - %sno claimable raft%s", hold, place)
	}
	return strings.Join(append(lines, passed...), "\n")
}

// Queue returns a line per raft, then per backlog issue in no raft, that the next action will not take.
func Queue(in Input) []string {
	return append(skipped(Kept(in.Rafts, in.Scope), in.Issues, &in), skippedIssues(keptIssues(in.Issues, in.Scope), in.Issues, &in)...)
}

// Say is a decision as one line.
func Say(d Decision) string {
	why := strings.ReplaceAll(d.Why, "\n", " ")
	if d.Raft == "" && d.Ticket != "" {
		return fmt.Sprintf("%s: %s - %s", d.Ticket, d.Action, why)
	}
	if d.Action == "none" && d.Raft == "" {
		return "nothing to do - " + why
	}
	where := d.Raft
	if where == "" {
		where = "nothing"
	}
	if d.Layer != "" {
		where += " layer " + d.Layer
	}
	ticket := ""
	if d.Ticket != "" {
		ticket = " " + d.Ticket
	}
	return fmt.Sprintf("%s: %s%s - %s", where, d.Action, ticket, why)
}

// ApplyDispatchOutcomes returns a copy of rafts with DispatchOutcome populated for active rafts whose
// dispatch state.json records an awaiting outcome and no questions.md.
func ApplyDispatchOutcomes(rafts []RaftFact, runs map[string]*board.Dispatch) []RaftFact {
	out := slices.Clone(rafts)
	for i := range out {
		if out[i].Where != "active" {
			continue
		}
		run := runs[out[i].ID]
		if run == nil || run.Questions || !dispatch.IsAwaitingOutcome(run.Outcome) {
			continue
		}
		out[i].DispatchOutcome = run.Outcome
	}
	return out
}

// Status returns a line per active raft: its top layer, who holds it since when, and the approvals it waits for.
func Status(rafts []RaftFact) []string {
	rows := slices.DeleteFunc(slices.Clone(rafts), func(r RaftFact) bool { return r.Where != "active" })
	slices.SortStableFunc(rows, func(a, b RaftFact) int { return strings.Compare(a.ID, b.ID) })
	out := make([]string, 0, len(rows))
	unknown := func(s string) string {
		if s == "" {
			return "unknown"
		}
		return s
	}
	for _, r := range rows {
		place, top := "claimed", 0
		for _, layer := range r.Layers {
			if place == "claimed" || layer.Position > top {
				place, top = fmt.Sprintf("layer %d %s", layer.Position, layer.Issue), layer.Position
			}
		}
		waits := ""
		if len(r.Unapproved) > 0 && ForRaft(r, nil).Action == "wait" {
			ids := make([]string, 0, len(r.Unapproved))
			for _, line := range r.Unapproved {
				if word := firstWord.FindString(line); word != "" {
					line = word
				}
				ids = append(ids, line)
			}
			waits = " waits for approval: " + strings.Join(ids, ", ")
		}
		disp := ""
		switch r.DispatchOutcome {
		case dispatch.OutcomeAwaitingApproval:
			if waits != "" {
				disp = " (dispatch: awaiting-approval)"
			} else {
				disp = " dispatch: awaiting-approval"
			}
		case dispatch.OutcomeAwaitingLand:
			disp = " dispatch: awaiting-land"
		}
		out = append(out, fmt.Sprintf("%s %s holder %s since %s%s%s", r.ID, place, unknown(r.Holder), unknown(r.Since), waits, disp))
	}
	return out
}
