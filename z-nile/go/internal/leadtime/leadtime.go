// Package leadtime is the one definition of a ticket's lead time and of the buckets it is split into, shared by ./zn metrics (f0532),
// the stats explorer (f0446) and the flow view (f0565). It is pure: it reads no file, runs no process and asks no clock.
package leadtime

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

// Bucket is one of the six parts a ticket's lead time is split into.
type Bucket int

const (
	// HumanWait is time waiting on the owner: an approval, a dispatch question, an unruled Open-to-the-human bullet.
	HumanWait Bucket = iota
	// QuotaWait is time waiting on a CLI's quota or cap, from the dispatcher's logged attempts.
	QuotaWait
	// MeasuredActive is time inside a spend row whose wall time was measured.
	MeasuredActive
	// UnmeasuredActive is time inside a spend row whose time was typed, or whose session was not read (d0328).
	UnmeasuredActive
	// QuotaUnavailable is the rest of a ticket whose dispatch record is missing or incomplete.
	QuotaUnavailable
	// Unclassified is the rest of a ticket whose dispatch record is complete.
	Unclassified
)

// Buckets lists every bucket in precedence and print order.
var Buckets = [...]Bucket{HumanWait, QuotaWait, MeasuredActive, UnmeasuredActive, QuotaUnavailable, Unclassified}

var bucketNames = [...]string{"human wait", "quota wait", "measured active", "unmeasured active", "quota wait unavailable", "unclassified"}
var bucketKeys = [...]string{"human_wait", "quota_wait", "measured_active", "unmeasured_active", "quota_unavailable", "unclassified"}

// String is the bucket's name as reports print it.
func (b Bucket) String() string {
	if b < 0 || int(b) >= len(bucketNames) {
		return fmt.Sprintf("bucket(%d)", int(b))
	}
	return bucketNames[b]
}

// Key is the bucket's name as JSON keys and flags spell it.
func (b Bucket) Key() string {
	if b < 0 || int(b) >= len(bucketKeys) {
		return fmt.Sprintf("bucket_%d", int(b))
	}
	return bucketKeys[b]
}

// Span is a half-open interval [From, To) of Unix seconds that one source puts in one measured bucket.
type Span struct {
	From, To int64
	Bucket   Bucket
	Source   string
}

// Quota says whether a ticket's quota wait was measured, and if not, why.
type Quota int

const (
	// QuotaComplete means every attempt of the ticket was logged with its times and every wait it opened was closed.
	QuotaComplete Quota = iota
	// QuotaMissing means neither the ticket nor its raft has a run folder under the dispatch home.
	QuotaMissing
	// QuotaUnreadable means an attempts.tsv or the since marker did not parse.
	QuotaUnreadable
	// QuotaUntimed means this machine began logging every attempt after the ticket's window started, or never did, or a run folder
	// records attempts with no log of their times.
	QuotaUntimed
	// QuotaUnclosed means a wait an attempt opened has no later attempt to close it.
	QuotaUnclosed
)

var quotaNames = [...]string{"complete", "no dispatch state", "unreadable", "attempts without times", "a wait with no end"}

// String is the availability as reports print it.
func (q Quota) String() string {
	if q < 0 || int(q) >= len(quotaNames) {
		return fmt.Sprintf("quota(%d)", int(q))
	}
	return quotaNames[q]
}

// Qualities lists every availability in print order.
var Qualities = [...]Quota{QuotaComplete, QuotaMissing, QuotaUnreadable, QuotaUntimed, QuotaUnclosed}

// Window is the part of a ticket's life that is split: [Start, End) in Unix seconds. Open is true when End is now rather than a closing
// commit, as for an open ticket's card (f0565): a wait still running at End is then measured to End.
type Window struct {
	ID      string
	Project string
	Start   int64
	End     int64
	Open    bool
}

// Ticket is a window with every span its sources gave and its quota availability.
type Ticket struct {
	Window
	Spans []Span
	Quota Quota
}

// Split is a ticket's window divided among the buckets; its Seconds sum to Lead.
type Split struct {
	ID      string
	Project string
	Lead    int64
	Seconds [len(Buckets)]int64
	Quota   Quota
}

