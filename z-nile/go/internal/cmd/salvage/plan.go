// Package salvage implements the native Go `./zn salvage` command and its pure planning/filtering rules.
package salvage

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"znile/internal/cmd/cli"
	"znile/internal/frontmatter"
)

// StopMember holds one pre-stop member's document before and after a stop commit.
type StopMember struct {
	ID        string
	BeforeDoc string
	HasBefore bool
	AfterDoc  string
	HasAfter  bool
}

// StopInfo holds the parsed raise-stop facts of a stopped raft.
type StopInfo struct {
	RaftID   string
	Members  []string
	Raised   map[string]string
	Unraised []string
	Deps     map[string][]string
}

// Eligibility reports whether one ticket can be salvaged from a stopped raft.
type Eligibility struct {
	Eligible bool
	Reason   string
}

// TargetMember describes one member layer in the target raft.
type TargetMember struct {
	ID            string
	Position      int
	Branch        string
	Finished      bool
	HasWork       bool
	FromBranch    string
	FromFinishSHA string
}

// Step describes one planned action for a target raft member.
type Step struct {
	ID         string
	Position   int
	Branch     string
	Action     string // "skip-finished", "salvage", "stop-blocked", "stop-uneligible"
	FromBranch string
	FromSHA    string
	Reason     string
}

// Plan holds the full salvage plan for a target raft.
type Plan struct {
	Steps        []Step
	SalvageCount int
	AllFinished  bool
	Refusal      string
}

var (
	exclActiveRe  = regexp.MustCompile(`^issues/active/([fdc]\d{4})/(.*)$`)
	exclDoneRe    = regexp.MustCompile(`^issues/done/([fdc]\d{4})/(.*)$`)
	exclBacklogRe = regexp.MustCompile(`^issues/([fdc]\d{4})/(.*)$`)
)

// ParseStopCommit parses a stopped raft's raise-stop commit metadata and refuses plain or malformed stops.
func ParseStopCommit(raftID, subject string, beforeRaftDoc string, hasBefore bool, afterRaftDoc string, hasAfter bool, members []StopMember) (*StopInfo, string) {
	stopPrefix := fmt.Sprintf("tracker: stop %s ", raftID)
	if !strings.HasPrefix(subject, stopPrefix) {
		return nil, fmt.Sprintf("%s was not stopped with a raise (newest commit: %s)", raftID, subject)
	}
	if !hasBefore || !hasAfter {
		return nil, fmt.Sprintf("%s's stop commit is missing %s.md before or after the stop", raftID, raftID)
	}
	beforeFront := cli.LenientFront(beforeRaftDoc)
	afterFront := cli.LenientFront(afterRaftDoc)
	beforeIds := frontmatter.IDList(beforeFront["issues"])
	afterIds := frontmatter.IDList(afterFront["issues"])
	if len(beforeIds) == 0 {
		return nil, fmt.Sprintf("%s's stop commit had no members before the stop", raftID)
	}
	if len(afterIds) != 0 {
		return nil, fmt.Sprintf("%s was not emptied on stop (plain stop, not a final-review raise stop)", raftID)
	}

	byID := make(map[string]StopMember, len(members))
	for _, m := range members {
		byID[m.ID] = m
	}

	raised := make(map[string]string)
	unraised := make([]string, 0)
	deps := make(map[string][]string)
	for _, id := range beforeIds {
		m, ok := byID[id]
		if !ok || !m.HasBefore || !m.HasAfter {
			return nil, fmt.Sprintf("%s's stop commit is missing %s.md before or after the stop", raftID, id)
		}
		bFront := cli.LenientFront(m.BeforeDoc)
		aFront := cli.LenientFront(m.AfterDoc)
		deps[id] = frontmatter.IDList(bFront["depends_on"])
		if aFront["design"] == "draft" {
			risk := aFront["risk"]
			if risk == "" {
				risk = "normal"
			}
			raised[id] = risk
		} else {
			unraised = append(unraised, id)
		}
	}
	if len(raised) == 0 {
		return nil, fmt.Sprintf("%s's stop commit reset no member to design: draft (not a final-review raise stop)", raftID)
	}
	return &StopInfo{
		RaftID:   raftID,
		Members:  beforeIds,
		Raised:   raised,
		Unraised: unraised,
		Deps:     deps,
	}, ""
}

