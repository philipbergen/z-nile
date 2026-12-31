package board

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"znile/internal/fsx"
)

const (
	// MarkedPath is the vendored markdown renderer the page holds.
	MarkedPath = "z-nile/vendor/marked.umd.js"
	// MarkedSHA256 pins that renderer.
	MarkedSHA256 = "21568877a938d2c4e7d74e27f18e60da96bb73a68809610ca39216e1efebae62"
	// TemplatePath is the page's template (z-nile/engine/board.html until the engine became Go, c0524).
	TemplatePath = "z-nile/templates/board.html"
)

var (
	sourceMapRe = regexp.MustCompile("\n//# sourceMappingURL=[^\n]*\n?$")
	statTypes   = []string{"all", "feature", "defect", "chore"}
	statViews   = []string{"month", "quarter", "year"}
	typeLabels  = map[string]string{"all": "All", "feature": "Feature", "defect": "Defect", "chore": "Chore"}
)

// CheckMarked refuses a vendored marked that is not the pinned build.
func CheckMarked(js string) error {
	if got := fsx.SHA256Bytes([]byte(js)); got != MarkedSHA256 {
		return fmt.Errorf("%s is not the pinned marked build (sha256 %s, expected %s)", MarkedPath, got, MarkedSHA256)
	}
	return nil
}

// InlineMarked returns marked without its trailing source-map comment, so that a browser never fetches the map.
func InlineMarked(js string) string {
	return sourceMapRe.ReplaceAllLiteralString(js, "\n")
}

// readTemplate reads the template from the checkout.
func readTemplate(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, TemplatePath))
	return string(raw), err
}

// number writes n with one decimal, or none when it is whole; "" when there is none.
func number(n *float64) string {
	if n == nil {
		return ""
	}
	if s := strconv.FormatFloat(*n, 'f', 1, 64); !strings.HasSuffix(s, ".0") {
		return s
	}
	return strconv.FormatFloat(*n, 'f', 0, 64)
}

func num(n float64) string { return number(&n) }

func percentCell(n *float64) string {
	if n == nil {
		return "<td></td>"
	}
	return "<td>" + number(n) + "%</td>"
}

// htmlTable writes a table of a caption, its heads and rows that are already cells.
func htmlTable(caption string, heads, rows []string) string {
	return "<table><caption>" + caption + "</caption><thead><tr><th>" + strings.Join(heads, "</th><th>") +
		"</th></tr></thead><tbody>" + strings.Join(rows, "") + "</tbody></table>"
}

func cells(values ...string) string {
	return "<td>" + strings.Join(values, "</td><td>") + "</td>"
}

func viewTable(title string, rows []StatsRow) string {
	body := []string{}
	for _, r := range rows {
		body = append(body, "<tr>"+cells(r.Bucket.Label, num(r.Opened.All), num(r.Closed.All), num(r.Net.All), num(r.Minutes.All),
			num(r.Added.All), num(r.Removed.All), num(r.NetLines.All))+"</tr>")
	}
	return htmlTable(title, []string{"bucket", "opened", "closed", "net", "minutes", "+lines", "−lines", "net lines"}, body)
}

func periodsTable(p *StatsPeriods) string {
	body := []string{}
	if p != nil {
		for _, r := range []StatsRow{p.Week, p.Month, p.Quarter, p.Year} {
			for _, ty := range statTypes {
				ratios := strings.Repeat("<td></td>", 4)
				if ty == "all" {
					ratios = percentCell(r.Ratios.DefectCount) + percentCell(r.Ratios.DefectTime) + percentCell(r.Ratios.ChoreCount) + percentCell(r.Ratios.ChoreTime)
				}
				body = append(body, "<tr>"+cells(r.Bucket.Label, typeLabels[ty], num(r.Opened.of(ty)), num(r.Closed.of(ty)), num(r.Minutes.of(ty)))+ratios+"</tr>")
			}
		}
	}
	return htmlTable("Periods", []string{"period", "type", "opened", "closed", "minutes", "defect %", "defect time %", "chore %", "chore time %"}, body)
}

// of returns the spread of one type, or of all.
func (b ByType) of(kind string) Spread {
	switch kind {
	case "feature":
		return b.Feature
	case "defect":
		return b.Defect
	case "chore":
		return b.Chore
	}
	return b.All
}

