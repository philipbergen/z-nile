package board

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/guardutil"
	"znile/internal/cmd/query"
	"znile/internal/cmd/spendutil"
	"znile/internal/cmd/stateutil"
	"znile/internal/cmd/who"
	"znile/internal/gittest"
	"znile/internal/gitx"
)

func num64(f float64) *float64 { return &f }

func TestDepGraph(t *testing.T) {
	t.Parallel()
	units := DepUnits(
		[]RaftNode{
			{ID: "R0001", Issues: []string{"c0001"}, DependsOn: []string{"c0003", "c0004", "c0005", "c0001", "c0099"}},
			{ID: "R0002", Issues: []string{"c0003"}},
			{ID: "R0003", Done: true, Issues: []string{"c0004"}},
			{ID: "R0004", Issues: []string{"c0008"}, After: []string{"R0001", "R0003", "R0004"}},
		},
		[]IssueNode{
			{ID: "c0001", Raft: "R0001"}, {ID: "c0003"}, {ID: "c0004", Raft: "R0003", Done: true}, {ID: "c0005"},
			{ID: "c0006", DependsOn: []string{"c0001", "c0006", "c0007"}}, {ID: "c0007", Done: true}, {ID: "c0008", Raft: "R0004"},
		},
	)
	waits := make(map[string]string)
	for _, u := range units {
		waits[u.ID] = strings.Join(u.WaitsOn, " ")
	}
	want := map[string]string{"R0001": "R0002 c0005", "R0002": "", "R0004": "R0001", "c0005": "", "c0006": "R0001"}
	if len(waits) != len(want) {
		t.Errorf("units = %v", waits)
	}
	for id, on := range want {
		if waits[id] != on {
			t.Errorf("%s waits on %q, want %q", id, waits[id], on)
		}
	}
	unblocks := DepUnblocks(units)
	if unblocks["R0002"] != 3 || unblocks["R0001"] != 2 || unblocks["c0006"] != 0 {
		t.Errorf("unblocks = %v", unblocks)
	}
	if got := DepOrder([]string{"c0006", "c0005", "R0002"}, unblocks); !slices.Equal(got, []string{"R0002", "c0005", "c0006"}) {
		t.Errorf("order = %v", got)
	}
	if got := DepClosure(units, "c0006"); !slices.Equal(got, []string{"R0001", "R0002", "c0005", "c0006"}) {
		t.Errorf("closure = %v", got)
	}
	if got := DepClosure(units, "c0007"); len(got) != 0 {
		t.Errorf("a done issue is no unit, its closure = %v", got)
	}
}

func TestDepBandsCycle(t *testing.T) {
	t.Parallel()
	bands, cyclic := DepBands([]DepUnit{
		{ID: "a"}, {ID: "b", WaitsOn: []string{"a", "gone"}}, {ID: "x", WaitsOn: []string{"y"}}, {ID: "y", WaitsOn: []string{"x"}}, {ID: "z", WaitsOn: []string{"x"}},
	})
	if bands["a"] != 0 || bands["b"] != 1 || bands["x"] != 2 || bands["y"] != 2 || bands["z"] != 2 {
		t.Errorf("bands = %v", bands)
	}
	if !slices.Equal(cyclic, []string{"x", "y"}) {
		t.Errorf("cyclic = %v: z waits behind the cycle and is not on it", cyclic)
	}
}

func TestEncodeJSON(t *testing.T) {
	t.Parallel()
	var unset *Live
	got, err := EncodeJSON(map[string]any{
		"b": "a<b>&\"\\\n\x01\x7f", "a": []string{}, "c": 12.50, "d": 3.0, "e": unset, "f": nil, "g": map[string]int{}, "h": Ratios{},
		"i": ColumnBand{IDs: []string{"x"}}, "j": ChartRange{Key: "k", Days: 3}, "k": []string(nil), "l": true,
	})
	want := `{"a":[],"b":"a\u003cb>&\"\\\n\u0001\u007f","c":12.5,"d":3,"g":[],"h":[],"i":{"ids":["x"]},"j":{"key":"k","label":""},"k":[],"l":true}`
	if err != nil || got != want {
		t.Errorf("EncodeJSON = %s, %v\nwant %s", got, err, want)
	}
	if _, err := EncodeJSON(map[int]int{1: 1}); err == nil {
		t.Error("a map with number keys was written")
	}
}

func TestStatsBuckets(t *testing.T) {
	t.Parallel()
	month := StatsBuckets("month", "2024-03-31")
	if len(month) != 32 || month[0] != (StatsBucket{"2024-02-29", "2024-03-01", "Feb 29"}) {
		t.Errorf("month starts at %+v and has %d days: a month back is clamped to its last day", month[0], len(month))
	}
	quarter := StatsBuckets("quarter", "2027-01-03")
	if last := quarter[len(quarter)-1]; last != (StatsBucket{"2026-12-28", "2027-01-04", "W53"}) {
		t.Errorf("last week = %+v", last)
	}
	year := StatsBuckets("year", "2026-12-13")
	if len(year) != 13 || year[0] != (StatsBucket{"2025-12-01", "2026-01-01", "Dec 25"}) {
		t.Errorf("year = %d buckets from %+v", len(year), year[0])
	}
	if StatsFloor("2026-12-13", "week") != "2026-12-07" || StatsFloor("2026-12-13", "quarter") != "2026-10-01" || StatsFloor("no", "year") != "" {
		t.Error("StatsFloor is wrong")
	}
}

