// Package work is `zn work`: it reads the tracker's facts and prints the one next action of a worker.
//
// The planner (this file, workpick.go, workwalk.go, workcan.go, workgraph.go) is pure over facts somebody has read; workread.go reads
// them from origin/main, the branches, the worktrees and gh. The skill carries none of this order: `zn work next` prints one line, and
// the worker does that one thing.
package work

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/cmd/guardutil"
	"znile/internal/dispatch"
	"znile/internal/projects"
)

// LayerFact is one layer branch of a raft.
type LayerFact struct {
	Position     int
	Issue        string
	Name         string
	Commits      int
	OnlyStart    bool // the layer's only commit is `tracker: start`
	Finished     bool
	Landed       bool
	ReviewReason string // non-empty when a finished risky layer on a marked raft needs review
}

// RestackStop is a restack stopped in the raft's worktree: on a conflict, or (Red) on a layer whose check is red.
type RestackStop struct {
	Layer string
	Files []string
	Red   bool
}

// CodeRework is an open code rework on a finished layer.
type CodeRework struct {
	Summary string
	Layer   string
}

// RaftFact is a raft as the planner reads it. A pointer field is nil when the reader has not judged it.
type RaftFact struct {
	ID             string
	Slug           string
	Title          string
	Where          string // backlog, active, done
	Status         string
	Blocked        string
	DesignReady    bool
	DepsMet        bool
	Questions      bool
	Issues         []string
	Layers         []LayerFact
	Holder         string
	Since          string
	Stacked        bool
	RestackStopped *RestackStop
	// FinalReview is none (file round 1), open (answer), due (file the next round), malformed, rule or approved (settled).
	FinalReview string
	Trace       bool
	TraceOK     bool
	TraceName   string
	Marked      bool
	Block       *string // "" when ready would accept, else why it would not
	Root        string  // the project's tracker root, "" when the reader has not placed it

	Lands             bool     // done asks every member for an approval that holds
	On                string   // the first unlanded (or first) raft it is built on
	Ons               []string // all rafts it is built on (1..3, sorted)
	UnlandedOn        []string // the rafts in Ons that have not landed yet
	OnLanded          bool     // every raft it is built on is done
	Optimistic        bool     // readied with Stack: optimistic
	Host              string   // durable claim Host: trailer from the ready commit
	LocalHost         string   // this machine's sanitized host name for foreign-host comparison
	StackHold         string   // non-empty formatted hold when held in the inbox
	GuessUnapproved   []string // "<id> (<why>)" per built member with unapproved guesses, read before final review
	Unapproved        []string // "<id> (<why>)" per member whose approval does not hold, read once the final review is approved
	Outside           []string // depends_on ids of its members that are not members
	CodeMax           int      // the most rounds its level allows, 0 when not known
	FinalRound        int      // the latest final review round, 0 for none
	FinalMax          int
	FinalNote         string  // why the final review is malformed or needs a ruling, or what settling it at the maximum asks
	RoundsProblem     string  // a bad risk or a bad [rounds]: the review stage stops until it is fixed
	BlockOn           *string // as Block, with the members of the one raft it could be built on taken as done
	Level             string  // easy, normal or risky: its members' highest; "" is normal
	Light             *bool   // the one light rule; nil: not marked
	LightWhy          string  // why a raft marked light is not light at its tip
	LevelProblem      string  // a final review's Level line holds no level
	Raised            map[string]string
	ApprovalProblem   string
	Waiting           map[string]string // issueID -> found: for unapproved unlanded waits: approval members
	ApprovalRaised    map[string]string
	AcceptanceProblem string
	Mine              bool   // preparing, and a worktree of this checkout remembers that very claim
	Worktree          string // where, relative to the main checkout
	PRState           string // open, merged, closed or none: that worktree's branch's pull request
	PRNumber          int
	Stamp             string // the status value as written, which a remembered claim equals
	Kind              string // feature, defect or chore
	Tributary         string // "" is unsorted
	Single            bool

	PreCodeUnapproved  map[string]string     // issue -> short reason when its pre-code approval is missing or stale
	CodeRework         map[string]CodeRework // issue -> open code rework on its finished layer
	DispatchOutcome    string                // awaiting-approval or awaiting-land when state.json has no questions.md
	BudgetWhy          string                // non-empty when backlog start is blocked by a budget envelope or config error
	Staged             *bool                 // published top-layer staged.md matches non-approval tree and origin/main
	Dispatched         bool                  // running under ZN_DISPATCH
	ClosesDiffs        []dispatch.ClosesDiff // merged commit diffs for closing rafts
	ClosesProblem      string                // non-empty when an active closing raft's Closes: line or diffs fail to load
	AgentCanFinishDone bool                  // active profile allows agent to run done directly
	HumanOnlyMerge     bool                  // active profile sets merge.who = "human"
}