func durationsTable(durations map[string]ByType) string {
	days := func(n *float64) string {
		if n == nil {
			return ""
		}
		return fmt.Sprintf("%.2f", *n)
	}
	body := []string{}
	for _, state := range statStates {
		by, ok := durations[state]
		if !ok {
			continue
		}
		for _, ty := range statTypes {
			s := by.of(ty)
			body = append(body, "<tr>"+cells(state, typeLabels[ty], strconv.Itoa(s.N), days(s.Mean), days(s.Median))+"</tr>")
		}
	}
	return htmlTable("Time in state", []string{"state", "type", "n", "mean days", "median days"}, body)
}

// statFigure is one chart of the statistics: the view and the type it belongs to, hidden unless the page opens on them.
func statFigure(id, view, ty, caption string, series, below []ChartSeries, unit, kind string, labels []string) string {
	hidden := " hidden"
	if (view == "month" || view == "all") && (ty == "all" || ty == "any") {
		hidden = ""
	}
	svg := ChartSVG(series, ChartOptions{ID: id, Title: caption, Unit: unit, Labels: labels, Kind: kind, Below: below})
	return fmt.Sprintf(`<figure class="chart-fig" data-view="%s" data-type="%s"%s>%s<figcaption>%s</figcaption></figure>`, view, ty, hidden, svg, caption)
}

// metric returns one series of a metric over the rows.
func metric(rows []StatsRow, key, label string, of func(StatsRow) *float64) ChartSeries {
	s := ChartSeries{Key: key, Label: label}
	for _, r := range rows {
		s.Values = append(s.Values, of(r))
	}
	return s
}

// metricByType returns a series per type for "all", else the one of the type, under label when it is given.
func metricByType(rows []StatsRow, ty, label string, of func(StatsRow) Counts) []ChartSeries {
	types := []string{ty}
	if ty == "all" {
		types, label = statTypes[1:], ""
	}
	out := []ChartSeries{}
	for _, t := range types {
		name := label
		if name == "" {
			name = typeLabels[t]
		}
		out = append(out, metric(rows, t, name, func(r StatsRow) *float64 { v := of(r).of(t); return &v }))
	}
	return out
}

func viewFigures(view string, rows []StatsRow) string {
	labels := []string{}
	for _, r := range rows {
		labels = append(labels, r.Bucket.Label)
	}
	var b strings.Builder
	for _, ty := range statTypes {
		add := func(name, caption string, series, below []ChartSeries, kind, unit string) {
			b.WriteString(statFigure(view+"/"+ty+"/"+name, view, ty, caption, series, below, unit, kind, labels))
		}
		add("opened", "Opened", metricByType(rows, ty, "", func(r StatsRow) Counts { return r.Opened }), nil, "stacked", "issues")
		add("closed", "Closed", metricByType(rows, ty, "", func(r StatsRow) Counts { return r.Closed }), nil, "stacked", "issues")
		add("minutes", "Minutes", metricByType(rows, ty, "", func(r StatsRow) Counts { return r.Minutes }), nil, "stacked", "minutes")
		add("net", "Net issues", []ChartSeries{metric(rows, "net", "Net", func(r StatsRow) *float64 { v := r.Net.of(ty); return &v })}, nil, "bars", "issues")
		add("lines", "Lines added and removed",
			metricByType(rows, ty, "Added", func(r StatsRow) Counts { return r.Added }),
			metricByType(rows, ty, "Removed", func(r StatsRow) Counts { return r.Removed }), "mirror", "lines")
	}
	b.WriteString(statFigure(view+"/ratios-count", view, "any", "Defect and chore share by count", []ChartSeries{
		metric(rows, "defect", "Defect %", func(r StatsRow) *float64 { return r.Ratios.DefectCount }),
		metric(rows, "chore", "Chore %", func(r StatsRow) *float64 { return r.Ratios.ChoreCount }),
	}, nil, "%", "lines", labels))
	b.WriteString(statFigure(view+"/ratios-time", view, "any", "Defect and chore share by time", []ChartSeries{
		metric(rows, "defect", "Defect %", func(r StatsRow) *float64 { return r.Ratios.DefectTime }),
		metric(rows, "chore", "Chore %", func(r StatsRow) *float64 { return r.Ratios.ChoreTime }),
	}, nil, "%", "lines", labels))
	return b.String()
}

