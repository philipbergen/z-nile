// Package rebalance implements deterministic offline tributary rebalancing for open idle backlog issues.
package rebalance

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"znile/internal/cmd/query"
)

// Ticket describes the pure planning metadata of one tracker issue or raft unit.
type Ticket struct {
	ID          string
	Root        string
	Project     string
	DocPath     string
	FolderState string // "backlog", "active", "done", or "retired"
	Status      string // effective status after local statebus overlay
	Raft        string
	Cohort      string
	DependsOn   []string
	Tributary   string
	Pinned      bool
	HasLiveRaft bool
	Title       string
	Slug        string
	Problem     string
	Solution    string
}

// ProjectInput holds one project's validated tributary definitions, issues, and non-retired rafts.
type ProjectInput struct {
	Name      string
	Root      string
	Defined   []query.Tributary
	Tickets   []Ticket
	RaftUnits []Ticket
}

// Assignment records one proposed or applied tributary change for a single eligible ticket.
type Assignment struct {
	Project string
	Root    string
	ID      string
	DocPath string
	From    string
	To      string
	Reason  string
}

// Plan holds the sorted assignments and skipped open-backlog count for one or more projects.
type Plan struct {
	Assignments []Assignment
	Skipped     int
}

var stopwords = map[string]bool{
	"an": true, "as": true, "at": true, "be": true, "by": true,
	"do": true, "if": true, "in": true, "is": true, "it": true,
	"no": true, "of": true, "on": true, "or": true, "so": true,
	"to": true, "up": true, "us": true, "we": true,
	"about": true, "after": true, "again": true, "all": true, "also": true,
	"and": true, "any": true, "are": true, "been": true, "before": true,
	"being": true, "between": true, "both": true, "but": true, "can": true,
	"could": true, "did": true, "does": true, "each": true, "few": true,
	"for": true, "from": true, "further": true, "had": true, "has": true,
	"have": true, "here": true, "how": true, "into": true, "its": true,
	"just": true, "may": true, "might": true, "more": true, "most": true,
	"must": true, "nor": true, "not": true, "now": true, "off": true,
	"once": true, "only": true, "other": true, "our": true, "out": true,
	"over": true, "own": true, "per": true, "same": true, "shall": true,
	"should": true, "some": true, "such": true, "than": true, "that": true,
	"the": true, "their": true, "them": true, "then": true, "there": true,
	"these": true, "they": true, "this": true, "those": true, "too": true,
	"under": true, "very": true, "via": true, "was": true, "were": true,
	"what": true, "when": true, "where": true, "which": true, "while": true,
	"who": true, "why": true, "will": true, "with": true, "would": true,
	"yet": true, "you": true,
}

// TokenizeCounts lowercases ASCII text, splits on non-[a-z0-9], and counts tokens of length >= 2 outside stopwords.
func TokenizeCounts(text string) map[string]int {
	out := make(map[string]int)
	var buf strings.Builder
	flush := func() {
		if buf.Len() >= 2 {
			tok := buf.String()
			if !stopwords[tok] {
				out[tok]++
			}
		}
		buf.Reset()
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			buf.WriteByte(c)
		} else {
			flush()
		}
	}
	flush()
	return out
}

// Tokenize lowercases ASCII text, splits on non-[a-z0-9], and keeps tokens of length >= 2 outside stopwords.
func Tokenize(text string) map[string]bool {
	counts := TokenizeCounts(text)
	out := make(map[string]bool, len(counts))
	for tok := range counts {
		out[tok] = true
	}
	return out
}

func ticketText(t Ticket) string {
	return t.Slug + " " + t.Title + " " + t.Problem + " " + t.Solution
}

