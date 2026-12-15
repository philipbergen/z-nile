package board

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/stateutil"
)

// LiveWorker is what is shown of a worker.
type LiveWorker struct {
	ID      string   `json:"id"`
	CLI     string   `json:"cli"`
	Account string   `json:"account,omitempty"`
	State   string   `json:"state"`
	Can     []string `json:"can"`
	Heard   *float64 `json:"heard"`
	Started *float64 `json:"started"`
	Quiet   *float64 `json:"quiet"` // when the daemon found it quiet: its process lives and nothing was heard
}

// LiveClaim is what is shown of a claim.
type LiveClaim struct {
	Unit     string   `json:"unit"`
	Activity string   `json:"activity"`
	Worker   string   `json:"worker"`
	Raft     string   `json:"raft,omitempty"`
	Since    *float64 `json:"since"`
}

// Live is the live layer's workers and claims, and the time they were taken.
type Live struct {
	At      int64        `json:"at"`
	Workers []LiveWorker `json:"workers"`
	Claims  []LiveClaim  `json:"claims"`
}

func textOf(v any) string {
	s, _ := v.(string)
	return s
}

func numOf(v any) *float64 {
	switch n := v.(type) {
	case float64:
		return &n
	case int64:
		f := float64(n)
		return &f
	case int:
		f := float64(n)
		return &f
	}
	return nil
}

// Slim returns what is shown of a snapshot, workers by id and claims by unit; nil when the layer did not answer.
func Slim(snap *stateutil.Snapshot) *Live {
	if snap == nil {
		return nil
	}
	out := &Live{At: snap.At, Workers: []LiveWorker{}, Claims: []LiveClaim{}}
	for _, raw := range snap.Workers {
		w, _ := raw.(map[string]any)
		if textOf(w["id"]) == "" {
			continue
		}
		can := []string{}
		list, _ := w["can"].([]any)
		for _, c := range list {
			if s, ok := c.(string); ok {
				can = append(can, s)
			}
		}
		out.Workers = append(out.Workers, LiveWorker{
			ID:      textOf(w["id"]),
			CLI:     textOf(w["cli"]),
			Account: textOf(w["account"]),
			State:   textOf(w["state"]),
			Can:     can,
			Heard:   numOf(w["heard"]),
			Started: numOf(w["started"]),
			Quiet:   numOf(w["lost_since"]),
		})
	}
	for _, raw := range snap.Claims {
		c, _ := raw.(map[string]any)
		if textOf(c["unit"]) == "" {
			continue
		}
		out.Claims = append(out.Claims, LiveClaim{
			Unit:     textOf(c["unit"]),
			Activity: textOf(c["activity"]),
			Worker:   textOf(c["worker"]),
			Raft:     textOf(c["raft"]),
			Since:    numOf(c["since"]),
		})
	}
	slices.SortStableFunc(out.Workers, func(a, b LiveWorker) int { return strings.Compare(a.ID, b.ID) })
	slices.SortStableFunc(out.Claims, func(a, b LiveClaim) int { return strings.Compare(a.Unit, b.Unit) })
	return out
}

// pacificTime returns t in US Pacific time and the zone's name, by the US rule (daylight time from 2:00 on the second Sunday of March to
// 2:00 on the first Sunday of November), so that it needs no zone database.
func pacificTime(t time.Time) (time.Time, string) {
	t = t.UTC()
	sunday := func(month time.Month, n, hour int) time.Time {
		first := time.Date(t.Year(), month, 1, hour, 0, 0, 0, time.UTC)
		return first.AddDate(0, 0, (7-int(first.Weekday()))%7+7*(n-1))
	}
	if !t.Before(sunday(time.March, 2, 10)) && t.Before(sunday(time.November, 1, 9)) {
		return t.Add(-7 * time.Hour), "PDT"
	}
	return t.Add(-8 * time.Hour), "PST"
}

// Pacific writes an instant in US Pacific time, `HH:MM PST`, with the date before it when it is not on now's Pacific day.
func Pacific(epoch, now float64) string {
	at, zone := pacificTime(time.Unix(int64(epoch), 0))
	today, _ := pacificTime(time.Unix(int64(now), 0))
	clock := at.Format("15:04 ") + zone
	if at.Format(dayLayout) == today.Format(dayLayout) {
		return clock
	}
	return at.Format("Jan 2 ") + clock
}