func durationsFigure(durations map[string]ByType) string {
	series := []ChartSeries{}
	for _, ty := range statTypes[1:] {
		s := ChartSeries{Key: ty, Label: typeLabels[ty]}
		for _, state := range statStates {
			spread := durations[state].of(ty)
			s.Values = append(s.Values, spread.Mean)
			s.Notes = append(s.Notes, fmt.Sprintf("n=%d", spread.N))
		}
		series = append(series, s)
	}
	return statFigure("durations", "all", "any", "Mean days in state", series, nil, "days", "hbars", statStates)
}

// statsHTML writes the statistics section on one line.
func statsHTML(s Stats) string {
	var b strings.Builder
	if !s.History {
		b.WriteString("<p>history unavailable (shallow or no git): closed and time in state are omitted</p>")
	}
	if s.Today == "" {
		b.WriteString("<p>no dated data</p>")
	}
	b.WriteString(`<div id="stats-view"><button type="button" data-view="month" class="on">Month</button><button type="button" data-view="quarter">Quarter</button><button type="button" data-view="year">Year</button></div>`)
	b.WriteString(`<div id="stats-type"><button type="button" data-type="all" class="on">All</button><button type="button" data-type="feature">Feature</button><button type="button" data-type="defect">Defect</button><button type="button" data-type="chore">Chore</button></div>`)
	b.WriteString(`<button id="stats-table-toggle" type="button">Table</button>`)
	b.WriteString(`<div id="stats-tables" hidden>` + viewTable("Month", s.Views.Month) + viewTable("Quarter", s.Views.Quarter) +
		viewTable("Year", s.Views.Year) + periodsTable(s.Periods) + durationsTable(s.Durations) + `</div>`)
	for n, rows := range [][]StatsRow{s.Views.Month, s.Views.Quarter, s.Views.Year} {
		b.WriteString(viewFigures(statViews[n], rows))
	}
	b.WriteString(durationsFigure(s.Durations))
	return b.String()
}

// noticeHTML is the watch net's stale-pass line above the board, nothing when the pass is fresh.
func noticeHTML(line string) string {
	if line == "" {
		return ""
	}
	text := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(line)
	return `<p class="note" id="no-pass">` + text + `</p>`
}

// RenderBytes puts marked, the notice, the statistics and the model into one buffer in place of the template's placeholders,
// which must come in that order. The page is assembled from pieces, so that nothing in them can be read as a placeholder.
func RenderBytes(m *Model, template, markedJS string) ([]byte, error) {
	est := len(template) + len(markedJS) + 4096
	if m != nil {
		for i := range m.Issues {
			est += len(m.Issues[i].Body) + len(m.Issues[i].Provenance)*120 + 640
		}
		for i := range m.Rafts {
			est += len(m.Rafts[i].Body) + len(m.Rafts[i].Provenance)*120 + 640
		}
	}
	var page bytes.Buffer
	page.Grow(est)
	rest := template
	for _, part := range []struct {
		mark string
		text string
		data bool
	}{
		{mark: "{{MARKED}}", text: InlineMarked(markedJS)},
		{mark: "{{NOTICE}}", text: noticeHTML(m.NoPass)},
		{mark: "{{STATS}}", text: statsHTML(m.Stats)},
		{mark: "{{DATA}}", data: true},
	} {
		before, after, ok := strings.Cut(rest, part.mark)
		if !ok {
			return nil, errors.New("the board template needs the MARKED, then the NOTICE, then the STATS, then the DATA placeholder, once each")
		}
		page.WriteString(before)
		if part.data {
			if err := EncodeJSONTo(&page, m); err != nil {
				return nil, err
			}
		} else {
			page.WriteString(part.text)
		}
		rest = after
	}
	page.WriteString(rest)
	return page.Bytes(), nil
}

// Render puts marked, the notice, the statistics and the model in place of the template's placeholders, which must come in that order.
// The page is assembled from pieces, so that nothing in them can be read as a placeholder.
func Render(m *Model, template, markedJS string) (string, error) {
	page, err := RenderBytes(m, template, markedJS)
	if err != nil {
		return "", err
	}
	return string(page), nil
}
