package leadtime_test

// f0532 AC1 (sequestered): the pure package z-nile/go/internal/leadtime, the one definition of a ticket's lead time and its buckets
// that ./zn metrics, the stats explorer (f0446) and the flow view (f0565) share. check.sh runs this file from a copy of z-nile/go under
// the home's .cache, placed in internal/leadtime, so it uses only the package's exported API.

import (
	"math/rand"
	"strings"
	"testing"

	"znile/internal/leadtime"
)

func f0532Wall(v float64) *float64 { return &v }

func f0532Split(t *testing.T, tk leadtime.Ticket) leadtime.Split {
	t.Helper()
	s, err := leadtime.SplitTicket(tk)
	if err != nil {
		t.Fatalf("SplitTicket(%s): %v", tk.ID, err)
	}
	var sum int64
	for _, v := range s.Seconds {
		sum += v
	}
	if sum != s.Lead || s.Lead != tk.End-tk.Start {
		t.Fatalf("%s: buckets sum %d, lead %d, window %d", tk.ID, sum, s.Lead, tk.End-tk.Start)
	}
	return s
}

func TestF0532BucketsInPrecedenceOrder(t *testing.T) {
	want := []struct{ name, key string }{
		{"human wait", "human_wait"}, {"quota wait", "quota_wait"}, {"measured active", "measured_active"},
		{"unmeasured active", "unmeasured_active"}, {"quota wait unavailable", "quota_unavailable"}, {"unclassified", "unclassified"},
	}
	if len(leadtime.Buckets) != len(want) {
		t.Fatalf("%d buckets, want %d", len(leadtime.Buckets), len(want))
	}
	for i, b := range leadtime.Buckets {
		if int(b) != i || b.String() != want[i].name || b.Key() != want[i].key {
			t.Errorf("bucket %d: %d %q %q, want %q %q", i, int(b), b.String(), b.Key(), want[i].name, want[i].key)
		}
	}
	if leadtime.HumanWait != leadtime.Buckets[0] || leadtime.Unclassified != leadtime.Buckets[5] {
		t.Error("HumanWait must come first and Unclassified last")
	}
	quotas := []struct {
		q    leadtime.Quota
		name string
	}{
		{leadtime.QuotaComplete, "complete"}, {leadtime.QuotaMissing, "no dispatch state"}, {leadtime.QuotaUnreadable, "unreadable"},
		{leadtime.QuotaUntimed, "attempts without times"}, {leadtime.QuotaUnclosed, "a wait with no end"},
	}
	for i, c := range quotas {
		if c.q.String() != c.name || leadtime.Qualities[i] != c.q {
			t.Errorf("quota %d: %q, want %q", i, c.q.String(), c.name)
		}
	}
}

func TestF0532EverySecondInExactlyOneBucketByPrecedence(t *testing.T) {
	// window 0..100; human 10..30, quota 20..50, measured 40..70, unmeasured 60..90, and spans reaching outside the window
	tk := leadtime.Ticket{
		Window: leadtime.Window{ID: "c0001", Project: "z-nile", Start: 0, End: 100},
		Spans: []leadtime.Span{
			{From: 60, To: 90, Bucket: leadtime.UnmeasuredActive, Source: "spend"},
			{From: 40, To: 70, Bucket: leadtime.MeasuredActive, Source: "spend"},
			{From: 20, To: 50, Bucket: leadtime.QuotaWait, Source: "quota"},
			{From: 10, To: 30, Bucket: leadtime.HumanWait, Source: "approval"},
			{From: -50, To: 5, Bucket: leadtime.MeasuredActive, Source: "spend"},
			{From: 95, To: 400, Bucket: leadtime.HumanWait, Source: "open-to-human"},
			{From: 200, To: 300, Bucket: leadtime.QuotaWait, Source: "quota"},
		},
		Quota: leadtime.QuotaComplete,
	}
	s := f0532Split(t, tk)
	want := [6]int64{20 + 5, 20, 20 + 5, 20, 0, 10}
	if s.Seconds != want || s.Lead != 100 || s.ID != "c0001" || s.Project != "z-nile" || s.Quota != leadtime.QuotaComplete {
		t.Errorf("complete record: %+v, want seconds %v", s, want)
	}
	tk.Quota = leadtime.QuotaUntimed
	s = f0532Split(t, tk)
	want = [6]int64{25, 20, 25, 20, 10, 0}
	if s.Seconds != want || s.Quota != leadtime.QuotaUntimed {
		t.Errorf("incomplete record: the rest must be quota wait unavailable: %v, want %v", s.Seconds, want)
	}
	// no span at all: the whole window is the rest
	s = f0532Split(t, leadtime.Ticket{Window: leadtime.Window{ID: "c0002", Start: 1000, End: 1060}, Quota: leadtime.QuotaMissing})
	if s.Seconds != [6]int64{0, 0, 0, 0, 60, 0} {
		t.Errorf("no spans, missing record: %v", s.Seconds)
	}
	// an empty window splits into nothing
	s = f0532Split(t, leadtime.Ticket{Window: leadtime.Window{ID: "c0003", Start: 7, End: 7}})
	if s.Lead != 0 || s.Seconds != [6]int64{} {
		t.Errorf("empty window: %+v", s)
	}
}

