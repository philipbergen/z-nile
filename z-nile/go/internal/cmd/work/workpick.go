package work

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Unmet returns the depends_on ids that have not landed: the ones in the list, which holds no done issue.
func Unmet(deps []string, issues []IssueFact) []string {
	var out []string
	for _, d := range deps {
		if issueOf(issues, d) != nil {
			out = append(out, d)
		}
	}
	return out
}

// undesigned returns the first of ids that is listed and not designed, or "".
func undesigned(ids []string, issues []IssueFact) string {
	for _, d := range ids {
		if dep := issueOf(issues, d); dep != nil && !dep.DesignReady {
			return d
		}
	}
	return ""
}

// wontDo returns the first of ids that is closed, or "".
func wontDo(ids []string, issues []IssueFact) string {
	for _, d := range ids {
		if dep := issueOf(issues, d); dep != nil && dep.Status == "closed" {
			return d
		}
	}
	return ""
}

func everyLayerFinished(r RaftFact) bool {
	if r.Where != "active" || len(r.Issues) == 0 {
		return false
	}
	for i, issue := range r.Issues {
		if layer := layerAt(r, i+1, issue); layer == nil || !layer.Finished {
			return false
		}
	}
	return true
}

// baseForDeps returns the one unlanded raft whose active, finished layers deliver every unmet dependency, or "" and the first reason.
func baseForDeps(deps []string, rafts []RaftFact, issues []IssueFact) (base, why string) {
	unmet := Unmet(deps, issues)
	if len(unmet) == 0 {
		return "", "has no unmet dependency"
	}
	var on *RaftFact
	for _, d := range unmet {
		var holder *RaftFact
		for i := range rafts {
			if rafts[i].Where == "active" && slices.Contains(rafts[i].Issues, d) {
				holder = &rafts[i]
			}
		}
		if holder == nil {
			return "", fmt.Sprintf("depends on %s, which is in no active raft with every layer finished", d)
		}
		if on != nil && on.ID != holder.ID {
			return "", fmt.Sprintf("depends on %s and %s: a raft is built on one raft", on.ID, holder.ID)
		}
		on = holder
	}
	if !everyLayerFinished(*on) {
		return "", fmt.Sprintf("depends on %s, which is in no active raft with every layer finished", unmet[0])
	}
	return on.ID, ""
}

// baseFor returns the one unlanded raft r could be built on, or "" and the first reason.
func baseFor(r RaftFact, rafts []RaftFact, issues []IssueFact) (base, why string) {
	return baseForDeps(r.Outside, rafts, issues)
}

func readyOn(r RaftFact) bool {
	if r.Where != "backlog" || Claimable(r) {
		return false
	}
	if r.BlockOn != nil {
		return *r.BlockOn == ""
	}
	return r.Status == "prepared" && r.DesignReady && !r.Questions
}

// isApprovalBlock says whether ready's refusal waits for the person's approval (never `fix`).
func isApprovalBlock(reason string) bool {
	for _, words := range []string{"changed since approval", "has no approval", "approval.md does not parse", "reworked since approval"} {
		if strings.Contains(reason, words) {
			return true
		}
	}
	return false
}

// isBudgetBlock says whether ready's refusal is a budget envelope or budgets.toml failure (never `fix`).
func isBudgetBlock(reason string) bool {
	return strings.Contains(reason, "budget") && strings.Contains(reason, "budgets.toml")
}

// isReworkOpenBlock says whether ready's refusal is an open rework, which a draft clears.
func isReworkOpenBlock(reason string) bool {
	return strings.Contains(reason, "rework W") && (strings.Contains(reason, "is open") || strings.Contains(reason, "has not been re-captured"))
}

var (
	approveCommand = regexp.MustCompile(`Run (\./zn approve \S+)`)
	approveTail    = regexp.MustCompile(`(?s) Run \./zn approve .*$`)
	leadingTicket  = regexp.MustCompile(`^[fdc]\d{4}`)
)

