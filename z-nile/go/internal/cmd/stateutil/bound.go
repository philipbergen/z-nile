package stateutil

import (
	"slices"

	"znile/internal/store"
)

// ExpandBound returns ids expanded transitively with any backlog issue carrying with: naming a member (or vice versa).
func ExpandBound(tracker *store.Tracker, ids []string) ([]string, error) {
	all, err := tracker.All(store.KindIssue)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]store.Item, len(all))
	children := make(map[string][]string)
	parentOf := make(map[string]string)
	for _, it := range all {
		if it.State != store.StateBacklog {
			continue
		}
		byID[it.ID] = it
		fm, ferr := tracker.ReadFront(it.Doc)
		if ferr != nil {
			continue
		}
		if w, ok := fm.Get("with"); ok && w != "" {
			parentOf[it.ID] = w
			children[w] = append(children[w], it.ID)
		}
	}
	seen := make(map[string]bool, len(ids))
	out := make([]string, 0, len(ids))
	queue := make([]string, 0, len(ids))
	add := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
		queue = append(queue, id)
	}
	for _, id := range ids {
		add(id)
	}
	baseLen := len(out)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range children[cur] {
			add(ch)
		}
		if p := parentOf[cur]; p != "" {
			if _, ok := byID[p]; ok {
				add(p)
			}
		}
	}
	// Preserve original order prefix, keeping expanded extras deterministic.
	slices.Sort(out[baseLen:])
	return out, nil
}