// DependsOnRaised returns the lowest-id raised ticket reachable from id through deps, or "". Cycle-safe.
func DependsOnRaised(id string, raised map[string]string, deps map[string][]string) string {
	visited := make(map[string]bool)
	best := ""
	var visit func(cur string)
	visit = func(cur string) {
		if visited[cur] {
			return
		}
		visited[cur] = true
		for _, dep := range deps[cur] {
			if _, isRaised := raised[dep]; isRaised {
				if best == "" || dep < best {
					best = dep
				}
			}
			visit(dep)
		}
	}
	visit(id)
	return best
}

func mergeDeps(base, extra map[string][]string) map[string][]string {
	out := make(map[string][]string, len(base))
	for k, list := range base {
		cp := make([]string, len(list))
		copy(cp, list)
		out[k] = cp
	}
	for k, list := range extra {
		merged := out[k]
		for _, dep := range list {
			if !slices.Contains(merged, dep) {
				merged = append(merged, dep)
			}
		}
		out[k] = merged
	}
	return out
}

// Classify decides whether id is an eligible unraised sibling from stop given merged dependency edges.
func Classify(id string, stop *StopInfo, extraDeps map[string][]string) Eligibility {
	if !slices.Contains(stop.Members, id) {
		return Eligibility{Eligible: false, Reason: fmt.Sprintf("%s is not a member of %s", id, stop.RaftID)}
	}
	if lvl, ok := stop.Raised[id]; ok {
		return Eligibility{Eligible: false, Reason: fmt.Sprintf("%s was raised to %s in %s", id, lvl, stop.RaftID)}
	}
	merged := mergeDeps(stop.Deps, extraDeps)
	if blocker := DependsOnRaised(id, stop.Raised, merged); blocker != "" {
		return Eligibility{Eligible: false, Reason: fmt.Sprintf("%s depends on raised ticket %s", id, blocker)}
	}
	return Eligibility{Eligible: true}
}