func approvalOwed(reason, fallbackDoc string) Owed {
	command := fallbackDoc
	if m := approveCommand.FindStringSubmatch(reason); m != nil {
		command = m[1]
	} else if id := leadingTicket.FindString(reason); id != "" {
		command = "./zn approve " + id
	}
	return Owed{Command: command, Note: approveTail.ReplaceAllString(reason, "")}
}

// notLanded is the sentence a design with unmet dependencies gets.
func notLanded(unmet []string) string {
	return fmt.Sprintf("It depends on %s, not landed: design from their documents, and run prototypes on their layer branches where they have one.", strings.Join(unmet, ", "))
}

func reworkDraftDecision(i IssueFact, all []IssueFact) Decision {
	rw := i.ReworkOpen
	parts := []string{fmt.Sprintf("%s has open rework (%s).", i.ID, rw.Summary)}
	if rw.NeedsIdea && !rw.IdeaRecaptured {
		parts = append(parts, fmt.Sprintf(`Re-capture the idea first in a capture worktree (capture-%[1]s): run ./zn idea %[1]s --text "%[2]s" and land it with ./zn land -m "tracker: new %[1]s <title>".`, i.ID, strings.ReplaceAll(rw.OwnerNotes, `"`, "'")))
	}
	if i.Raft != "" {
		parts = append(parts, fmt.Sprintf("Redesign %[1]s in guess mode (z-design) in a prep worktree: ./zn status %[1]s preparing, keep raft: %[2]s intact (do not unfold it), merge the prep pull request when green, then ask again.", i.ID, i.Raft))
	} else {
		parts = append(parts, fmt.Sprintf("Redesign %[1]s in guess mode (z-design) in a prep worktree: ./zn status %[1]s preparing, merge the prep pull request when green, then ask again.", i.ID))
	}
	if len(rw.MissingGuesses) > 0 {
		from := ""
		if rw.LayerHint != "" {
			from = " from " + rw.LayerHint
		}
		parts = append(parts, fmt.Sprintf("Carry %s%s into guesses.md before ./zn status %s prepared.", strings.Join(rw.MissingGuesses, ", "), from, i.ID))
	}
	if unmet := Unmet(i.Deps, all); len(unmet) > 0 {
		parts = append(parts, notLanded(unmet))
	}
	return Decision{Raft: i.Raft, Ticket: i.ID, Action: "draft", Why: strings.Join(parts, " ")}
}

// raftReworkMember returns the first member of a backlog raft that has an open idea or design rework, or nil.
func raftReworkMember(r RaftFact, all []IssueFact) *IssueFact {
	if r.Where != "backlog" || r.Questions || r.Status == "preparing" {
		return nil
	}
	for _, id := range r.Issues {
		if m := issueOf(all, id); m != nil && m.ReworkOpen != nil {
			return m
		}
	}
	return nil
}

// raftReworkPick returns a backlog raft's open-rework member when it is a pick in tier (1: no unmet dependency, 2: unmet ones that are
// designed), or the reason it is none.
func raftReworkPick(r RaftFact, all []IssueFact, tier int, in *Input) (*IssueFact, string) {
	if r.BudgetWhy != "" {
		return nil, r.BudgetWhy
	}
	m := raftReworkMember(r, all)
	if m == nil {
		return nil, ""
	}
	if m.Status == "preparing" && !(m.Mine && Free(m.ID, in)) && !needsCapture(m.ReworkOpen) {
		return nil, m.ID + " is being designed (preparing): name it to resume"
	}
	unmet := Unmet(m.Deps, all)
	if d := wontDo(unmet, all); d != "" {
		return nil, fmt.Sprintf("%s depends on %s, which is closed (won't do): its depends_on needs the person", m.ID, d)
	}
	if raw := undesigned(unmet, all); raw != "" {
		return nil, fmt.Sprintf("%s depends on %s, which is not designed", m.ID, raw)
	}
	if (len(unmet) > 0) != (tier == 2) {
		return nil, ""
	}
	return m, ""
}

func needsCapture(rw *ReworkOpen) bool { return rw.NeedsIdea && !rw.IdeaRecaptured }

