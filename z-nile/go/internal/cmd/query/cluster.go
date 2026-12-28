package query

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"znile/internal/store"
	"znile/internal/trackerfmt"
)

// ClusterIssue holds the facts for one issue used by concept-coupled clustering.
type ClusterIssue struct {
	ID          string
	Root        string
	Project     string
	Type        string
	Status      string
	DesignReady bool
	Raft        string
	Solo        bool
	Deps        []string
	Tributary   string
	Cohort      string
	With        string
	Touched     []string
	ReworkOpen  bool
	GroupedBy   string
	ReadyWhy    string
	DraftBlock  string
	BudgetWhy   string
	Mine        bool
}

// ClusterRaft holds the facts for one raft considered as a fold target.
type ClusterRaft struct {
	ID      string
	Root    string
	Type    string
	Status  string
	Single  bool
	Members []string
}

// CoupledGroup describes one compatible concept-coupled subgroup of eligible backlog issues.
type CoupledGroup struct {
	Members    []string
	Type       string
	FoldRaftID string
	Reason     string
	BlockedBy  []string
}

// RaftProposal describes one proposed raft-plan command (`new-raft` or `fold`).
type RaftProposal struct {
	Action  string
	RaftID  string
	Type    string
	Slug    string
	Project string
	Members []string
	Reason  string
}

// RaftSkip describes one prepared raftless issue skipped by raft-plan.
type RaftSkip struct {
	ID     string
	Reason string
}

// RaftPlan holds the deterministic proposals and skip lines produced by PlanCoupledRafts.
type RaftPlan struct {
	Proposals []RaftProposal
	Skips     []RaftSkip
}

var cohortSlugRe = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ValidCohort reports whether s is empty or a valid lowercase hyphenated cohort slug.
func ValidCohort(s string) bool {
	if s == "" {
		return true
	}
	return cohortSlugRe.MatchString(s)
}

func isEligibleClusterIssue(it ClusterIssue, hasWithChild ...bool) bool {
	if it.Raft != "" {
		return false
	}
	if it.Solo && it.With == "" && !(len(hasWithChild) > 0 && hasWithChild[0]) {
		return false
	}
	return it.Status == "new" || it.Status == "preparing" || it.Status == "prepared"
}

func isImplicitTributary(t string) bool {
	return t == "" || t == "unsorted" || t == "earlier-work"
}

func hasTouchedOverlap(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, x := range a {
		for _, y := range b {
			if PathOverlaps(x, y) {
				return true
			}
		}
	}
	return false
}

// coupledPairReason returns the coupling reason between two issues in the same tracker root
// without checking eligibility (used for fold-target matching against already-rafted members).
func coupledPairReason(a, b ClusterIssue) string {
	if a.ID == b.ID || a.Root != b.Root {
		return ""
	}
	if a.With != "" && a.With == b.ID {
		return "with:" + b.ID
	}
	if b.With != "" && b.With == a.ID {
		return "with:" + a.ID
	}
	// A solo: true parent enters clustering only for its with: chain, never coupling to unrelated issues.
	if a.Solo || b.Solo {
		return ""
	}
	if strings.HasPrefix(a.Cohort, "salvage-") || strings.HasPrefix(b.Cohort, "salvage-") {
		if a.Cohort != "" && a.Cohort == b.Cohort {
			return "cohort:" + a.Cohort
		}
		return ""
	}
	if slices.Contains(a.Deps, b.ID) || slices.Contains(b.Deps, a.ID) {
		return "depends_on"
	}
	if a.Cohort != "" && a.Cohort == b.Cohort {
		return "cohort:" + a.Cohort
	}
	if !isImplicitTributary(a.Tributary) && a.Tributary == b.Tributary && hasTouchedOverlap(a.Touched, b.Touched) {
		return "tributary:" + a.Tributary + "+overlap"
	}
	return ""
}