// PlanSalvage plans layer-by-layer salvage for toRaftID in target layer order.
func PlanSalvage(toRaftID string, stop *StopInfo, targets []TargetMember, extraDeps map[string][]string) Plan {
	steps := make([]Step, 0, len(targets))
	var firstStop *Step
	var salvageAfterStop *Step
	salvageCount := 0
	hasEligible := false
	allEligibleFinished := true

	for _, target := range targets {
		elig := Classify(target.ID, stop, extraDeps)
		if elig.Eligible {
			hasEligible = true
		}
		var step Step
		switch {
		case target.Finished:
			step = Step{
				ID:         target.ID,
				Position:   target.Position,
				Branch:     target.Branch,
				Action:     "skip-finished",
				FromBranch: target.FromBranch,
				FromSHA:    target.FromFinishSHA,
			}
		case target.HasWork:
			if elig.Eligible {
				allEligibleFinished = false
			}
			step = Step{
				ID:       target.ID,
				Position: target.Position,
				Branch:   target.Branch,
				Action:   "stop-blocked",
				Reason:   fmt.Sprintf("%s already has unfinished worker commits (finish or reset it before salvaging)", target.Branch),
			}
		case !elig.Eligible:
			step = Step{
				ID:       target.ID,
				Position: target.Position,
				Branch:   target.Branch,
				Action:   "stop-uneligible",
				Reason:   elig.Reason,
			}
		case target.FromFinishSHA == "":
			allEligibleFinished = false
			step = Step{
				ID:       target.ID,
				Position: target.Position,
				Branch:   target.Branch,
				Action:   "stop-uneligible",
				Reason:   fmt.Sprintf("%s has no verified finished layer in %s", target.ID, stop.RaftID),
			}
		default:
			allEligibleFinished = false
			step = Step{
				ID:         target.ID,
				Position:   target.Position,
				Branch:     target.Branch,
				Action:     "salvage",
				FromBranch: target.FromBranch,
				FromSHA:    target.FromFinishSHA,
			}
		}
		steps = append(steps, step)
		sCopy := step
		if firstStop == nil {
			if step.Action == "stop-blocked" || step.Action == "stop-uneligible" {
				firstStop = &sCopy
			} else if step.Action == "salvage" {
				salvageCount++
			}
		} else if step.Action == "salvage" && salvageAfterStop == nil {
			salvageAfterStop = &sCopy
		}
	}

	if len(targets) == 0 {
		return Plan{Steps: steps, Refusal: fmt.Sprintf("%s has no members", toRaftID)}
	}
	if !hasEligible {
		reasons := make([]string, 0, len(steps))
		for _, s := range steps {
			r := s.Reason
			if r == "" {
				r = "not eligible"
			}
			reasons = append(reasons, fmt.Sprintf("%s: %s", s.ID, r))
		}
		return Plan{
			Steps:   steps,
			Refusal: fmt.Sprintf("no member of %s can be salvaged from %s: %s", toRaftID, stop.RaftID, strings.Join(reasons, "; ")),
		}
	}
	if salvageCount == 0 && firstStop != nil && firstStop.Action == "stop-blocked" {
		return Plan{Steps: steps, Refusal: firstStop.Reason}
	}
	if salvageCount == 0 && salvageAfterStop != nil && firstStop != nil {
		reason := firstStop.Reason
		if reason == "" {
			reason = "not eligible"
		}
		return Plan{
			Steps:   steps,
			Refusal: fmt.Sprintf("cannot salvage %s (%s) past unfinished non-salvageable layer %s (%s: %s). Finish %s first, then rerun ./zn salvage %s --from %s", salvageAfterStop.Branch, salvageAfterStop.ID, firstStop.Branch, firstStop.ID, reason, firstStop.ID, toRaftID, stop.RaftID),
		}
	}
	if salvageCount == 0 && allEligibleFinished {
		return Plan{Steps: steps, AllFinished: true}
	}
	if salvageCount == 0 {
		why := "missing finished layer"
		if firstStop != nil && firstStop.Reason != "" {
			why = firstStop.Reason
		}
		return Plan{
			Steps:   steps,
			Refusal: fmt.Sprintf("no layer of %s could be salvaged from %s: %s", toRaftID, stop.RaftID, why),
		}
	}
	return Plan{Steps: steps, SalvageCount: salvageCount}
}

// IsExcludedPath reports whether path belongs to the stopped raft, another issue, or issueID's sequestered files.
func IsExcludedPath(path, fromRaftID, issueID string, roots []string) bool {
	for _, root := range roots {
		prefix := root + "/"
		if !strings.HasPrefix(path, prefix) {
			continue
		}
		rel := strings.TrimPrefix(path, prefix)
		if strings.HasPrefix(rel, fmt.Sprintf("rafts/%s/", fromRaftID)) || strings.HasPrefix(rel, fmt.Sprintf("rafts/active/%s/", fromRaftID)) {
			return true
		}
		m := exclActiveRe.FindStringSubmatch(rel)
		if m == nil {
			m = exclDoneRe.FindStringSubmatch(rel)
		}
		if m == nil {
			m = exclBacklogRe.FindStringSubmatch(rel)
		}
		if m != nil {
			stateIssue, rest := m[1], m[2]
			if stateIssue != issueID {
				return true
			}
			if rest == "check.sh" || strings.HasPrefix(rest, "acceptance/") {
				return true
			}
			return false
		}
	}
	return false
}

// IsEmptyStartOnly reports whether a branch holds only one empty `tracker: start <toRaftID>` commit with no changed files.
func IsEmptyStartOnly(count int, subject string, diffFiles []string, toRaftID string) bool {
	if count != 1 || len(diffFiles) != 0 {
		return false
	}
	exact := "tracker: start " + toRaftID
	return subject == exact || strings.HasPrefix(subject, exact+" ")
}
