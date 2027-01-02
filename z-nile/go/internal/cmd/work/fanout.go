package work

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strings"

	"znile/internal/cmd/board"
	"znile/internal/cmd/query"
	"znile/internal/dispatch"
	"znile/internal/projects"
)

// DefaultFanoutConcurrency is the default upper bound on parallel fan-out tasks.
const DefaultFanoutConcurrency = 4

// DefaultFanoutMaxWaves is the default number of waves executed by RunFanoutLoop.
const DefaultFanoutMaxWaves = 1

// FanoutTask is one planned unit of concurrent work emitted by PlanFanout.
type FanoutTask struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`               // "idea", "design", "ready", or "raft"
	Activity string   `json:"activity,omitempty"` // "idea", "design", "code", "final-review", "raft", or ""
	Level    string   `json:"level,omitempty"`    // "easy", "normal", or "risky"
	Argv     []string `json:"argv"`               // deterministic logical command (["zn", ...])
	Paths    []string `json:"paths,omitempty"`    // normalized repo-relative Touched modules for rafts
	Why      string   `json:"why"`
}

// FanoutBlocker carries structured blocker metadata for one skipped or isolated unit.
type FanoutBlocker struct {
	Reason      string `json:"reason"`
	BlockerKind string `json:"blocker_kind"`
	BlockerPath string `json:"blocker_path,omitempty"`
	BlockedBy   string `json:"blocked_by,omitempty"`
	NextAction  string `json:"next_action"`
}

// FanoutSkip records a candidate excluded from a fan-out batch and the reason why.
type FanoutSkip struct {
	ID          string `json:"id"`
	Reason      string `json:"reason"`
	BlockerKind string `json:"blocker_kind"`
	BlockerPath string `json:"blocker_path,omitempty"`
	BlockedBy   string `json:"blocked_by,omitempty"`
	NextAction  string `json:"next_action"`
}

// FanoutOpts configures PlanFanout and RunFanoutLoop.
type FanoutOpts struct {
	MaxConcurrency int
	Isolated       map[string]string // unit id -> root stop reason
	ActiveHeld     []string          // raft/issue ids holding active dispatch locks (modelstep.LockHeld)
	Homes          []string          // known project home directories (e.g., ["arcade", "pickman", "z-nile"])
	HomeOf         func(root string) string
}

// FanoutPlan is the deterministic output of PlanFanout.
type FanoutPlan struct {
	MaxConcurrency  int                      `json:"max_concurrency"`
	Tasks           []FanoutTask             `json:"tasks"`
	Skips           []FanoutSkip             `json:"skips"`
	Isolated        map[string]string        `json:"isolated"`
	IsolatedDetails map[string]FanoutBlocker `json:"isolated_details"`
}

func isEmptyBacklogRaft(r RaftFact) bool {
	return r.Where == "backlog" && len(r.Issues) == 0
}

var repoRootFiles = map[string]bool{
	"AGENTS.md":    true,
	"CLAUDE.md":    true,
	"zn":           true,
	".models.toml": true,
	".luaurc":      true,
	"rokit.toml":   true,
	"stylua.toml":  true,
	"selene.toml":  true,
}

func isRepoRelative(cleaned string, homes []string) bool {
	if repoRootFiles[cleaned] || cleaned == "scripts" || strings.HasPrefix(cleaned, "scripts/") {
		return true
	}
	if cleaned == ".trackers" || strings.HasPrefix(cleaned, ".trackers/") {
		return true
	}
	for _, h := range homes {
		if h == "" || h == "." {
			continue
		}
		if cleaned == h || strings.HasPrefix(cleaned, h+"/") {
			return true
		}
	}
	return false
}

// NormalizeTouchedPaths converts an issue's Touched modules into sorted, deduplicated repo-relative slash paths.
func NormalizeTouchedPaths(home string, raw []string, homes []string) ([]string, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	cleaned := make([]string, 0, len(raw))
	wholeRepo := false
	for _, item := range raw {
		s := strings.TrimSpace(item)
		if s == "" || strings.HasPrefix(s, "/") || strings.ContainsAny(s, "*?[") {
			return nil, false
		}
		c := path.Clean(s)
		if c == "." || c == ".." {
			return nil, false
		}
		if isRepoRelative(c, homes) {
			wholeRepo = true
		}
		cleaned = append(cleaned, c)
	}
	out := make([]string, 0, len(cleaned))
	for _, c := range cleaned {
		norm := c
		if !wholeRepo && home != "" && home != "." {
			norm = path.Clean(path.Join(home, c))
		}
		if norm == "." || norm == ".." || strings.HasPrefix(norm, "../") || strings.HasPrefix(norm, "/") {
			return nil, false
		}
		out = append(out, norm)
	}
	slices.Sort(out)
	return slices.Compact(out), true
}

func defaultHomeOf(root string) string {
	if root == "" || root == projects.RootTracker {
		return "."
	}
	if name, ok := strings.CutPrefix(root, ".trackers/"); ok && name != "" && !strings.Contains(name, "/") {
		return name
	}
	if name, _, ok := strings.Cut(root, "/"); ok && name != "" {
		return name
	}
	return "."
}

// RaftPaths returns the sorted union of normalized repo-relative Touched modules for non-landed members of r.
func RaftPaths(r RaftFact, issues []IssueFact, homeOf func(root string) string, homes []string) (paths []string, unknown bool) {
	if len(r.Issues) == 0 {
		return nil, true
	}
	resolve := homeOf
	if resolve == nil {
		resolve = defaultHomeOf
	}
	var all []string
	for idx, mid := range r.Issues {
		if l := layerAt(r, idx+1, mid); l != nil && l.Landed {
			continue
		}
		m := issueOf(issues, mid)
		if m == nil {
			return nil, true
		}
		home := resolve(m.Root)
		if home == "" {
			home = "."
		}
		norm, ok := NormalizeTouchedPaths(home, m.Touched, homes)
		if !ok {
			return nil, true
		}
		all = append(all, norm...)
	}
	if len(all) == 0 {
		return nil, false
	}
	slices.Sort(all)
	return slices.Compact(all), false
}

// PathsConflict reports whether two path sets conflict under query.PathOverlaps or fail-closed unknown state.
func PathsConflict(aPaths []string, aUnknown bool, bPaths []string, bUnknown bool) bool {
	if aUnknown || bUnknown {
		return true
	}
	for _, a := range aPaths {
		for _, b := range bPaths {
			if query.PathOverlaps(a, b) {
				return true
			}
		}
	}
	return false
}

func isolateDependentsDetailed(in Input, stops map[string]FanoutBlocker) (map[string]string, map[string]FanoutBlocker) {
	reasons := make(map[string]string, len(stops))
	details := make(map[string]FanoutBlocker, len(stops))
	for _, id := range sortedKeys(stops) {
		b := stops[id]
		if b.Reason == "" {
			continue
		}
		if b.BlockerKind == "" {
			b.BlockerKind = "isolated"
		}
		if b.NextAction == "" {
			b.NextAction = "inspect and unblock " + id
		}
		reasons[id] = b.Reason
		details[id] = b
	}
	// Bridge stopped member issues of open rafts onto their owning raft ID because board.DepUnits collapses them.
	for _, id := range sortedKeys(details) {
		i := issueOf(in.Issues, id)
		if i == nil || i.Raft == "" {
			continue
		}
		r := find(in.Rafts, i.Raft)
		if r == nil || r.Where == "done" {
			continue
		}
		if _, exists := details[i.Raft]; !exists {
			b := details[id]
			reasons[i.Raft] = fmt.Sprintf("member %s: %s", i.ID, b.Reason)
			details[i.Raft] = FanoutBlocker{
				Reason:      reasons[i.Raft],
				BlockerKind: b.BlockerKind,
				BlockerPath: b.BlockerPath,
				BlockedBy:   i.ID,
				NextAction:  b.NextAction,
			}
		}
	}
	units := depUnitsOf(&in)
	rev := make(map[string][]string, len(units))
	for _, u := range units {
		for _, dep := range u.WaitsOn {
			rev[dep] = append(rev[dep], u.ID)
		}
	}
	for dep := range rev {
		slices.Sort(rev[dep])
	}
	roots := sortedKeys(details)
	rootOf := make(map[string]string, len(roots))
	queue := make([]string, 0, len(roots))
	for _, id := range roots {
		rootOf[id] = id
		queue = append(queue, id)
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		root := rootOf[cur]
		rootB := details[root]
		for _, next := range rev[cur] {
			if _, seen := details[next]; seen {
				continue
			}
			reasons[next] = fmt.Sprintf("blocked by upstream %s: %s", root, rootB.Reason)
			details[next] = FanoutBlocker{
				Reason:      reasons[next],
				BlockerKind: "upstream",
				BlockedBy:   root,
				NextAction:  fmt.Sprintf("resolve %s (%s)", root, rootB.NextAction),
			}
			rootOf[next] = root
			queue = append(queue, next)
		}
	}
	return reasons, details
}

// IsolateDependents propagates root stops to owning open rafts and every direct or transitive dependent.
func IsolateDependents(in Input, stops map[string]string) map[string]string {
	detailed := make(map[string]FanoutBlocker, len(stops))
	for id, reason := range stops {
		if reason == "" {
			continue
		}
		detailed[id] = blockerFromStopReason(id, reason, "")
	}
	reasons, _ := isolateDependentsDetailed(in, detailed)
	return reasons
}

func blockerFromStopReason(id, reason, path string) FanoutBlocker {
	switch reason {
	case "questions.md":
		next := "answer questions.md for " + id
		if path != "" {
			next = "answer " + path
		}
		return FanoutBlocker{Reason: reason, BlockerKind: "questions", BlockerPath: path, NextAction: next}
	case "pending approval":
		return FanoutBlocker{Reason: reason, BlockerKind: "approval", NextAction: "run zn approve " + id}
	case "pending land":
		return FanoutBlocker{Reason: reason, BlockerKind: "land", NextAction: "run zn done " + id}
	case "failing check.sh":
		return FanoutBlocker{Reason: reason, BlockerKind: "check_failed", NextAction: "fix failing check.sh for " + id}
	default:
		return FanoutBlocker{Reason: reason, BlockerKind: "isolated", BlockerPath: path, NextAction: "inspect and unblock " + id}
	}
}

func unapprovedUpstreamDetail(in Input, raftID string) (bool, string, string) {
	r := find(in.Rafts, raftID)
	if r == nil {
		return true, raftID + " not found", ""
	}
	if unlanded := unlandedOns(*r); len(unlanded) > 0 {
		return true, "built on unlanded raft " + strings.Join(unlanded, ", "), unlanded[0]
	}
	for _, uid := range board.DepClosure(depUnitsOf(&in), raftID) {
		if uid == raftID {
			continue
		}
		if u := find(in.Rafts, uid); u != nil {
			if len(u.Unapproved) > 0 || len(u.PreCodeUnapproved) > 0 || dispatch.IsAwaitingOutcome(u.DispatchOutcome) {
				return true, uid + " is awaiting approval", uid
			}
			if u.Where != "done" {
				return true, uid + " is not landed", uid
			}
			continue
		}
		if u := issueOf(in.Issues, uid); u != nil && u.Status != "closed" {
			return true, uid + " is not landed", uid
		}
	}
	return false, "", ""
}

// HasUnapprovedUpstream reports whether raftID is missing or depends on any unapproved or unlanded upstream unit.
func HasUnapprovedUpstream(in Input, raftID string) (bool, string) {
	bad, why, _ := unapprovedUpstreamDetail(in, raftID)
	return bad, why
}

func isQueuedIdea(i IssueFact) bool {
	return i.Status == "new" && i.IdeaState == "queued"
}

func isUnchallengedIdea(i IssueFact) bool {
	return i.Status == "new" && !isQueuedIdea(i) && strings.Contains(i.DraftBlock, "no idea-review")
}

type pathReservation struct {
	id      string
	paths   []string
	unknown bool
}

// PlanFanout computes one bounded concurrent batch of independent rafts and unblocked idea/design/ready issues.
func PlanFanout(in Input, opts FanoutOpts) FanoutPlan {
	maxConc := opts.MaxConcurrency
	if maxConc <= 0 {
		maxConc = DefaultFanoutConcurrency
	}
	// Exclude empty backlog rafts so they never seed stops, tasks, skips, or isolation.
	filteredRafts := make([]RaftFact, 0, len(in.Rafts))
	for _, r := range in.Rafts {
		if isEmptyBacklogRaft(r) {
			continue
		}
		filteredRafts = append(filteredRafts, r)
	}
	in.Rafts = filteredRafts

	stops := make(map[string]FanoutBlocker, len(opts.Isolated))
	for id, reason := range opts.Isolated {
		if reason == "" {
			continue
		}
		qPath := ""
		if reason == "questions.md" {
			if iss := issueOf(in.Issues, id); iss != nil {
				qPath = iss.QuestionsPath
			} else if rf := find(in.Rafts, id); rf != nil {
				qPath = rf.QuestionsPath
			}
		}
		stops[id] = blockerFromStopReason(id, reason, qPath)
	}
	// Seed static stops from the full unfiltered tracker facts (excluding finished units).
	for _, i := range in.Issues {
		if i.Status == "closed" {
			continue
		}
		if i.Questions {
			if _, ok := stops[i.ID]; !ok {
				stops[i.ID] = blockerFromStopReason(i.ID, "questions.md", i.QuestionsPath)
			}
		}
		if i.Status == "new" && i.DraftBlock != "" && !isUnchallengedIdea(i) && !isQueuedIdea(i) {
			if _, ok := stops[i.ID]; !ok {
				stops[i.ID] = FanoutBlocker{
					Reason:      "idea needs human: " + i.DraftBlock,
					BlockerKind: "idea_human",
					BlockerPath: i.DocPath,
					NextAction:  "resolve open idea ruling on " + i.ID,
				}
			}
		}
	}
	for _, r := range in.Rafts {
		if r.Where == "done" {
			continue
		}
		if r.Questions {
			if _, ok := stops[r.ID]; !ok {
				stops[r.ID] = blockerFromStopReason(r.ID, "questions.md", r.QuestionsPath)
			}
		}
		if len(r.Unapproved) > 0 || len(r.PreCodeUnapproved) > 0 || dispatch.IsAwaitingOutcome(r.DispatchOutcome) {
			if _, ok := stops[r.ID]; !ok {
				if r.DispatchOutcome == dispatch.OutcomeAwaitingLand {
					stops[r.ID] = blockerFromStopReason(r.ID, "pending land", "")
				} else {
					stops[r.ID] = blockerFromStopReason(r.ID, "pending approval", "")
				}
			}
		}
		if r.RestackStopped != nil && r.RestackStopped.Red {
			if _, ok := stops[r.ID]; !ok {
				stops[r.ID] = blockerFromStopReason(r.ID, "failing check.sh", "")
			}
		}
	}
	isolated, isolatedDetails := isolateDependentsDetailed(in, stops)

	// Reserve normalized paths for EVERY open active raft across the unfiltered tracker.
	activeRes := make([]pathReservation, 0)
	for _, r := range in.Rafts {
		if r.Where != "active" {
			continue
		}
		paths, unk := RaftPaths(r, in.Issues, opts.HomeOf, opts.Homes)
		activeRes = append(activeRes, pathReservation{id: r.ID, paths: paths, unknown: unk})
	}
	slices.SortFunc(activeRes, func(a, b pathReservation) int { return cmp.Compare(a.id, b.id) })

	held := make(map[string]string, len(in.Claims)+len(opts.ActiveHeld))
	for id, who := range in.Claims {
		if who != "" {
			held[id] = who
		}
	}
	for _, id := range opts.ActiveHeld {
		if id != "" {
			if _, ok := held[id]; !ok {
				held[id] = "active dispatch lock"
			}
		}
	}

	plan := FanoutPlan{
		MaxConcurrency:  maxConc,
		Tasks:           []FanoutTask{},
		Skips:           []FanoutSkip{},
		Isolated:        isolated,
		IsolatedDetails: isolatedDetails,
	}
	addSkip := func(id string, b FanoutBlocker) {
		if b.BlockerKind == "" {
			b.BlockerKind = "status"
		}
		if b.NextAction == "" {
			b.NextAction = "inspect " + id
		}
		plan.Skips = append(plan.Skips, FanoutSkip{
			ID:          id,
			Reason:      b.Reason,
			BlockerKind: b.BlockerKind,
			BlockerPath: b.BlockerPath,
			BlockedBy:   b.BlockedBy,
			NextAction:  b.NextAction,
		})
	}

	scopedRafts := Kept(in.Rafts, in.Scope)
	raftIDs := make([]string, 0, len(scopedRafts))
	for _, r := range scopedRafts {
		raftIDs = append(raftIDs, r.ID)
	}
	selected := make([]pathReservation, 0, maxConc)
	type unknownCandidate struct {
		task FanoutTask
	}
	var unknownQueue []unknownCandidate

	// Pass 1: independent ready rafts (prefer known-path rafts first so unknown-path rafts never deadlock or starve parallelism).
	for _, rid := range Order(raftIDs, &in) {
		r := find(scopedRafts, rid)
		if r == nil || r.Where == "done" {
			continue
		}
		if b, ok := isolatedDetails[r.ID]; ok {
			addSkip(r.ID, b)
			continue
		}
		if who, ok := held[r.ID]; ok {
			addSkip(r.ID, FanoutBlocker{
				Reason:      "claimed (" + who + ")",
				BlockerKind: "claimed",
				NextAction:  "wait for " + who + " to release " + r.ID,
			})
			continue
		}
		if r.BudgetWhy != "" {
			addSkip(r.ID, FanoutBlocker{
				Reason:      r.BudgetWhy,
				BlockerKind: "budget",
				NextAction:  "wait for budget window or adjust budget for " + r.ID,
			})
			continue
		}
		var d Decision
		switch r.Where {
		case "backlog":
			if !Claimable(*r) {
				reason := cmp.Or(oneReason(*r, in.Issues, &in), "not claimable")
				addSkip(r.ID, FanoutBlocker{
					Reason:      reason,
					BlockerKind: "not_claimable",
					BlockerPath: r.DocPath,
					NextAction:  "resolve readiness blocker on " + r.ID,
				})
				continue
			}
			d = Decision{Raft: r.ID, Action: "ready", Why: r.ID + " is prepared and ready to dispatch"}
		case "active":
			d = ForRaft(*r, nil)
			if slices.Contains([]string{"wait", "none", "end", "release"}, d.Action) {
				addSkip(r.ID, FanoutBlocker{
					Reason:      cmp.Or(d.Why, "action is "+d.Action),
					BlockerKind: "raft_state",
					BlockerPath: r.DocPath,
					NextAction:  "run zn work next " + r.ID,
				})
				continue
			}
		default:
			addSkip(r.ID, FanoutBlocker{
				Reason:      "is " + r.Where,
				BlockerKind: "status",
				NextAction:  "inspect " + r.ID,
			})
			continue
		}
		if bad, why, by := unapprovedUpstreamDetail(in, r.ID); bad {
			next := "land " + by + " first"
			if by == "" {
				next = "resolve upstream blocker for " + r.ID
			} else if strings.Contains(why, "awaiting approval") {
				next = "run zn approve " + by
			}
			addSkip(r.ID, FanoutBlocker{
				Reason:      why,
				BlockerKind: "upstream",
				BlockedBy:   by,
				NextAction:  next,
			})
			continue
		}
		activity, _, level := ActivityOf(in, d)
		if in.Capable != nil && activity != "" {
			if need := in.Capable.Lacks(activity, level, TurnIn(in, d, activity)); need != "" {
				addSkip(r.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("%s%s: %s %s needs it and %s cannot deliver it", WaitingWords, need, r.ID, d.Action, in.Capable.CLI),
					BlockerKind: "model_routing",
					NextAction:  fmt.Sprintf("run on a worker with %s for %s", need, r.ID),
				})
				continue
			}
		}
		paths, unk := RaftPaths(*r, in.Issues, opts.HomeOf, opts.Homes)
		if unk {
			unknownQueue = append(unknownQueue, unknownCandidate{
				task: FanoutTask{
					ID:       r.ID,
					Kind:     "raft",
					Activity: activity,
					Level:    level,
					Argv:     []string{"zn", "dispatch", r.ID},
					Why:      cmp.Or(d.Why, "ready raft") + " (serialized: unknown Touched modules)",
				},
			})
			continue
		}
		conflict := ""
		conflictID := ""
		for _, res := range activeRes {
			if res.id == r.ID {
				continue
			}
			if PathsConflict(paths, unk, res.paths, res.unknown) {
				conflictID = res.id
				if res.unknown {
					conflict = "path overlap with " + res.id + " (unknown Touched modules)"
				} else {
					conflict = "path overlap with " + res.id
				}
				break
			}
		}
		if conflict == "" {
			for _, res := range selected {
				if PathsConflict(paths, unk, res.paths, res.unknown) {
					conflictID = res.id
					conflict = "path overlap with " + res.id
					break
				}
			}
		}
		if conflict != "" {
			addSkip(r.ID, FanoutBlocker{
				Reason:      conflict,
				BlockerKind: "path_overlap",
				BlockedBy:   conflictID,
				NextAction:  "wait for " + conflictID + " to land",
			})
			continue
		}
		if len(plan.Tasks) >= maxConc {
			addSkip(r.ID, FanoutBlocker{
				Reason:      fmt.Sprintf("concurrency limit reached (%d)", maxConc),
				BlockerKind: "concurrency",
				NextAction:  "re-run zn work fanout after active tasks finish",
			})
			continue
		}
		plan.Tasks = append(plan.Tasks, FanoutTask{
			ID:       r.ID,
			Kind:     "raft",
			Activity: activity,
			Level:    level,
			Argv:     []string{"zn", "dispatch", r.ID},
			Paths:    paths,
			Why:      cmp.Or(d.Why, "ready raft"),
		})
		selected = append(selected, pathReservation{id: r.ID, paths: paths, unknown: unk})
	}

	// Schedule at most one unknown-path raft solo when no other raft was selected and no other active raft exists.
	pickedUnknown := false
	for _, cand := range unknownQueue {
		hasOtherActive := false
		for _, res := range activeRes {
			if res.id != cand.task.ID {
				hasOtherActive = true
				break
			}
		}
		if !pickedUnknown && len(selected) == 0 && len(plan.Tasks) < maxConc && !hasOtherActive {
			plan.Tasks = append(plan.Tasks, cand.task)
			selected = append(selected, pathReservation{id: cand.task.ID, unknown: true})
			pickedUnknown = true
			continue
		}
		addSkip(cand.task.ID, FanoutBlocker{
			Reason:      "unknown Touched modules; serialized",
			BlockerKind: "unknown_paths",
			NextAction:  "wait for active rafts to finish or declare Touched modules for " + cand.task.ID,
		})
	}

	// Pass 2: unblocked, unclaimed idea, design, and standalone prepared ready issues.
	scopedIssues := keptIssues(in.Issues, in.Scope)
	issueIDs := make([]string, 0, len(scopedIssues))
	for _, i := range scopedIssues {
		issueIDs = append(issueIDs, i.ID)
	}
	for _, iid := range Order(issueIDs, &in) {
		i := issueOf(scopedIssues, iid)
		if i == nil || i.Raft != "" || i.Added || i.Status == "closed" || i.Status == "active" {
			continue
		}
		if i.Status == "prepared" && i.DesignReady {
			if b, ok := isolatedDetails[i.ID]; ok {
				addSkip(i.ID, b)
				continue
			}
			if who, ok := held[i.ID]; ok {
				addSkip(i.ID, FanoutBlocker{
					Reason:      "claimed (" + who + ")",
					BlockerKind: "claimed",
					NextAction:  "wait for " + who + " to release " + i.ID,
				})
				continue
			}
			if i.BudgetWhy != "" {
				addSkip(i.ID, FanoutBlocker{
					Reason:      i.BudgetWhy,
					BlockerKind: "budget",
					NextAction:  "wait for budget window or adjust budget for " + i.ID,
				})
				continue
			}
			if i.GroupedBy != "" {
				addSkip(i.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("is being grouped by %s (z-raft)", i.GroupedBy),
					BlockerKind: "grouped",
					BlockedBy:   i.GroupedBy,
					NextAction:  "wait for " + i.GroupedBy + " grouping to finish",
				})
				continue
			}
			if i.ReadyWhy != "" {
				kind := "not_ready"
				next := "resolve readiness blocker on " + i.ID + " and run zn ready " + i.ID
				if strings.Contains(i.ReadyWhy, "zn approve") {
					kind = "approval"
					next = "run zn approve " + i.ID
				}
				addSkip(i.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("prepared without raft (%s); run zn ready %s or group via z-raft", i.ReadyWhy, i.ID),
					BlockerKind: kind,
					BlockerPath: i.DocPath,
					NextAction:  next,
				})
				continue
			}
			unmet := Unmet(i.Deps, in.Issues)
			if closed := wontDo(unmet, in.Issues); closed != "" {
				addSkip(i.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("depends on %s, which is closed (won't do)", closed),
					BlockerKind: "upstream",
					BlockedBy:   closed,
					NextAction:  fmt.Sprintf("update depends_on on %s (remove closed %s)", i.ID, closed),
				})
				continue
			}
			if len(unmet) > 0 {
				addSkip(i.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("depends on %s, which is not landed", unmet[0]),
					BlockerKind: "upstream",
					BlockedBy:   unmet[0],
					NextAction:  "land " + unmet[0] + " first",
				})
				continue
			}
			if len(plan.Tasks) >= maxConc {
				addSkip(i.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("concurrency limit reached (%d)", maxConc),
					BlockerKind: "concurrency",
					NextAction:  "re-run zn work fanout after active tasks finish",
				})
				continue
			}
			plan.Tasks = append(plan.Tasks, FanoutTask{
				ID:       i.ID,
				Kind:     "ready",
				Activity: "",
				Level:    cmp.Or(i.Level, "normal"),
				Argv:     []string{"zn", "ready", i.ID},
				Why:      "standalone prepared issue ready for zn ready",
			})
			continue
		}
		if b, ok := isolatedDetails[i.ID]; ok {
			addSkip(i.ID, b)
			continue
		}
		if who, ok := held[i.ID]; ok {
			addSkip(i.ID, FanoutBlocker{
				Reason:      "claimed (" + who + ")",
				BlockerKind: "claimed",
				NextAction:  "wait for " + who + " to release " + i.ID,
			})
			continue
		}
		if i.BudgetWhy != "" {
			addSkip(i.ID, FanoutBlocker{
				Reason:      i.BudgetWhy,
				BlockerKind: "budget",
				NextAction:  "wait for budget window or adjust budget for " + i.ID,
			})
			continue
		}
		if i.Status == "preparing" && !(i.Mine && Free(i.ID, &in)) {
			addSkip(i.ID, FanoutBlocker{
				Reason:      "is being designed (preparing)",
				BlockerKind: "preparing",
				NextAction:  "wait for designer to finish " + i.ID,
			})
			continue
		}
		unmet := Unmet(i.Deps, in.Issues)
		if closed := wontDo(unmet, in.Issues); closed != "" {
			addSkip(i.ID, FanoutBlocker{
				Reason:      fmt.Sprintf("depends on %s, which is closed (won't do)", closed),
				BlockerKind: "upstream",
				BlockedBy:   closed,
				NextAction:  fmt.Sprintf("update depends_on on %s (remove closed %s)", i.ID, closed),
			})
			continue
		}
		if raw := undesigned(unmet, in.Issues); raw != "" {
			addSkip(i.ID, FanoutBlocker{
				Reason:      fmt.Sprintf("depends on %s, which is not designed", raw),
				BlockerKind: "upstream",
				BlockedBy:   raw,
				NextAction:  "design " + raw + " first",
			})
			continue
		}
		if i.ReworkOpen != nil && needsCapture(i.ReworkOpen) {
			addSkip(i.ID, FanoutBlocker{
				Reason:      fmt.Sprintf(`open idea rework requires recapture: run zn idea %[1]s --text "..." and zn publish -m "tracker: new %[1]s <title>"`, i.ID),
				BlockerKind: "rework",
				BlockerPath: i.DocPath,
				NextAction:  fmt.Sprintf(`run zn idea %s --text "..."`, i.ID),
			})
			continue
		}
		var kind, activity, why string
		var argv []string
		switch {
		case isQueuedIdea(*i):
			kind = "idea"
			activity = "idea"
			argv = []string{"zn", "idea", i.ID, "--mature"}
			why = "queued idea ready for zn idea --mature"
		case isUnchallengedIdea(*i):
			kind = "idea"
			activity = "idea"
			argv = []string{"zn", "idea", i.ID}
			why = "unchallenged idea ready for zn idea"
		case (i.Status == "new" && i.DraftBlock == "") || (i.Status == "preparing" && i.Mine && Free(i.ID, &in)):
			kind = "design"
			activity = "design"
			argv = []string{"zn", "dispatch", "z-design", i.ID}
			if i.Status == "preparing" {
				why = "resuming design in prep worktree"
			} else {
				why = "unblocked issue ready for z-design"
			}
		default:
			addSkip(i.ID, FanoutBlocker{
				Reason:      "is " + i.Status,
				BlockerKind: "status",
				NextAction:  "inspect " + i.ID,
			})
			continue
		}
		level := cmp.Or(i.Level, "normal")
		d := Decision{Ticket: i.ID, Action: "draft"}
		if in.Capable != nil && activity != "" {
			turn := TurnIn(in, d, activity)
			need := in.Capable.Lacks(activity, level, turn)
			if need == "" && kind == "idea" {
				need = in.Capable.Lacks("idea-challenge", "normal", turn)
			}
			if need != "" {
				addSkip(i.ID, FanoutBlocker{
					Reason:      fmt.Sprintf("%s%s: %s %s needs it and %s cannot deliver it", WaitingWords, need, i.ID, kind, in.Capable.CLI),
					BlockerKind: "model_routing",
					NextAction:  fmt.Sprintf("run on a worker with %s for %s", need, i.ID),
				})
				continue
			}
		}
		if len(plan.Tasks) >= maxConc {
			addSkip(i.ID, FanoutBlocker{
				Reason:      fmt.Sprintf("concurrency limit reached (%d)", maxConc),
				BlockerKind: "concurrency",
				NextAction:  "re-run zn work fanout after active tasks finish",
			})
			continue
		}
		plan.Tasks = append(plan.Tasks, FanoutTask{
			ID:       i.ID,
			Kind:     kind,
			Activity: activity,
			Level:    level,
			Argv:     argv,
			Why:      why,
		})
	}

	slices.SortFunc(plan.Skips, func(a, b FanoutSkip) int {
		if c := cmp.Compare(a.ID, b.ID); c != 0 {
			return c
		}
		return cmp.Compare(a.Reason, b.Reason)
	})
	return plan
}

func formatBlockerTags(kind, blockerPath, blockedBy, next string) string {
	var parts []string
	if kind != "" {
		parts = append(parts, "kind="+kind)
	}
	if blockerPath != "" {
		parts = append(parts, "path="+blockerPath)
	}
	if blockedBy != "" {
		parts = append(parts, "blocked_by="+blockedBy)
	}
	if next != "" {
		parts = append(parts, "next="+next)
	}
	if len(parts) == 0 {
		return ""
	}
	return " [" + strings.Join(parts, ", ") + "]"
}

// FormatFanoutPlan renders a FanoutPlan as human-readable lines.
func FormatFanoutPlan(plan FanoutPlan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "fanout plan (max_concurrency=%d): %d task(s), %d skip(s), %d isolated\n",
		plan.MaxConcurrency, len(plan.Tasks), len(plan.Skips), len(plan.Isolated))
	for _, t := range plan.Tasks {
		fmt.Fprintf(&b, "  run  %s [%s] %s (%s)\n", t.ID, t.Kind, strings.Join(t.Argv, " "), t.Why)
	}
	for _, s := range plan.Skips {
		fmt.Fprintf(&b, "  skip %s: %s%s\n", s.ID, s.Reason, formatBlockerTags(s.BlockerKind, s.BlockerPath, s.BlockedBy, s.NextAction))
	}
	for _, id := range sortedKeys(plan.Isolated) {
		tags := ""
		if d, ok := plan.IsolatedDetails[id]; ok {
			tags = formatBlockerTags(d.BlockerKind, d.BlockerPath, d.BlockedBy, d.NextAction)
		}
		fmt.Fprintf(&b, "  iso  %s: %s%s\n", id, plan.Isolated[id], tags)
	}
	return b.String()
}

// FormatFanoutResult renders a FanoutResult as human-readable lines.
func FormatFanoutResult(res FanoutResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "fanout result: %d wave(s), %d completed, %d stopped, %d isolated",
		res.Waves, len(res.Completed), len(res.Stopped), len(res.Isolated))
	if res.GlobalStop != "" {
		fmt.Fprintf(&b, ", global_stop=%s", res.GlobalStop)
	}
	b.WriteByte('\n')
	for _, id := range res.Completed {
		fmt.Fprintf(&b, "  done %s\n", id)
	}
	for _, st := range res.Stopped {
		fmt.Fprintf(&b, "  stop %s (exit %d): %s\n", st.ID, st.ExitCode, st.Reason)
	}
	for _, id := range sortedKeys(res.Isolated) {
		fmt.Fprintf(&b, "  iso  %s: %s\n", id, res.Isolated[id])
	}
	return b.String()
}
