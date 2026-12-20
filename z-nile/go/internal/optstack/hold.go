package optstack

import (
	"fmt"

	"znile/internal/statebus"
)

// Hold describes one effective stack hold on an active raft (persisted, derived, or both).
type Hold struct {
	Raft      string
	RootRaft  string
	Cause     string
	Detail    string
	Derived   bool
	Persisted bool
	BaseSHA   string
	UpdatedAt string
	Actor     string
}

// EffectiveHolds combines persisted stack-hold records with fail-closed derived holds from open rework or stopped/missing bases.
func EffectiveHolds(nodes []Node, persisted map[string]statebus.StackHoldRecord) map[string]Hold {
	byID := indexNodes(nodes)
	out := map[string]Hold{}

	// Start with persisted holds for active rafts.
	for id, rec := range persisted {
		n, ok := byID[id]
		if !ok || n.Where != "active" {
			continue
		}
		out[id] = Hold{
			Raft:      rec.Raft,
			RootRaft:  rec.RootRaft,
			Cause:     rec.Cause,
			Detail:    rec.Detail,
			Persisted: true,
			BaseSHA:   rec.BaseSHA,
			UpdatedAt: rec.UpdatedAt,
			Actor:     rec.Actor,
		}
	}

	// Derive fail-closed holds from any non-done On: ancestor with open rework, backlog state, or missing node.
	for _, n := range nodes {
		if n.Where != "active" || n.On == "" {
			continue
		}
		seen := map[string]bool{n.ID: true}
		curOn := n.On
		var derived *Hold
		for curOn != "" {
			if seen[curOn] {
				break
			}
			seen[curOn] = true
			anc, exists := byID[curOn]
			if !exists {
				if derived == nil {
					derived = &Hold{
						Raft:     n.ID,
						RootRaft: curOn,
						Cause:    statebus.HoldCauseStopped,
						Detail:   fmt.Sprintf("base raft %s is missing or stopped", curOn),
						Derived:  true,
					}
				}
				break
			}
			if anc.Where == "done" {
				break
			}
			if anc.HasOpenRework {
				derived = &Hold{
					Raft:     n.ID,
					RootRaft: anc.ID,
					Cause:    statebus.HoldCauseRework,
					Detail:   fmt.Sprintf("base raft %s has open rework", anc.ID),
					Derived:  true,
				}
				break
			}
			if anc.Where == "backlog" {
				if derived == nil {
					derived = &Hold{
						Raft:     n.ID,
						RootRaft: anc.ID,
						Cause:    statebus.HoldCauseStopped,
						Detail:   fmt.Sprintf("base raft %s was stopped back to backlog", anc.ID),
						Derived:  true,
					}
				}
			}
			curOn = anc.On
		}
		if derived != nil {
			if prev, exists := out[n.ID]; exists {
				prev.Derived = true
				if prev.Cause == statebus.HoldCauseStopped && derived.Cause == statebus.HoldCauseRework {
					prev.Cause = derived.Cause
					prev.RootRaft = derived.RootRaft
					prev.Detail = derived.Detail
				}
				out[n.ID] = prev
			} else {
				out[n.ID] = *derived
			}
		}
	}

	// Propagate any active hold down to all transitive active descendants until fixed point.
	for changed := true; changed; {
		changed = false
		for _, n := range nodes {
			if n.Where != "active" || n.On == "" {
				continue
			}
			if _, already := out[n.ID]; already {
				continue
			}
			if parentHold, parentHeld := out[n.On]; parentHeld {
				out[n.ID] = Hold{
					Raft:      n.ID,
					RootRaft:  parentHold.RootRaft,
					Cause:     parentHold.Cause,
					Detail:    fmt.Sprintf("stacked on held raft %s (%s)", n.On, parentHold.Detail),
					Derived:   true,
					BaseSHA:   parentHold.BaseSHA,
					UpdatedAt: parentHold.UpdatedAt,
					Actor:     parentHold.Actor,
				}
				changed = true
			}
		}
	}
	return out
}

// FormatHold returns the canonical one-line description and recovery command for a stack hold.
func FormatHold(h Hold) string {
	return fmt.Sprintf("%s held on %s (%s: %s) — run ./zn stack resolve %s --action continue|restack|drop",
		h.Raft, h.RootRaft, h.Cause, h.Detail, h.Raft)
}

// ValidateResolveAction validates a human stack-resolve action against the current stack health.
func ValidateResolveAction(action, raftID string, nodes []Node, holds map[string]Hold) error {
	switch action {
	case "continue", "restack", "drop":
	default:
		return fmt.Errorf("invalid stack resolve action %q for %s (expected continue, restack, or drop)", action, raftID)
	}
	byID := indexNodes(nodes)
	n, ok := byID[raftID]
	if !ok || n.Where != "active" {
		return fmt.Errorf("raft %s is not active; cannot resolve stack hold", raftID)
	}
	if action == "drop" {
		return nil
	}
	// Both continue and restack refuse when any non-done On: ancestor has open rework, is stopped, or is missing.
	seen := map[string]bool{raftID: true}
	curOn := n.On
	for curOn != "" {
		if seen[curOn] {
			break
		}
		seen[curOn] = true
		anc, exists := byID[curOn]
		if !exists {
			return fmt.Errorf("cannot %s %s: ancestor %s is missing or stopped (use --action drop or restore %s)", action, raftID, curOn, curOn)
		}
		if anc.Where == "done" {
			break
		}
		if anc.HasOpenRework {
			return fmt.Errorf("cannot %s %s: ancestor %s still has open rework (finish rework on %s first, or use --action drop)", action, raftID, anc.ID, anc.ID)
		}
		if anc.Where == "backlog" {
			return fmt.Errorf("cannot %s %s: ancestor %s is stopped in backlog (ready %s first, or use --action drop)", action, raftID, anc.ID, anc.ID)
		}
		if action == "continue" {
			if h, held := holds[anc.ID]; held {
				return fmt.Errorf("cannot continue %s: ancestor %s is still held (%s: %s); resolve %s first or use --action drop", raftID, anc.ID, h.Cause, h.Detail, anc.ID)
			}
		}
		curOn = anc.On
	}
	return nil
}
