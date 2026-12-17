package board

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// ChartSeries is one series of a chart: a value per label, nil where there is none, and optional notes for the tips.
type ChartSeries struct {
	Key    string
	Label  string
	Values []*float64
	Notes  []string
}

// ChartOptions describe a chart. Kind is bars, stacked, mirror, lines or hbars; Below holds the lower half of a mirror.
type ChartOptions struct {
	ID     string
	Title  string
	Unit   string
	Labels []string
	Kind   string
	Below  []ChartSeries
}

const (
	chartWidth = 640
	// barGap is the space between stacked bars and between slots, 2px in tenths.
	barGap = 20
	hRow   = 28
)

var chartEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func chartEsc(s string) string { return chartEscaper.Replace(s) }

// at returns the value of label i, nil when the series has none.
func (s ChartSeries) at(i int) *float64 {
	if i < len(s.Values) {
		return s.Values[i]
	}
	return nil
}

func (s ChartSeries) note(i int) string {
	if i < len(s.Notes) {
		return s.Notes[i]
	}
	return ""
}

// tenths rounds half away from zero to a whole number of tenths: positions are kept in tenths so that stacked edges add back up.
func tenths(n float64) int {
	t := int(math.Floor(float64(math.Abs(n)*10) + 0.5))
	if n < 0 {
		return -t
	}
	return t
}

// fmtTenths writes tenths with one decimal, a trailing .0 dropped.
func fmtTenths(t int) string {
	sign := ""
	if t < 0 {
		sign, t = "-", -t
	}
	if t%10 == 0 {
		return sign + strconv.Itoa(t/10)
	}
	return fmt.Sprintf("%s%d.%d", sign, t/10, t%10)
}

// niceAxis picks an axis around lo..hi with three to six ticks, as close to five as it can, at steps of 1, 2 or 5 times a power of ten.
func niceAxis(lo, hi float64) (bottom, top, step float64) {
	if lo == 0 && hi == 0 {
		return 0, 2, 1
	}
	bottom, top, step = 0, 1, 1
	best := math.Inf(1)
	exp := int(math.Floor(math.Log10(math.Max((hi-lo)/4, 0.1))))
	for e := exp - 2; e <= exp+3; e++ {
		for _, mant := range []float64{1, 2, 5} {
			s := mant * math.Pow10(e)
			if s < 0.1-1e-9 {
				continue
			}
			b := math.Floor(lo/s+1e-8) * s
			t := math.Ceil(hi/s-1e-8) * s
			if b > lo {
				b -= s
			}
			if t < hi {
				t += s
			}
			count := math.Floor((t-b)/s+0.5) + 1
			if count < 3 || count > 6 || t+1e-6 < hi || b-1e-6 > lo {
				continue
			}
			if score := float64(math.Abs(count-5)*1000) + (t - b); score < best {
				best = score
				bottom, top, step = b, t, s
			}
		}
	}
	return bottom, top, step
}

// labelIndexes picks at most eight of n labels, the first and the last among them.
func labelIndexes(n int) []int {
	out := []int{}
	if n <= 8 {
		for i := range n {
			out = append(out, i)
		}
		return out
	}
	for k := range 8 {
		out = append(out, int(math.Floor(1+float64(k*(n-1))/7+0.5))-1)
	}
	return out
}

// upSum adds the positive values of label i.
func upSum(series []ChartSeries, i int) float64 {
	sum := 0.0
	for _, s := range series {
		if v := s.at(i); v != nil && *v > 0 {
			sum += *v
		}
	}
	return sum
}

// chartRange returns the lowest and highest value the chart shows (0 always among them) and whether it shows any.
func chartRange(series []ChartSeries, opts ChartOptions) (lo, hi float64, shown bool) {
	note := func(v *float64) {
		if v != nil && *v != 0 {
			shown = true
			lo, hi = math.Min(lo, *v), math.Max(hi, *v)
		}
	}
	for i := range opts.Labels {
		switch opts.Kind {
		case "stacked":
			up := upSum(series, i)
			shown = shown || up > 0
			hi = math.Max(hi, up)
			for _, s := range series {
				if v := s.at(i); v != nil && *v < 0 {
					note(v)
				}
			}
		case "mirror":
			up, down := upSum(series, i), upSum(opts.Below, i)
			shown = shown || up > 0 || down > 0
			hi, lo = math.Max(hi, up), math.Min(lo, -down)
		default:
			for _, list := range [][]ChartSeries{series, opts.Below} {
				for _, s := range list {
					note(s.at(i))
				}
			}
		}
	}
	return lo, hi, shown
}