// Fixable says whether ready refuses a backlog raft for something a worker can repair: not a dependency, not questions.md, not an
// approval, not a budget block, not an open rework, and not an emptied raft (naming it retires it).
func Fixable(r RaftFact, all []IssueFact) bool {
	if r.BudgetWhy != "" {
		return false
	}
	b := blocked(r)
	return r.Where == "backlog" && r.Status == "prepared" && !r.Questions && r.DepsMet && b != "" &&
		!isApprovalBlock(b) && !isReworkOpenBlock(b) && !isBudgetBlock(b) && raftReworkMember(r, all) == nil &&
		(len(r.Issues) > 0 || !strings.Contains(b, "has no member issues"))
}

// issuePick returns the action of a backlog issue in no raft, or why it is not picked; both are "" for one that is not this function's
// and for one that is a pick of the other tier. Tier 1 asks for nothing unmet.
func issuePick(i IssueFact, issues []IssueFact, tier int, free bool, rafts []RaftFact) (action, why string) {
	if i.Raft != "" || i.Added || i.Status == "closed" || i.Status == "active" {
		return "", ""
	}
	if i.BudgetWhy != "" {
		return "", i.BudgetWhy
	}
	const beingDesigned = "is being designed (preparing): name it to resume"
	switch {
	case i.ReworkOpen != nil:
		if i.Status == "preparing" && !(i.Mine && free) && !needsCapture(i.ReworkOpen) {
			return "", beingDesigned
		}
		action = "rework-draft"
	case i.Status == "preparing":
		if !(i.Mine && free) {
			return "", beingDesigned
		}
		action = "resume"
	case i.Status == "prepared" && i.DesignReady && i.GroupedBy != "":
		return "", fmt.Sprintf("is being grouped by %s (z-raft)", i.GroupedBy)
	case i.Status == "prepared" && i.DesignReady:
		action = "ready"
		if i.ReadyWhy != "" {
			if isApprovalBlock(i.ReadyWhy) || isReworkOpenBlock(i.ReadyWhy) {
				return "", "ready refuses it: " + i.ReadyWhy
			}
			action = "fix"
		}
	case i.Status == "new":
		if i.DraftBlock != "" {
			return "", fmt.Sprintf("its idea needs the person (%s)", i.DraftBlock)
		}
		action = "draft"
	default:
		return "", "is " + i.Status
	}
	unmet := Unmet(i.Deps, issues)
	if d := wontDo(unmet, issues); d != "" {
		return "", fmt.Sprintf("depends on %s, which is closed (won't do): its depends_on needs the person", d)
	}
	if raw := undesigned(unmet, issues); raw != "" {
		return "", fmt.Sprintf("depends on %s, which is not designed", raw)
	}
	if (len(unmet) > 0) != (tier == 2) {
		return "", ""
	}
	if tier == 2 && action == "ready" {
		if base, why := baseForDeps(i.Deps, rafts, issues); base == "" {
			return "", why
		}
	}
	return action, ""
}

func issueDecision(i IssueFact, action string, issues []IssueFact, rafts []RaftFact) Decision {
	unmet := Unmet(i.Deps, issues)
	tail := ""
	if len(unmet) > 0 {
		tail = " " + notLanded(unmet)
	}
	d := Decision{Ticket: i.ID, Action: action}
	switch action {
	case "rework-draft":
		return reworkDraftDecision(i, issues)
	case "resume":
		d.Action = "draft"
		d.Why = fmt.Sprintf("%s is being designed and its prep worktree is here: resume it (z-design, guess mode), then ask again.%s", i.ID, tail)
	case "ready":
		base := ""
		if len(unmet) > 0 {
			base, _ = baseForDeps(i.Deps, rafts, issues)
		}
		switch {
		case base != "":
			d.Why = fmt.Sprintf("%[1]s is prepared, in no raft, and depends on %[2]s, delivered by %[3]s, whose layers are finished. From the main checkout run ./zn ready %[1]s --on %[3]s: it makes the single raft for it in its claim commit, built on %[3]s. Then ask again.", i.ID, strings.Join(unmet, ", "), base)
		case i.Light:
			d.Why = fmt.Sprintf("%[1]s is prepared, easy and in no raft, so it takes the light path (one pull request, no rafting step: the final review is its one review, as for every raft). From the main checkout run ./zn ready %[1]s: it makes the single raft for it in its claim commit. Then ask again.", i.ID)
		default:
			d.Why = fmt.Sprintf("%[1]s is prepared and in no raft: it is delivered alone, on its own branch and pull request, with no rafting step. From the main checkout run ./zn ready %[1]s: it makes the single raft for it in its claim commit. Then ask again.", i.ID)
		}
	case "fix":
		why := i.ReadyWhy
		if why == "" {
			why = "it cannot be readied"
		}
		d.Why = fmt.Sprintf("ready refuses %s: %s. Repair it in guess mode (z-design), merge the pull request when it is green, then ask again.", i.ID, why)
	default:
		d.Why = fmt.Sprintf("Design %[1]s in guess mode (z-design): ./zn status %[1]s preparing in a prep worktree, record every open choice with ./zn guess, merge the prep pull request when it is green, then ask again.%[2]s", i.ID, tail)
	}
	return d
}