// ReworkOpen is the open idea or design rework of a backlog issue.
type ReworkOpen struct {
	Summary        string
	NeedsIdea      bool
	IdeaRecaptured bool
	MaxIdeaN       int
	OwnerNotes     string
	MissingGuesses []string
	LayerHint      string
}

// IssueFact is an issue not in done/: a dependency that is not listed has landed.
type IssueFact struct {
	ID             string
	Root           string
	Status         string // new, preparing, prepared, active, closed
	Raft           string // "" when it is in none
	DesignReady    bool
	Sized          bool
	Deps           []string
	DraftBlock     string // "" when z-design's claim gate accepts it, else its reason
	Added          bool   // an issue added to a running raft: never picked here
	Mine           bool   // preparing, and its prep worktree is in this checkout
	Level          string // "" is normal
	Light          bool   // in no raft and light
	LightWhy       string
	ReadyWhy       string // why `ready <issue>` refuses it with its dependencies taken as done; "" when it readies it
	DesignReviewed bool
	GroupedBy      string // the raft not done that lists it while z-raft groups it
	Tributary      string
	Type           string
	Project        string
	Cohort         string
	Touched        []string
	Solo           bool
	Questions      bool `json:"questions,omitempty"`
	IdeaState      string
	ReworkOpen     *ReworkOpen
	BudgetWhy      string // non-empty when backlog start is blocked by a budget envelope or config error
}

// Carrier is the session that last asked for an item, and how many seconds ago.
type Carrier struct {
	Session string
	Age     int
}

// ClaimFact is what a checkout remembers of a claim: the worktree, and the state of its branch's pull request.
type ClaimFact struct {
	Worktree string
	PR       string
	Number   int
}

// Capability is what the worker's CLI can deliver: Lacks returns "" when it can do the activity at the level, else the need as the
// waiting line words it. Gap optionally returns the eligible one-step-down substitute gap for that activity/level.
type Capability struct {
	CLI   string
	Lacks func(activity, level string, turn int) string
	Gap   func(activity, level string, turn int) *guardutil.ConsentGap
}

// Input is everything Decide reads.
type Input struct {
	KeeperProblem  func(r RaftFact) string     // why `status <R> prepared` would refuse this raft; "" for nothing
	ClaimOf        func(r RaftFact) *ClaimFact // looked up only for a unit of a named walk
	GivenBack      string                      // the unit this session gave back last
	Asked          string
	Held           string
	Author         string // "Name <email>" of this checkout
	Released       int    // how many rafts this session released in a row
	Scope          string // a project's tracker root; "" is every project
	Rafts          []RaftFact
	Issues         []IssueFact
	TakenRaftSlugs map[string]bool     // global taken raft slugs across backlog, active, done, and retired
	Session        string              // "" when it cannot be named: nothing held is resumed
	Carriers       map[string]Carrier  // by raft or issue id
	One            bool                // a named raft answers only its own next action
	Tributary      string              // an unnamed pick is limited to this tributary and what it depends on
	Optimistic     bool                // continuous optimistic tributary flow (--optimistic)
	Claims         map[string]string   // unit id -> the worker that holds its activity
	Paused         bool                // daemon global pause flag (f0566)
	PausedUnits    map[string]bool     // daemon per-unit pause flags (f0566)
	Capable        *Capability         // nil: it can deliver everything
	MechanicalOnly bool                // --cli none: return only mechanical actions
	ExcludeGating  bool                // cap refusal retry: skip gating actions
	RaftRequired   *bool               // nil defaults to true; false skips z-raft clustering
	Plans          map[string][]string // PlanKey(root, tributary) -> ordered ID list
	PlanErrors     map[string]error    // PlanKey(root, tributary) -> parse/validation error
	lacking        map[string]string   // set by Decide: unit id -> its waiting line
}

