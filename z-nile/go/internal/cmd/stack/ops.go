package stack

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/rework"
	"znile/internal/cmd/stateutil"
	"znile/internal/optstack"
	"znile/internal/statebus"
	"znile/internal/store"
)

func runStatus(ctx context.Context, e guardutil.Env, tribFilter string) int {
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "stack status", stateutil.EngineErr(err))
	}
	nodes, holds, err := stateutil.ReadEffectiveHoldsWithOpts(ctx, e, tracker, false, false, true)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "stack status", err)
	}
	var active []optstack.Node
	for _, n := range nodes {
		if n.Where != "active" {
			continue
		}
		if tribFilter != "" && strings.TrimSpace(n.Tributary) != tribFilter {
			continue
		}
		active = append(active, n)
	}
	sort.Slice(active, func(i, j int) bool {
		if active[i].Tributary != active[j].Tributary {
			return active[i].Tributary < active[j].Tributary
		}
		return active[i].ID < active[j].ID
	})
	if len(active) == 0 {
		if tribFilter != "" {
			fmt.Fprintf(e.Stdout, "no active rafts in tributary %s\n", tribFilter)
		} else {
			fmt.Fprintln(e.Stdout, "no active rafts")
		}
		return 0
	}
	for _, n := range active {
		trib := n.Tributary
		if trib == "" {
			trib = "unsorted"
		}
		base := "main"
		if n.On != "" {
			base = n.On
		}
		opt := ""
		if n.Optimistic {
			opt = " optimistic"
		}
		fin := "unfinished"
		if n.AllFinished {
			fin = "finished"
		}
		rw := ""
		if n.HasOpenRework {
			rw = " rework-open"
		}
		fmt.Fprintf(e.Stdout, "%s [%s] on=%s%s %s%s\n", n.ID, trib, base, opt, fin, rw)
		if h, held := holds[n.ID]; held {
			fmt.Fprintf(e.Stdout, "  held: %s\n", optstack.FormatHold(h))
		}
	}
	return 0
}

func runResolve(ctx context.Context, e guardutil.Env, raftID, action string) int {
	if !store.IsRaftID(raftID) || action == "" {
		fmt.Fprintln(e.Stderr, "usage: stack resolve <R-id> --action continue|restack|drop")
		return 1
	}
	hint := fmt.Sprintf("run ./zn stack resolve %s --action %s from a human terminal", raftID, action)
	if err := rework.RefuseAgentFor(e, "stack resolve", raftID, hint); err != nil {
		return stateutil.WriteErr(e.Stderr, "stack resolve", err)
	}
	tracker, err := store.OpenTracker(e.RepoRoot)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "stack resolve", stateutil.EngineErr(err))
	}
	nodes, holds, err := stateutil.ReadEffectiveHoldsWithOpts(ctx, e, tracker, true, true, false)
	if err != nil {
		return stateutil.WriteErr(e.Stderr, "stack resolve", err)
	}
	if err := optstack.ValidateResolveAction(action, raftID, nodes, holds); err != nil {
		return stateutil.WriteErr(e.Stderr, "stack resolve", stateutil.CLIFail(err.Error()))
	}
	bus := stateutil.NewBus(e)
	actor := stateutil.StackActor(ctx, e)
	now := time.Now().UTC().Format(time.RFC3339)

	switch action {
	case "continue":
		_, cerr := bus.MutateStackHoldsCAS(ctx, true, func(cur map[string]statebus.StackHoldRecord) (map[string]statebus.StackHoldRecord, string, error) {
			next := make(map[string]statebus.StackHoldRecord, len(cur))
			for k, v := range cur {
				if k != raftID {
					next[k] = v
				}
			}
			return next, fmt.Sprintf("statebus: resolve %s (continue)", raftID), nil
		})
		if cerr != nil {
			return stateutil.WriteErr(e.Stderr, "stack resolve", cerr)
		}
		fmt.Fprintf(e.Stdout, "resolved %s: hold cleared (continue)\n", raftID)
		return 0

	case "restack":
		root := raftID
		if ancs := optstack.Ancestors(nodes, raftID); len(ancs) > 0 {
			root = ancs[len(ancs)-1]
		} else if h, ok := holds[raftID]; ok && h.RootRaft != "" {
			root = h.RootRaft
		}
		_, cerr := bus.MutateStackHoldsCAS(ctx, true, func(cur map[string]statebus.StackHoldRecord) (map[string]statebus.StackHoldRecord, string, error) {
			next := make(map[string]statebus.StackHoldRecord, len(cur)+1)
			for k, v := range cur {
				next[k] = v
			}
			createdAt := now
			if prev, exists := next[raftID]; exists && prev.CreatedAt != "" {
				createdAt = prev.CreatedAt
			}
			next[raftID] = statebus.StackHoldRecord{
				Version:   1,
				Raft:      raftID,
				RootRaft:  root,
				Cause:     statebus.HoldCauseNeedsRestack,
				Detail:    "owner requested cascade restack",
				CreatedAt: createdAt,
				UpdatedAt: now,
				Actor:     actor,
			}
			return next, fmt.Sprintf("statebus: mark %s needs-restack", raftID), nil
		})
		if cerr != nil {
			return stateutil.WriteErr(e.Stderr, "stack resolve", cerr)
		}
		fmt.Fprintf(e.Stdout, "marked %s for cascade restack: run ./zn restack %s --cascade from .worktree/%s\n", raftID, root, root)
		return 0

	case "drop":
		if err := stateutil.MainCheckoutGuards(ctx, e, "stack resolve"); err != nil {
			return stateutil.WriteErr(e.Stderr, "stack resolve", err)
		}
		deps := optstack.TransitiveDependents(nodes, raftID)
		slices.Reverse(deps)
		dropOrder := append(deps, raftID)
		for _, id := range dropOrder {
			tr, terr := store.OpenTracker(e.RepoRoot)
			if terr != nil {
				return stateutil.WriteErr(e.Stderr, "stack resolve", stateutil.EngineErr(terr))
			}
			item, ferr := tr.Find(id)
			if ferr != nil {
				return stateutil.WriteErr(e.Stderr, "stack resolve", stateutil.EngineErr(ferr))
			}
			if item != nil && item.Kind == store.KindRaft && item.State == store.StateActive {
				if serr := stateutil.StopActiveRaft(ctx, e, id); serr != nil {
					return stateutil.WriteErr(e.Stderr, "stack resolve", serr)
				}
			}
			fmt.Fprintf(e.Stdout, "dropped %s\n", id)
		}
		dropSet := make(map[string]bool, len(dropOrder))
		for _, id := range dropOrder {
			dropSet[id] = true
		}
		_, cerr := bus.MutateStackHoldsCAS(ctx, true, func(cur map[string]statebus.StackHoldRecord) (map[string]statebus.StackHoldRecord, string, error) {
			next := make(map[string]statebus.StackHoldRecord, len(cur))
			for k, v := range cur {
				if !dropSet[k] {
					next[k] = v
				}
			}
			return next, fmt.Sprintf("statebus: clear holds for dropped %s", strings.Join(dropOrder, ",")), nil
		})
		if cerr != nil {
			return stateutil.WriteErr(e.Stderr, "stack resolve", cerr)
		}
		return 0
	}
	return 1
}