func TestStatsCompute(t *testing.T) {
	t.Parallel()
	items := []StatsItem{
		{ID: "d0001", Type: "defect", Opened: "2026-12-01", Closed: "2026-12-03", Spells: []spendutil.Spell{
			{State: "new", From: "2026-12-01T00:00:00Z", To: "2026-12-02T12:00:00Z"}, {State: "active", From: "2026-12-02T12:00:00Z"},
		}},
		{ID: "f0001", Type: "feature", Opened: "2026-12-02", Closed: "2026-12-03"},
		{ID: "f0002", Type: "feature", Opened: "2026-12-02", Closed: "2026-12-04"},
	}
	s := StatsCompute(items, []StatsSpend{{Type: "defect", Day: "2026-12-03", Added: 5, Removed: 7, Minutes: 1.25}}, "2026-12-05", true)
	w := s.Periods.Week
	if w.Opened.All != 3 || w.Net.All != 0 || w.Minutes.All != 1.3 || w.NetLines.Defect != -2 {
		t.Errorf("week = %+v", w)
	}
	if w.Ratios.DefectCount == nil || *w.Ratios.DefectCount != 33.3 || w.Ratios.ChoreTime == nil || *w.Ratios.ChoreTime != 0 {
		t.Errorf("ratios = %+v", w.Ratios)
	}
	if d := s.Durations["new"].Defect; d.N != 1 || *d.Mean != 1.5 || s.Durations["active"].All.N != 0 {
		t.Errorf("durations = %+v: a spell that has not ended has none", s.Durations)
	}
	if got := StatsCompute(items, nil, "2026-12-05", false); len(got.Durations) != 0 {
		t.Error("durations without history")
	}
	if got := StatsCompute(nil, nil, "", true); got.Periods != nil || got.Today != "" {
		t.Errorf("no dated data = %+v", got)
	}
}

func TestChartSVG(t *testing.T) {
	t.Parallel()
	two := []ChartSeries{{Key: "a", Label: "A<", Values: []*float64{num64(1), num64(3)}}, {Key: "b", Label: "B", Values: []*float64{num64(2), nil}}}
	svg := ChartSVG(two, ChartOptions{ID: "i", Title: "T", Unit: "u", Labels: []string{"x", "y"}, Kind: "stacked"})
	for _, want := range []string{
		`viewBox="0 0 640 200"><title>T</title>`, `<title>A&lt;, x: 1 u</title>`, `<title>B, x: 2 u</title>`, `<g class="legend">`,
		// 154 high with the legend, an axis of 0 to 3: the 2 sits on the 1 with 2px between them
		`<rect class="mark ser-a" x="45" y="114.7" width="290" height="51.3">`, `<rect class="mark ser-b" x="45" y="10" width="290" height="102.7">`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("the chart has no %s:\n%s", want, svg)
		}
	}
	if strings.Contains(svg, "B, y") {
		t.Error("a value that is not there is drawn")
	}
	lines := ChartSVG([]ChartSeries{{Key: "a", Label: "A", Values: []*float64{num64(1), nil, num64(2)}}}, ChartOptions{Labels: []string{"x", "y", "z"}, Kind: "lines"})
	if strings.Count(lines, "M ") != 2 || strings.Contains(lines, "legend") {
		t.Errorf("a gap lifts the pen, and one series has no legend:\n%s", lines)
	}
	if got := ChartSVG(nil, ChartOptions{Kind: "bars"}); !strings.Contains(got, ">no data</text>") {
		t.Errorf("an empty chart = %s", got)
	}
}

func TestColumns(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		stage    string
		launched bool
		want     string
	}{{"new", false, "ticket"}, {"preparing", false, "design"}, {"prepared", false, "raft"}, {"active", false, "ready"}, {"active", true, "run"}, {"done", true, "done"}} {
		if got, err := ColumnOf(c.stage, c.launched); err != nil || got != c.want {
			t.Errorf("ColumnOf(%s, %v) = %s, %v", c.stage, c.launched, got, err)
		}
	}
	if _, err := ColumnOf("closed", false); err == nil {
		t.Error("a closed issue has a column")
	}
	bands := BandsOf([]ColumnCard{{"c0003", ""}, {"c0002", "R0002"}, {"c0001", "R0002"}, {"c0004", "R0001"}})
	if len(bands) != 3 || bands[0].Raft != "R0001" || !slices.Equal(bands[1].IDs, []string{"c0001", "c0002"}) || bands[2].Raft != "" {
		t.Errorf("bands = %+v", bands)
	}
	if Age(num64(5), num64(3)) == nil || *Age(num64(5), num64(3)) != 0 || Age(nil, num64(3)) != nil {
		t.Error("an age is never negative, and unknown without both times")
	}
}