// PlanKey returns the map key for a project root's tributary plan.
func PlanKey(root, tributary string) string {
	if root == "" {
		return tributary
	}
	return root + ":" + tributary
}

// Stale is how long in seconds a carrier may be silent before it is taken as gone.
const Stale = 6 * 3600

// BlockedInARow is how many blocked releases in a row stop an unnamed session.
const BlockedInARow = 2

// WaitingWords start a wait for a worker whose CLI has the model: it does not clear by itself.
const WaitingWords = "waiting for a worker with "

// activityOf is the activity (.models.toml) an action is; the actions left out need no model.
var activityOf = map[string]string{
	"idea":         "idea",
	"draft":        "design",
	"rafting":      "raft",
	"implement":    "code",
	"rework":       "code",
	"finish":       "code",
	"review":       "code",
	"trace":        "code",
	"final-review": "final-review",
	"ready":        "code", // a readied raft is built next: a CLI that cannot code it is not handed it
}

// mechanicalActions are the actions allowed under --cli none.
var mechanicalActions = map[string]bool{
	"ready":   true,
	"restack": true,
	"done":    true,
	"stage":   true,
	"release": true,
	"wait":    true,
	"end":     true,
	"none":    true,
}

// gatingActions are the actions capped by [workers] gate_slots.
var gatingActions = map[string]bool{
	"draft":     true,
	"fix":       true,
	"implement": true,
	"finish":    true,
	"rework":    true,
	"done":      true,
	"stage":     true,
	"restack":   true,
}

func unlandedOns(r RaftFact) []string {
	if len(r.UnlandedOn) > 0 {
		return r.UnlandedOn
	}
	if r.On != "" && !r.OnLanded {
		return []string{r.On}
	}
	return nil
}

func isForeignHost(r RaftFact) bool {
	return r.Where == "active" && r.Host != "" && r.LocalHost != "" && r.Host != r.LocalHost
}

// Owed is something only the person can do: a command to paste, or the path of a file to edit or answer, and what to do.
type Owed struct {
	Command string
	Note    string
}

// Decision is the one next action.
type Decision struct {
	Owed    []Owed // a stop: what the person owes
	Raft    string
	Layer   string
	Ticket  string
	Action  string
	Why     string
	CLIGap  bool                   `json:"cliGap,omitempty"`
	Gaps    []guardutil.ConsentGap `json:"gaps,omitempty"`
	OnBases []string               `json:"onBases,omitempty"` // structured --on base raft IDs for mechanical ready execution
}

// Free says whether this session may resume a held item nobody named: only a session that can be named, and only when no other live
// session carries the item.
func Free(id string, in *Input) bool {
	if in == nil || in.Session == "" {
		return false
	}
	c, ok := in.Carriers[id]
	return !ok || c.Session == in.Session || c.Age > Stale
}

func blockedWhy() string {
	return fmt.Sprintf("%d rafts in a row were released as blocked. Stop. This is more likely the worker or the tool than the rafts.", BlockedInARow)
}

func blank(action, why, raft string) Decision {
	return Decision{Raft: raft, Action: action, Why: why}
}

func find(rafts []RaftFact, id string) *RaftFact {
	for i := range rafts {
		if rafts[i].ID == id {
			return &rafts[i]
		}
	}
	return nil
}

func issueOf(issues []IssueFact, id string) *IssueFact {
	for i := range issues {
		if issues[i].ID == id {
			return &issues[i]
		}
	}
	return nil
}

// Claimable says whether an unnamed session may take this raft.
func Claimable(r RaftFact) bool {
	if r.Blocked != "" || r.Status == "blocked" {
		return false
	}
	if r.BudgetWhy != "" {
		return false
	}
	if r.Block != nil {
		return *r.Block == ""
	}
	return r.Where == "backlog" && r.Status == "prepared" && r.DesignReady && r.DepsMet && !r.Questions
}