// SplitTicket gives every second of the window to exactly one bucket: the first of HumanWait, QuotaWait, MeasuredActive and
// UnmeasuredActive whose span covers it, else QuotaUnavailable when the ticket's quota availability is not complete, else Unclassified.
func SplitTicket(t Ticket) (Split, error) {
	out := Split{ID: t.ID, Project: t.Project, Quota: t.Quota}
	if t.End < t.Start {
		return out, fmt.Errorf("%s: its window ends (%d) before it starts (%d)", t.ID, t.End, t.Start)
	}
	type edge struct {
		at    int64
		b     Bucket
		delta int
	}
	edges := make([]edge, 0, 2*len(t.Spans))
	for _, s := range t.Spans {
		if s.To < s.From {
			return out, fmt.Errorf("%s: a %s span from %s ends (%d) before it starts (%d)", t.ID, s.Bucket, s.Source, s.To, s.From)
		}
		if s.Bucket < HumanWait || s.Bucket > UnmeasuredActive {
			return out, fmt.Errorf("%s: a span from %s is in %s, which only the rest of a window fills", t.ID, s.Source, s.Bucket)
		}
		from, to := max(s.From, t.Start), min(s.To, t.End)
		if to <= from {
			continue
		}
		edges = append(edges, edge{from, s.Bucket, 1}, edge{to, s.Bucket, -1})
	}
	sort.Slice(edges, func(i, j int) bool { return edges[i].at < edges[j].at })
	rest := Unclassified
	if t.Quota != QuotaComplete {
		rest = QuotaUnavailable
	}
	var open [UnmeasuredActive + 1]int
	at := t.Start
	for i := 0; i <= len(edges); i++ {
		next := t.End
		if i < len(edges) {
			next = edges[i].at
		}
		if next > at {
			b := rest
			for _, c := range []Bucket{HumanWait, QuotaWait, MeasuredActive, UnmeasuredActive} {
				if open[c] > 0 {
					b = c
					break
				}
			}
			out.Seconds[b] += next - at
			at = next
		}
		if i < len(edges) {
			open[edges[i].b] += edges[i].delta
		}
	}
	out.Lead = t.End - t.Start
	return out, nil
}

// Summary sums the splits of one group of tickets (a project, or all).
type Summary struct {
	Group       string
	Tickets     int
	Lead        int64
	Seconds     [len(Buckets)]int64
	Unavailable int // tickets whose quota availability is not complete
}

// Summarize sums splits into one group's summary.
func Summarize(group string, splits []Split) Summary {
	s := Summary{Group: group}
	for _, sp := range splits {
		s.Tickets++
		s.Lead += sp.Lead
		for i, v := range sp.Seconds {
			s.Seconds[i] += v
		}
		if sp.Quota != QuotaComplete {
			s.Unavailable++
		}
	}
	return s
}

// Share is the bucket's percent of the group's summed lead time; false when that is 0.
func (s Summary) Share(b Bucket) (float64, bool) {
	if s.Lead <= 0 || b < 0 || int(b) >= len(s.Seconds) {
		return 0, false
	}
	return 100 * float64(s.Seconds[b]) / float64(s.Lead), true
}

// Bottleneck is the group's largest bucket, a tie going to the earlier bucket; false when the group has no lead time or any of its
// tickets has its quota wait unavailable.
func (s Summary) Bottleneck() (Bucket, bool) {
	if s.Lead <= 0 || s.Unavailable > 0 {
		return 0, false
	}
	best := Buckets[0]
	for _, b := range Buckets[1:] {
		if s.Seconds[b] > s.Seconds[best] {
			best = b
		}
	}
	return best, true
}

// ApprovalSpans gives one HumanWait span per approval: from the start of the latest prepared spell that began after the previous
// approval and at or before this one, to the approval. An approval with no such spell gives none.
func ApprovalSpans(prepared, approvals []int64) []Span {
	ps := slices.Sorted(slices.Values(prepared))
	as := slices.Sorted(slices.Values(approvals))
	var out []Span
	prev, have := int64(0), false
	for _, a := range as {
		start, found := int64(0), false
		for _, p := range ps {
			if (!have || p > prev) && p <= a && (!found || p > start) {
				start, found = p, true
			}
		}
		if found && start < a {
			out = append(out, Span{From: start, To: a, Bucket: HumanWait, Source: "approval"})
		}
		prev, have = a, true
	}
	return out
}

// DocVersion is one committed text of a ticket's document and the time of its commit.
type DocVersion struct {
	At   int64
	Text string
}

// Bullets counts the bullets of the document's "## Open to the human" section, and those still waiting: a bullet whose text holds
// neither "Ruled (user, " nor "Guessed (agent, ".
func Bullets(doc string) (total, waiting int) {
	in := false
	cur, have := "", false
	flush := func() {
		if have {
			total++
			if !strings.Contains(cur, "Ruled (user, ") && !strings.Contains(cur, "Guessed (agent, ") {
				waiting++
			}
		}
		cur, have = "", false
	}
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimRight(line, " \t\r")
		if strings.HasPrefix(trimmed, "## ") {
			flush()
			in = trimmed == "## Open to the human"
			continue
		}
		if !in {
			continue
		}
		if strings.HasPrefix(trimmed, "- ") {
			flush()
			cur, have = trimmed, true
			continue
		}
		if have {
			cur += "\n" + trimmed
		}
	}
	flush()
	return total, waiting
}

