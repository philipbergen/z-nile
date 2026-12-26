package approvalrules

import (
	"slices"
	"strings"
)

// TicketMeta holds the classification inputs for one ticket.
type TicketMeta struct {
	ID           string
	Type         string
	Risk         string
	Tributary    string
	ApprovalMode string
	Size         int
	TouchedPaths []string
}

// Classification is the risk tier and matched rule ID (empty when high-risk).
type Classification struct {
	Tier   string
	RuleID string
}

// NotabilityInput holds the flags used to decide whether a ticket must be approved one-at-a-time.
type NotabilityInput struct {
	ApprovalState   string
	Guesses         int
	GuessesParseErr bool
	RejectCount     int
	ReworkParseErr  bool
	FailedCheck     string
	StackHeld       bool
	HasOpenToHuman  bool
}

// DigestCandidate is one waiting ticket evaluated for inclusion in the low-risk digest.
type DigestCandidate struct {
	Meta       TicketMeta
	Title      string
	Hash       string
	Place      string
	Why        string
	Notability NotabilityInput
}

// DigestItem is a classified waiting ticket routed to either Covered or Individual.
type DigestItem struct {
	ID      string
	Title   string
	Hash    string
	RuleID  string
	Tier    string
	Place   string
	Why     string
	Reasons []string
}

// DigestPlan partitions waiting tickets into one clean low-risk digest and individual approvals.
type DigestPlan struct {
	Covered    []DigestItem
	Individual []DigestItem
}

func cleanRelativePath(raw string) (string, bool) {
	if raw == "" || strings.HasPrefix(raw, "/") || strings.Contains(raw, "\\") || strings.Contains(raw, "//") {
		return "", false
	}
	p := raw
	for strings.HasPrefix(p, "./") {
		p = strings.TrimPrefix(p, "./")
	}
	p = strings.TrimRight(p, "/")
	if p == "" || p == "." {
		return "", false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", false
		}
	}
	return p, true
}

func matchesPathPrefix(path, prefix string) bool {
	if !validPathPrefix(prefix) {
		return false
	}
	p, ok := cleanRelativePath(path)
	if !ok {
		return false
	}
	norm := strings.TrimRight(prefix, "/")
	return p == norm || strings.HasPrefix(p, norm+"/")
}

func ruleMatches(r Rule, t TicketMeta) bool {
	if r.Status != StatusApproved {
		return false
	}
	if len(r.Types) > 0 && !slices.Contains(r.Types, t.Type) {
		return false
	}
	if len(r.Risks) > 0 && !slices.Contains(r.Risks, t.Risk) {
		return false
	}
	if len(r.Tributaries) > 0 {
		trib := t.Tributary
		if trib == "" {
			trib = "unsorted"
		}
		if !slices.Contains(r.Tributaries, trib) {
			return false
		}
	}
	if len(r.ApprovalModes) > 0 && !slices.Contains(r.ApprovalModes, t.ApprovalMode) {
		return false
	}
	if r.MaxSize > 0 && (t.Size <= 0 || t.Size > r.MaxSize) {
		return false
	}
	if len(r.PathPrefixes) > 0 {
		if len(t.TouchedPaths) == 0 {
			return false
		}
		for _, p := range t.TouchedPaths {
			matched := false
			for _, prefix := range r.PathPrefixes {
				if matchesPathPrefix(p, prefix) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
	}
	return true
}

// Classify assigns a ticket to TierLowRisk under the first matching owner-approved rule, or TierHighRisk otherwise.
func Classify(t TicketMeta, rf RulesFile) Classification {
	if t.Risk != "easy" && t.Risk != "normal" {
		return Classification{Tier: TierHighRisk}
	}
	for _, r := range rf.Rules {
		if ruleMatches(r, t) {
			return Classification{Tier: TierLowRisk, RuleID: r.ID}
		}
	}
	return Classification{Tier: TierHighRisk}
}

// NotabilityOf returns the sorted, deterministic list of reasons a ticket must be excluded from a digest.
func NotabilityOf(n NotabilityInput) []string {
	var reasons []string
	if (n.ApprovalState != "holds" && n.Guesses > 0) || n.ApprovalState == "guesses" || n.GuessesParseErr {
		reasons = append(reasons, "open guess")
	}
	if n.RejectCount > 0 || n.ReworkParseErr {
		reasons = append(reasons, "reject in history")
	}
	if n.FailedCheck != "" {
		reasons = append(reasons, "failed check")
	}
	if n.StackHeld {
		reasons = append(reasons, "stack hold")
	}
	if n.HasOpenToHuman {
		reasons = append(reasons, "open to human")
	}
	if n.ApprovalState == "bad" {
		reasons = append(reasons, "bad approval.md")
	}
	if n.ApprovalState == "stale" {
		reasons = append(reasons, "stale approval")
	}
	slices.Sort(reasons)
	return reasons
}

// BuildDigest partitions waiting ticket candidates into clean covered digest items and individual items.
func BuildDigest(cands []DigestCandidate, rf RulesFile) DigestPlan {
	var plan DigestPlan
	for _, c := range cands {
		cls := Classify(c.Meta, rf)
		reasons := NotabilityOf(c.Notability)
		item := DigestItem{
			ID:      c.Meta.ID,
			Title:   c.Title,
			Hash:    c.Hash,
			RuleID:  cls.RuleID,
			Tier:    cls.Tier,
			Place:   c.Place,
			Why:     c.Why,
			Reasons: reasons,
		}
		if cls.Tier == TierLowRisk && len(reasons) == 0 {
			plan.Covered = append(plan.Covered, item)
		} else {
			plan.Individual = append(plan.Individual, item)
		}
	}
	slices.SortFunc(plan.Covered, func(a, b DigestItem) int {
		return strings.Compare(a.ID, b.ID)
	})
	return plan
}
