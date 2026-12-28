// Package added holds pure rules for ordering, waiting, validation, and blocker selection of added raft members.
package added

import (
	"fmt"
	"sort"
)

// Fact holds the ordering and approval facts for one raft member.
type Fact struct {
	ID       string
	Landed   bool
	Waits    string
	Before   string
	Approved bool
}

// IsWaiting reports whether fact waits for approval (waits: approval, not approved, not landed).
func IsWaiting(fact Fact) bool {
	return fact.Waits == "approval" && !fact.Approved && !fact.Landed
}

// Problem returns "" or a rule-naming refusal for unknown waits: or invalid/self/cyclic before: (landed items ignored).
func Problem(fact Fact, facts []Fact) string {
	if fact.Landed {
		return ""
	}
	if fact.Waits != "" && fact.Waits != "approval" {
		return fmt.Sprintf("%s: waits is %q: only approval is allowed", fact.ID, fact.Waits)
	}
	if fact.Before == "" {
		return ""
	}
	if fact.Before == fact.ID {
		return fmt.Sprintf("%s: before cannot name itself (%s)", fact.ID, fact.Before)
	}
	byID := make(map[string]Fact, len(facts))
	for _, f := range facts {
		byID[f.ID] = f
	}
	target, ok := byID[fact.Before]
	if !ok {
		return fmt.Sprintf("%s: before %s is not a member of the raft", fact.ID, fact.Before)
	}
	if target.Landed {
		return fmt.Sprintf("%s: before %s is already landed", fact.ID, fact.Before)
	}
	seen := map[string]bool{fact.ID: true}
	cur := fact.Before
	for cur != "" {
		if seen[cur] {
			return fmt.Sprintf("%s: cyclic before: chain involving %s", fact.ID, cur)
		}
		seen[cur] = true
		next, exists := byID[cur]
		if !exists || next.Landed {
			break
		}
		cur = next.Before
	}
	return ""
}

// Place inserts waiting/added members before their Before target (which may be another added issue) or last, lowest ID first.
func Place(base []string, facts []Fact) []string {
	inBase := make(map[string]bool, len(base))
	for _, id := range base {
		inBase[id] = true
	}
	addedIDs := make([]string, 0)
	byID := make(map[string]Fact, len(facts))
	for _, f := range facts {
		byID[f.ID] = f
		if !inBase[f.ID] && (f.Waits != "" || f.Before != "") {
			addedIDs = append(addedIDs, f.ID)
		}
	}
	if len(addedIDs) == 0 {
		out := make([]string, len(base))
		copy(out, base)
		return out
	}
	sort.Strings(addedIDs)
	isAdded := make(map[string]bool, len(addedIDs))
	for _, id := range addedIDs {
		isAdded[id] = true
	}
	children := make(map[string][]string)
	tail := make([]string, 0)
	for _, id := range addedIDs {
		before := byID[id].Before
		if before != "" && (inBase[before] || isAdded[before]) && before != id {
			children[before] = append(children[before], id)
		} else {
			tail = append(tail, id)
		}
	}
	out := make([]string, 0, len(base)+len(addedIDs))
	emitted := make(map[string]bool, len(base)+len(addedIDs))
	visiting := make(map[string]bool, len(base)+len(addedIDs))
	var emit func(id string)
	emit = func(id string) {
		if emitted[id] || visiting[id] {
			return
		}
		visiting[id] = true
		for _, child := range children[id] {
			emit(child)
		}
		delete(visiting, id)
		emitted[id] = true
		out = append(out, id)
	}
	for _, id := range base {
		emit(id)
	}
	for _, id := range tail {
		emit(id)
	}
	for _, id := range addedIDs {
		emit(id)
	}
	return out
}

// Blocker returns the first waiting member in order and the last member before it ("" if none below it is unlanded).
func Blocker(order []string, facts []Fact) (blocker, below string) {
	byID := make(map[string]Fact, len(facts))
	for _, f := range facts {
		byID[f.ID] = f
	}
	for i, id := range order {
		if !IsWaiting(byID[id]) {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if !byID[order[j]].Landed {
				return id, order[j]
			}
		}
		return id, ""
	}
	return "", ""
}