// chartPen draws one chart: the frame's measures in pixels, the axis, and the markup so far.
type chartPen struct {
	strings.Builder
	opts               ChartOptions
	padL, padT         float64
	plotW, plotH, slot float64
	axisLo, axisHi     float64
	baseT              int // the zero line's y, in tenths
}

func (p *chartPen) y(v float64) float64 {
	return p.padT + float64(p.plotH*(1-(v-p.axisLo)/(p.axisHi-p.axisLo)))
}

func (p *chartPen) tip(s ChartSeries, i int, v float64) string {
	text := fmt.Sprintf("%s, %s: %s %s", s.Label, p.opts.Labels[i], fmtTenths(tenths(v)), p.opts.Unit)
	if n := s.note(i); n != "" {
		text += " (" + n + ")"
	}
	return chartEsc(text)
}

func (p *chartPen) mark(s ChartSeries, i int, v float64, x, y, w, h int) {
	fmt.Fprintf(p, `<rect class="mark ser-%s" x="%s" y="%s" width="%s" height="%s"><title>%s</title></rect>`,
		s.Key, fmtTenths(x), fmtTenths(y), fmtTenths(w), fmtTenths(h), p.tip(s, i, v))
}

func (p *chartPen) line(class string, x1, y1, x2, y2 int) {
	fmt.Fprintf(p, `<line class="%s" x1="%s" y1="%s" x2="%s" y2="%s"></line>`, class, fmtTenths(x1), fmtTenths(y1), fmtTenths(x2), fmtTenths(y2))
}

func (p *chartPen) text(class string, x, y float64, anchor, text string) {
	fmt.Fprintf(p, `<text class="%s" x="%s" y="%s" text-anchor="%s" dominant-baseline="middle">%s</text>`,
		class, fmtTenths(tenths(x)), fmtTenths(tenths(y)), anchor, text)
}

// rows draws the horizontal bars: one band of rows per label.
func (p *chartPen) rows(series []ChartSeries, shown bool) {
	x0 := tenths(p.padL)
	p.line("baseline", x0, tenths(p.padT), x0, tenths(p.padT+float64(hRow*max(len(p.opts.Labels), 1))))
	for i, label := range p.opts.Labels {
		rowY := p.padT + float64(i*hRow)
		p.text("x", p.padL-8, rowY+hRow/2, "end", chartEsc(label))
		band := float64(hRow) / float64(max(len(series), 1))
		for si, s := range series {
			v := s.at(i)
			if !shown || v == nil || *v == 0 {
				continue
			}
			h := max(tenths(band-6), 1)
			y := tenths(rowY + float64(float64(si)*band) + (band-float64(h)/10)/2)
			w := max(tenths(math.Abs(*v)/p.axisHi*p.plotW), 1)
			p.mark(s, i, *v, x0, y, w, h)
		}
	}
}

func (p *chartPen) barHeight(v float64) int {
	return max(tenths(math.Abs(v)/(p.axisHi-p.axisLo)*p.plotH), 1)
}

// stack draws the positive values of label i on top of each other, away from the zero line: up, or down for the half below.
func (p *chartPen) stack(series []ChartSeries, i, x, w int, down bool) {
	cursor := p.baseT
	first := true
	for _, s := range series {
		v := s.at(i)
		if v == nil || *v <= 0 {
			continue
		}
		h := p.barHeight(*v)
		gap := barGap
		if first {
			gap = 0
		}
		first = false
		if down {
			p.mark(s, i, *v, x, cursor+gap, w, h)
			cursor += gap + h
		} else {
			cursor -= gap + h
			p.mark(s, i, *v, x, cursor, w, h)
		}
	}
}

func (p *chartPen) lines(series []ChartSeries) {
	for _, s := range series {
		var path []string
		var circles strings.Builder
		move := "M"
		for i := range p.opts.Labels {
			v := s.at(i)
			if v == nil {
				move = "M"
				continue
			}
			x := fmtTenths(tenths(p.padL + float64((float64(i)+0.5)*p.slot)))
			y := fmtTenths(tenths(p.y(*v)))
			path = append(path, move+" "+x+" "+y)
			move = "L"
			fmt.Fprintf(&circles, `<circle class="point ser-%s" cx="%s" cy="%s" r="4"><title>%s</title></circle>`, s.Key, x, y, p.tip(s, i, *v))
		}
		if len(path) > 0 {
			fmt.Fprintf(p, `<path class="line ser-%s" d="%s"></path>%s`, s.Key, strings.Join(path, " "), circles.String())
		}
	}
}