// CoupledReason returns the direct coupling reason between two eligible open backlog issues, or "".
func CoupledReason(a, b ClusterIssue) string {
	aHasChild := b.With == a.ID
	bHasChild := a.With == b.ID
	if !isEligibleClusterIssue(a, aHasChild) || !isEligibleClusterIssue(b, bHasChild) {
		return ""
	}
	return coupledPairReason(a, b)
}

// DominantRaftType returns the dominant raft type across issues ("feature" > "defect" > "chore").
func DominantRaftType(issues []ClusterIssue) string {
	hasDefect := false
	for _, it := range issues {
		if it.Type == "feature" {
			return "feature"
		}
		if it.Type == "defect" {
			hasDefect = true
		}
	}
	if hasDefect {
		return "defect"
	}
	return "chore"
}

// OrderClusterMembers orders members topologically by intra-group depends_on, breaking ties by ascending ID.
// Cycles fall back deterministically to ascending ID.
func OrderClusterMembers(members []ClusterIssue) []string {
	if len(members) == 0 {
		return nil
	}
	byID := make(map[string]ClusterIssue, len(members))
	ids := make([]string, 0, len(members))
	for _, m := range members {
		byID[m.ID] = m
		ids = append(ids, m.ID)
	}
	sort.Strings(ids)
	inDeg := make(map[string]int, len(ids))
	adj := make(map[string][]string, len(ids))
	for _, id := range ids {
		inDeg[id] = 0
	}
	for _, id := range ids {
		seen := make(map[string]bool)
		for _, dep := range byID[id].Deps {
			if _, ok := byID[dep]; !ok || dep == id || seen[dep] {
				continue
			}
			seen[dep] = true
			adj[dep] = append(adj[dep], id)
			inDeg[id]++
		}
	}
	for _, id := range ids {
		sort.Strings(adj[id])
	}
	out := make([]string, 0, len(ids))
	remaining := make(map[string]bool, len(ids))
	for _, id := range ids {
		remaining[id] = true
	}
	for len(out) < len(ids) {
		picked := ""
		for _, id := range ids {
			if remaining[id] && inDeg[id] == 0 {
				picked = id
				break
			}
		}
		if picked == "" {
			// Cycle fallback: append remaining IDs in ascending order.
			for _, id := range ids {
				if remaining[id] {
					out = append(out, id)
				}
			}
			break
		}
		delete(remaining, picked)
		out = append(out, picked)
		for _, next := range adj[picked] {
			inDeg[next]--
		}
	}
	return out
}

func firstGroupReason(members []ClusterIssue) string {
	order := map[string]int{"depends_on": 0}
	best := ""
	bestRank := 99
	for i := 0; i < len(members); i++ {
		for j := i + 1; j < len(members); j++ {
			r := coupledPairReason(members[i], members[j])
			if r == "" {
				continue
			}
			rank := 2
			if r == "depends_on" {
				rank = order[r]
			} else if strings.HasPrefix(r, "cohort:") {
				rank = 1
			}
			if rank < bestRank || (rank == bestRank && r < best) {
				bestRank = rank
				best = r
			}
		}
	}
	return best
}