func normalizeVec(vec map[string]float64) map[string]float64 {
	if len(vec) == 0 {
		return nil
	}
	keys := make([]string, 0, len(vec))
	for k := range vec {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	sumSq := 0.0
	for _, k := range keys {
		v := vec[k]
		sumSq += v * v
	}
	if sumSq == 0 {
		return nil
	}
	norm := math.Sqrt(sumSq)
	out := make(map[string]float64, len(vec))
	for _, k := range keys {
		out[k] = vec[k] / norm
	}
	return out
}

func dotVec(a, b map[string]float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	var shared []string
	if len(a) > len(b) {
		a, b = b, a
	}
	for k := range a {
		if _, ok := b[k]; ok {
			shared = append(shared, k)
		}
	}
	if len(shared) == 0 {
		return 0
	}
	sort.Strings(shared)
	sum := 0.0
	for _, k := range shared {
		sum += a[k] * b[k]
	}
	return sum
}

func isEligible(t Ticket, definedSet map[string]bool) bool {
	if t.FolderState != "backlog" {
		return false
	}
	switch t.Status {
	case "closed", "active", "done", "preparing":
		return false
	}
	if t.Pinned {
		return false
	}
	if t.HasLiveRaft {
		return false
	}
	if t.Tributary == "" || t.Tributary == query.TributaryUnsorted {
		return true
	}
	return !definedSet[t.Tributary]
}

// PlanProject computes deterministic tributary assignments for one project across four passes.
func PlanProject(in ProjectInput) (Plan, error) {
	definedOrder := make(map[string]int, len(in.Defined))
	definedSet := make(map[string]bool, len(in.Defined))
	for i, tr := range in.Defined {
		definedOrder[tr.Name] = i
		definedSet[tr.Name] = true
	}

	tickets := append([]Ticket(nil), in.Tickets...)
	sort.Slice(tickets, func(i, j int) bool { return tickets[i].ID < tickets[j].ID })

	var eligible []Ticket
	skipped := 0
	for _, t := range tickets {
		if isEligible(t, definedSet) {
			eligible = append(eligible, t)
		} else if t.FolderState == "backlog" && t.Status != "closed" && t.Status != "done" {
			skipped++
		}
	}
	if len(eligible) == 0 {
		return Plan{Skipped: skipped}, nil
	}
	if len(in.Defined) == 0 {
		return Plan{}, fmt.Errorf("%s/%s defines no tributaries", in.Root, query.TributariesFile)
	}

	assigned := make(map[string]string, len(tickets)+len(in.RaftUnits))
	cohortItems := make(map[string][]Ticket)
	itemByID := make(map[string]Ticket, len(tickets)+len(in.RaftUnits))
	revDeps := make(map[string][]string)
	load := make(map[string]int, len(in.Defined))

	addContext := func(t Ticket) {
		if t.FolderState == "retired" {
			return
		}
		itemByID[t.ID] = t
		if t.Cohort != "" {
			cohortItems[t.Cohort] = append(cohortItems[t.Cohort], t)
		}
		for _, dep := range t.DependsOn {
			revDeps[dep] = append(revDeps[dep], t.ID)
		}
		if definedSet[t.Tributary] {
			assigned[t.ID] = t.Tributary
			if t.FolderState == "backlog" && t.Status != "closed" && t.Status != "active" && t.Status != "done" && t.Status != "preparing" {
				load[t.Tributary]++
			}
		}
	}
	for _, r := range in.RaftUnits {
		addContext(r)
	}
	for _, t := range tickets {
		addContext(t)
	}
	for k := range revDeps {
		sort.Strings(revDeps[k])
	}

	result := make(map[string]Assignment, len(eligible))
	record := func(t Ticket, to, reason string) {
		from := t.Tributary
		if from == "" {
			from = query.TributaryUnsorted
		}
		assigned[t.ID] = to
		load[to]++
		result[t.ID] = Assignment{
			Project: in.Name,
			Root:    in.Root,
			ID:      t.ID,
			DocPath: t.DocPath,
			From:    from,
			To:      to,
			Reason:  reason,
		}
	}

	pickPlurality := func(votes map[string]int, bestPeer map[string]string) (trib, peer string) {
		bestCount := 0
		bestIdx := len(in.Defined) + 1
		for tr, count := range votes {
			idx := definedOrder[tr]
			if count > bestCount || (count == bestCount && idx < bestIdx) {
				bestCount = count
				bestIdx = idx
				trib = tr
				if bestPeer != nil {
					peer = bestPeer[tr]
				}
			}
		}
		return trib, peer
	}

	matchCohort := func(t Ticket) (string, string, bool) {
		if t.Cohort == "" {
			return "", "", false
		}
		votes := make(map[string]int)
		for _, peer := range cohortItems[t.Cohort] {
			if peer.ID == t.ID {
				continue
			}
			if tr, ok := assigned[peer.ID]; ok {
				votes[tr]++
			}
		}
		if len(votes) == 0 {
			return "", "", false
		}
		tr, _ := pickPlurality(votes, nil)
		return tr, "cohort:" + t.Cohort, true
	}

	matchPeers := func(peers []string) (string, string, bool) {
		votes := make(map[string]int)
		lowest := make(map[string]string)
		seen := make(map[string]bool, len(peers))
		for _, pid := range peers {
			if seen[pid] {
				continue
			}
			seen[pid] = true
			if tr, ok := assigned[pid]; ok {
				votes[tr]++
				if cur, exists := lowest[tr]; !exists || pid < cur {
					lowest[tr] = pid
				}
			}
		}
		if len(votes) == 0 {
			return "", "", false
		}
		tr, peer := pickPlurality(votes, lowest)
		return tr, "depends_on:" + peer, true
	}

	// Pass 1: existing anchors (fixed point in ascending ID order).
	for {
		changed := false
		for _, t := range eligible {
			if _, done := result[t.ID]; done {
				continue
			}
			if to, reason, ok := matchCohort(t); ok {
				record(t, to, reason)
				changed = true
			} else if to, reason, ok := matchPeers(t.DependsOn); ok {
				record(t, to, reason)
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Pass 2: smooth TF-IDF cosine similarity to member centroid + 0.25 * purpose vector.
	const (
		purposeWeight = 0.25
		simTieEps     = 1e-12
	)
	var corpus []Ticket
	for _, t := range tickets {
		if t.FolderState != "retired" && t.Status != "closed" {
			corpus = append(corpus, t)
		}
	}
	numDocs := len(corpus)
	docCounts := make(map[string]map[string]int, numDocs)
	df := make(map[string]int)
	for _, t := range corpus {
		counts := TokenizeCounts(ticketText(t))
		docCounts[t.ID] = counts
		for tok := range counts {
			df[tok]++
		}
	}
	idf := func(tok string) float64 {
		return math.Log(float64(1+numDocs)/float64(1+df[tok])) + 1.0
	}

	dvecs := make(map[string]map[string]float64, numDocs)
	for _, t := range corpus {
		raw := make(map[string]float64, len(docCounts[t.ID]))
		for tok, count := range docCounts[t.ID] {
			raw[tok] = (1.0 + math.Log(float64(count))) * idf(tok)
		}
		dvecs[t.ID] = normalizeVec(raw)
	}

	raftTrib := make(map[string]string, len(in.RaftUnits))
	for _, r := range in.RaftUnits {
		if r.FolderState != "retired" && r.Status != "closed" && definedSet[r.Tributary] {
			raftTrib[r.ID] = r.Tributary
		}
	}
	memberSums := make(map[string]map[string]float64, len(in.Defined))
	for _, t := range corpus {
		ctxTrib := ""
		if definedSet[t.Tributary] {
			ctxTrib = t.Tributary
		} else if rt, ok := raftTrib[t.Raft]; ok {
			ctxTrib = rt
		}
		if ctxTrib == "" {
			continue
		}
		dv := dvecs[t.ID]
		if len(dv) == 0 {
			continue
		}
		sum := memberSums[ctxTrib]
		if sum == nil {
			sum = make(map[string]float64, len(dv))
			memberSums[ctxTrib] = sum
		}
		for tok, w := range dv {
			sum[tok] += w
		}
	}

	cvecs := make([]map[string]float64, len(in.Defined))
	for i, tr := range in.Defined {
		nTok := Tokenize(tr.Name)
		pTok := Tokenize(tr.Purpose)
		for tok := range nTok {
			delete(pTok, tok)
		}
		pRaw := make(map[string]float64, len(nTok)+len(pTok))
		for tok := range nTok {
			pRaw[tok] = 3.0 * idf(tok)
		}
		for tok := range pTok {
			pRaw[tok] = 1.0 * idf(tok)
		}
		pvec := normalizeVec(pRaw)
		mvec := normalizeVec(memberSums[tr.Name])

		combined := make(map[string]float64, len(mvec)+len(pvec))
		for tok, w := range mvec {
			combined[tok] += w
		}
		for tok, w := range pvec {
			combined[tok] += purposeWeight * w
		}
		cvecs[i] = normalizeVec(combined)
	}

	for _, t := range eligible {
		if _, done := result[t.ID]; done {
			continue
		}
		dv := dvecs[t.ID]
		bestScore := 0.0
		bestTrib := ""
		for i, tr := range in.Defined {
			sim := dotVec(dv, cvecs[i])
			if sim > bestScore+simTieEps {
				bestScore = sim
				bestTrib = tr.Name
			}
		}
		if bestScore > 0 {
			record(t, bestTrib, fmt.Sprintf("similarity:%.3f", bestScore))
		}
	}

	// Pass 3: propagate from Pass 2 anchors (fixed point in ascending ID order).
	for {
		changed := false
		for _, t := range eligible {
			if _, done := result[t.ID]; done {
				continue
			}
			if to, reason, ok := matchCohort(t); ok {
				record(t, to, reason)
				changed = true
			} else if to, reason, ok := matchPeers(t.DependsOn); ok {
				record(t, to, reason)
				changed = true
			} else if to, reason, ok := matchPeers(revDeps[t.ID]); ok {
				record(t, to, reason)
				changed = true
			}
		}
		if !changed {
			break
		}
	}

	// Pass 4: least-loaded fallback (ascending ID order).
	for _, t := range eligible {
		if _, done := result[t.ID]; done {
			continue
		}
		bestTrib := in.Defined[0].Name
		bestLoad := load[bestTrib]
		for _, tr := range in.Defined[1:] {
			if load[tr.Name] < bestLoad {
				bestLoad = load[tr.Name]
				bestTrib = tr.Name
			}
		}
		record(t, bestTrib, "fallback")
	}

	assignments := make([]Assignment, 0, len(result))
	for _, t := range eligible {
		if a, ok := result[t.ID]; ok {
			assignments = append(assignments, a)
		}
	}
	return Plan{Assignments: assignments, Skipped: skipped}, nil
}

// FormatLine formats one assignment line as `<project>: <id> <from> -> <to> (<reason>)`.
func FormatLine(a Assignment) string {
	from := a.From
	if from == "" {
		from = query.TributaryUnsorted
	}
	return fmt.Sprintf("%s: %s %s -> %s (%s)", a.Project, a.ID, from, a.To, a.Reason)
}

// FormatSummary formats the closing preview or apply summary line for plan p.
func FormatSummary(p Plan, applied bool) string {
	if len(p.Assignments) == 0 {
		return "rebalance-tributaries: nothing to rebalance"
	}
	if applied {
		return fmt.Sprintf("rebalance-tributaries: %d applied (%d skipped)", len(p.Assignments), p.Skipped)
	}
	return fmt.Sprintf("rebalance-tributaries: %d proposed (%d skipped); re-run with --apply in a worktree to write", len(p.Assignments), p.Skipped)
}