// grid draws the ticks, the zero line and the labels under the plot; labelY is where those sit.
func (p *chartPen) grid(step, labelY float64) {
	x1, x2 := tenths(p.padL), tenths(p.padL+p.plotW)
	ticks := []float64{}
	for i := 0; i <= int(math.Floor((p.axisHi-p.axisLo)/step+0.5)); i++ {
		ticks = append(ticks, p.axisLo+float64(float64(i)*step))
	}
	for _, t := range ticks {
		if math.Abs(t) > 1e-9 {
			y := tenths(p.y(t))
			p.line("grid", x1, y, x2, y)
		}
	}
	p.line("baseline", x1, p.baseT, x2, p.baseT)
	for _, t := range ticks {
		p.text("tick", p.padL-6, p.y(t), "end", fmtTenths(tenths(t)))
	}
	for _, i := range labelIndexes(len(p.opts.Labels)) {
		p.text("x", p.padL+float64((float64(i)+0.5)*p.slot), labelY, "middle", chartEsc(p.opts.Labels[i]))
	}
}

func (p *chartPen) columns(series []ChartSeries) {
	w := max(tenths(p.slot)-barGap, 1)
	for i := range p.opts.Labels {
		x := tenths(p.padL+float64(float64(i)*p.slot)) + barGap/2
		switch p.opts.Kind {
		case "mirror":
			p.stack(series, i, x, w, false)
			p.stack(p.opts.Below, i, x, w, true)
		case "stacked":
			p.stack(series, i, x, w, false)
		case "bars":
			if len(series) == 0 {
				continue
			}
			if v := series[0].at(i); v != nil && *v != 0 {
				h := p.barHeight(*v)
				y := p.baseT
				if *v > 0 {
					y -= h
				}
				p.mark(series[0], i, *v, x, y, w, h)
			}
		}
	}
}

// legendOf returns the series of both halves, each key once.
func legendOf(series, below []ChartSeries) []ChartSeries {
	seen := make(map[string]bool)
	out := []ChartSeries{}
	for _, list := range [][]ChartSeries{series, below} {
		for _, s := range list {
			if !seen[s.Key] {
				seen[s.Key] = true
				out = append(out, s)
			}
		}
	}
	return out
}

// ChartSVG draws series as one SVG. It holds no colour: the page's CSS paints by class.
func ChartSVG(series []ChartSeries, opts ChartOptions) string {
	n := len(opts.Labels)
	keys := legendOf(series, opts.Below)
	legend := len(keys) >= 2
	lo, hi, shown := chartRange(series, opts)
	if !shown {
		lo, hi = 0, 0
	}
	height, padL, padT, padB := 200, 44, 12, 20
	if opts.Kind == "hbars" {
		height, padL, padT = 40+hRow*max(n, 1), 72, 20
	} else if legend {
		padB = 34
	}
	p := &chartPen{opts: opts, padL: float64(padL), padT: float64(padT), plotW: float64(chartWidth - padL - 12), plotH: float64(height - padT - padB)}
	var step float64
	p.axisLo, p.axisHi, step = niceAxis(lo, hi)
	p.slot = p.plotW
	if n > 0 {
		p.slot = p.plotW / float64(n)
	}
	p.baseT = tenths(p.y(0))
	title := chartEsc(opts.Title)
	fmt.Fprintf(p, `<svg class="chart" data-chart="%s" role="img" aria-label="%s" viewBox="0 0 %d %d"><title>%s</title>`, chartEsc(opts.ID), title, chartWidth, height, title)
	if opts.Kind == "hbars" {
		p.rows(series, shown)
	} else {
		p.grid(step, float64(height-padB+12))
		if shown {
			p.columns(series)
			if opts.Kind == "lines" {
				p.lines(series)
			}
		}
	}
	if !shown {
		p.text("empty", chartWidth/2, float64(height)/2, "middle", "no data")
	}
	if legend {
		p.WriteString(`<g class="legend">`)
		x, y := 8, height-14
		for _, s := range keys {
			fmt.Fprintf(p, `<rect class="swatch ser-%s" x="%d" y="%d" width="8" height="8"></rect><text class="legend-label" x="%d" y="%d" dominant-baseline="middle">%s</text>`,
				s.Key, x, y, x+12, y+4, chartEsc(s.Label))
			x += 12 + len(s.Label)*7 + 16
		}
		p.WriteString(`</g>`)
	}
	p.WriteString(`</svg>`)
	return p.String()
}