// blocked returns the judged reason ready refuses the raft, "" when it was not judged or accepts.
func blocked(r RaftFact) string {
	if r.Block == nil {
		return ""
	}
	return *r.Block
}

// Kept returns the rafts of one project's tracker root, or all of them for "".
func Kept(rafts []RaftFact, scope string) []RaftFact {
	if scope == "" {
		return rafts
	}
	var out []RaftFact
	for _, r := range rafts {
		if r.Root == scope {
			out = append(out, r)
		}
	}
	return out
}

// ScopeName returns the project name of a tracker root, or "" for none.
func ScopeName(scope string, reg *projects.Registry) string {
	if scope == "" {
		return ""
	}
	if reg != nil {
		if p, ok := reg.ProjectOf(scope); ok {
			return p.Name
		}
	}
	if scope == projects.RootTracker {
		return "__root__"
	}
	if name, ok := strings.CutPrefix(scope, ".trackers/"); ok && name != "" && !strings.Contains(name, "/") {
		return name
	}
	if name, _, ok := strings.Cut(scope, "/"); ok && name != "" {
		return name
	}
	return scope
}

// firstOf returns the first of rafts in Order (the unit that unblocks the most, then the lowest id), or nil for none.
func firstOf(rafts []RaftFact, in *Input) *RaftFact {
	if len(rafts) == 0 {
		return nil
	}
	ids := make([]string, 0, len(rafts))
	for _, r := range rafts {
		ids = append(ids, r.ID)
	}
	return find(rafts, Order(ids, in)[0])
}

// nextClaimable returns the next raft an unnamed session may take.
func nextClaimable(rafts []RaftFact, in *Input) *RaftFact {
	var candidates []RaftFact
	for _, r := range rafts {
		if Claimable(r) {
			candidates = append(candidates, r)
		}
	}
	return firstOf(candidates, in)
}

// oneReason returns the first reason this raft is not offered, "" when it is offered or done. all is nil when the issues were not read.
func oneReason(r RaftFact, all []IssueFact, in *Input) string {
	if in != nil && in.PausedUnits[r.ID] {
		return "paused by owner"
	}
	if r.Where == "backlog" && r.BudgetWhy != "" {
		return r.BudgetWhy
	}
	if Claimable(r) || r.Where == "done" {
		return ""
	}
	if r.Blocked != "" || r.Status == "blocked" {
		reason := r.Blocked
		if reason == "" {
			reason = "blocked"
		}
		return fmt.Sprintf("is blocked (%s): a human resolves it with ./zn resolve", reason)
	}
	if r.Where == "backlog" && raftReworkMember(r, all) != nil {
		for _, tier := range []int{1, 2} {
			m, why := raftReworkPick(r, all, tier, in)
			if m != nil {
				return ""
			}
			if why != "" {
				return why
			}
		}
	}
	if b := blocked(r); b != "" {
		return b
	}
	if r.Where == "active" {
		if d := ForRaft(r, nil); d.Action == "wait" {
			if len(r.Unapproved) > 0 {
				return "waits for approval: " + strings.Join(r.Unapproved, ", ")
			}
			if why := r.PreCodeUnapproved[d.Ticket]; why != "" {
				return fmt.Sprintf("waits for approval: %s (%s)", d.Ticket, why)
			}
		}
		return "is held"
	}
	if r.Where == "backlog" {
		switch {
		case r.Questions:
			return "needs a human (questions.md)"
		case r.Status != "prepared" || !r.DesignReady:
			return fmt.Sprintf("is %s, design not ready", r.Status)
		case !r.DepsMet:
			return "has a dependency that is not done"
		}
	}
	return "is " + r.Where
}

// skipped returns a sorted "<id>: <why>" line per raft that is not offered.
func skipped(rafts []RaftFact, all []IssueFact, in *Input) []string {
	var lines []string
	for _, r := range rafts {
		if why := oneReason(r, all, in); why != "" {
			lines = append(lines, r.ID+": "+why)
		}
	}
	slices.Sort(lines)
	return lines
}

func whyNone(rafts []RaftFact, all []IssueFact, in *Input) string {
	lines := skipped(rafts, all, in)
	if len(lines) == 0 {
		return "no claimable raft"
	}
	return strings.Join(lines, "; ")
}