// skippedIssues returns a sorted line per backlog issue in no raft that is not picked. all holds every project's issues.
func skippedIssues(issues, all []IssueFact, in *Input) []string {
	var lines []string
	for _, i := range issues {
		var rafts []RaftFact
		if in != nil {
			rafts = in.Rafts
		}
		if action, why := issuePick(i, all, 1, Free(i.ID, in), rafts); action == "" && why != "" {
			lines = append(lines, i.ID+": "+why)
		}
	}
	slices.Sort(lines)
	return lines
}

func keptIssues(issues []IssueFact, scope string) []IssueFact {
	var out []IssueFact
	for _, i := range issues {
		if scope == "" || i.Root == scope {
			out = append(out, i)
		}
	}
	slices.SortStableFunc(out, func(a, b IssueFact) int { return cmp.Compare(a.ID, b.ID) })
	return out
}

// lowestIssue returns the issue Order puts first among those whose pick in tier is action, or nil.
func lowestIssue(issues, all []IssueFact, tier int, action string, in *Input) *IssueFact {
	ids := make([]string, 0, len(issues))
	for _, i := range issues {
		ids = append(ids, i.ID)
	}
	for _, id := range Order(ids, in) {
		i := issueOf(issues, id)
		if got, _ := issuePick(*i, all, tier, Free(i.ID, in), in.Rafts); got == action {
			return i
		}
	}
	return nil
}

// ForIssue returns the action for an issue that was named.
func ForIssue(i IssueFact, in *Input) Decision {
	if i.Raft != "" {
		r := find(in.Rafts, i.Raft)
		if r == nil {
			return blank("none", fmt.Sprintf("%s is in %s, which is not in the tracker", i.ID, i.Raft), "")
		}
		if i.ReworkOpen != nil && r.Where == "backlog" && !r.Questions && r.Status != "preparing" {
			return reworkDraftDecision(i, in.Issues)
		}
		return ForRaft(*r, in.Issues)
	}
	if i.ReworkOpen != nil {
		return reworkDraftDecision(i, in.Issues)
	}
	if i.Status == "preparing" {
		return Decision{Ticket: i.ID, Action: "draft", Why: i.ID + " is being designed: resume its prep worktree (z-design, guess mode), then ask again."}
	}
	action, why := issuePick(i, in.Issues, 1, true, in.Rafts)
	if action == "" && why == "" {
		action, why = issuePick(i, in.Issues, 2, true, in.Rafts)
	}
	if action != "" {
		return issueDecision(i, action, in.Issues, in.Rafts)
	}
	if why == "" {
		why = fmt.Sprintf("%s is %s", i.ID, i.Status)
	}
	return Decision{Ticket: i.ID, Action: "none", Why: why}
}

// HeldBy returns the sorted ids of the active rafts this checkout's author readied.
func HeldBy(in *Input) []string {
	if in.Author == "" {
		return nil
	}
	var out []string
	for _, r := range Kept(in.Rafts, in.Scope) {
		if r.Where == "active" && r.Holder == in.Author {
			out = append(out, r.ID)
		}
	}
	slices.Sort(out)
	return out
}
