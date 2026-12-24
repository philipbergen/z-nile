package tributaryplan

import (
	"fmt"
	"slices"
)

// ApplySet validates and returns a new plan order from ids, rejecting invalid syntax and duplicates.
func ApplySet(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	seen := make(map[string]int, len(ids))
	for i, id := range ids {
		pos := i + 1
		if !ValidID(id) {
			return nil, fmt.Errorf("id %q at position %d is not a valid tracker ID ([fdcR]NNNN)", id, pos)
		}
		if prev, dup := seen[id]; dup {
			return nil, fmt.Errorf("order has duplicate id %s at positions %d and %d", id, prev, pos)
		}
		seen[id] = pos
		out = append(out, id)
	}
	return out, nil
}

// ApplyAdd inserts id into current (appending when both before and after are empty), rejecting invalid IDs, duplicates, self-anchors, conflicting flags, and missing anchors.
func ApplyAdd(current []string, id, before, after string) ([]string, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("id %q is not a valid tracker ID ([fdcR]NNNN)", id)
	}
	if before != "" && after != "" {
		return nil, fmt.Errorf("specify at most one of --before or --after")
	}
	if slices.Contains(current, id) {
		return nil, fmt.Errorf("id %s is already in the plan", id)
	}
	anchor := before
	if anchor == "" {
		anchor = after
	}
	if anchor == "" {
		return append(slices.Clone(current), id), nil
	}
	if anchor == id {
		return nil, fmt.Errorf("cannot add %s relative to itself", id)
	}
	idx := slices.Index(current, anchor)
	if idx < 0 {
		return nil, fmt.Errorf("anchor id %s is not in the plan", anchor)
	}
	if after != "" {
		idx++
	}
	out := make([]string, 0, len(current)+1)
	out = append(out, current[:idx]...)
	out = append(out, id)
	out = append(out, current[idx:]...)
	return out, nil
}

// ApplyRemove removes id from current, allowing removal of stale IDs that no longer exist in the tracker.
func ApplyRemove(current []string, id string) ([]string, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("id %q is not a valid tracker ID ([fdcR]NNNN)", id)
	}
	idx := slices.Index(current, id)
	if idx < 0 {
		return nil, fmt.Errorf("id %s is not in the plan", id)
	}
	out := make([]string, 0, len(current)-1)
	out = append(out, current[:idx]...)
	out = append(out, current[idx+1:]...)
	return out, nil
}

// ApplyMove moves id within current according to exactly one of before, after, top, or bottom.
func ApplyMove(current []string, id, before, after string, top, bottom bool) ([]string, error) {
	if !ValidID(id) {
		return nil, fmt.Errorf("id %q is not a valid tracker ID ([fdcR]NNNN)", id)
	}
	flags := 0
	if before != "" {
		flags++
	}
	if after != "" {
		flags++
	}
	if top {
		flags++
	}
	if bottom {
		flags++
	}
	if flags != 1 {
		return nil, fmt.Errorf("move requires exactly one of --before, --after, --top, or --bottom")
	}
	idx := slices.Index(current, id)
	if idx < 0 {
		return nil, fmt.Errorf("id %s is not in the plan", id)
	}
	if before == id || after == id {
		return nil, fmt.Errorf("cannot move %s relative to itself", id)
	}
	without := make([]string, 0, len(current)-1)
	without = append(without, current[:idx]...)
	without = append(without, current[idx+1:]...)
	if top {
		return append([]string{id}, without...), nil
	}
	if bottom {
		return append(without, id), nil
	}
	anchor := before
	if anchor == "" {
		anchor = after
	}
	aidx := slices.Index(without, anchor)
	if aidx < 0 {
		return nil, fmt.Errorf("anchor id %s is not in the plan", anchor)
	}
	if after != "" {
		aidx++
	}
	out := make([]string, 0, len(current))
	out = append(out, without[:aidx]...)
	out = append(out, id)
	out = append(out, without[aidx:]...)
	return out, nil
}
