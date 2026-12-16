package board

import (
	"fmt"
	"math"
	"slices"
	"time"

	"znile/internal/cmd/spendutil"
)

// StatsItem is an issue as the statistics count it: Opened and Closed are days (YYYY-MM-DD, "" when unknown).
type StatsItem struct {
	ID     string
	Type   string // feature, defect or chore
	Opened string
	Closed string
	Spells []spendutil.Spell
}

// StatsSpend is one spend row as the statistics count it.
type StatsSpend struct {
	Type    string
	Day     string
	Added   int
	Removed int
	Minutes float64
}

// StatsBucket is a span of days: Start is in it, Stop is the day after its last.
type StatsBucket struct {
	Start string `json:"start"`
	Stop  string `json:"stop"`
	Label string `json:"label"`
}

// Counts is one number per issue type, and their sum.
type Counts struct {
	All     float64 `json:"all"`
	Feature float64 `json:"feature"`
	Defect  float64 `json:"defect"`
	Chore   float64 `json:"chore"`
}

// Ratios are the defect and chore shares in percent; nil when there is nothing to divide by.
type Ratios struct {
	DefectCount *float64 `json:"defectCount"`
	DefectTime  *float64 `json:"defectTime"`
	ChoreCount  *float64 `json:"choreCount"`
	ChoreTime   *float64 `json:"choreTime"`
}

// StatsRow is everything counted in one bucket.
type StatsRow struct {
	Bucket   StatsBucket `json:"bucket"`
	Opened   Counts      `json:"opened"`
	Closed   Counts      `json:"closed"`
	Net      Counts      `json:"net"`
	Minutes  Counts      `json:"minutes"`
	Added    Counts      `json:"added"`
	Removed  Counts      `json:"removed"`
	NetLines Counts      `json:"netLines"`
	Ratios   Ratios      `json:"ratios"`
}

// Spread is the count, the mean and the median of a set of durations in days.
type Spread struct {
	N      int      `json:"n"`
	Mean   *float64 `json:"mean"`
	Median *float64 `json:"median"`
}

// ByType is one spread per issue type, and one over all.
type ByType struct {
	All     Spread `json:"all"`
	Feature Spread `json:"feature"`
	Defect  Spread `json:"defect"`
	Chore   Spread `json:"chore"`
}

// StatsViews are the rows of the last month by day, the last quarter by week and the last year by month.
type StatsViews struct {
	Month   []StatsRow `json:"month"`
	Quarter []StatsRow `json:"quarter"`
	Year    []StatsRow `json:"year"`
}

// StatsPeriods are the rows of this week, month, quarter and year so far.
type StatsPeriods struct {
	Week    StatsRow `json:"week"`
	Month   StatsRow `json:"month"`
	Quarter StatsRow `json:"quarter"`
	Year    StatsRow `json:"year"`
}

// Stats is the statistics section of the board.
type Stats struct {
	Today     string            `json:"today"`
	History   bool              `json:"history"`
	Views     StatsViews        `json:"views"`
	Periods   *StatsPeriods     `json:"periods"`
	Durations map[string]ByType `json:"durations"`
}

// statStates are the states whose durations are measured, in pipeline order.
var statStates = []string{"new", "preparing", "prepared", "active"}

const (
	dayLayout  = "2006-01-02"
	daySeconds = 86400
)

func parseDay(day string) (time.Time, bool) {
	t, err := time.Parse(dayLayout, day)
	return t, err == nil
}

// addMonths moves a day n months, clamping it to the length of the month it lands in.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), last)-1)
}