// PartitionCoupledGroups partitions eligible open backlog issues into compatible concept-coupled groups.
func PartitionCoupledGroups(issues []ClusterIssue, rafts []ClusterRaft) []CoupledGroup {
	byID := make(map[string]ClusterIssue, len(issues))
	hasWithChild := make(map[string]bool)
	for _, it := range issues {
		byID[it.ID] = it
		if it.With != "" && it.Raft == "" && (it.Status == "new" || it.Status == "preparing" || it.Status == "prepared") {
			hasWithChild[it.With] = true
		}
	}
	eligible := make([]ClusterIssue, 0, len(issues))
	for _, it := range issues {
		if isEligibleClusterIssue(it, hasWithChild[it.ID]) {
			eligible = append(eligible, it)
		}
	}
	sort.Slice(eligible, func(i, j int) bool { return eligible[i].ID < eligible[j].ID })

	// Build adjacency over eligible open backlog issues.
	adj := make(map[string][]string, len(eligible))
	for i := 0; i < len(eligible); i++ {
		for j := i + 1; j < len(eligible); j++ {
			if coupledPairReason(eligible[i], eligible[j]) != "" {
				a, b := eligible[i].ID, eligible[j].ID
				adj[a] = append(adj[a], b)
				adj[b] = append(adj[b], a)
			}
		}
	}
	for id := range adj {
		sort.Strings(adj[id])
	}

	// Connected components.
	visited := make(map[string]bool, len(eligible))
	var components [][]ClusterIssue
	for _, it := range eligible {
		if visited[it.ID] {
			continue
		}
		var comp []ClusterIssue
		queue := []string{it.ID}
		visited[it.ID] = true
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			comp = append(comp, byID[cur])
			for _, nb := range adj[cur] {
				if !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		sort.Slice(comp, func(i, j int) bool { return comp[i].ID < comp[j].ID })
		components = append(components, comp)
	}

	// Split any component containing both feature and defect issues deterministically.
	var subgroups [][]ClusterIssue
	for _, comp := range components {
		hasFeat, hasDef := false, false
		for _, m := range comp {
			if m.Type == "feature" {
				hasFeat = true
			} else if m.Type == "defect" {
				hasDef = true
			}
		}
		if !hasFeat || !hasDef {
			subgroups = append(subgroups, comp)
			continue
		}
		inComp := make(map[string]ClusterIssue, len(comp))
		for _, m := range comp {
			inComp[m.ID] = m
		}
		// Keep with:-bound clusters indivisible across feature/defect splitting (AC12).
		withAdj := make(map[string][]string, len(comp))
		for _, m := range comp {
			if m.With != "" {
				if _, ok := inComp[m.With]; ok {
					withAdj[m.ID] = append(withAdj[m.ID], m.With)
					withAdj[m.With] = append(withAdj[m.With], m.ID)
				}
			}
		}
		var featGroup, defGroup []ClusterIssue
		blockSeen := make(map[string]bool, len(comp))
		for _, m := range comp {
			if blockSeen[m.ID] {
				continue
			}
			var block []ClusterIssue
			bq := []string{m.ID}
			blockSeen[m.ID] = true
			for len(bq) > 0 {
				cur := bq[0]
				bq = bq[1:]
				block = append(block, inComp[cur])
				for _, nb := range withAdj[cur] {
					if !blockSeen[nb] {
						blockSeen[nb] = true
						bq = append(bq, nb)
					}
				}
			}
			blockHasFeat, blockHasDef := false, false
			for _, bm := range block {
				if bm.Type == "feature" {
					blockHasFeat = true
				} else if bm.Type == "defect" {
					blockHasDef = true
				}
			}
			if blockHasFeat {
				featGroup = append(featGroup, block...)
				continue
			}
			if blockHasDef {
				defGroup = append(defGroup, block...)
				continue
			}
			// Chore-only block: assign to direct depends_on non-chore neighbor (lowest ID on tie).
			depTarget := ""
			depID := ""
			for _, bm := range block {
				for _, dep := range bm.Deps {
					if nb, ok := inComp[dep]; ok && (nb.Type == "feature" || nb.Type == "defect") {
						if depID == "" || nb.ID < depID {
							depID = nb.ID
							depTarget = nb.Type
						}
					}
				}
			}
			if depTarget == "" {
				for _, bm := range block {
					for _, nb := range comp {
						if (nb.Type == "feature" || nb.Type == "defect") && slices.Contains(nb.Deps, bm.ID) {
							if depID == "" || nb.ID < depID {
								depID = nb.ID
								depTarget = nb.Type
							}
						}
					}
				}
			}
			if depTarget == "" {
				for _, bm := range block {
					for _, nbID := range adj[bm.ID] {
						if nb, ok := inComp[nbID]; ok && (nb.Type == "feature" || nb.Type == "defect") {
							if depID == "" || nb.ID < depID {
								depID = nb.ID
								depTarget = nb.Type
							}
						}
					}
				}
			}
			if depTarget == "defect" {
				defGroup = append(defGroup, block...)
			} else {
				// feature wins ties and chore-only chains.
				featGroup = append(featGroup, block...)
			}
		}
		if len(featGroup) > 0 {
			subgroups = append(subgroups, connectedSubgroups(featGroup, adj)...)
		}
		if len(defGroup) > 0 {
			subgroups = append(subgroups, connectedSubgroups(defGroup, adj)...)
		}
	}

	// Sort open non-single prepared backlog rafts by ID for deterministic lowest-ID fold matching.
	openRafts := make([]ClusterRaft, 0, len(rafts))
	for _, r := range rafts {
		if r.Status == "prepared" && !r.Single {
			openRafts = append(openRafts, r)
		}
	}
	sort.Slice(openRafts, func(i, j int) bool { return openRafts[i].ID < openRafts[j].ID })

	groups := make([]CoupledGroup, 0, len(subgroups))
	for _, sg := range subgroups {
		if len(sg) == 0 {
			continue
		}
		ordered := OrderClusterMembers(sg)
		var blocked []string
		for _, m := range sg {
			if m.Status != "prepared" || !m.DesignReady || m.ReworkOpen {
				blocked = append(blocked, m.ID)
			}
		}
		sort.Strings(blocked)
		root := sg[0].Root
		foldRaftID := ""
		foldRaftType := ""
		for _, r := range openRafts {
			if r.Root != root {
				continue
			}
			rMembers := make(map[string]bool, len(r.Members))
			for _, mid := range r.Members {
				rMembers[mid] = true
			}
			sgMembers := make(map[string]bool, len(sg))
			for _, m := range sg {
				sgMembers[m.ID] = true
			}
			boundToRaft := func(id string) bool {
				seen := map[string]bool{}
				cur := id
				for cur != "" && !seen[cur] {
					seen[cur] = true
					it, ok := byID[cur]
					if !ok || it.With == "" {
						return false
					}
					if rMembers[it.With] {
						return true
					}
					if !sgMembers[it.With] {
						return false
					}
					cur = it.With
				}
				return false
			}
			compatible := true
			for _, m := range sg {
				if !store.CanRaftContain(r.Type, m.Type) && !boundToRaft(m.ID) {
					compatible = false
					break
				}
			}
			if !compatible {
				continue
			}
			coupled := false
			for _, mid := range r.Members {
				rm, ok := byID[mid]
				if !ok {
					continue
				}
				for _, m := range sg {
					if coupledPairReason(m, rm) != "" {
						coupled = true
						break
					}
				}
				if coupled {
					break
				}
			}
			if coupled {
				foldRaftID = r.ID
				foldRaftType = r.Type
				break
			}
		}
		gType := DominantRaftType(sg)
		if foldRaftID != "" {
			gType = foldRaftType
		}
		groups = append(groups, CoupledGroup{
			Members:    ordered,
			Type:       gType,
			FoldRaftID: foldRaftID,
			Reason:     firstGroupReason(sg),
			BlockedBy:  blocked,
		})
	}
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].Members[0] < groups[j].Members[0]
	})
	return groups
}

