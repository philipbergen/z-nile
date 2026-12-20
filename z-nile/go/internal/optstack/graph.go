// Package optstack implements pure optimistic tributary stacking, hold derivation, and cascade restack planning.
package optstack

import (
	"fmt"
	"sort"
	"strings"
)

// Node describes one raft's identity, placement, stacking link, and health in the stack graph.
type Node struct {
	ID            string
	Tributary     string
	Where         string // "active", "backlog", or "done"
	On            string
	Optimistic    bool
	AllFinished   bool
	HasOpenRework bool
	Issues        []string
}

// TipResult summarizes the unique or forked active unmerged tip of a tributary.
type TipResult struct {
	Tip       string
	Ambiguous []string
	Reason    string
}

// IsImplicitTributary reports whether tributary is empty or one of the implicit buckets.
func IsImplicitTributary(tributary string) bool {
	t := strings.TrimSpace(tributary)
	return t == "" || t == "unsorted" || t == "earlier-work"
}

func indexNodes(nodes []Node) map[string]Node {
	byID := make(map[string]Node, len(nodes))
	for _, n := range nodes {
		if n.ID != "" {
			byID[n.ID] = n
		}
	}
	return byID
}

// Ancestors returns the active On: ancestors of id nearest-first, cycle-safe, stopping at missing or done bases.
func Ancestors(nodes []Node, id string) []string {
	byID := indexNodes(nodes)
	cur, ok := byID[id]
	if !ok {
		return nil
	}
	seen := map[string]bool{id: true}
	var out []string
	for cur.On != "" {
		if seen[cur.On] {
			break
		}
		seen[cur.On] = true
		parent, exists := byID[cur.On]
		if !exists || parent.Where == "done" {
			break
		}
		out = append(out, parent.ID)
		cur = parent
	}
	return out
}

// AncestorIssues returns the union of member issue IDs across id and all its non-done On: ancestors.
func AncestorIssues(nodes []Node, id string) map[string]bool {
	byID := indexNodes(nodes)
	out := map[string]bool{}
	if self, ok := byID[id]; ok {
		for _, iss := range self.Issues {
			out[iss] = true
		}
	}
	for _, aid := range Ancestors(nodes, id) {
		if anc, ok := byID[aid]; ok {
			for _, iss := range anc.Issues {
				out[iss] = true
			}
		}
	}
	return out
}

// TransitiveDependents returns every active raft stacked directly or transitively On: rootID in bottom-up (depth, ID) order.
func TransitiveDependents(nodes []Node, rootID string) []string {
	children := map[string][]string{}
	for _, n := range nodes {
		if n.Where == "active" && n.On != "" {
			children[n.On] = append(children[n.On], n.ID)
		}
	}
	for parent := range children {
		sort.Strings(children[parent])
	}
	seen := map[string]bool{rootID: true}
	type item struct {
		id    string
		depth int
	}
	queue := []item{{id: rootID, depth: 0}}
	var found []item
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, cid := range children[cur.id] {
			if seen[cid] {
				continue
			}
			seen[cid] = true
			it := item{id: cid, depth: cur.depth + 1}
			found = append(found, it)
			queue = append(queue, it)
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].depth != found[j].depth {
			return found[i].depth < found[j].depth
		}
		return found[i].id < found[j].id
	})
	out := make([]string, len(found))
	for i, it := range found {
		out[i] = it.id
	}
	return out
}