func floorTo(t time.Time, unit string) time.Time {
	switch unit {
	case "week":
		return t.AddDate(0, 0, -(int(t.Weekday())+6)%7)
	case "month":
		return t.AddDate(0, 0, 1-t.Day())
	case "quarter":
		return time.Date(t.Year(), t.Month()-(t.Month()-1)%3, 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
}

// StatsFloor returns the first day of the week (Monday), month, quarter or year that holds day; "" when day is no day.
func StatsFloor(day, unit string) string {
	t, ok := parseDay(day)
	if !ok {
		return ""
	}
	return floorTo(t, unit).Format(dayLayout)
}

// StatsBuckets returns the buckets of a view up to today: the last month by day, the last quarter by week, the last year by month.
func StatsBuckets(view, today string) []StatsBucket {
	out := []StatsBucket{}
	t, ok := parseDay(today)
	if !ok {
		return out
	}
	add := func(start, stop time.Time, label string) {
		out = append(out, StatsBucket{Start: start.Format(dayLayout), Stop: stop.Format(dayLayout), Label: label})
	}
	switch view {
	case "month":
		for d := addMonths(t, -1); !d.After(t); d = d.AddDate(0, 0, 1) {
			add(d, d.AddDate(0, 0, 1), d.Format("Jan 2"))
		}
	case "quarter":
		for d := floorTo(addMonths(t, -3), "week"); !d.After(t); d = d.AddDate(0, 0, 7) {
			_, week := d.ISOWeek()
			add(d, d.AddDate(0, 0, 7), fmt.Sprintf("W%d", week))
		}
	default:
		for d := floorTo(addMonths(t, -12), "month"); !d.After(t); d = d.AddDate(0, 1, 0) {
			add(d, d.AddDate(0, 1, 0), d.Format("Jan 06"))
		}
	}
	return out
}

func (c *Counts) add(kind string, n float64) {
	c.All += n
	switch kind {
	case "feature":
		c.Feature += n
	case "defect":
		c.Defect += n
	default:
		c.Chore += n
	}
}

func (c Counts) minus(b Counts) Counts {
	return Counts{All: c.All - b.All, Feature: c.Feature - b.Feature, Defect: c.Defect - b.Defect, Chore: c.Chore - b.Chore}
}

// of returns the count of one type, or of all.
func (c Counts) of(kind string) float64 {
	switch kind {
	case "feature":
		return c.Feature
	case "defect":
		return c.Defect
	case "chore":
		return c.Chore
	}
	return c.All
}

// roundTo rounds half away from zero. The products are converted so that no platform fuses them into the sum beside them.
func roundTo(n float64, places int) float64 {
	scale := math.Pow10(places)
	r := math.Floor(float64(math.Abs(n)*scale)+0.5) / scale
	if n < 0 {
		return -r
	}
	return r
}

func percent(part, whole float64) *float64 {
	if whole == 0 {
		return nil
	}
	p := roundTo(float64(100*part)/whole, 1)
	return &p
}

// StatsRowOf counts the items and the spend rows that fall in bucket.
func StatsRowOf(items []StatsItem, spends []StatsSpend, bucket StatsBucket) StatsRow {
	row := StatsRow{Bucket: bucket}
	inside := func(day string) bool { return day != "" && day >= bucket.Start && day < bucket.Stop }
	for _, i := range items {
		if inside(i.Opened) {
			row.Opened.add(i.Type, 1)
		}
		if inside(i.Closed) {
			row.Closed.add(i.Type, 1)
		}
	}
	for _, s := range spends {
		if inside(s.Day) {
			row.Minutes.add(s.Type, s.Minutes)
			row.Added.add(s.Type, float64(s.Added))
			row.Removed.add(s.Type, float64(s.Removed))
		}
	}
	// one decimal before the ratios, so the table and the time percentages share a tenth
	m := row.Minutes
	row.Minutes = Counts{All: roundTo(m.All, 1), Feature: roundTo(m.Feature, 1), Defect: roundTo(m.Defect, 1), Chore: roundTo(m.Chore, 1)}
	row.Net = row.Opened.minus(row.Closed)
	row.NetLines = row.Added.minus(row.Removed)
	row.Ratios = Ratios{
		DefectCount: percent(row.Closed.Defect, row.Closed.Defect+row.Closed.Feature),
		DefectTime:  percent(row.Minutes.Defect, row.Minutes.Defect+row.Minutes.Feature),
		ChoreCount:  percent(row.Closed.Chore, row.Closed.All),
		ChoreTime:   percent(row.Minutes.Chore, row.Minutes.All),
	}
	return row
}

func spreadOf(values []float64) Spread {
	n := len(values)
	if n == 0 {
		return Spread{}
	}
	slices.Sort(values)
	sum := 0.0
	for _, v := range values {
		sum += v
	}
	middle := values[n/2]
	if n%2 == 0 {
		middle = (values[n/2-1] + values[n/2]) / 2
	}
	mean, median := roundTo(sum/float64(n), 2), roundTo(middle, 2)
	return Spread{N: n, Mean: &mean, Median: &median}
}

// StatsDurations returns how many days the items spent in each state, for the spells that have ended.
func StatsDurations(items []StatsItem) map[string]ByType {
	days := make(map[string]map[string][]float64, len(statStates))
	for _, s := range statStates {
		days[s] = make(map[string][]float64)
	}
	for _, i := range items {
		for _, spell := range i.Spells {
			if bag := days[spell.State]; bag != nil && spell.To != "" {
				d := roundTo((spendutil.ISOSeconds(spell.To)-spendutil.ISOSeconds(spell.From))/daySeconds, 2)
				bag["all"] = append(bag["all"], d)
				bag[i.Type] = append(bag[i.Type], d)
			}
		}
	}
	out := make(map[string]ByType, len(statStates))
	for state, bag := range days {
		out[state] = ByType{
			All:     spreadOf(bag["all"]),
			Feature: spreadOf(bag["feature"]),
			Defect:  spreadOf(bag["defect"]),
			Chore:   spreadOf(bag["chore"]),
		}
	}
	return out
}

// StatsCompute returns the statistics as of the day today; with no day, or without history, what they would need is left empty.
func StatsCompute(items []StatsItem, spends []StatsSpend, today string, history bool) Stats {
	out := Stats{Today: today, History: history, Durations: map[string]ByType{}}
	t, ok := parseDay(today)
	if !ok {
		out.Today = ""
		return out
	}
	rows := func(view string) []StatsRow {
		list := []StatsRow{}
		for _, b := range StatsBuckets(view, today) {
			list = append(list, StatsRowOf(items, spends, b))
		}
		return list
	}
	soFar := func(unit string) StatsRow {
		return StatsRowOf(items, spends, StatsBucket{
			Start: StatsFloor(today, unit),
			Stop:  t.AddDate(0, 0, 1).Format(dayLayout),
			Label: "This " + unit,
		})
	}
	out.Views = StatsViews{Month: rows("month"), Quarter: rows("quarter"), Year: rows("year")}
	out.Periods = &StatsPeriods{Week: soFar("week"), Month: soFar("month"), Quarter: soFar("quarter"), Year: soFar("year")}
	if history {
		out.Durations = StatsDurations(items)
	}
	return out
}