// OpenSpans gives the HumanWait spans of a document's Open-to-the-human section over its versions: a span opens at a version with more
// waiting bullets than the version before (the first counts from none) when no span is open, and closes at the first later version
// with no waiting bullet or at the first approval after it opened, whichever is earlier; one still open after the last version
// closes at end.
func OpenSpans(versions []DocVersion, approvals []int64, end int64) []Span {
	vs := slices.Clone(versions)
	sort.SliceStable(vs, func(i, j int) bool { return vs[i].At < vs[j].At })
	as := slices.Sorted(slices.Values(approvals))
	var out []Span
	isOpen, from, prevWaiting := false, int64(0), 0
	closeBy := func(at int64) int64 {
		for _, a := range as {
			if a > from && a < at {
				return a
			}
		}
		return at
	}
	for _, v := range vs {
		_, waiting := Bullets(v.Text)
		if isOpen {
			if c := closeBy(v.At); c < v.At {
				out = append(out, Span{From: from, To: c, Bucket: HumanWait, Source: "open-to-human"})
				isOpen = false
			} else if waiting == 0 {
				out = append(out, Span{From: from, To: v.At, Bucket: HumanWait, Source: "open-to-human"})
				isOpen = false
			}
		}
		if !isOpen && waiting > prevWaiting {
			isOpen, from = true, v.At
		}
		prevWaiting = waiting
	}
	if isOpen {
		if c := closeBy(end); c > from {
			out = append(out, Span{From: from, To: c, Bucket: HumanWait, Source: "open-to-human"})
		}
	}
	return out
}

// Attempt is one logged dispatch attempt: its start and end in Unix seconds, its outcome and whether it left questions.md.
type Attempt struct {
	Start, End int64
	Outcome    string
	Questions  bool
}

// Dispatch is what the dispatch home holds for one ticket: its run folders and its raft's, every logged attempt in them, and since
// when this machine logs every attempt.
type Dispatch struct {
	Found      bool
	Unreadable bool
	Unlogged   bool // a run folder records attempts but has no attempts log
	Since      int64
	Attempts   []Attempt
}

// QuotaOutcomes are the attempt outcomes that open a quota wait: the CLI's own quota, and its caps.
var QuotaOutcomes = []string{"quota", "cap", "cap-unknown"}

// DispatchSpans gives the waits the logged attempts show and the ticket's quota availability. An attempt whose outcome is a quota
// outcome opens a QuotaWait, and one that left questions a HumanWait, from its end to the start of the first attempt that starts at
// or after that end; with no such attempt the wait runs to the window's end when the window is open, and is unclosed otherwise. No span
// is given unless the ticket has a run folder, every log was read, and the machine logged every attempt from the window's start.
func DispatchSpans(d Dispatch, w Window) ([]Span, Quota) {
	switch {
	case !d.Found:
		return nil, QuotaMissing
	case d.Unreadable:
		return nil, QuotaUnreadable
	case d.Unlogged || d.Since <= 0 || d.Since > w.Start:
		return nil, QuotaUntimed
	}
	as := slices.Clone(d.Attempts)
	sort.SliceStable(as, func(i, j int) bool {
		if as[i].Start != as[j].Start {
			return as[i].Start < as[j].Start
		}
		return as[i].End < as[j].End
	})
	quota := QuotaComplete
	var out []Span
	for i, a := range as {
		var kinds []Span
		if slices.Contains(QuotaOutcomes, a.Outcome) {
			kinds = append(kinds, Span{Bucket: QuotaWait, Source: a.Outcome})
		}
		if a.Questions {
			kinds = append(kinds, Span{Bucket: HumanWait, Source: "question"})
		}
		if len(kinds) == 0 {
			continue
		}
		to, closed := int64(0), false
		for j, b := range as {
			if j != i && b.Start >= a.End {
				to, closed = b.Start, true
				break
			}
		}
		if !closed {
			if !w.Open {
				quota = QuotaUnclosed
				continue
			}
			to = w.End
		}
		for _, k := range kinds {
			if to > a.End {
				k.From, k.To = a.End, to
				out = append(out, k)
			}
		}
	}
	return out, quota
}

// SpendRow is one spend row as the lead time reads it.
type SpendRow struct {
	End    int64    // the row's when, read as UTC
	Wall   *float64 // measured wall seconds; nil when the row has none or names wall unmeasured
	Typed  float64  // typed minutes of a row with no measured cell (an old spend.md row); 0 otherwise
	Phase  string   // the row's phase
	Unread bool     // its unmeasured cell names tokens or ai
	Runs   int      // how many runs the row sums: 1 for a plain row
}

// SpendSpan gives a spend row's span: [End - Wall, End) when its wall was measured and it is not the sum of several runs, in
// MeasuredActive when its phase is test or other or its tokens and AI were read, in UnmeasuredActive otherwise; [End - Typed minutes,
// End) in UnmeasuredActive for a typed row; none for any other row.
func SpendSpan(r SpendRow) (Span, bool) {
	switch {
	case r.Runs > 1:
		return Span{}, false
	case r.Wall != nil:
		secs := int64(*r.Wall + 0.5)
		if secs <= 0 {
			return Span{}, false
		}
		b := MeasuredActive
		if r.Unread && r.Phase != "test" && r.Phase != "other" {
			b = UnmeasuredActive
		}
		return Span{From: r.End - secs, To: r.End, Bucket: b, Source: "spend"}, true
	case r.Typed > 0:
		secs := int64(r.Typed*60 + 0.5)
		if secs <= 0 {
			return Span{}, false
		}
		return Span{From: r.End - secs, To: r.End, Bucket: UnmeasuredActive, Source: "spend"}, true
	}
	return Span{}, false
}