func TestWeeklySeries(t *testing.T) {
	t.Parallel()
	asOf, _ := RowInstant("2026-12-13 12:00")
	week, _ := RowInstant("2026-12-06 23:59") // the Sunday before: the week of Nov 30
	rounds := RoundsByWeek([]Landed{{At: week, Design: 2, Code: 1}, {At: asOf + 1, Design: 9}}, asOf, 7)
	if !slices.Equal(rounds.Labels, []string{"Nov 30", "Dec 7"}) || *rounds.Series[0].Values[0] != 2 || *rounds.Series[0].Values[1] != 0 {
		t.Errorf("rounds = %+v", rounds)
	}
	rows := []TokenRow{
		{At: week, Phase: "code-review", Tokens: 11_000}, {At: week, Phase: "deliver", Tokens: 5, Model: "x"}, {At: week, Phase: "design-review", Tokens: 1, Model: "z"},
	}
	for i := range maxModels + 1 {
		rows = append(rows, TokenRow{At: week, Phase: "code-review", Tokens: int64(100 - i), Model: string(rune('a' + i))})
	}
	tokens := TokensByWeek(rows, asOf, 0)
	if n := len(tokens.Series); n != maxModels+2 || tokens.Series[0].Label != "a" || *tokens.Series[n-2].Values[0] != 93 || tokens.Series[n-1].Key != "unrecorded" {
		t.Errorf("tokens = %+v", tokens.Series)
	}
	scaled, unit := Scaled(tokens, "tokens")
	if unit != "k tokens" || *scaled.Series[maxModels+1].Values[0] != 11 || *scaled.Series[0].Values[0] != 0.1 {
		t.Errorf("scaled to %s: %v", unit, *scaled.Series[0].Values[0])
	}
	if _, unit := Scaled(rounds, "rounds"); unit != "rounds" {
		t.Errorf("small numbers are scaled to %s", unit)
	}
	if _, ok := RowInstant("soon"); ok {
		t.Error("a text with no day has an instant")
	}
}

func TestLiveView(t *testing.T) {
	t.Parallel()
	if Slim(nil) != nil || len((*Live)(nil).Holders()) != 0 {
		t.Error("a layer that did not answer holds something")
	}
	at := 1797233074.0 // 2026-12-13 23:24 PST
	live := Slim(&stateutil.Snapshot{At: int64(at), Workers: []any{
		map[string]any{"id": "w2", "cli": "agy", "state": "lost", "lost_since": at - 60, "can": []any{"code/high"}},
		map[string]any{"id": "w1", "cli": "claude", "state": "idle", "account": "main", "heard": at, "can": []any{"e/x", "d/x", "c/x", "b/x", "a/x"}}, "junk",
	}, Claims: []any{map[string]any{"unit": "c0001", "activity": "code", "worker": "w2", "raft": "R0001", "since": at - 86400}}})
	want := []string{
		"w1 claude (account main) idle heard 23:24 PST can a,b,c,d, +1 more (5 pairs)",
		"w2 agy working, quiet since 23:23 PST on c0001 code since Dec 12 23:24 PST heard never can code (1 pair)",
	}
	if got := live.WorkerLines(); !slices.Equal(got, want) {
		t.Errorf("worker lines = %q", got)
	}
	if held := live.Holders(); !slices.Equal(held["R0001"], []string{"agy w2"}) || !slices.Equal(held["c0001"], []string{"agy w2"}) {
		t.Errorf("holders = %v", held)
	}
	if got := live.HeldLines("", true); len(got) != 1 || !strings.HasSuffix(got[0], "free it with zn live release --worker w2") {
		t.Errorf("held lines = %q", got)
	}
	if got := live.HeldLines("w2", false); len(got) != 0 {
		t.Errorf("a worker's own claims are shown to it: %q", got)
	}
	if got := Pacific(1781000000, 1781000000); got != "03:13 PDT" {
		t.Errorf("summer time = %q", got)
	}
}

func TestBranchOf(t *testing.T) {
	t.Parallel()
	facts := checkoutFacts{refs: []branchRef{{"R0001-old", 5}, {"R0001/1/c0001", 20}, {"R0001/2/c0002", 8}, {"R0002-slug", 20}}}
	for _, c := range []struct {
		id    string
		since *float64
		want  string
	}{{"R0001", nil, "R0001/2/c0002"}, {"R0001", num64(10), "R0001/1/c0001"}, {"R0002", nil, "R0002-slug"}, {"R0001", num64(20), ""}} {
		if got := facts.branchOf(c.id, c.since); got != c.want {
			t.Errorf("branchOf(%s) = %q, want %q", c.id, got, c.want)
		}
	}
}

func TestBodyOf(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{"---\nid: x\n---\n\n# x\n": "# x\n", "no front": "no front", "---\nopen": "---\nopen", "---\n---": ""} {
		if got := bodyOf(text); got != want {
			t.Errorf("bodyOf(%q) = %q, want %q", text, got, want)
		}
	}
}