// ClosureOf returns the transitive open depends_on and with: closure starting from issue or raft id without crossing tributary+overlap edges.
func ClosureOf(issues []ClusterIssue, rafts []ClusterRaft, id string) map[string]bool {
	byID := make(map[string]ClusterIssue, len(issues))
	withChildren := make(map[string][]string)
	for _, it := range issues {
		byID[it.ID] = it
		if it.With != "" {
			withChildren[it.With] = append(withChildren[it.With], it.ID)
		}
	}
	var start []string
	if store.IsRaftID(id) {
		for _, r := range rafts {
			if r.ID == id {
				start = append(start, r.Members...)
				break
			}
		}
	} else if _, ok := byID[id]; ok {
		start = append(start, id)
	}
	if len(start) == 0 {
		return nil
	}
	closure := make(map[string]bool, len(start))
	queue := make([]string, 0, len(start))
	for _, sid := range start {
		if !closure[sid] {
			closure[sid] = true
			queue = append(queue, sid)
		}
	}
	for len(queue) > 0 {
		curID := queue[0]
		queue = queue[1:]
		cur, ok := byID[curID]
		if !ok || cur.Status == "closed" || cur.Status == "done" {
			continue
		}
		for _, dep := range cur.Deps {
			d, exists := byID[dep]
			if !exists || d.Status == "closed" || d.Status == "done" {
				continue
			}
			if !closure[dep] {
				closure[dep] = true
				queue = append(queue, dep)
			}
		}
		if cur.With != "" {
			if p, exists := byID[cur.With]; exists && p.Status != "closed" && p.Status != "done" && !closure[cur.With] {
				closure[cur.With] = true
				queue = append(queue, cur.With)
			}
		}
		for _, ch := range withChildren[curID] {
			if c, exists := byID[ch]; exists && c.Status != "closed" && c.Status != "done" && !closure[ch] {
				closure[ch] = true
				queue = append(queue, ch)
			}
		}
	}
	return closure
}