// CanSummary says what a worker can deliver in a few words: at most four activities, then how many activity/level pairs there are.
func CanSummary(can []string) string {
	if len(can) == 0 {
		return "can: nothing recorded"
	}
	names := make(map[string]bool)
	for _, c := range can {
		a, _, _ := strings.Cut(c, "/")
		if a == "" {
			a = c
		}
		names[a] = true
	}
	sorted := sortedSet(names)
	more := ""
	if len(sorted) > 4 {
		more = fmt.Sprintf(", +%d more", len(sorted)-4)
		sorted = sorted[:4]
	}
	pairs := "pairs"
	if len(can) == 1 {
		pairs = "pair"
	}
	return fmt.Sprintf("can %s%s (%d %s)", strings.Join(sorted, ","), more, len(can), pairs)
}

// ClaimOf returns the claim a worker holds, nil when it holds none.
func (l *Live) ClaimOf(worker string) *LiveClaim {
	for i := range l.Claims {
		if l.Claims[i].Worker == worker {
			return &l.Claims[i]
		}
	}
	return nil
}

func (l *Live) worker(id string) *LiveWorker {
	for i := range l.Workers {
		if l.Workers[i].ID == id {
			return &l.Workers[i]
		}
	}
	return nil
}

// Holders returns who holds each unit now, `<cli> <worker id>`, unique and sorted: a claim holds its unit and the raft it names.
func (l *Live) Holders() map[string][]string {
	out := make(map[string][]string)
	if l == nil {
		return out
	}
	for _, c := range l.Claims {
		cliName := "worker"
		if w := l.worker(c.Worker); w != nil {
			cliName = w.CLI
		}
		label := cliName + " " + c.Worker
		for _, id := range []string{c.Unit, c.Raft} {
			if id != "" && !slices.Contains(out[id], label) {
				out[id] = append(out[id], label)
				slices.Sort(out[id])
			}
		}
	}
	return out
}

// quietSince writes ` since <time>` of when a quiet worker went quiet: the daemon's own time, else when it was last heard.
func (l *Live) quietSince(w *LiveWorker) string {
	at := w.Quiet
	if at == nil {
		at = w.Heard
	}
	if at == nil {
		return ""
	}
	return " since " + Pacific(*at, float64(l.At))
}

// WorkerLines returns one line per worker for `work status`: id, cli, one state word, what it holds and since when, when it was last
// heard, and what it can deliver. The daemon calls a worker whose process lives but who has said nothing for a while `lost`; nobody is
// lost while its process lives, so such a worker is shown as quiet, and as working when it holds a claim.
func (l *Live) WorkerLines() []string {
	out := []string{}
	for i := range l.Workers {
		w := &l.Workers[i]
		state, what := w.State, ""
		if c := l.ClaimOf(w.ID); c != nil {
			state, what = "holds", fmt.Sprintf(" %s %s", c.Unit, c.Activity)
			if c.Since != nil {
				what += " since " + Pacific(*c.Since, float64(l.At))
			}
			if w.State == "lost" {
				state, what = "working, quiet"+l.quietSince(w), " on"+what
			}
		} else if w.State == "lost" {
			state = "quiet" + l.quietSince(w)
		}
		label := ""
		if w.Account != "" {
			label = " (account " + w.Account + ")"
		}
		heard := "heard never"
		if w.Heard != nil {
			heard = "heard " + Pacific(*w.Heard, float64(l.At))
		}
		out = append(out, fmt.Sprintf("%s %s%s %s%s %s %s", w.ID, w.CLI, label, state, what, heard, CanSummary(w.Can)))
	}
	return out
}

// HeldLines returns one line per claim, `<unit> is held by <worker>`; a quiet holder's says since when and names the manual release.
// The claims of the worker me are left out; onlyQuiet keeps just the quiet holders' units.
func (l *Live) HeldLines(me string, onlyQuiet bool) []string {
	out := []string{}
	for _, c := range l.Claims {
		if c.Worker == me {
			continue
		}
		line := fmt.Sprintf("%s is held by %s", c.Unit, c.Worker)
		if w := l.worker(c.Worker); w != nil && w.State == "lost" {
			line += fmt.Sprintf(", quiet%s: if that worker is gone, free it with ./zn live release --worker %s", l.quietSince(w), c.Worker)
		} else if onlyQuiet {
			continue
		}
		out = append(out, line)
	}
	return out
}