func TestF0532SplitMatchesASecondBySecondCount(t *testing.T) {
	rng := rand.New(rand.NewSource(532))
	measured := []leadtime.Bucket{leadtime.HumanWait, leadtime.QuotaWait, leadtime.MeasuredActive, leadtime.UnmeasuredActive}
	for round := 0; round < 300; round++ {
		start := int64(rng.Intn(50))
		end := start + int64(rng.Intn(120))
		tk := leadtime.Ticket{Window: leadtime.Window{ID: "c0004", Start: start, End: end}, Quota: leadtime.Quota(rng.Intn(5))}
		for n := rng.Intn(9); n > 0; n-- {
			from := int64(rng.Intn(200)) - 20
			tk.Spans = append(tk.Spans, leadtime.Span{From: from, To: from + int64(rng.Intn(60)), Bucket: measured[rng.Intn(4)], Source: "x"})
		}
		var want [6]int64
		for sec := start; sec < end; sec++ {
			b := leadtime.Unclassified
			if tk.Quota != leadtime.QuotaComplete {
				b = leadtime.QuotaUnavailable
			}
			for _, s := range tk.Spans {
				if s.From <= sec && sec < s.To && s.Bucket < b {
					b = s.Bucket
				}
			}
			want[b]++
		}
		if got := f0532Split(t, tk); got.Seconds != want {
			t.Fatalf("round %d: %+v gives %v, want %v", round, tk, got.Seconds, want)
		}
	}
}

func TestF0532SplitRefusesWhatCannotBeSplit(t *testing.T) {
	for _, c := range []struct {
		tk   leadtime.Ticket
		want string
	}{
		{leadtime.Ticket{Window: leadtime.Window{ID: "c0005", Start: 10, End: 9}}, "c0005"},
		{leadtime.Ticket{Window: leadtime.Window{ID: "c0006", Start: 0, End: 9}, Spans: []leadtime.Span{{From: 5, To: 4, Bucket: leadtime.HumanWait, Source: "approval"}}}, "c0006"},
		{leadtime.Ticket{Window: leadtime.Window{ID: "c0007", Start: 0, End: 9}, Spans: []leadtime.Span{{From: 1, To: 4, Bucket: leadtime.Unclassified, Source: "x"}}}, "c0007"},
		{leadtime.Ticket{Window: leadtime.Window{ID: "c0008", Start: 0, End: 9}, Spans: []leadtime.Span{{From: 1, To: 4, Bucket: leadtime.QuotaUnavailable, Source: "x"}}}, "c0008"},
	} {
		if _, err := leadtime.SplitTicket(c.tk); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one naming %s", c.tk.ID, err, c.want)
		}
	}
}