// FilterClusterScope filters issues to allowed IDs and drops any raft with a member outside allowed (nil returns inputs unchanged).
func FilterClusterScope(issues []ClusterIssue, rafts []ClusterRaft, allowed map[string]bool) ([]ClusterIssue, []ClusterRaft) {
	if allowed == nil {
		return issues, rafts
	}
	filteredIssues := make([]ClusterIssue, 0, len(issues))
	for _, it := range issues {
		if allowed[it.ID] {
			filteredIssues = append(filteredIssues, it)
		}
	}
	filteredRafts := make([]ClusterRaft, 0, len(rafts))
	for _, r := range rafts {
		if len(r.Members) == 0 {
			continue
		}
		allIn := true
		for _, mid := range r.Members {
			if !allowed[mid] {
				allIn = false
				break
			}
		}
		if allIn {
			filteredRafts = append(filteredRafts, r)
		}
	}
	return filteredIssues, filteredRafts
}

// PlanCoupledRaftsScoped turns issues and rafts into deterministic raft-plan proposals limited to allowed IDs (nil for all).
func PlanCoupledRaftsScoped(issues []ClusterIssue, rafts []ClusterRaft, allowed map[string]bool) RaftPlan {
	return PlanCoupledRaftsScopedWithSlugs(issues, rafts, allowed, nil)
}