func of(r RaftFact, action, why, ticket string, layer *LayerFact) Decision {
	d := Decision{Raft: r.ID, Ticket: ticket, Action: action, Why: why}
	if layer != nil {
		d.Layer = fmt.Sprintf("%d %s", layer.Position, layer.Issue)
	}
	return d
}

func layerAt(r RaftFact, _ int, issue string) *LayerFact {
	for i := range r.Layers {
		if r.Layers[i].Issue == issue {
			return &r.Layers[i]
		}
	}
	return nil
}

func ofAtMost(most int) string {
	if most == 0 {
		return ""
	}
	return fmt.Sprintf(" of at most %d", most)
}

func roundFile(prefix string, n int) string {
	if n == 0 {
		return fmt.Sprintf("the open %s file", prefix)
	}
	return fmt.Sprintf("%s-%03d.md", prefix, n)
}

func lastRound(n, most int, prefix string) string {
	if n == 0 || most == 0 || n < most {
		return ""
	}
	return fmt.Sprintf(" This is round %d of %d, the last: after it, what stays refuted or open goes under ## Open to the human, qualified by its review file after round 1 (- %s-%03d F1: ...).", n, most, prefix, n)
}

func lapsed(r RaftFact) string {
	if r.Light != nil && !*r.Light && r.LightWhy != "" {
		return dispatch.LapsedNote(r.LightWhy)
	}
	return ""
}

// restackRedNote is the worker's note for a restack stopped at a layer whose check is red.
func restackRedNote(raft, layer, issue string) string {
	return fmt.Sprintf("A restack of %[1]s stopped at %[2]s: %[3]s's check.sh is red on the restacked tip. That tip is on the branch %[2]s and not pushed (the layers below it that passed already are). Fix the layer on that tip (run zn check %[3]s), run zn finish %[3]s, then zn restack %[1]s and ask again. If the failure is not yours to fix, or the fix is not clear, stop and ask the owner (write questions.md, as z-work says), naming the layer and the failing check. Never force-push by hand. zn restack %[1]s --abort puts the layers not yet pushed back as before the run.", raft, layer, issue)
}

// restackConflictNote is the worker's note for a restack stopped on a conflict.
func restackConflictNote(raft, layer string, files []string) string {
	named := "the conflicted files"
	if len(files) > 0 {
		named = strings.Join(files, ", ")
	}
	return fmt.Sprintf("A restack of %[1]s is stopped on a conflict at %[2]s. Read both sides of %[3]s and resolve them keeping both intents, git add them, run the specs they select by name (lune run z-nile/affected -- <the files> lists them), then run zn restack %[1]s --continue and ask again; a later layer may stop again, then repeat. If the check goes red after the continue, that layer and the ones above it are not pushed (the layers below it that passed already are) and your resolution stays on the layer locally: fix the layer, zn finish its issue, then run a plain zn restack %[1]s. If the resolution empties a commit (its change is already below), stop and ask; never git rebase --skip and never --allow-empty without the owner's answer. If the two sides changed the same behaviour on purpose and you cannot tell which the owner wants, stop and ask (write questions.md, as z-work says), naming the files and both intents. Never drop a commit, never force-push by hand. zn restack %[1]s --abort puts the layers not yet pushed and the worktree back and leaves the pushed ones (it never moves origin back); a plain zn restack %[1]s then goes on from them.", raft, layer, named)
}

var firstWord = regexp.MustCompile(`^\S+`)