func TestF0532SummaryShareAndBottleneck(t *testing.T) {
	a := leadtime.Split{ID: "c0010", Lead: 100, Seconds: [6]int64{10, 20, 30, 0, 0, 40}, Quota: leadtime.QuotaComplete}
	b := leadtime.Split{ID: "c0011", Lead: 300, Seconds: [6]int64{200, 0, 0, 0, 0, 100}, Quota: leadtime.QuotaComplete}
	s := leadtime.Summarize("z-nile", []leadtime.Split{a, b})
	if s.Group != "z-nile" || s.Tickets != 2 || s.Lead != 400 || s.Seconds != [6]int64{210, 20, 30, 0, 0, 140} || s.Unavailable != 0 {
		t.Fatalf("summary %+v", s)
	}
	if v, ok := s.Share(leadtime.HumanWait); !ok || v != 52.5 {
		t.Errorf("human share %v %v, want 52.5 (210 of 400, never a mean of per-ticket shares)", v, ok)
	}
	if v, ok := s.Share(leadtime.Unclassified); !ok || v != 35 {
		t.Errorf("unclassified share %v %v, want 35", v, ok)
	}
	if bn, ok := s.Bottleneck(); !ok || bn != leadtime.HumanWait {
		t.Errorf("bottleneck %v %v, want human wait", bn, ok)
	}
	// the largest bucket is named whatever it is, unclassified included
	c := leadtime.Summarize("all", []leadtime.Split{{Lead: 10, Seconds: [6]int64{1, 2, 3, 0, 0, 4}}})
	if bn, ok := c.Bottleneck(); !ok || bn != leadtime.Unclassified {
		t.Errorf("bottleneck %v %v, want unclassified", bn, ok)
	}
	// a tie goes to the earlier bucket
	tie := leadtime.Summarize("all", []leadtime.Split{{Lead: 20, Seconds: [6]int64{0, 0, 5, 5, 0, 10}}, {Lead: 10, Seconds: [6]int64{0, 10, 0, 0, 0, 0}}})
	if bn, ok := tie.Bottleneck(); !ok || bn != leadtime.QuotaWait {
		t.Errorf("tie: %v %v, want quota wait (10 against unclassified's 10)", bn, ok)
	}
	// one ticket whose quota wait is unavailable: no bottleneck for the whole group, shares still printed
	u := leadtime.Summarize("all", []leadtime.Split{a, b, {ID: "c0012", Lead: 1, Seconds: [6]int64{0, 0, 0, 0, 1, 0}, Quota: leadtime.QuotaUntimed}})
	if u.Unavailable != 1 || u.Tickets != 3 {
		t.Errorf("unavailable %d of %d", u.Unavailable, u.Tickets)
	}
	if bn, ok := u.Bottleneck(); ok {
		t.Errorf("a group with an unavailable ticket named %v", bn)
	}
	if v, ok := u.Share(leadtime.QuotaUnavailable); !ok || v <= 0 {
		t.Errorf("unavailable share %v %v", v, ok)
	}
	// no lead time: no share and no bottleneck
	z := leadtime.Summarize("pickman", nil)
	if _, ok := z.Share(leadtime.HumanWait); ok {
		t.Error("a share of no lead time")
	}
	if _, ok := z.Bottleneck(); ok {
		t.Error("a bottleneck of no lead time")
	}
}

