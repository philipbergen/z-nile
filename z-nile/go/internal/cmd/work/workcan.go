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
	return &Capability{CLI: cli, Lacks: func(activity, level string) string {
		level = knownLevel(level)
		if spec, _, err := guardutil.ResolveActivityErr(layers, cli, activity, level, "", session); err != nil || spec != nil {
			return ""
		}
		need, err := guardutil.Waiting(layers, activity, level)
		if err != nil {
			return ""
		}
		return need
	}}
}

// WaitingFor returns a line per active raft whose next action needs a model that no registered worker delivers. Nothing when no worker
// is registered. need words the need of an activity at a level.
func WaitingFor(rafts []RaftFact, workers []board.LiveWorker, need func(activity, level string) string) []string {
	var out []string
	if len(workers) == 0 {
		return out
	}
	for _, r := range rafts {
		if r.Where != "active" {
			continue
		}
		activity, _, level := ActivityOf(Input{Rafts: []RaftFact{r}}, ForRaft(r, nil))
		if activity == "" {
			continue
		}
		pair := activity + "/" + level
		// a worker with nothing listed has an unknown capability (the models file was unreadable when it joined) and runs unfiltered
		if !slices.ContainsFunc(workers, func(w board.LiveWorker) bool { return len(w.Can) == 0 || slices.Contains(w.Can, pair) }) {
			out = append(out, r.ID+": "+WaitingWords+need(activity, knownLevel(level)))
		}
	}
	return out
}
