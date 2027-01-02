package board

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"znile/internal/cmd/spendutil"
)

// boardColumns are the seven columns, left to right.
var boardColumns = []string{"blocked", "ticket", "design", "raft", "ready", "run", "done"}

// Columns returns a copy of the board's columns in left-to-right order.
func Columns() []string { return slices.Clone(boardColumns) }

// doneWindows are the choices of the done column's window in seconds, from an hour to 30 days; doneWindow is the default, a day.
var doneWindows = []int{3600, 3 * 3600, 6 * 3600, 12 * 3600, daySeconds, 2 * daySeconds, 3 * daySeconds, 7 * daySeconds, 14 * daySeconds, 30 * daySeconds}

const doneWindow = daySeconds

// ChartRange is a choice of the weekly charts' range.
type ChartRange struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Days  int    `json:"-"` // 0: all history
}

var chartRanges = []ChartRange{
	{Key: "30d", Label: "30 days", Days: 30},
	{Key: "90d", Label: "90 days", Days: 90},
	{Key: "1y", Label: "1 year", Days: 365},
	{Key: "all", Label: "All"},
}

const (
	defaultRange = "90d"
	// maxModels is how many model series the tokens chart names; the rest are summed as "other models".
	maxModels = 8
)

// ColumnBand is the cards of one raft in one column; the cards in no raft come last, with Raft "".
type ColumnBand struct {
	Raft string   `json:"raft,omitempty"`
	IDs  []string `json:"ids"`
}

// ColumnCard is a card to group: an issue and its raft, "" when none.
type ColumnCard struct{ ID, Raft string }

// Landed is a raft that landed, with its review rounds.
type Landed struct {
	At     float64
	Design int
	Code   int
}

// TokenRow is a spend row with tokens.
type TokenRow struct {
	At     float64
	Phase  string
	Tokens int64
	Model  string
}

// Weekly is a chart's series by week, with a label per week.
type Weekly struct {
	Labels []string
	Series []ChartSeries
}

// ColumnOf returns the column of an issue whose effective status is stage; launched is whether its raft has a branch.
func ColumnOf(stage string, launched bool) (string, error) {
	switch stage {
	case "blocked":
		return "blocked", nil
	case "done":
		return "done", nil
	case "active":
		if launched {
			return "run", nil
		}
		return "ready", nil
	case "prepared":
		return "raft", nil
	case "preparing":
		return "design", nil
	case "new":
		return "ticket", nil
	}
	return "", fmt.Errorf("%s is not an effective status (blocked, new, preparing, prepared, active, done)", stage)
}

// BandsOf groups the cards of one column: one band per raft in id order, then the cards in no raft; ids sorted.
func BandsOf(cards []ColumnCard) []ColumnBand {
	byRaft := make(map[string][]string)
	for _, c := range cards {
		byRaft[c.Raft] = append(byRaft[c.Raft], c.ID)
	}
	out := []ColumnBand{}
	for raft, ids := range byRaft {
		slices.Sort(ids)
		out = append(out, ColumnBand{Raft: raft, IDs: ids})
	}
	slices.SortFunc(out, func(a, b ColumnBand) int {
		if (a.Raft == "") != (b.Raft == "") {
			return strings.Compare(b.Raft, a.Raft)
		}
		return strings.Compare(a.Raft, b.Raft)
	})
	return out
}

// Age is how many seconds before asOf a card arrived in done/, never negative; nil when either is unknown.
func Age(doneAt, asOf *float64) *float64 {
	if doneAt == nil || asOf == nil {
		return nil
	}
	age := math.Max(0, *asOf-*doneAt)
	return &age
}

// weekOf returns the Monday (UTC) that starts the week holding the instant at.
func weekOf(at float64) time.Time {
	return floorTo(time.Unix(int64(math.Floor(at)), 0).UTC().Truncate(daySeconds*time.Second), "week")
}

// weekly is the frame both charts share: the weeks from `days` before asOf (from the earliest instant when days is 0) to asOf.
type weekly struct {
	from, asOf float64
	first      time.Time
	labels     []string
}

func newWeekly(ats []float64, asOf float64, days int) *weekly {
	w := &weekly{from: asOf - float64(days*daySeconds), asOf: asOf}
	if days == 0 {
		if len(ats) == 0 {
			return nil
		}
		w.from = slices.Min(ats)
	}
	w.first = weekOf(w.from)
	for d, last := w.first, weekOf(asOf); !d.After(last); d = d.AddDate(0, 0, 7) {
		w.labels = append(w.labels, d.Format("Jan 2"))
	}
	return w
}

// index returns the week of at, or false when it is outside the range.
func (w *weekly) index(at float64) (int, bool) {
	if at < w.from || at > w.asOf {
		return 0, false
	}
	return int(weekOf(at).Sub(w.first).Hours()) / (24 * 7), true
}