func TestF0532ApprovalWaitsFromTheLatestPreparedSpell(t *testing.T) {
	got := leadtime.ApprovalSpans([]int64{100, 150, 400, 900}, []int64{300, 500, 600, 1000, 1000})
	want := []leadtime.Span{
		{From: 150, To: 300, Bucket: leadtime.HumanWait, Source: "approval"},  // the later of two spells before it
		{From: 400, To: 500, Bucket: leadtime.HumanWait, Source: "approval"},  // only a spell after the previous approval
		{From: 900, To: 1000, Bucket: leadtime.HumanWait, Source: "approval"}, // 600 had no spell of its own; the second 1000 neither
	}
	if len(got) != len(want) {
		t.Fatalf("spans %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("span %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if s := leadtime.ApprovalSpans([]int64{50}, []int64{50}); len(s) != 0 {
		t.Errorf("a spell that starts at the approval waited nothing: %+v", s)
	}
	if s := leadtime.ApprovalSpans(nil, []int64{50}); len(s) != 0 {
		t.Errorf("an approval given before the design reached the history: %+v", s)
	}
	if s := leadtime.ApprovalSpans([]int64{900, 100}, []int64{1000, 300}); len(s) != 2 || s[0].From != 100 || s[1].From != 900 {
		t.Errorf("unsorted input: %+v", s)
	}
}

const f0532Doc = `---
id: c0020
---

# c0020: A ticket

## Design
- F9: not this section. Answer: no.

## Open to the human
- F1: first question. Answer: yes. Decision: which?
  Ruled (user, 2026-12-01): "the first".
- F2: second question. Answer: maybe.
- F3: third. Guessed (agent, 2026-12-02): G4
- design-review-002 F1: still open,
  over two lines.

## Verification log
- F8: not this section either.
`

func TestF0532BulletsCountsTheOpenToTheHumanSection(t *testing.T) {
	if total, waiting := leadtime.Bullets(f0532Doc); total != 4 || waiting != 2 {
		t.Errorf("bullets %d waiting %d, want 4 and 2", total, waiting)
	}
	for _, doc := range []string{"# x\n\n## Open to the human\nnone\n", "# x\n", "## Open to the human\n"} {
		if total, waiting := leadtime.Bullets(doc); total != 0 || waiting != 0 {
			t.Errorf("%q: %d %d", doc, total, waiting)
		}
	}
	ruled := strings.Replace(f0532Doc, "Answer: maybe.", "Answer: maybe. Ruled (user, 2026-12-03): \"no\".", 1)
	ruled = strings.Replace(ruled, "over two lines.", "over two lines. Ruled (user, 2026-12-03): \"yes\".", 1)
	if total, waiting := leadtime.Bullets(ruled); total != 4 || waiting != 0 {
		t.Errorf("all ruled: %d %d", total, waiting)
	}
}

func TestF0532OpenToTheHumanWaits(t *testing.T) {
	doc := func(bullets ...string) string {
		body := "none"
		if len(bullets) > 0 {
			body = strings.Join(bullets, "\n")
		}
		return "# c0021\n\n## Open to the human\n" + body + "\n"
	}
	open1 := "- F1: which? Decision: a or b"
	ruled1 := "- F1: which? Ruled (user, 2026-12-05): a"
	open2 := "- F2: and this?"
	got := leadtime.OpenSpans([]leadtime.DocVersion{
		{At: 200, Text: doc(open1)},                // opens
		{At: 100, Text: doc()},                     // out of order on purpose: read in time order
		{At: 300, Text: doc(open1)},                // still waiting
		{At: 400, Text: doc(ruled1)},               // ruled: closes at 400
		{At: 500, Text: doc(ruled1, open2)},        // a new waiting bullet: opens at 500
		{At: 700, Text: doc(ruled1, open2)},        // after the approval at 650 closed it, the same bullet does not reopen it
		{At: 800, Text: doc(ruled1, open2, open1)}, // one more waiting bullet: opens at 800
	}, []int64{50, 650}, 1000)
	want := []leadtime.Span{
		{From: 200, To: 400, Bucket: leadtime.HumanWait, Source: "open-to-human"},
		{From: 500, To: 650, Bucket: leadtime.HumanWait, Source: "open-to-human"},
		{From: 800, To: 1000, Bucket: leadtime.HumanWait, Source: "open-to-human"}, // still open after the last version: to end
	}
	if len(got) != len(want) {
		t.Fatalf("spans %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("span %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if s := leadtime.OpenSpans([]leadtime.DocVersion{{At: 10, Text: doc()}, {At: 20, Text: doc(ruled1)}}, nil, 99); len(s) != 0 {
		t.Errorf("never waiting: %+v", s)
	}
}

func TestF0532DispatchWaits(t *testing.T) {
	w := leadtime.Window{ID: "c0030", Start: 1000, End: 9000}
	attempts := []leadtime.Attempt{
		{Start: 5000, End: 5100, Outcome: "ok"},
		{Start: 1100, End: 1200, Outcome: "quota"},               // quota wait 1200..1500
		{Start: 1500, End: 1600, Outcome: "cap"},                 // quota wait 1600..2000
		{Start: 2000, End: 2100, Outcome: "ok", Questions: true}, // human wait 2100..3000
		{Start: 3000, End: 3100, Outcome: "cap-unknown"},         // quota wait 3100..4000 (the 3050 run started before it ended)
		{Start: 3050, End: 3060, Outcome: "ok"},
		{Start: 4000, End: 4100, Outcome: "stalled"}, // no wait: not a quota outcome
		{Start: 4200, End: 4300, Outcome: "failed"},
	}
	d := leadtime.Dispatch{Found: true, Since: 900, Attempts: attempts}
	spans, q := leadtime.DispatchSpans(d, w)
	if q != leadtime.QuotaComplete {
		t.Errorf("availability %v", q)
	}
	want := map[leadtime.Span]bool{
		{From: 1200, To: 1500, Bucket: leadtime.QuotaWait, Source: "quota"}:       true,
		{From: 1600, To: 2000, Bucket: leadtime.QuotaWait, Source: "cap"}:         true,
		{From: 2100, To: 3000, Bucket: leadtime.HumanWait, Source: "question"}:    true,
		{From: 3100, To: 4000, Bucket: leadtime.QuotaWait, Source: "cap-unknown"}: true,
	}
	if len(spans) != len(want) {
		t.Fatalf("spans %+v", spans)
	}
	for _, s := range spans {
		if !want[s] {
			t.Errorf("unexpected span %+v", s)
		}
	}

	// a wait no later attempt closes: unclosed in a closed window, the other waits still given; to End in an open one
	last := append(attempts[:0:0], attempts...)
	last = append(last, leadtime.Attempt{Start: 6000, End: 6100, Outcome: "quota"})
	spans, q = leadtime.DispatchSpans(leadtime.Dispatch{Found: true, Since: 900, Attempts: last}, w)
	if q != leadtime.QuotaUnclosed || len(spans) != 4 {
		t.Errorf("closed window: %v %+v", q, spans)
	}
	open := w
	open.Open = true
	spans, q = leadtime.DispatchSpans(leadtime.Dispatch{Found: true, Since: 900, Attempts: last}, open)
	if q != leadtime.QuotaComplete || len(spans) != 5 {
		t.Fatalf("open window: %v %+v", q, spans)
	}
	found := false
	for _, s := range spans {
		found = found || s == leadtime.Span{From: 6100, To: 9000, Bucket: leadtime.QuotaWait, Source: "quota"}
	}
	if !found {
		t.Errorf("open window: the running quota wait must reach the window's end: %+v", spans)
	}

	// what makes the record incomplete, in this order, and gives no span at all
	for _, c := range []struct {
		d    leadtime.Dispatch
		want leadtime.Quota
	}{
		{leadtime.Dispatch{Found: false, Unreadable: true, Since: 900, Attempts: attempts}, leadtime.QuotaMissing},
		{leadtime.Dispatch{Found: true, Unreadable: true, Since: 0, Attempts: attempts}, leadtime.QuotaUnreadable},
		{leadtime.Dispatch{Found: true, Since: 0, Attempts: attempts}, leadtime.QuotaUntimed},
		{leadtime.Dispatch{Found: true, Unlogged: true, Since: 900, Attempts: attempts}, leadtime.QuotaUntimed},
		{leadtime.Dispatch{Found: true, Since: 1001, Attempts: attempts}, leadtime.QuotaUntimed},
	} {
		spans, q := leadtime.DispatchSpans(c.d, w)
		if q != c.want || len(spans) != 0 {
			t.Errorf("%+v: %v %+v, want %v and no span", c.d, q, spans, c.want)
		}
	}
	// logging that began exactly at the window's start covers it
	if _, q := leadtime.DispatchSpans(leadtime.Dispatch{Found: true, Since: 1000}, w); q != leadtime.QuotaComplete {
		t.Errorf("since == start: %v", q)
	}
}

func TestF0532SpendRowSpans(t *testing.T) {
	for _, c := range []struct {
		name string
		row  leadtime.SpendRow
		want leadtime.Span
		ok   bool
	}{
		{"a gate run", leadtime.SpendRow{End: 1000, Wall: f0532Wall(120.4), Phase: "test", Unread: true, Runs: 1}, leadtime.Span{From: 880, To: 1000, Bucket: leadtime.MeasuredActive, Source: "spend"}, true},
		{"one ./zn run", leadtime.SpendRow{End: 1000, Wall: f0532Wall(9.6), Phase: "other", Unread: true, Runs: 1}, leadtime.Span{From: 990, To: 1000, Bucket: leadtime.MeasuredActive, Source: "spend"}, true},
		{"an idea row with its tokens", leadtime.SpendRow{End: 1000, Wall: f0532Wall(60), Phase: "idea", Runs: 1}, leadtime.Span{From: 940, To: 1000, Bucket: leadtime.MeasuredActive, Source: "spend"}, true},
		{"a build row whose session was not read (d0328)", leadtime.SpendRow{End: 1000, Wall: f0532Wall(300), Phase: "build", Unread: true, Runs: 1}, leadtime.Span{From: 700, To: 1000, Bucket: leadtime.UnmeasuredActive, Source: "spend"}, true},
		{"an old typed row", leadtime.SpendRow{End: 1000, Typed: 2.5, Phase: "build", Runs: 1}, leadtime.Span{From: 850, To: 1000, Bucket: leadtime.UnmeasuredActive, Source: "spend"}, true},
		{"several runs summed", leadtime.SpendRow{End: 1000, Wall: f0532Wall(50), Phase: "other", Unread: true, Runs: 3}, leadtime.Span{}, false},
		{"no wall and nothing typed", leadtime.SpendRow{End: 1000, Phase: "build", Unread: true, Runs: 1}, leadtime.Span{}, false},
		{"a zero wall", leadtime.SpendRow{End: 1000, Wall: f0532Wall(0.2), Phase: "test", Runs: 1}, leadtime.Span{}, false},
	} {
		got, ok := leadtime.SpendSpan(c.row)
		if ok != c.ok || got != c.want {
			t.Errorf("%s: %+v %v, want %+v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
