package work

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/board"
	"znile/internal/cmd/cli"
	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/livefacts"
	"znile/internal/cmd/stateutil"
)

// QueueFactsVersion is the schema version written to queue.json.
const QueueFactsVersion = livefacts.QueueFactsVersion

// NextPick is one ranked next action from iterative work.Decide simulation.
type NextPick = livefacts.QueueNextPick

// QueueSkip is one open raft or backlog issue skipped by the planner.
type QueueSkip = livefacts.QueueSkip

// ClaimRecord is one live, active, or preparing claim surfaced in queue.json.
type ClaimRecord = livefacts.QueueClaimRecord

// QueueFacts is the structured queue and claim snapshot written to <liveDir>/queue.json.
type QueueFacts = livefacts.QueueFacts

// LiveClaimHint is one live worker claim read from the daemon snapshot.
type LiveClaimHint struct {
	Unit     string
	Worker   string
	State    string // "working", "lost", or ""
	SinceSec int64
}

// ClassifyClaim classifies a claim's liveness state, releasability, and plain-English reason.
func ClassifyClaim(liveState string, hasCarrier bool, carrierAgeSec int64, staleSec int64) (state string, releasable bool, why string) {
	if staleSec <= 0 {
		staleSec = Stale
	}
	switch liveState {
	case "lost":
		return "silent", true, "live worker is quiet past lost-after threshold"
	case "working":
		return "active", false, "held by an active live worker"
	}
	if hasCarrier && carrierAgeSec >= 0 && carrierAgeSec <= staleSec {
		return "orphaned", true, "no live worker holds this claim (carrier still within 6h window)"
	}
	return "expired", true, "no live worker and carrier absent or older than 6h"
}

func skipCategory(why string) string {
	lw := strings.ToLower(why)
	switch {
	case strings.Contains(lw, "approval") || strings.Contains(lw, "unapproved"):
		return "approval"
	case strings.Contains(lw, "held") || strings.Contains(lw, "paused"):
		return "held"
	case strings.Contains(lw, "questions.md") || strings.Contains(lw, "owner") || strings.Contains(lw, "human"):
		return "owner"
	case strings.Contains(lw, "preparing"):
		return "preparing"
	case strings.Contains(lw, "dependency") || strings.Contains(lw, "blocked") || strings.Contains(lw, "wait"):
		return "blocked"
	default:
		return "other"
	}
}

func claimStateRank(state string) int {
	switch state {
	case "silent":
		return 0
	case "expired":
		return 1
	case "orphaned":
		return 2
	default:
		return 3
	}
}

func parseSkipLine(line string) (unit, why string) {
	u, w, ok := strings.Cut(line, ": ")
	if !ok {
		return strings.TrimSpace(line), ""
	}
	return strings.TrimSpace(u), strings.TrimSpace(w)
}

