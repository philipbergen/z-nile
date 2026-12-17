package board

import (
	"slices"
	"strings"
)

// DepUnit is one open unit and the open units it waits on (done ones are left out by whoever makes it).
type DepUnit struct {
	ID      string
	WaitsOn []string
}

// RaftNode is a raft as DepUnits reads it: its members' dependencies and, in After, rafts it waits on whatever its tickets say.
type RaftNode struct {
	ID        string
	Done      bool
	Issues    []string
	DependsOn []string
	After     []string
}

// IssueNode is an issue as DepUnits reads it; Raft is "" when it names none.
type IssueNode struct {
	ID        string
	Raft      string
	Done      bool
	DependsOn []string
}

func sortedSet(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// knownDeps returns each unit's dependencies that are units themselves, each once.
func knownDeps(units []DepUnit) map[string][]string {
	ids := make(map[string]bool, len(units))
	for _, u := range units {
		ids[u.ID] = true
	}
	out := make(map[string][]string, len(units))
	for _, u := range units {
		deps := out[u.ID]
		for _, w := range u.WaitsOn {
			if ids[w] && !slices.Contains(deps, w) {
				deps = append(deps, w)
			}
		}
		out[u.ID] = deps
	}
	return out
}

// reach returns every id reachable from start over edges (start itself only when an edge path returns to it).
func reach(start string, edges map[string][]string) map[string]bool {
	seen := make(map[string]bool)
	todo := []string{start}
	for len(todo) > 0 {
		id := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, n := range edges[id] {
			if !seen[n] {
				seen[n] = true
				todo = append(todo, n)
			}
		}
	}
	return seen
}

// DepBands returns each unit's band: 0 when it waits on nothing, else one more than the highest band it waits on. Units on or behind
// a dependency cycle get one past the highest acyclic band; the second result lists the ids that sit on a cycle, sorted.
func DepBands(units []DepUnit) (map[string]int, []string) {
	deps := knownDeps(units)
	band := make(map[string]int, len(units))
	highest := 0
	for progressed := true; progressed; {
		progressed = false
		for _, u := range units {
			if _, ok := band[u.ID]; ok {
				continue
			}
			top, ready := -1, true
			for _, d := range deps[u.ID] {
				b, ok := band[d]
				if !ok {
					ready = false
					break
				}
				top = max(top, b)
			}
			if ready {
				band[u.ID] = top + 1
				highest = max(highest, top+1)
				progressed = true
			}
		}
	}
	cyclic := []string{}
	for _, u := range units {
		if _, ok := band[u.ID]; !ok {
			band[u.ID] = highest + 1
			if reach(u.ID, deps)[u.ID] {
				cyclic = append(cyclic, u.ID)
			}
		}
	}
	slices.Sort(cyclic)
	return band, cyclic
}

// DepUnblocks returns, for each unit, how many distinct units sit downstream of it, itself not counted.
func DepUnblocks(units []DepUnit) map[string]int {
	dependents := make(map[string][]string, len(units))
	for id, list := range knownDeps(units) {
		for _, d := range list {
			dependents[d] = append(dependents[d], id)
		}
	}
	out := make(map[string]int, len(units))
	for _, u := range units {
		seen := reach(u.ID, dependents)
		delete(seen, u.ID)
		out[u.ID] = len(seen)
	}
	return out
}

// DepOrder returns ids by unblocks count, highest first, ties by id; a missing count is 0.
func DepOrder(ids []string, unblocks map[string]int) []string {
	out := slices.Clone(ids)
	slices.SortFunc(out, func(a, b string) int {
		if x, y := unblocks[a], unblocks[b]; x != y {
			return y - x
		}
		return strings.Compare(a, b)
	})
	return out
}

// DepUnits returns the open rafts in the order given, then the open issues in no raft in theirs, each with the sorted units it waits
// on: the open raft of each dependency, or the dependency itself when it is in no raft. A dependency that is not among issues has
// landed.
func DepUnits(rafts []RaftNode, issues []IssueNode) []DepUnit {
	raftByID := make(map[string]RaftNode, len(rafts))
	ownerOf := make(map[string]string)
	for _, r := range rafts {
		raftByID[r.ID] = r
		for _, m := range r.Issues {
			ownerOf[m] = r.ID
		}
	}
	issueByID := make(map[string]IssueNode, len(issues))
	for _, i := range issues {
		issueByID[i.ID] = i
	}
	raftOf := func(i IssueNode) (RaftNode, bool) {
		id := i.Raft
		if id == "" {
			id = ownerOf[i.ID]
		}
		r, ok := raftByID[id]
		return r, ok
	}
	// waits adds what a dependency of the unit self is waited on as
	waits := func(set map[string]bool, self string, deps []string) {
		for _, dep := range deps {
			target, ok := issueByID[dep]
			if !ok {
				continue
			}
			if owner, ok := raftOf(target); ok {
				if owner.ID != self && !owner.Done {
					set[owner.ID] = true
				}
			} else if !target.Done {
				set[target.ID] = true
			}
		}
	}
	units := []DepUnit{}
	for _, r := range rafts {
		if r.Done {
			continue
		}
		set := make(map[string]bool)
		waits(set, r.ID, r.DependsOn)
		for _, id := range r.After {
			if other, ok := raftByID[id]; ok && other.ID != r.ID && !other.Done {
				set[other.ID] = true
			}
		}
		units = append(units, DepUnit{ID: r.ID, WaitsOn: sortedSet(set)})
	}
	for _, i := range issues {
		if _, ok := raftOf(i); ok || i.Done {
			continue
		}
		set := make(map[string]bool)
		// a done dependency is over for an issue in no raft even while its raft is still open
		open := slices.DeleteFunc(slices.Clone(i.DependsOn), func(dep string) bool { return dep == i.ID || issueByID[dep].Done })
		waits(set, i.ID, open)
		units = append(units, DepUnit{ID: i.ID, WaitsOn: sortedSet(set)})
	}
	return units
}

// DepClosure returns start and every unit it waits on, directly or not, sorted; nothing when start is no unit.
func DepClosure(units []DepUnit, start string) []string {
	deps := knownDeps(units)
	if _, ok := deps[start]; !ok {
		return []string{}
	}
	seen := reach(start, deps)
	seen[start] = true
	return sortedSet(seen)
}