// PlanCoupledRaftsScopedWithSlugs turns issues and rafts into deterministic proposals, picking free suffixed slugs against takenRafts.
func PlanCoupledRaftsScopedWithSlugs(issues []ClusterIssue, rafts []ClusterRaft, allowed map[string]bool, takenRafts map[string]bool) RaftPlan {
	taken := make(map[string]bool, len(takenRafts))
	for s, used := range takenRafts {
		if used && s != "" {
			taken[s] = true
		}
	}
	issues, rafts = FilterClusterScope(issues, rafts, allowed)
	byID := make(map[string]ClusterIssue, len(issues))
	for _, it := range issues {
		byID[it.ID] = it
	}
	var plan RaftPlan
	for _, it := range issues {
		if it.Raft == "" && it.Status == "prepared" && it.DesignReady && it.Solo {
			plan.Skips = append(plan.Skips, RaftSkip{
				ID:     it.ID,
				Reason: fmt.Sprintf("skip %s: solo: true: zn ready %s readies it alone", it.ID, it.ID),
			})
		}
	}
	groups := PartitionCoupledGroups(issues, rafts)
	for _, g := range groups {
		if len(g.BlockedBy) > 0 {
			for _, id := range g.Members {
				it := byID[id]
				if it.Raft == "" && it.Status == "prepared" && it.DesignReady && !it.ReworkOpen {
					plan.Skips = append(plan.Skips, RaftSkip{
						ID:     id,
						Reason: fmt.Sprintf("skip %s: coupled with %s (not prepared): design coupled siblings first", id, strings.Join(g.BlockedBy, ", ")),
					})
				}
			}
			continue
		}
		if g.FoldRaftID != "" {
			plan.Proposals = append(plan.Proposals, RaftProposal{
				Action:  "fold",
				RaftID:  g.FoldRaftID,
				Type:    g.Type,
				Project: byID[g.Members[0]].Project,
				Members: g.Members,
				Reason:  g.Reason,
			})
			continue
		}
		if len(g.Members) >= 2 {
			first := g.Members[0]
			slug := trackerfmt.FreeSlug("coupled-"+first, taken)
			taken[slug] = true
			plan.Proposals = append(plan.Proposals, RaftProposal{
				Action:  "new-raft",
				Type:    g.Type,
				Slug:    slug,
				Project: byID[first].Project,
				Members: g.Members,
				Reason:  g.Reason,
			})
			continue
		}
		id := g.Members[0]
		plan.Skips = append(plan.Skips, RaftSkip{
			ID:     id,
			Reason: fmt.Sprintf("skip %s: standalone (no coupled siblings): zn ready %s readies it alone", id, id),
		})
	}
	sort.Slice(plan.Proposals, func(i, j int) bool {
		a, b := plan.Proposals[i], plan.Proposals[j]
		if a.Action != b.Action {
			return a.Action < b.Action
		}
		if a.RaftID != b.RaftID {
			return a.RaftID < b.RaftID
		}
		return a.Members[0] < b.Members[0]
	})
	sort.Slice(plan.Skips, func(i, j int) bool {
		return plan.Skips[i].ID < plan.Skips[j].ID
	})
	return plan
}

// PlanCoupledRafts turns issues and rafts into deterministic raft-plan proposals and skip lines.
func PlanCoupledRafts(issues []ClusterIssue, rafts []ClusterRaft) RaftPlan {
	return PlanCoupledRaftsScoped(issues, rafts, nil)
}

// FormatProposal renders one RaftProposal as a copy-pasteable zn command line.
func FormatProposal(p RaftProposal) string {
	if p.Action == "fold" {
		return fmt.Sprintf("fold %s %s", p.RaftID, strings.Join(p.Members, " "))
	}
	return fmt.Sprintf("new raft %s %s %s --project %s", p.Type, p.Slug, strings.Join(p.Members, " "), p.Project)
}

// connectedSubgroups splits members into connected components using only intra-subgroup edges from adj.
func connectedSubgroups(members []ClusterIssue, adj map[string][]string) [][]ClusterIssue {
	inSub := make(map[string]ClusterIssue, len(members))
	for _, m := range members {
		inSub[m.ID] = m
	}
	visited := make(map[string]bool, len(members))
	var out [][]ClusterIssue
	for _, start := range members {
		if visited[start.ID] {
			continue
		}
		queue := []string{start.ID}
		visited[start.ID] = true
		var comp []ClusterIssue
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			comp = append(comp, inSub[cur])
			for _, nb := range adj[cur] {
				if _, ok := inSub[nb]; ok && !visited[nb] {
					visited[nb] = true
					queue = append(queue, nb)
				}
			}
		}
		out = append(out, comp)
	}
	return out
}

// OpenTributarySiblings returns open backlog issues in root (excluding excludeID) sharing the exact non-implicit tributary, sorted by ID.
func OpenTributarySiblings(tributary, root, excludeID string, issues []ClusterIssue) []ClusterIssue {
	if isImplicitTributary(tributary) {
		return nil
	}
	var out []ClusterIssue
	for _, it := range issues {
		if it.Root != root || it.ID == excludeID || it.Tributary != tributary {
			continue
		}
		if it.Status == "new" || it.Status == "preparing" || it.Status == "prepared" {
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