// BuildQueueFacts builds a deterministic QueueFacts snapshot by reusing Decide, Queue, and claim liveness rules.
func BuildQueueFacts(in Input, liveHints []LiveClaimHint, commit string, nowSec int64) QueueFacts {
	facts := QueueFacts{
		Version:   QueueFactsVersion,
		At:        nowSec,
		Commit:    commit,
		NextPicks: []NextPick{},
		Skipped:   []QueueSkip{},
		Claims:    []ClaimRecord{},
	}

	hintsByUnit := make(map[string]LiveClaimHint, len(liveHints))
	simClaims := make(map[string]string, len(in.Claims)+len(liveHints))
	for k, v := range in.Claims {
		simClaims[k] = v
	}
	for _, h := range liveHints {
		if h.Unit == "" {
			continue
		}
		hintsByUnit[h.Unit] = h
		if h.Worker != "" {
			simClaims[h.Unit] = h.Worker
		}
	}

	// Snapshot baseIn with merged in.Claims + liveHints before simulation mutates sim.Claims (F3).
	baseIn := in
	baseIn.Claims = maps.Clone(simClaims)

	// Iterative unnamed work.Decide simulation, bounded by len(rafts) + len(issues).
	sim := in
	sim.Asked = ""
	sim.Scope = ""
	sim.Tributary = ""
	sim.Capable = nil
	sim.MechanicalOnly = false
	sim.ExcludeGating = false
	sim.One = false
	sim.Claims = simClaims
	sim.Rafts = slices.Clone(in.Rafts)
	sim.Issues = slices.Clone(in.Issues)

	bound := len(sim.Rafts) + len(sim.Issues)
	seenUnits := make(map[string]bool, bound)
	for rank := 1; rank <= bound; rank++ {
		d := Decide(sim)
		if d.Action == "none" || d.Action == "wait" || d.Action == "end" || d.Action == "" {
			break
		}
		unit := d.Raft
		if unit == "" {
			unit = d.Ticket
		}
		if unit == "" || seenUnits[unit] {
			break
		}
		seenUnits[unit] = true
		activity, _, _ := ActivityOf(sim, d)
		if activity == "" {
			activity = d.Action
		}
		facts.NextPicks = append(facts.NextPicks, NextPick{
			Rank:     rank,
			Unit:     unit,
			Ticket:   d.Ticket,
			Activity: activity,
			Why:      strings.TrimSpace(d.Why),
		})
		sim.Claims[unit] = "simulated"
	}

	// Structured skipped list reusing Queue(baseIn) so live-held and paused units are included without simulated claims.
	queueLines := Queue(baseIn)
	seenSkipped := make(map[string]bool, len(queueLines))
	for _, line := range queueLines {
		u, w := parseSkipLine(line)
		if u == "" || seenSkipped[u] {
			continue
		}
		seenSkipped[u] = true
		facts.Skipped = append(facts.Skipped, QueueSkip{
			Unit:     u,
			Category: skipCategory(w),
			Why:      w,
		})
	}

	// Collect claims from preparing issues, preparing backlog rafts, active rafts, orphan active issues, and silent live claims.
	seenClaim := make(map[string]bool)
	addClaim := func(id, kind string) {
		if id == "" || seenClaim[id] {
			return
		}
		seenClaim[id] = true
		hint, hasHint := hintsByUnit[id]
		carrier, hasCarrier := in.Carriers[id]
		liveState := ""
		worker := ""
		ageSec := int64(0)
		if hasHint {
			liveState = hint.State
			worker = hint.Worker
			if hint.SinceSec > 0 && nowSec >= hint.SinceSec {
				ageSec = nowSec - hint.SinceSec
			}
		} else if hasCarrier {
			ageSec = int64(carrier.Age)
		}
		state, releasable, why := ClassifyClaim(liveState, hasCarrier, ageSec, Stale)
		facts.Claims = append(facts.Claims, ClaimRecord{
			ID:         id,
			Kind:       kind,
			State:      state,
			Releasable: releasable,
			Worker:     worker,
			AgeSec:     ageSec,
			Why:        why,
		})
	}

	activeRaftIDs := make(map[string]bool)
	for _, r := range in.Rafts {
		if r.Where == "active" {
			activeRaftIDs[r.ID] = true
			addClaim(r.ID, "active")
		} else if r.Where == "backlog" && strings.HasPrefix(r.Status, "preparing") {
			addClaim(r.ID, "preparing")
		}
	}
	for _, i := range in.Issues {
		if strings.HasPrefix(i.Status, "preparing") {
			addClaim(i.ID, "preparing")
		} else if i.Status == "active" && (i.Raft == "" || !activeRaftIDs[i.Raft]) {
			addClaim(i.ID, "active")
		}
	}
	for _, h := range liveHints {
		if h.Unit != "" && (h.State == "lost" || !seenClaim[h.Unit]) {
			addClaim(h.Unit, "live")
		}
	}

	slices.SortFunc(facts.Claims, func(a, b ClaimRecord) int {
		if ra, rb := claimStateRank(a.State), claimStateRank(b.State); ra != rb {
			return ra - rb
		}
		return strings.Compare(a.ID, b.ID)
	})
	return facts
}

// LiveHintsFromSnapshot extracts LiveClaimHint values from a daemon snapshot without starting a daemon.
func LiveHintsFromSnapshot(snap *board.Live) []LiveClaimHint {
	if snap == nil {
		return nil
	}
	workerState := make(map[string]string, len(snap.Workers))
	for _, w := range snap.Workers {
		workerState[w.ID] = w.State
	}
	var out []LiveClaimHint
	for _, c := range snap.Claims {
		if c.Unit == "" {
			continue
		}
		st := workerState[c.Worker]
		if st == "" {
			st = "working"
		}
		var sinceSec int64
		if c.Since != nil {
			sinceSec = int64(*c.Since)
		}
		out = append(out, LiveClaimHint{
			Unit:     c.Unit,
			Worker:   c.Worker,
			State:    st,
			SinceSec: sinceSec,
		})
	}
	return out
}

// CollectQueueFacts gathers work.Input and read-only live hints for mainRoot and returns a QueueFacts snapshot.
func CollectQueueFacts(ctx context.Context, env guardutil.Env, mainRoot, commit string) (QueueFacts, error) {
	e := env.Normalized()
	e.RepoRoot = mainRoot
	in, err := Collect(ctx, e, "")
	if err != nil {
		return QueueFacts{}, err
	}
	if commit == "" {
		out, _, code, _ := cli.GitRun(ctx, mainRoot, e.Environ, "rev-parse", "--short", "HEAD")
		if code == 0 {
			commit = strings.TrimSpace(out)
		}
	}
	rawSnap := stateutil.LiveSnapshot(ctx, e)
	if rawSnap != nil {
		in.Paused = rawSnap.Paused
		if len(rawSnap.PausedUnits) > 0 {
			in.PausedUnits = make(map[string]bool, len(rawSnap.PausedUnits))
			for _, u := range rawSnap.PausedUnits {
				in.PausedUnits[u] = true
			}
		}
	}
	hints := LiveHintsFromSnapshot(board.Slim(rawSnap))
	return BuildQueueFacts(in, hints, commit, time.Now().Unix()), nil
}