// ForRaft returns the one next action for a raft this session already holds, or was named. all is nil when the issues were not read.
func ForRaft(r RaftFact, all []IssueFact) Decision {
	const fresh = "Stop. Tell the person to start a fresh session (or /clear) and run z-work again."
	if r.Where == "done" {
		return of(r, "end", r.ID+" landed. "+fresh, "", nil)
	}
	if r.Blocked != "" || r.Status == "blocked" {
		reason := r.Blocked
		if reason == "" {
			reason = "blocked"
		}
		return of(r, "end", fmt.Sprintf("%s is blocked (%s): a human resolves it with ./zn resolve %s <decision>. %s", r.ID, reason, r.ID, fresh), "", nil)
	}
	if r.Questions && r.Where == "backlog" {
		return of(r, "end", r.ID+" was released and needs a human (questions.md). "+fresh, "", nil)
	}
	if r.Questions && r.Where == "active" {
		return of(r, "release", fmt.Sprintf("questions.md is in %[1]s. From the main checkout run zn stop %[1]s, tell the person, then ask again.", r.ID), "", nil)
	}
	if r.Where == "backlog" {
		return forBacklogRaft(r, all)
	}
	if r.Where != "active" {
		return of(r, "none", fmt.Sprintf("%s is %s: nothing to run", r.ID, r.Where), "", nil)
	}
	if len(r.Issues) == 0 {
		return of(r, "none", r.ID+" has no issues", "", nil)
	}
	if r.RoundsProblem != "" {
		return of(r, "none", r.RoundsProblem, "", nil)
	}
	if r.ClosesProblem != "" {
		return of(r, "none", r.ClosesProblem, "", nil)
	}
	if r.LevelProblem != "" {
		return of(r, "none", fmt.Sprintf("%s: %s: fix the review's Level line (easy, normal or risky); nothing runs until then", r.ID, r.LevelProblem), "", nil)
	}
	if r.ApprovalProblem != "" {
		return of(r, "none", fmt.Sprintf("%s: %s: fix the review's Approval line (auto, post-code, pre-code or both); nothing runs until then", r.ID, r.ApprovalProblem), "", nil)
	}
	if len(r.Raised) > 0 {
		var named []string
		for _, ticket := range sortedKeys(r.Raised) {
			named = append(named, ticket+" to "+r.Raised[ticket])
		}
		survivors := 0
		for _, id := range r.Issues {
			if _, isRaised := r.Raised[id]; !isRaised {
				survivors++
			}
		}
		tail := "the other members stay prepared with no raft and are readied again, each alone (zn ready <id>)"
		if survivors >= 2 {
			tail = fmt.Sprintf("surviving unraised siblings remain grouped (cohort: salvage-%s) for zn salvage <new-R> --from %s (a lone survivor is readied alone with zn ready <id>)", strings.ToLower(r.ID), r.ID)
		}
		return of(r, "release", fmt.Sprintf("A review of %[1]s raised %[2]s. From the main checkout run zn stop %[1]s: it empties the raft and gives it back to the backlog, publishes each raised risk: and sets each raised ticket back to design: draft; %[3]s. Then ask again (a ticket raised to risky needs a design review).", r.ID, strings.Join(named, ", "), tail), "", nil)
	}
	if s := r.RestackStopped; s != nil {
		if s.Red {
			return of(r, "restack", restackRedNote(r.ID, s.Layer, s.Layer[strings.LastIndex(s.Layer, "/")+1:]), "", nil)
		}
		return of(r, "restack", restackConflictNote(r.ID, s.Layer, s.Files), "", nil)
	}
	if r.StackHold != "" {
		return of(r, "wait", fmt.Sprintf("%s is held in the inbox (%s): ask the person to run zn stack resolve %s --action continue|restack|drop", r.ID, r.StackHold, r.ID), "", nil)
	}
	if isForeignHost(r) {
		return of(r, "wait", fmt.Sprintf("%s is held on %s: ask again once that host releases or R0100 takes it over", r.ID, r.Host), "", nil)
	}
	below := ""
	for i, issue := range r.Issues {
		layer := layerAt(r, i+1, issue)
		if _, waiting := r.Waiting[issue]; waiting && (layer == nil || !layer.Landed) {
			if below == "" {
				if d, ok := forLayer(r, issue, layer); ok {
					return d
				}
			}
			// At least one unlanded member sits below this waiting issue:
			// stop here and proceed to forBuiltRaft scoped to <= below.
			break
		}
		if d, ok := forLayer(r, issue, layer); ok {
			return d
		}
		if layer == nil || !layer.Landed {
			below = issue
		}
	}
	if r.AcceptanceProblem != "" {
		return of(r, "none", fmt.Sprintf("%s: %s", r.ID, r.AcceptanceProblem), "", nil)
	}
	return forBuiltRaft(r)
}