// zeros returns a value of 0 for every week.
func (w *weekly) zeros() []*float64 {
	out := make([]*float64, len(w.labels))
	for i := range out {
		out[i] = new(float64)
	}
	return out
}

// RoundsByWeek returns the design and code review rounds of the rafts that landed in the range, by the UTC week they landed in.
func RoundsByWeek(landed []Landed, asOf float64, days int) Weekly {
	ats := []float64{}
	for _, l := range landed {
		if l.At <= asOf {
			ats = append(ats, l.At)
		}
	}
	w := newWeekly(ats, asOf, days)
	if w == nil {
		return Weekly{}
	}
	design, code := w.zeros(), w.zeros()
	for _, l := range landed {
		if i, ok := w.index(l.At); ok {
			*design[i] += float64(l.Design)
			*code[i] += float64(l.Code)
		}
	}
	return Weekly{Labels: w.labels, Series: []ChartSeries{
		{Key: "design", Label: "Design reviews", Values: design},
		{Key: "code", Label: "Code reviews", Values: code},
	}}
}

// TokensByWeek returns the review tokens by model by week: one series per model, largest total first (ties by id), at most maxModels
// of them and the rest summed as "other models"; rows with no model are the last series.
func TokensByWeek(rows []TokenRow, asOf float64, days int) Weekly {
	kept := []TokenRow{}
	ats := []float64{}
	for _, r := range rows {
		if (r.Phase == "design-review" || r.Phase == "code-review") && r.Tokens > 0 && r.At <= asOf {
			kept = append(kept, r)
			ats = append(ats, r.At)
		}
	}
	w := newWeekly(ats, asOf, days)
	if w == nil {
		return Weekly{}
	}
	perWeek := make(map[string][]*float64)
	totals := make(map[string]int64)
	for _, r := range kept {
		i, ok := w.index(r.At)
		if !ok {
			continue
		}
		if perWeek[r.Model] == nil {
			perWeek[r.Model] = w.zeros()
		}
		*perWeek[r.Model][i] += float64(r.Tokens)
		totals[r.Model] += r.Tokens
	}
	named := []string{}
	for m := range perWeek {
		if m != "" {
			named = append(named, m)
		}
	}
	slices.SortFunc(named, func(a, b string) int {
		if totals[a] != totals[b] {
			if totals[a] > totals[b] {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	out := Weekly{Labels: w.labels}
	var other []*float64
	for i, m := range named {
		if i < maxModels {
			out.Series = append(out.Series, ChartSeries{Key: fmt.Sprintf("m%d", i+1), Label: m, Values: perWeek[m]})
			continue
		}
		if other == nil {
			other = w.zeros()
		}
		for k, v := range perWeek[m] {
			*other[k] += *v
		}
	}
	if other != nil {
		out.Series = append(out.Series, ChartSeries{Key: "other", Label: "other models", Values: other})
	}
	if unrecorded := perWeek[""]; unrecorded != nil {
		out.Series = append(out.Series, ChartSeries{Key: "unrecorded", Label: "unrecorded model", Values: unrecorded})
	}
	return out
}

// Scaled returns the series scaled so the axis stays short, and their unit: by 1,000 ("k ") when the largest week tops 10,000, by
// 1,000,000 ("M ") when it tops 10,000,000.
func Scaled(w Weekly, unit string) (Weekly, string) {
	top := 0.0
	for i := range w.Labels {
		sum := 0.0
		for _, s := range w.Series {
			sum += *s.Values[i]
		}
		top = math.Max(top, sum)
	}
	div, prefix := 1000.0, "k "
	if top > 10_000_000 {
		div, prefix = 1_000_000, "M "
	} else if top <= 10_000 {
		return w, unit
	}
	out := Weekly{Labels: w.Labels}
	for _, s := range w.Series {
		values := make([]*float64, len(s.Values))
		for i, v := range s.Values {
			scaled := math.Floor(float64(*v/div*10)+0.5) / 10
			values[i] = &scaled
		}
		out.Series = append(out.Series, ChartSeries{Key: s.Key, Label: s.Label, Values: values})
	}
	return out, prefix + unit
}

var (
	rowDayRe  = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	rowTimeRe = regexp.MustCompile(`^[ T]([0-9]{2}:[0-9]{2})`)
)

// RowInstant returns a spend row's time (UTC `YYYY-MM-DD HH:MM`, or a bare day) as epoch seconds; ok is false when it is neither.
func RowInstant(when string) (at float64, ok bool) {
	day := rowDayRe.FindString(when)
	if day == "" {
		return 0, false
	}
	clock := "00:00"
	if m := rowTimeRe.FindStringSubmatch(when[len(day):]); m != nil {
		clock = m[1]
	}
	return spendutil.ISOSeconds(day + "T" + clock + ":00Z"), true
}