// TributaryTip returns the unique active unmerged tip of tributary, or ambiguity if multiple tips exist.
func TributaryTip(nodes []Node, tributary string) TipResult {
	trib := strings.TrimSpace(tributary)
	if IsImplicitTributary(trib) {
		return TipResult{Reason: fmt.Sprintf("tributary %q is implicit; optimistic stacking requires an explicit tributary", tributary)}
	}
	inTrib := map[string]bool{}
	var active []string
	for _, n := range nodes {
		if n.Where == "active" && strings.TrimSpace(n.Tributary) == trib {
			inTrib[n.ID] = true
			active = append(active, n.ID)
		}
	}
	if len(active) == 0 {
		return TipResult{}
	}
	hasChild := map[string]bool{}
	for _, n := range nodes {
		if n.Where == "active" && strings.TrimSpace(n.Tributary) == trib && n.On != "" && inTrib[n.On] {
			hasChild[n.On] = true
		}
	}
	var tips []string
	for _, id := range active {
		if !hasChild[id] {
			tips = append(tips, id)
		}
	}
	sort.Strings(tips)
	if len(tips) == 1 {
		return TipResult{Tip: tips[0]}
	}
	return TipResult{
		Ambiguous: tips,
		Reason:    fmt.Sprintf("tributary %s is forked with %d active tips (%s)", trib, len(tips), strings.Join(tips, ", ")),
	}
}

// CanStackOptimistic validates whether candidateID may be stacked optimistically On: baseID.
func CanStackOptimistic(nodes []Node, candidateID, candidateTrib string, candidateDeps []string, doneIssues map[string]bool, baseID string, holds map[string]Hold) error {
	trib := strings.TrimSpace(candidateTrib)
	if IsImplicitTributary(trib) {
		return fmt.Errorf("%s cannot stack optimistically on %s: tributary %q is implicit (set an explicit tributary)", candidateID, baseID, candidateTrib)
	}
	byID := indexNodes(nodes)
	base, ok := byID[baseID]
	if !ok || base.Where != "active" {
		return fmt.Errorf("%s cannot stack optimistically on %s: base raft %s is not active", candidateID, baseID, baseID)
	}
	baseTrib := strings.TrimSpace(base.Tributary)
	if IsImplicitTributary(baseTrib) {
		return fmt.Errorf("%s cannot stack optimistically on %s: base raft %s has implicit tributary %q", candidateID, baseID, baseID, base.Tributary)
	}
	if baseTrib != trib {
		return fmt.Errorf("%s cannot stack optimistically on %s: tributary mismatch (%s is %q, %s is %q)", candidateID, baseID, candidateID, trib, baseID, baseTrib)
	}
	if !base.AllFinished {
		return fmt.Errorf("%s cannot stack optimistically on %s: base raft %s is not finished yet", candidateID, baseID, baseID)
	}
	tip := TributaryTip(nodes, trib)
	if len(tip.Ambiguous) > 0 {
		return fmt.Errorf("%s cannot stack optimistically on %s: %s", candidateID, baseID, tip.Reason)
	}
	if tip.Tip != baseID {
		return fmt.Errorf("%s cannot stack optimistically on %s: %s is not the tip of tributary %s (current tip is %s)", candidateID, baseID, baseID, trib, tip.Tip)
	}
	// Check base and its non-done On: ancestors for holds or open rework.
	chain := append([]string{baseID}, Ancestors(nodes, baseID)...)
	for _, aid := range chain {
		if h, held := holds[aid]; held {
			return fmt.Errorf("%s cannot stack optimistically on %s: ancestor %s is held (%s)", candidateID, baseID, aid, FormatHold(h))
		}
		if an, exists := byID[aid]; exists && an.HasOpenRework {
			return fmt.Errorf("%s cannot stack optimistically on %s: ancestor %s has open rework", candidateID, baseID, aid)
		}
	}
	// Check external depends_on are either done, own members, or delivered by base's ancestor stack.
	allowed := AncestorIssues(nodes, baseID)
	if self, exists := byID[candidateID]; exists {
		for _, iss := range self.Issues {
			allowed[iss] = true
		}
	}
	var unmet []string
	seenUnmet := map[string]bool{}
	for _, dep := range candidateDeps {
		if dep == "" || doneIssues[dep] || allowed[dep] || seenUnmet[dep] {
			continue
		}
		seenUnmet[dep] = true
		unmet = append(unmet, dep)
	}
	if len(unmet) > 0 {
		sort.Strings(unmet)
		return fmt.Errorf("%s cannot stack optimistically on %s: unmet depends_on outside stack (%s)", candidateID, baseID, strings.Join(unmet, ", "))
	}
	return nil
}
