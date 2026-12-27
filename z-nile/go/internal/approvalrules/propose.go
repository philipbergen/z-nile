package approvalrules

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// HistoryTicket summarizes one ticket's recorded human approval and rejection history for rule proposals.
type HistoryTicket struct {
	ID             string
	Type           string
	Risk           string
	Tributary      string
	ApprovalMode   string
	HumanApprovals int
	HumanRejects   int
}

// ProposeConfig configures history-only rule proposals.
type ProposeConfig struct {
	MinApprovals int
}

var nonAlnumRe = regexp.MustCompile(`[^a-z0-9]+`)

func sanitizeSlug(s string) string {
	return strings.Trim(nonAlnumRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// RuleIDForBucket builds a deterministic, collision-resistant rule ID matching ^[a-z][a-z0-9-]{0,39}$.
func RuleIDForBucket(typ, risk, tributary, approvalMode string) string {
	trib := strings.TrimSpace(tributary)
	if trib == "" {
		trib = "unsorted"
	}
	tribSlug := sanitizeSlug(trib)
	if tribSlug == "" {
		tribSlug = "unsorted"
	}
	var parts []string
	for _, p := range []string{typ, risk, tribSlug, approvalMode} {
		if sp := sanitizeSlug(p); sp != "" {
			parts = append(parts, sp)
		}
	}
	id := strings.Join(parts, "-")
	if len(id) <= 40 {
		return id
	}
	canonical := strings.Join([]string{typ, risk, tribSlug, approvalMode}, "|")
	sum := sha256.Sum256([]byte(canonical))
	prefix := strings.TrimRight(id[:35], "-")
	return prefix + "-" + hex.EncodeToString(sum[:])[:4]
}

func summaryForBucket(typ, risk, trib, mode string) string {
	base := fmt.Sprintf("%s %ss in %s", strings.ToUpper(risk[:1])+risk[1:], typ, trib)
	if mode != "" {
		return fmt.Sprintf("%s (%s)", base, mode)
	}
	return base
}

// Propose derives proposed low-risk rules solely from recorded human approval and rejection history.
func Propose(history []HistoryTicket, existing RulesFile, cfg ProposeConfig) []Rule {
	minApprovals := cfg.MinApprovals
	if minApprovals <= 0 {
		minApprovals = DefaultMinApprovals
	}
	existingIDs := make(map[string]bool, len(existing.Rules))
	for _, r := range existing.Rules {
		existingIDs[r.ID] = true
	}

	type bucketKey struct {
		typ, risk, trib, mode string
	}
	type bucket struct {
		key      bucketKey
		tickets  map[string]TicketMeta
		rejected bool
	}
	buckets := make(map[bucketKey]*bucket)
	for _, h := range history {
		if h.HumanApprovals == 0 && h.HumanRejects == 0 {
			continue
		}
		if h.Type == "" || !slices.Contains(validTypes, h.Type) {
			continue
		}
		if h.Risk == "" || h.Risk == "risky" || !slices.Contains(validRisks, h.Risk) {
			continue
		}
		trib := strings.TrimSpace(h.Tributary)
		if trib == "" {
			trib = "unsorted"
		}
		if !isASCII(trib) {
			continue
		}
		mode := strings.TrimSpace(h.ApprovalMode)
		if mode != "" && !slices.Contains(validApprovalModes, mode) {
			continue
		}
		k := bucketKey{typ: h.Type, risk: h.Risk, trib: trib, mode: mode}
		b := buckets[k]
		if b == nil {
			b = &bucket{key: k, tickets: make(map[string]TicketMeta)}
			buckets[k] = b
		}
		if h.HumanRejects > 0 {
			b.rejected = true
		}
		if h.HumanApprovals > 0 && h.ID != "" {
			b.tickets[h.ID] = TicketMeta{
				ID:           h.ID,
				Type:         h.Type,
				Risk:         h.Risk,
				Tributary:    trib,
				ApprovalMode: mode,
			}
		}
	}

	var out []Rule
	for _, b := range buckets {
		if b.rejected || len(b.tickets) < minApprovals {
			continue
		}
		id := RuleIDForBucket(b.key.typ, b.key.risk, b.key.trib, b.key.mode)
		if existingIDs[id] {
			continue
		}
		allCovered := true
		ids := make([]string, 0, len(b.tickets))
		for tid, meta := range b.tickets {
			ids = append(ids, tid)
			if Classify(meta, existing).Tier != TierLowRisk {
				allCovered = false
			}
		}
		if allCovered {
			continue
		}
		slices.Sort(ids)
		r := Rule{
			ID:            id,
			Status:        StatusProposed,
			Summary:       summaryForBucket(b.key.typ, b.key.risk, b.key.trib, b.key.mode),
			Types:         []string{b.key.typ},
			Risks:         []string{b.key.risk},
			Tributaries:   []string{b.key.trib},
			Source:        SourceHistory,
			EvidenceCount: len(ids),
			EvidenceIDs:   ids,
		}
		if b.key.mode != "" {
			r.ApprovalModes = []string{b.key.mode}
		}
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b Rule) int {
		return strings.Compare(a.ID, b.ID)
	})
	return out
}