func forBacklogRaft(r RaftFact, all []IssueFact) Decision {
	if r.BudgetWhy != "" {
		return of(r, "none", r.BudgetWhy, "", nil)
	}
	if m := raftReworkMember(r, all); m != nil {
		return reworkDraftDecision(*m, all)
	}
	if Claimable(r) {
		return of(r, "ready", fmt.Sprintf("%[1]s is prepared and ready would accept it. From the main checkout run zn ready %[1]s, then ask again.", r.ID), "", nil)
	}
	why := r.ID + " has a dependency that is not done"
	switch {
	case r.BudgetWhy != "":
		why = r.BudgetWhy
	case blocked(r) != "":
		why = blocked(r)
	case !r.DesignReady:
		why = r.ID + " is not design: ready"
	case r.Status != "prepared":
		why = fmt.Sprintf("%s is %s, not prepared", r.ID, r.Status)
	}
	return of(r, "none", why, "", nil)
}

// forLayer returns what the layer of one member asks for; false when it is finished.
func forLayer(r RaftFact, issue string, layer *LayerFact) (Decision, bool) {
	preCode := func() Decision {
		return of(r, "wait", fmt.Sprintf("%[1]s waits for the person before coding %[2]s: zn approve %[2]s from anywhere in the checkout (%[3]s); zn guesses %[1]s lists what to review. Tell the person, then ask again with no raft.", r.ID, issue, r.PreCodeUnapproved[issue]), issue, layer)
	}
	_, unapproved := r.PreCodeUnapproved[issue]
	if layer != nil && layer.Landed {
		return Decision{}, false
	}
	if layer == nil {
		if found, waiting := r.Waiting[issue]; waiting {
			if found != "" {
				return of(r, "wait", fmt.Sprintf("%s waits for approval (%s): zn approve %s, or zn reject %s", issue, found, issue, issue), issue, nil), true
			}
			return of(r, "wait", fmt.Sprintf("%s waits for approval: zn approve %s, or zn reject %s", issue, issue, issue), issue, nil), true
		}
		if unapproved {
			return preCode(), true
		}
		return of(r, "implement", fmt.Sprintf("%s has no layer yet. Run zn start %s and ask again.", issue, r.ID), issue, nil), true
	}
	if !layer.Finished {
		if layer.OnlyStart || layer.Commits == 0 {
			if unapproved {
				return preCode(), true
			}
			return of(r, "implement", fmt.Sprintf("Build %[1]s on %[2]s until zn check %[1]s is green, then ask again. Do not run zn finish yet.", issue, layer.Name), issue, layer), true
		}
		return of(r, "finish", fmt.Sprintf("Run zn finish %s. If the check is red, fix the code and run finish again. The same check failing after a real second attempt is blocked: write questions.md, commit it, zn stop %s, and ask again.", issue, r.ID), issue, layer), true
	}
	if r.Marked && layer.ReviewReason != "" {
		return of(r, "review", fmt.Sprintf("Run the per-layer code review for %s (%s) before starting the next layer: %s%s", issue, layer.Name, layer.ReviewReason, dispatch.ClosingBrief(r.ClosesDiffs)), issue, layer), true
	}
	if cr, ok := r.CodeRework[issue]; ok {
		return of(r, "rework", fmt.Sprintf("%[1]s has open code rework on %[2]s: %[3]s. Change the code, run zn finish %[1]s, then zn restack %[4]s, and ask again.", issue, layer.Name, cr.Summary, r.ID), issue, layer), true
	}
	return Decision{}, false
}

