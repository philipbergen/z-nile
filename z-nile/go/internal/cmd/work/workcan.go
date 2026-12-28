package work

import (
	"slices"

	"znile/internal/cmd/board"
	"znile/internal/cmd/guardutil"
)

func knownLevel(level string) string {
	if level == "easy" || level == "risky" {
		return level
	}
	return "normal"
}

// CapabilityOf returns what cli can deliver by the models files. session is the model the session runs, for a CLI whose table holds
// several. A file that cannot be asked filters nothing.
func CapabilityOf(layers []guardutil.ModelsLayer, cli, session string) *Capability {
	return CapabilityOfPreferredWithConsent(layers, cli, session, "", nil)
}

// CapabilityOfWithConsent returns what cli can deliver by the models files and consented one-step-down substitutes.
func CapabilityOfWithConsent(layers []guardutil.ModelsLayer, cli, session string, consent []guardutil.ConsentRow) *Capability {
	return CapabilityOfPreferredWithConsent(layers, cli, session, "", consent)
}

// CapabilityOfPreferred is CapabilityOf with level lists stably reordered by prefer.
func CapabilityOfPreferred(layers []guardutil.ModelsLayer, cli, session, prefer string) *Capability {
	return CapabilityOfPreferredWithConsent(layers, cli, session, prefer, nil)
}

// CapabilityOfPreferredWithConsent combines prefer ordering with consented one-step-down substitutes.
func CapabilityOfPreferredWithConsent(layers []guardutil.ModelsLayer, cli, session, prefer string, consent []guardutil.ConsentRow) *Capability {
	return &Capability{
		CLI: cli,
		Lacks: func(activity, level string, turn int) string {
			level = knownLevel(level)
			if spec, _, err := guardutil.ResolveActivityPreferredWithConsent(layers, cli, activity, level, "", session, turn, prefer, consent); err != nil || spec != nil {
				return ""
			}
			var (
				need string
				err  error
			)
			if prefer != "" {
				need, err = guardutil.WaitingPreferred(layers, activity, level, turn, prefer)
			} else {
				need, err = guardutil.WaitingAt(layers, activity, level, turn)
			}
			if err != nil {
				return ""
			}
			return need
		},
		Gap: func(activity, level string, _ int) *guardutil.ConsentGap {
			gap, err := guardutil.EligibleStandIn(layers, cli, activity, knownLevel(level))
			if err != nil || gap == nil {
				return nil
			}
			return gap
		},
	}
}

// WaitingFor returns a line per active raft whose next action needs a model that no registered worker delivers. Nothing when no worker
// is registered. need words the need of an activity at a level.
func WaitingFor(rafts []RaftFact, workers []board.LiveWorker, need func(activity, level string, turn int) string) []string {
	var out []string
	if len(workers) == 0 {
		return out
	}
	for _, r := range rafts {
		if r.Where != "active" {
			continue
		}
		in, d := Input{Rafts: []RaftFact{r}}, ForRaft(r, nil)
		activity, _, level := ActivityOf(in, d)
		if activity == "" {
			continue
		}
		pair := activity + "/" + level
		// a worker with nothing listed has an unknown capability (the models file was unreadable when it joined) and runs unfiltered
		if !slices.ContainsFunc(workers, func(w board.LiveWorker) bool { return len(w.Can) == 0 || slices.Contains(w.Can, pair) }) {
			out = append(out, r.ID+": "+WaitingWords+need(activity, knownLevel(level), TurnIn(in, d, activity)))
		}
	}
	return out
}

// TurnIn is the turn (f0661) of decision d's activity, as query.TurnFor reads it: a raft step of a unit in a raft takes
// the raft's lowest member's number, every other activity its ticket's own (an issue of a raft in idea or design rework
// takes its own number).
func TurnIn(in Input, d Decision, activity string) int {
	raft := d.Raft
	if raft == "" && d.Ticket != "" {
		if is := issueOf(in.Issues, d.Ticket); is != nil {
			raft = is.Raft
		}
	}
	var members []string
	if raft != "" {
		if r := find(in.Rafts, raft); r != nil {
			members = r.Issues
		}
	}
	if d.Ticket == "" {
		return guardutil.TurnOf(raft, members)
	}
	return guardutil.TicketTurn(d.Ticket, raft, members, activity)
}