// checkout makes a tracker with no git: one raft of two issues, a done one, a closed one and a raft folded into the first.
func checkout(t *testing.T) (string, guardutil.Env, *bytes.Buffer) {
	t.Helper()
	root := t.TempDir()
	for _, from := range []string{MarkedPath, TemplatePath} {
		// read from the z-nile home above the module, never the checkout above it: AC7 of c0524 runs a copy of go/ with
		// its home's files beside it
		// affected: z-nile/vendor/marked.umd.js, z-nile/templates/board.html
		raw, err := os.ReadFile(filepath.Join("../../../..", strings.TrimPrefix(from, "z-nile/")))
		if err != nil {
			t.Fatal(err)
		}
		put(t, root, from, string(raw))
	}
	doc := func(id, front, body string) string {
		return "---\nid: " + id + "\n" + front + "\n---\n\n" + body + "\n"
	}
	put(t, root, "z-nile/projects.toml", "[[project]]\nname = \"p\"\nroot = \".trackers/p\"\n")
	put(t, root, ".trackers/p/tributaries.toml", "[[tributary]]\nname = \"a\"\npurpose = \"pa\"\n")
	put(t, root, ".trackers/p/rafts/active/R0001/R0001.md", doc("R0001", "type: chore\ntitle: The raft\ntributary: nowhere", "# R0001"))
	put(t, root, ".trackers/p/rafts/active/R0001/review-001.md", "x")
	put(t, root, ".trackers/p/rafts/retired/R0002/R0002.md", doc("R0002", "title: Folded\nretired: R0001", ""))
	put(t, root, ".trackers/p/rafts/retired/R0002/design-review-001.md", "x")
	put(t, root, ".trackers/p/issues/active/c0001/c0001.md", doc("c0001", "type: chore\ntitle: One\nraft: R0001\ndepends_on: [c0003]\ntributary: a", "</script>"))
	put(t, root, ".trackers/p/issues/active/c0001/questions.md", "?")
	put(t, root, ".trackers/p/issues/active/d0002/d0002.md", doc("d0002", "type: defect\ntitle: Two\nraft: R0001\ncreated: 2026-12-01", ""))
	put(t, root, ".trackers/p/issues/c0003/c0003.md", doc("c0003", "type: chore\ntitle: Three", ""))
	put(t, root, ".trackers/p/issues/c0004/c0004.md", doc("c0004", "type: chore\ntitle: Never\nstatus: closed-quiet-copper-falcon", ""))
	put(t, root, ".trackers/p/issues/done/c0005/c0005.md", doc("c0005", "type: chore\ntitle: Landed", ""))
	put(t, root, ".trackers/p/issues/done/c0005/spend.md", "not a ledger |\n| broken")
	var errOut bytes.Buffer
	return root, guardutil.Env{RepoRoot: root, Environ: []string{"ZN_LIVE=off"}, Stdout: &bytes.Buffer{}, Stderr: &errOut}, &errOut
}