// forBuiltRaft returns the next action of an active raft whose every layer is finished.
func forBuiltRaft(r RaftFact) Decision {
	traceFile := r.TraceName
	if traceFile == "" {
		traceFile = "trace.md"
	}
	if !r.Stacked {
		return of(r, "restack", fmt.Sprintf("Run zn restack %s, then ask again.", r.ID), "", nil)
	}
	if !r.Trace {
		return of(r, "trace", fmt.Sprintf("Append and commit the final Verification log entries (zz-execute Phase 5 step 1), then run zn trace %[1]s and commit that skeleton as %[2]s in %[1]s's folder, then ask again.", r.ID, traceFile), "", nil)
	}
	if len(r.GuessUnapproved) > 0 {
		return of(r, "wait", fmt.Sprintf("%[1]s waits for approval before final review: %[2]s; walk them with zn approve %[1]s.", r.ID, strings.Join(r.GuessUnapproved, ", ")), "", nil)
	}
	brief := dispatch.FinalBrief(r.ID) + lapsed(r) + dispatch.ClosingBrief(r.ClosesDiffs)
	review, refute := roundFile("final-review", r.FinalRound), roundFile("final-refute", r.FinalRound)
	switch r.FinalReview {
	case "approved":
	case "open":
		return of(r, "final-review", fmt.Sprintf("Answer %s in %s (zz-execute Phase 5): every finding gets a line, fixed or refuted, and nothing goes to the human between rounds. Commit, then ask again.%s%s", review, refute, lastRound(r.FinalRound, r.FinalMax, "final-review"), brief), "", nil)
	case "malformed", "rule":
		note := r.FinalNote
		if note == "" {
			note = "the final review is not in order"
		}
		return of(r, "final-review", note+" Do not guess a ruling under zn dispatch; otherwise answer an open ruling with a recorded guess (zn guess).", "", nil)
	case "due":
		return of(r, "final-review", fmt.Sprintf("Run final review round %d%s (zz-execute Phase 5); it refills %s. %s%s", r.FinalRound+1, ofAtMost(r.FinalMax), traceFile, dispatch.LaterRule(review, refute), brief), "", nil)
	default:
		return of(r, "final-review", fmt.Sprintf("Run the final review (zz-execute Phase 5). It fills %s and writes final-review-NNN.md. Then ask again.%s", traceFile, brief), "", nil)
	}
	if !r.TraceOK {
		return of(r, "trace", fmt.Sprintf("zn trace %s --check does not pass. Fix %s, then ask again.", r.ID, traceFile), "", nil)
	}
	unlanded := unlandedOns(r)
	onUnlanded := len(unlanded) > 0
	if !onUnlanded && r.Staged != nil && !*r.Staged && (len(r.Unapproved) > 0 || r.Dispatched || r.HumanOnlyMerge) {
		return of(r, "stage", fmt.Sprintf("Run zn done %[1]s --stage to rehearse the merge and affected gate before owner approval. If staging fails, fix the failure on the branch (re-finishing, re-reviewing, and re-checking trace if code changes) and re-stage; once staging passes, ask again.", r.ID), "", nil)
	}
	if len(r.Unapproved) > 0 {
		ids := make([]string, 0, len(r.Unapproved))
		for _, line := range r.Unapproved {
			if word := firstWord.FindString(line); word != "" {
				line = word
			}
			ids = append(ids, line)
		}
		return of(r, "wait", fmt.Sprintf("%[1]s waits for the person: zn approve %[2]s from anywhere in the checkout (%[3]s); zn guesses %[1]s lists what to review. Tell the person, then ask again with no raft.", r.ID, strings.Join(ids, ", "), strings.Join(r.Unapproved, ", ")), "", nil)
	}
	if onUnlanded {
		if len(unlanded) == 1 {
			return of(r, "wait", fmt.Sprintf("%s is built on %s, which has not landed. Tell the person, then ask again with no raft.", r.ID, unlanded[0]), "", nil)
		}
		return of(r, "wait", fmt.Sprintf("%s is built on %s, which have not landed. Tell the person, then ask again with no raft.", r.ID, strings.Join(unlanded, ", ")), "", nil)
	}
	if (r.Dispatched && !r.AgentCanFinishDone) || r.HumanOnlyMerge {
		return of(r, "wait", fmt.Sprintf("%[1]s is staged and ready to land; the person runs zn done %[1]s with their own credentials.", r.ID), "", nil)
	}
	note := ""
	if r.FinalNote != "" {
		note = r.FinalNote + " "
	}
	return of(r, "done", fmt.Sprintf("%sRun zn done %s. It lands the stack. Then ask again.", note, r.ID), "", nil)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// depUnitsOf is the graph Order ranks by: over the whole open tracker, as the board counts it.
func depUnitsOf(in *Input) []board.DepUnit {
	rafts, issues := nodesOf(in)
	return board.DepUnits(rafts, issues)
}
