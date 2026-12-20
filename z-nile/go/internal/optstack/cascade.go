package optstack

import (
	"znile/internal/statebus"
)

// CascadeStep names one active dependent raft, its direct On: parent, and its 1-based depth below root.
type CascadeStep struct {
	Raft   string
	Parent string
	Depth  int
}

// PlanCascade returns all active transitive dependents of rootID ordered bottom-up by (depth, raftID).
func PlanCascade(nodes []Node, rootID string) []CascadeStep {
	byID := indexNodes(nodes)
	deps := TransitiveDependents(nodes, rootID)
	depths := map[string]int{rootID: 0}
	steps := make([]CascadeStep, 0, len(deps))
	for _, rid := range deps {
		n := byID[rid]
		d := depths[n.On] + 1
		depths[rid] = d
		steps = append(steps, CascadeStep{
			Raft:   rid,
			Parent: n.On,
			Depth:  d,
		})
	}
	return steps
}

func cloneHolds(cur map[string]statebus.StackHoldRecord) map[string]statebus.StackHoldRecord {
	out := make(map[string]statebus.StackHoldRecord, len(cur))
	for k, v := range cur {
		out[k] = v
	}
	return out
}

// ClearOnCascadePass removes passedRaft from cur only if none of its non-done ancestors remain held, reworked, or stopped/missing.
func ClearOnCascadePass(cur map[string]statebus.StackHoldRecord, passedRaft string, nodes []Node) map[string]statebus.StackHoldRecord {
	out := cloneHolds(cur)
	byID := indexNodes(nodes)
	n, ok := byID[passedRaft]
	if ok {
		seen := map[string]bool{passedRaft: true}
		curOn := n.On
		for curOn != "" {
			if seen[curOn] {
				break
			}
			seen[curOn] = true
			if _, held := out[curOn]; held {
				return out
			}
			anc, exists := byID[curOn]
			if !exists {
				return out
			}
			if anc.Where == "done" {
				break
			}
			if anc.Where == "backlog" || anc.HasOpenRework {
				return out
			}
			curOn = anc.On
		}
	}
	delete(out, passedRaft)
	return out
}

// HoldSubtree marks failingRaft and every active transitive dependent stacked above it as held.
func HoldSubtree(cur map[string]statebus.StackHoldRecord, failingRaft, rootRaft, cause, detail, baseSHA, now, actor string, nodes []Node) map[string]statebus.StackHoldRecord {
	out := cloneHolds(cur)
	targets := append([]string{failingRaft}, TransitiveDependents(nodes, failingRaft)...)
	for _, rid := range targets {
		createdAt := now
		if prev, exists := out[rid]; exists && prev.CreatedAt != "" {
			createdAt = prev.CreatedAt
		}
		out[rid] = statebus.StackHoldRecord{
			Version:   1,
			Raft:      rid,
			RootRaft:  rootRaft,
			Cause:     cause,
			Detail:    detail,
			BaseSHA:   baseSHA,
			CreatedAt: createdAt,
			UpdatedAt: now,
			Actor:     actor,
		}
	}
	return out
}