func put(t *testing.T, root, rel, text string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildHTML(t *testing.T) {
	t.Parallel()
	root, env, _ := checkout(t)
	page, m, dropped, err := BuildHTML(context.Background(), env, root, Deps{})
	if err != nil {
		t.Fatal(err)
	}
	raft := m.Rafts[0]
	if raft.Label != "mix" || !raft.Asks || raft.Command != "/z-code R0001" || raft.Rounds != (Rounds{Design: 1, Code: 1}) {
		t.Errorf("raft = %+v", raft)
	}
	if !slices.Equal(raft.WaitsOn, []string{"c0003"}) || *raft.Band != 1 || raft.TopLevel || !slices.Equal(raft.Themes, []string{"a"}) {
		t.Errorf("raft waits on %v, band %v, themes %v", raft.WaitsOn, raft.Band, raft.Themes)
	}
	loose := m.Issues[1]
	if loose.ID != "c0003" || loose.Unblocks != 1 || !slices.Equal(loose.Dependents, []string{"R0001"}) || loose.Command != "/z-design c0003" {
		t.Errorf("issue in no raft = %+v", loose)
	}
	if row := m.Tributaries["p"][0]; row.Name != "a" || row.Waiting != 1 {
		t.Errorf("tributaries = %+v: a raft whose member asks waits on the owner", m.Tributaries)
	}
	if len(m.Issues) != 4 || len(dropped) != 2 || dropped[0].ID != "R0002" || dropped[1].State != "closed" {
		t.Errorf("issues %d, dropped %+v", len(m.Issues), dropped)
	}
	if len(m.Problems) != 2 || !strings.Contains(m.Problems[0], "c0005/spend.md does not parse") ||
		!strings.Contains(m.Problems[1], "R0001.md: R0001 has tributary: nowhere") {
		t.Errorf("problems = %q", m.Problems)
	}
	if m.History || m.Stats.Today != "2026-12-01" {
		t.Errorf("history %v, today %q", m.History, m.Stats.Today)
	}
	if strings.Contains(page, "{{DATA}}") || strings.Contains(page, `"body":"</script>`) || !strings.Contains(page, `\u003c/script>`) {
		t.Error("a document's text can end the page's script")
	}
	for _, i := range m.Issues {
		if i.ID == "c0004" {
			t.Error("closed issue c0004 must stay out of m.Issues")
		}
	}
	if len(m.Closed) != 2 || m.Closed[0].ID != "R0002" || m.Closed[0].Stage != "closed" || m.Closed[0].Reason != "retired" ||
		m.Closed[1].ID != "c0004" || m.Closed[1].Stage != "closed" || m.Closed[1].Reason != "closed" {
		t.Errorf("closed = %+v", m.Closed)
	}
	again, _, _, err := BuildHTML(context.Background(), env, root, Deps{})
	if err != nil || again != page {
		t.Errorf("the same tracker gave another page (%v)", err)
	}
}

// The template has one place, z-nile/templates/board.html: the engine's old place is never read (R0319
// final-review-001 F9), and a template that cannot be read is an error.
func TestTemplateHasOnePlace(t *testing.T) {
	t.Parallel()
	root, env, _ := checkout(t)
	if _, _, _, err := BuildHTML(context.Background(), env, root, Deps{}); err != nil {
		t.Errorf("the template's place: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "z-nile/engine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, TemplatePath), filepath.Join(root, "z-nile/engine/board.html")); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := BuildHTML(context.Background(), env, root, Deps{}); err == nil {
		t.Error("a template at the retired engine's place was read")
	}
	if err := os.Mkdir(filepath.Join(root, TemplatePath), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := BuildHTML(context.Background(), env, root, Deps{}); err == nil {
		t.Error("a template that is there and cannot be read was taken")
	}
	put(t, root, MarkedPath, "evil()")
	if _, _, _, err := BuildHTML(context.Background(), env, root, Deps{}); err == nil || !strings.Contains(err.Error(), "pinned") {
		t.Errorf("another marked build was taken: %v", err)
	}
}

func TestRenderPlaceholders(t *testing.T) {
	t.Parallel()
	m := &Model{NoPass: "a<b", Problems: []string{"{{STATS}}"}}
	page, err := Render(m, "1{{MARKED}}2{{NOTICE}}3{{STATS}}4{{DATA}}5", "x{{DATA}}\n//# sourceMappingURL=y\n")
	if err != nil || !strings.HasPrefix(page, "1x{{DATA}}\n2<p class=\"note\" id=\"no-pass\">a&lt;b</p>3") || !strings.HasSuffix(page, "}5") || !strings.Contains(page, `"{{STATS}}"`) {
		t.Errorf("page = %.200q, %v", page, err)
	}
	if _, err := Render(m, "{{NOTICE}}{{MARKED}}{{STATS}}{{DATA}}", ""); err == nil {
		t.Error("placeholders out of order were taken")
	}
}

func TestWriteMainBoardHTMLRefusesLink(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := WriteMainBoardHTML(root, "p"); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(other, ".cache")); err != nil {
		t.Fatal(err)
	}
	if err := WriteMainBoardHTML(other, "p"); err == nil {
		t.Error("the page was written through a link")
	}
}

func TestRunOutput(t *testing.T) {
	t.Parallel()
	root, env, errOut := checkout(t)
	out := env.Stdout.(*bytes.Buffer)
	if code := Run(context.Background(), env, []string{"-O", "--out", "sub/p.html"}, Deps{}); code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if want := root + "/sub/p.html\n"; out.String() != want || !guardutil.IsFile(root+"/sub/p.html") {
		t.Errorf("printed %q, want %q", out, want)
	}
	// an opener that fails is a warning, and the page stands. Only this one is on PATH: no test opens a window
	bin := t.TempDir()
	for _, name := range []string{"open", "xdg-open"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env.Environ = append(env.Environ, "PATH="+bin)
	if code := Run(context.Background(), env, nil, Deps{}); code != 0 || !strings.Contains(errOut.String(), "the page is written") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	for _, bad := range [][]string{{"x"}, {"--out", ""}, {"--out", "-x"}, {"--open", "-O"}} {
		if code := Run(context.Background(), env, bad, Deps{}); code == 0 {
			t.Errorf("board %q was accepted", bad)
		}
	}
}

// TestRefreshOrder pins that the approval facts are made before the themes facts, which count what those list, and that one that fails
// is a warning alone.
func TestRefreshOrder(t *testing.T) {
	t.Parallel()
	root, env, errOut := checkout(t)
	live := filepath.Join(t.TempDir(), "live")
	env.Environ = append(env.Environ, "ZN_LIVE_DIR="+live)
	themesAtApproval := true
	deps := Deps{RefreshApprovals: func(context.Context, guardutil.Env, string) error {
		themesAtApproval = guardutil.IsFile(filepath.Join(live, "themes.json"))
		return errors.New("no approvals\nmore")
	}}
	if err := RefreshMainCheckout(context.Background(), env, root, deps); err != nil {
		t.Fatal(err)
	}
	if themesAtApproval || !guardutil.IsFile(filepath.Join(live, "themes.json")) {
		t.Error("the themes facts were not written after the approval facts")
	}
	if got := errOut.String(); got != "warning: approval facts not refreshed (no approvals): the app's Approvals view keeps showing the earlier facts\n" {
		t.Errorf("warnings = %q", got)
	}
	if guardutil.IsFile(filepath.Join(live, "units.json")) {
		t.Error("a tree that git does not call the main checkout wrote the units index")
	}
}

func TestIssueRiskAndSince(t *testing.T) {
	t.Parallel()
	root, env, _ := checkout(t)
	put(t, root, ".trackers/p/issues/c0006/c0006.md", "---\nid: c0006\ntype: chore\ntitle: Easy\nrisk: easy\n---\n\n")
	put(t, root, ".trackers/p/issues/c0007/c0007.md", "---\nid: c0007\ntype: chore\ntitle: Risky\nrisk: risky\n---\n\n")
	put(t, root, ".trackers/p/issues/c0008/c0008.md", "---\nid: c0008\ntype: chore\ntitle: Bad\nrisk: extreme\n---\n\n")
	_, m, _, err := BuildHTML(context.Background(), env, root, Deps{})
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]Issue, len(m.Issues))
	for _, i := range m.Issues {
		byID[i.ID] = i
	}
	if byID["c0003"].Risk != "normal" || byID["c0006"].Risk != "easy" || byID["c0007"].Risk != "risky" || byID["c0008"].Risk != "" {
		t.Errorf("risks = c0003:%q c0006:%q c0007:%q c0008:%q", byID["c0003"].Risk, byID["c0006"].Risk, byID["c0007"].Risk, byID["c0008"].Risk)
	}
	// Verify open vs closed history spells for since via collector.sinceOf.
	c := &collector{
		history: &spendutil.ParsedHistory{
			Spells: map[string][]spendutil.Spell{
				"open":   {{State: "new", From: "2026-01-15T12:00:00Z"}},
				"closed": {{State: "new", From: "2026-01-15T12:00:00Z", To: "2026-01-16T12:00:00Z"}},
				"badts":  {{State: "new", From: "not-a-timestamp"}},
			},
		},
	}
	if got := c.sinceOf("open"); got == nil || *got != 1768478400 {
		t.Errorf("open since = %v, want 1768478400", got)
	}
	if got := c.sinceOf("closed"); got != nil {
		t.Errorf("closed since = %v, want nil", *got)
	}
	if got := c.sinceOf("badts"); got != nil {
		t.Errorf("badts since = %v, want nil", *got)
	}
	if got := c.sinceOf("none"); got != nil {
		t.Errorf("none since = %v, want nil", *got)
	}
}

