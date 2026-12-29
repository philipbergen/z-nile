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
	Kind     string   `json:"kind"`               // "idea", "design", or "raft"
	Activity string   `json:"activity,omitempty"` // "idea", "design", "code", "final-review", "raft", or ""
	Level    string   `json:"level,omitempty"`    // "easy", "normal", or "risky"
	Argv     []string `json:"argv"`               // deterministic logical command (["./zn", ...])
	Paths    []string `json:"paths,omitempty"`    // normalized repo-relative Touched modules for rafts
	Why      string   `json:"why"`
}

// FanoutSkip records a candidate excluded from a fan-out batch and the reason why.
type FanoutSkip struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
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
	MaxConcurrency int               `json:"max_concurrency"`
	Tasks          []FanoutTask      `json:"tasks"`
	Skips          []FanoutSkip      `json:"skips"`
	Isolated       map[string]string `json:"isolated"`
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

// IsolateDependents propagates root stops to owning open rafts and every direct or transitive dependent.
func IsolateDependents(in Input, stops map[string]string) map[string]string {
	out := make(map[string]string, len(stops))
	for _, id := range sortedKeys(stops) {
		reason := stops[id]
		if reason == "" {
			continue
		}
		out[id] = reason
	}
	// Bridge stopped member issues of open rafts onto their owning raft ID because board.DepUnits collapses them.
	for _, id := range sortedKeys(out) {
		i := issueOf(in.Issues, id)
		if i == nil || i.Raft == "" {
			continue
		}
		r := find(in.Rafts, i.Raft)
		if r == nil || r.Where == "done" {
			continue
		}
		if _, exists := out[i.Raft]; !exists {
			out[i.Raft] = fmt.Sprintf("member %s: %s", i.ID, out[id])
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
	roots := sortedKeys(out)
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
		for _, next := range rev[cur] {
			if _, seen := out[next]; seen {
				continue
			}
			out[next] = fmt.Sprintf("blocked by upstream %s: %s", root, out[root])
			rootOf[next] = root
			queue = append(queue, next)
		}
	}
	return out
}

// HasUnapprovedUpstream reports whether raftID is missing or depends on any unapproved or unlanded upstream unit.
func HasUnapprovedUpstream(in Input, raftID string) (bool, string) {
	r := find(in.Rafts, raftID)
	if r == nil {
		return true, raftID + " not found"
	}
	if unlanded := unlandedOns(*r); len(unlanded) > 0 {
		return true, "built on unlanded raft " + strings.Join(unlanded, ", ")
	}
	for _, uid := range board.DepClosure(depUnitsOf(&in), raftID) {
		if uid == raftID {
			continue
		}
		if u := find(in.Rafts, uid); u != nil {
			if len(u.Unapproved) > 0 || len(u.PreCodeUnapproved) > 0 || dispatch.IsAwaitingOutcome(u.DispatchOutcome) {
				return true, uid + " is awaiting approval"
			}
			if u.Where != "done" {
				return true, uid + " is not landed"
			}
			continue
		}
		if u := issueOf(in.Issues, uid); u != nil && u.Status != "closed" {
			return true, uid + " is not landed"
		}
	}
	return false, ""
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

// PlanFanout computes one bounded concurrent batch of independent rafts and unblocked idea/design issues.
func PlanFanout(in Input, opts FanoutOpts) FanoutPlan {
	maxConc := opts.MaxConcurrency
	if maxConc <= 0 {
		maxConc = DefaultFanoutConcurrency
	}
	stops := make(map[string]string, len(opts.Isolated))
	for id, reason := range opts.Isolated {
		if reason != "" {
			stops[id] = reason
		}
	}
	// Seed static stops from the full unfiltered tracker facts (excluding finished units).
	for _, i := range in.Issues {
		if i.Status == "closed" {
			continue
		}
		if i.Questions {
			if _, ok := stops[i.ID]; !ok {
				stops[i.ID] = "questions.md"
			}
		}
		if i.Status == "new" && i.DraftBlock != "" && !isUnchallengedIdea(i) && !isQueuedIdea(i) {
			if _, ok := stops[i.ID]; !ok {
				stops[i.ID] = "idea needs human: " + i.DraftBlock
			}
		}
	}
	for _, r := range in.Rafts {
		if r.Where == "done" {
			continue
		}
		if r.Questions {
			if _, ok := stops[r.ID]; !ok {
				stops[r.ID] = "questions.md"
			}
		}
		if len(r.Unapproved) > 0 || len(r.PreCodeUnapproved) > 0 || dispatch.IsAwaitingOutcome(r.DispatchOutcome) {
			if _, ok := stops[r.ID]; !ok {
				if r.DispatchOutcome == dispatch.OutcomeAwaitingLand {
					stops[r.ID] = "pending land"
				} else {
					stops[r.ID] = "pending approval"
				}
			}
		}
		if r.RestackStopped != nil && r.RestackStopped.Red {
			if _, ok := stops[r.ID]; !ok {
				stops[r.ID] = "failing check.sh"
			}
		}
	}
	isolated := IsolateDependents(in, stops)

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
		MaxConcurrency: maxConc,
		Tasks:          []FanoutTask{},
		Skips:          []FanoutSkip{},
		Isolated:       isolated,
	}
	addSkip := func(id, reason string) {
		plan.Skips = append(plan.Skips, FanoutSkip{ID: id, Reason: reason})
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
		if reason, ok := isolated[r.ID]; ok {
			addSkip(r.ID, reason)
			continue
		}
		if who, ok := held[r.ID]; ok {
			addSkip(r.ID, "claimed ("+who+")")
			continue
		}
		if r.BudgetWhy != "" {
			addSkip(r.ID, r.BudgetWhy)
			continue
		}
		var d Decision
		switch r.Where {
		case "backlog":
			if !Claimable(*r) {
				addSkip(r.ID, cmp.Or(oneReason(*r, in.Issues, &in), "not claimable"))
				continue
			}
			d = Decision{Raft: r.ID, Action: "ready", Why: r.ID + " is prepared and ready to dispatch"}
		case "active":
			d = ForRaft(*r, nil)
			if slices.Contains([]string{"wait", "none", "end", "release"}, d.Action) {
				addSkip(r.ID, cmp.Or(d.Why, "action is "+d.Action))
				continue
			}
		default:
			addSkip(r.ID, "is "+r.Where)
			continue
		}
		if bad, why := HasUnapprovedUpstream(in, r.ID); bad {
			addSkip(r.ID, why)
			continue
		}
		activity, _, level := ActivityOf(in, d)
		if in.Capable != nil && activity != "" {
			if need := in.Capable.Lacks(activity, level, TurnIn(in, d, activity)); need != "" {
				addSkip(r.ID, fmt.Sprintf("%s%s: %s %s needs it and %s cannot deliver it", WaitingWords, need, r.ID, d.Action, in.Capable.CLI))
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
		for _, res := range activeRes {
			if res.id == r.ID {
				continue
			}
			if PathsConflict(paths, unk, res.paths, res.unknown) {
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
					conflict = "path overlap with " + res.id
					break
				}
			}
		}
		if conflict != "" {
			addSkip(r.ID, conflict)
			continue
		}
		if len(plan.Tasks) >= maxConc {
			addSkip(r.ID, fmt.Sprintf("concurrency limit reached (%d)", maxConc))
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
		addSkip(cand.task.ID, "unknown Touched modules; serialized")
	}

	// Pass 2: unblocked, unclaimed idea and design issues.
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
			switch {
			case i.GroupedBy != "":
				addSkip(i.ID, fmt.Sprintf("is being grouped by %s (z-raft)", i.GroupedBy))
			case i.ReadyWhy != "":
				addSkip(i.ID, fmt.Sprintf("prepared without raft (%s); run zn ready %s or group via z-raft", i.ReadyWhy, i.ID))
			default:
				addSkip(i.ID, fmt.Sprintf("prepared without raft; run zn ready %s or group via z-raft", i.ID))
			}
			continue
		}
		if reason, ok := isolated[i.ID]; ok {
			addSkip(i.ID, reason)
			continue
		}
		if who, ok := held[i.ID]; ok {
			addSkip(i.ID, "claimed ("+who+")")
			continue
		}
		if i.BudgetWhy != "" {
			addSkip(i.ID, i.BudgetWhy)
			continue
		}
		if i.Status == "preparing" && !(i.Mine && Free(i.ID, &in)) {
			addSkip(i.ID, "is being designed (preparing)")
			continue
		}
		unmet := Unmet(i.Deps, in.Issues)
		if closed := wontDo(unmet, in.Issues); closed != "" {
			addSkip(i.ID, fmt.Sprintf("depends on %s, which is closed (won't do)", closed))
			continue
		}
		if raw := undesigned(unmet, in.Issues); raw != "" {
			addSkip(i.ID, fmt.Sprintf("depends on %s, which is not designed", raw))
			continue
		}
		if i.ReworkOpen != nil && needsCapture(i.ReworkOpen) {
			addSkip(i.ID, fmt.Sprintf(`open idea rework requires recapture: run zn idea %[1]s --text "..." and zn publish -m "tracker: new %[1]s <title>"`, i.ID))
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
			addSkip(i.ID, "is "+i.Status)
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
				addSkip(i.ID, fmt.Sprintf("%s%s: %s %s needs it and %s cannot deliver it", WaitingWords, need, i.ID, kind, in.Capable.CLI))
				continue
			}
		}
		if len(plan.Tasks) >= maxConc {
			addSkip(i.ID, fmt.Sprintf("concurrency limit reached (%d)", maxConc))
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

// FormatFanoutPlan renders a FanoutPlan as human-readable lines.
func FormatFanoutPlan(plan FanoutPlan) string {
	var b strings.Builder
	fmt.Fprintf(&b, "fanout plan (max_concurrency=%d): %d task(s), %d skip(s), %d isolated\n",
		plan.MaxConcurrency, len(plan.Tasks), len(plan.Skips), len(plan.Isolated))
	for _, t := range plan.Tasks {
		fmt.Fprintf(&b, "  run  %s [%s] %s (%s)\n", t.ID, t.Kind, strings.Join(t.Argv, " "), t.Why)
	}
	for _, s := range plan.Skips {
		fmt.Fprintf(&b, "  skip %s: %s\n", s.ID, s.Reason)
	}
	for _, id := range sortedKeys(plan.Isolated) {
		fmt.Fprintf(&b, "  iso  %s: %s\n", id, plan.Isolated[id])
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