func TestTrackerModelCarriesOwnership(t *testing.T) {
	t.Parallel()
	m := &Model{
		Projects: []Project{{Name: "z-nile", Root: ".trackers/z-nile"}},
		Tributaries: map[string][]query.TributaryRow{
			"z-nile": {
				{Name: "ui", Purpose: "UI", Deadline: "2027-01-15", POC: "philip", Assignees: []string{"alice"}},
			},
		},
		Issues: []Issue{
			{ID: "f0001", Project: "z-nile", State: "backlog", Tributary: "ui", Themes: []string{"ui"}, Assignees: []string{"bob"}},
		},
	}
	tm := m.trackerModel(nil)
	if len(tm.Themes) != 1 || tm.Themes[0].Deadline != "2027-01-15" || tm.Themes[0].POC != "philip" || !slices.Equal(tm.Themes[0].Assignees, []string{"alice"}) {
		t.Fatalf("tm.Themes = %+v", tm.Themes)
	}
	if len(tm.Issues) != 1 || !slices.Equal(tm.Issues[0].Assignees, []string{"bob"}) {
		t.Fatalf("tm.Issues = %+v", tm.Issues)
	}
}

func TestBoardClosedItemsRenderJS(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	// affected: local (reads z-nile/templates/board.html relative to package dir; covered by TestBoardClosedItemsRenderJS)
	tplPath, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "templates", "board.html"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(tplPath)
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)
	const openTag = "<script>\n"
	const closeTag = "\n</script>\n</body>"
	start := strings.Index(html, openTag)
	end := strings.Index(html, closeTag)
	if start < 0 || end < 0 || end <= start {
		t.Fatalf("could not extract inline script from %s", tplPath)
	}
	script := html[start+len(openTag) : end]

	m := &Model{
		InitialView: "board",
		Projects: []Project{
			{Name: "alpha", Root: ".trackers/alpha"},
			{Name: "beta", Root: ".trackers/beta"},
			{Name: "gamma", Root: ".trackers/gamma"},
		},
		Windows: []int{7},
		Window:  7,
		Ranges:  []ChartRange{{Key: "4w", Label: "4w"}},
		Range:   "4w",
		Rafts:   []Raft{},
		Issues:  []Issue{},
		Closed: []ClosedItem{
			{ID: "c0002", Kind: "issue", Title: "Closed alpha issue", Project: "alpha", Stage: "closed", Reason: "closed"},
			{ID: "R0002", Kind: "raft", Title: "Retired alpha raft", Project: "alpha", Stage: "closed", Reason: "retired"},
			{ID: "c0099", Kind: "issue", Title: "Closed beta issue", Project: "beta", Stage: "closed", Reason: "closed"},
		},
		Columns: map[string]map[string][]ColumnBand{
			"alpha": {},
			"beta":  {},
			"gamma": {},
		},
		Tributaries: map[string][]query.TributaryRow{},
		Charts:      map[string]ProjectCharts{},
		Stats:       Stats{Today: "2026-12-28"},
	}
	modelJSON, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	harness := `
const modelJSON = process.env.BOARD_MODEL_JSON;
function makeEl(id) {
  const attrs = {};
  const handlers = {};
  return {
    id,
    innerHTML: "",
    textContent: id === "board-data" ? modelJSON : "",
    value: "",
    className: "",
    hidden: false,
    classList: { toggle() {}, add() {}, remove() {} },
    setAttribute(k, v) { attrs[k] = String(v); if (k === "hidden") this.hidden = true; },
    removeAttribute(k) { delete attrs[k]; if (k === "hidden") this.hidden = false; },
    hasAttribute(k) { return Object.prototype.hasOwnProperty.call(attrs, k); },
    getAttribute(k) { return Object.prototype.hasOwnProperty.call(attrs, k) ? attrs[k] : null; },
    addEventListener(ev, fn) { (handlers[ev] = handlers[ev] || []).push(fn); },
    trigger(ev, target) { (handlers[ev] || []).forEach(fn => fn({ target, preventDefault() {} })); },
    querySelectorAll() { return []; },
    focus() {},
    select() {},
  };
}
const els = {};
global.document = {
  getElementById(id) { return els[id] || (els[id] = makeEl(id)); },
  addEventListener() {},
};
global.location = { hash: "" };
global.history = { replaceState() {} };
global.marked = { use() {}, parse(s) { return s; } };
global.localStorage = { getItem() { return null; }, setItem() {} };
` + script + `
function switchProject(name) {
  const p = document.getElementById("projects");
  p.trigger("click", {
    closest(sel) {
      if (sel === "button[data-project]") {
        return { getAttribute(k) { return k === "data-project" ? name : null; } };
      }
      return null;
    },
  });
}
const closed = document.getElementById("closed-items");
const results = {};
for (const name of ["alpha", "beta", "gamma"]) {
  switchProject(name);
  results[name] = { hidden: closed.hasAttribute("hidden"), html: closed.innerHTML };
}
console.log(JSON.stringify(results));
`
	cmd := exec.Command(node, "-e", harness)
	cmd.Env = append(os.Environ(), "BOARD_MODEL_JSON="+string(modelJSON))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node failed: %v\n%s", err, out)
	}
	var got map[string]struct {
		Hidden bool   `json:"hidden"`
		HTML   string `json:"html"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("unmarshal node output %q: %v", out, err)
	}
	alpha := got["alpha"]
	if alpha.Hidden {
		t.Errorf("alpha #closed-items must not be hidden; got %+v", alpha)
	}
	for _, want := range []string{"Closed (2)", "c0002", "R0002", `badge s-closed`, ">closed<", ">retired<"} {
		if !strings.Contains(alpha.HTML, want) {
			t.Errorf("alpha #closed-items HTML missing %q: %s", want, alpha.HTML)
		}
	}
	if strings.Contains(alpha.HTML, "c0099") {
		t.Errorf("alpha #closed-items must exclude beta item c0099: %s", alpha.HTML)
	}
	beta := got["beta"]
	if beta.Hidden || !strings.Contains(beta.HTML, "c0099") || strings.Contains(beta.HTML, "c0002") {
		t.Errorf("beta #closed-items unexpected: %+v", beta)
	}
	gamma := got["gamma"]
	if !gamma.Hidden || gamma.HTML != "" {
		t.Errorf("gamma #closed-items must be hidden and empty: %+v", gamma)
	}
}

func TestProvItemsReusesBusSpend(t *testing.T) {
	t.Parallel()
	r := &reader{
		dir: t.TempDir(),
		issues: []rawItem{
			{
				id:  "c0010",
				dir: ".trackers/z-nile/issues/c0010",
				committedSpend: []spendutil.Row{
					{When: "2026-12-01 10:00", Phase: "prep", Model: "m1"},
				},
			},
			{
				id:      "c0020",
				dir:     ".trackers/z-nile/issues/c0020",
				noSpend: true,
			},
		},
		rafts: []rawItem{
			{id: "R0010", dir: ".trackers/z-nile/rafts/R0010"},
		},
		busSpend: map[string][]spendutil.Row{
			"c0010": {
				{When: "2026-12-02 11:00", Phase: "build", Model: "m2"},
			},
		},
	}
	items := r.provItems()
	if len(items) != 2 {
		t.Fatalf("provItems len = %d; want 2 (c0010 and R0010, skipping noSpend c0020)", len(items))
	}
	if items[0].id != "c0010" || len(items[0].spend) != 2 {
		t.Fatalf("c0010 provItem = %+v; want 2 unioned spend rows", items[0])
	}
	if items[0].spend[0].Phase != "prep" || items[0].spend[1].Phase != "build" {
		t.Fatalf("c0010 spend phases = %+v; want prep then build", items[0].spend)
	}
	if items[1].id != "R0010" || !items[1].raft {
		t.Fatalf("raft provItem = %+v", items[1])
	}
}

func TestStreamBlobsAndFrontOfBytes(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := []string{"PATH=/usr/bin:/bin", "HOME=" + dir}
	gittest.Run(t, dir, env, "init", "-q", "-b", "main")
	docBody := "---\nid: c0010\nstatus: active-quiet-amber-otter\nraft: R0010\n---\n" + strings.Repeat("x", 4096) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "doc.md"), []byte(docBody), 0o644); err != nil {
		t.Fatal(err)
	}
	gittest.Run(t, dir, env, "add", "doc.md")
	gittest.Run(t, dir, env, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "add doc")

	specs := []string{"HEAD:doc.md", "HEAD:missing.md"}
	want, err := guardutil.BatchBlobs(context.Background(), dir, env, specs)
	if err != nil {
		t.Fatalf("BatchBlobs: %v", err)
	}

	// Fallback path (no session ReaderFor)
	gotFallback := make(map[string]string)
	if err := guardutil.StreamBlobs(context.Background(), dir, env, specs, func(spec string, data []byte) {
		gotFallback[spec] = string(data)
	}); err != nil {
		t.Fatalf("StreamBlobs fallback: %v", err)
	}
	if len(gotFallback) != len(want) || gotFallback["HEAD:doc.md"] != want["HEAD:doc.md"] {
		t.Fatalf("StreamBlobs fallback mismatch: got len=%d want len=%d", len(gotFallback), len(want))
	}

	// Session ReaderFor path
	sctx, end := gitx.StartSession(context.Background())
	defer end()
	gotSession := make(map[string]string)
	if err := guardutil.StreamBlobs(sctx, dir, env, specs, func(spec string, data []byte) {
		gotSession[spec] = string(data)
	}); err != nil {
		t.Fatalf("StreamBlobs session: %v", err)
	}
	if len(gotSession) != len(want) || gotSession["HEAD:doc.md"] != want["HEAD:doc.md"] {
		t.Fatalf("StreamBlobs session mismatch: got len=%d want len=%d", len(gotSession), len(want))
	}

	// FrontOfBytes parity with missing fence, normal frontmatter, and large body
	fm := who.FrontOfBytes([]byte(docBody))
	if fm.Status != "active-quiet-amber-otter" || fm.Raft != "R0010" {
		t.Fatalf("FrontOfBytes(docBody) = %+v", fm)
	}
	if got := who.FrontOfBytes([]byte("no frontmatter here\n")); got.Status != "" || got.Raft != "" {
		t.Fatalf("FrontOfBytes(no fence) = %+v; want empty", got)
	}
	if got := who.FrontOfBytes([]byte("---\nstatus: done\n")); got.Status != "" || got.Raft != "" {
		t.Fatalf("FrontOfBytes(unclosed) = %+v; want empty", got)
	}
	if got := who.FrontOfBytes([]byte("---\n---\nbody\n")); got.Status != "" || got.Raft != "" {
		t.Fatalf("FrontOfBytes(empty) = %+v; want empty", got)
	}
}

func TestEncodeJSONToAndRenderBytesParity(t *testing.T) {
	t.Parallel()
	type inner struct {
		A int      `json:"a"`
		B string   `json:"b,omitempty"`
		C []string `json:"c,omitempty"`
		D *int     `json:"d"`
		E string   `json:"-"`
	}
	type sample struct {
		Z string         `json:"z"`
		A inner          `json:"a"`
		M map[string]any `json:"m"`
	}
	empty := sample{
		Z: "hello <world>\n\"quoted\"\\\t\r\x01\x7f",
		A: inner{A: 7, E: "secret"},
		M: map[string]any{},
	}
	var buf bytes.Buffer
	if err := EncodeJSONTo(&buf, empty); err != nil {
		t.Fatalf("EncodeJSONTo: %v", err)
	}
	want, err := EncodeJSON(empty)
	if err != nil {
		t.Fatalf("EncodeJSON: %v", err)
	}
	if buf.String() != want {
		t.Fatalf("EncodeJSONTo != EncodeJSON:\ngot:  %s\nwant: %s", buf.String(), want)
	}
	expected := `{"a":{"a":7},"m":[],"z":"hello \u003cworld>\n\"quoted\"\\\t\r\u0001\u007f"}`
	if buf.String() != expected {
		t.Fatalf("EncodeJSONTo = %s\nwant: %s", buf.String(), expected)
	}

	m := &Model{Projects: []Project{{Name: "z-nile", Root: ".trackers/z-nile"}}}
	tmpl := "<div>{{MARKED}}|{{NOTICE}}|{{STATS}}|{{DATA}}</div>"
	gotBytes, err := RenderBytes(m, tmpl, "/* marked */")
	if err != nil {
		t.Fatalf("RenderBytes: %v", err)
	}
	wantStr, err := Render(m, tmpl, "/* marked */")
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if string(gotBytes) != wantStr {
		t.Fatalf("RenderBytes != Render:\ngot:  %s\nwant: %s", gotBytes, wantStr)
	}

	// WriteMainBoardHTMLBytes preserves .cache symlink refusal
	tmp := t.TempDir()
	link := filepath.Join(tmp, ".cache")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Fatal(err)
	}
	if err := WriteMainBoardHTMLBytes(tmp, []byte("ok")); err == nil {
		t.Fatal("WriteMainBoardHTMLBytes allowed symlink .cache")
	}
}
