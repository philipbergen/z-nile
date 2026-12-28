package livefacts

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"znile/internal/cmd/query"
)

// TestInsideCodeCases reads the table of cases the page's renderer is tested on too.
func TestInsideCodeCases(t *testing.T) {
	t.Parallel()
	// affected: z-nile/tests/fixtures/inside-code-cases.json
	raw, err := os.ReadFile("../../../../tests/fixtures/inside-code-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Template string `json:"template"`
		Cases    []struct {
			Name     string          `json:"name"`
			Text     string          `json:"text"`
			Comments int             `json:"comments"`
			Fenced   []FencedHeading `json:"fenced"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Cases) == 0 {
		t.Fatal("the table has no cases")
	}
	templates := TemplateComments([]string{"## Design\n" + table.Template + "\n"})
	for _, c := range table.Cases {
		// serial: the cases share the parent's templates
		t.Run(c.Name, func(t *testing.T) {
			s := Sections(c.Text, templates)
			if s.Comments != c.Comments {
				t.Errorf("dropped %d comments, want %d", s.Comments, c.Comments)
			}
			if !slices.Equal(s.Fenced, list(c.Fenced)) {
				t.Errorf("fenced = %v, want %v", s.Fenced, c.Fenced)
			}
		})
	}
}

func TestCodeMap(t *testing.T) {
	t.Parallel()
	lines := []string{
		"```", "in", "~~~", "``", "```", // closes only at the same character, as long
		"para", "    not code in a paragraph", "", "    code", "",
		"- ~~~", "  in the item", "  ~~~", "out",
		"> ```", "> in", "gone with the quote",
		"``` a`b", "no fence: the info string holds a backtick",
		"\tnot after a blank line", "", "\ttab is code", "1234567890. ```",
	}
	inFence, inIndented := CodeMap(lines)
	var fenced, indented []int
	for i := range lines {
		if inFence[i] {
			fenced = append(fenced, i)
		}
		if inIndented[i] {
			indented = append(indented, i)
		}
	}
	if want := []int{0, 1, 2, 3, 4, 10, 11, 12, 14, 15}; !slices.Equal(fenced, want) {
		t.Errorf("in a fence: %v, want %v", fenced, want)
	}
	if want := []int{8, 21}; !slices.Equal(indented, want) {
		t.Errorf("indented code: %v, want %v", indented, want)
	}
}

func TestClips(t *testing.T) {
	t.Parallel()
	if got := ClipAt("aé", 2); got != "a..." {
		t.Errorf("ClipAt split a character: %q", got)
	}
	if got := ClipAt("ab", 2); got != "ab" {
		t.Errorf("ClipAt cut a text that fits: %q", got)
	}
	long := strings.Repeat("é", 300)
	if got := CapAt(long, 299); !strings.HasPrefix(got, strings.Repeat("é", 99)+"\n\n[first 99 of 300 characters") {
		t.Errorf("CapAt = %q", got)
	}
	if got := CapAt(long, 300); got != long {
		t.Error("CapAt cut a text that fits")
	}
	if got := CapAt(strings.Repeat("\xff", 300), 299); !strings.Contains(got, "[first 99 of 300 ") {
		t.Errorf("CapAt of bytes that are no text = %q", got)
	}
	if got := CloseFence("a\n```go\nx"); got != "a\n```go\nx\n```\n\n(the code continues in the ticket file)" {
		t.Errorf("CloseFence = %q", got)
	}
	if got := CloseFence("```\nx\n````"); got != "```\nx\n````" {
		t.Errorf("CloseFence closed a closed fence: %q", got)
	}
}

func TestBuildApprovals(t *testing.T) {
	t.Parallel()
	tokens := int64(5)
	entry := func(id, unit, tributary, state string) ApprovalEntry {
		return ApprovalEntry{Project: "p", ID: id, Unit: unit, Tributary: tributary, State: state, Hash: "h" + id}
	}
	first := entry("c0002", "R0001", "b", "waits")
	first.Lines = []string{"b", "nowhere", "a", "b"}
	first.Tokens = &tokens
	first.Sections = ExtractedSections{Acceptance: "AC"}
	facts := BuildApprovals(ApprovalInput{
		Themes: []ThemeDef{{Project: "p", Name: "a", Purpose: "pa"}, {Project: "p", Name: "b", Purpose: "pb"}},
		Entries: []ApprovalEntry{
			first, entry("c0001", "R0001", "b", "waits"), entry("c0003", "c0003", "", "waits"),
			entry("c0004", "c0004", "undefined", "waits"), entry("c0005", "c0005", "a", "clear"),
		},
	})
	var themes []string
	for _, th := range facts.Themes {
		themes = append(themes, th.ID)
	}
	if !slices.Equal(themes, []string{"b", query.TributaryUnsorted}) {
		t.Fatalf("themes = %v: file order, a theme with nothing waiting left out, unsorted last", themes)
	}
	raft := facts.Themes[0].Rafts[0]
	if raft.Single || len(raft.Tickets) != 2 || raft.Tickets[0].ID != "c0002" {
		t.Errorf("the raft does not keep its tickets in the queue's order: %+v", raft)
	}
	if !slices.Equal(raft.Themes, []string{"b", query.TributaryUnsorted, "a"}) {
		t.Errorf("raft themes = %v", raft.Themes)
	}
	if got := raft.Tickets[0].Extra; len(got) != 1 || got[0].Heading != "Acceptance criteria" {
		t.Errorf("extra = %v", got)
	}
	if raft.Tickets[0].Cost == nil || raft.Tickets[1].Cost != nil {
		t.Error("a cost nobody recorded must be left out")
	}
	if got := facts.Themes[1].Rafts; len(got) != 2 || !got[0].Single || !slices.Equal(got[0].Themes, []string{query.TributaryUnsorted}) {
		t.Errorf("unsorted = %+v", got)
	}
	text, err := EncodeApprovals(facts)
	if err != nil || strings.Contains(string(text), "null") {
		t.Errorf("the facts hold a null (%v): %s", err, text)
	}
	waiting, err := WaitingFromJSON(text)
	if err != nil || len(waiting.Units) != 3 || !waiting.Units["R0001"] {
		t.Errorf("waiting = %v, %v", waiting, err)
	}
	path := filepath.Join(t.TempDir(), FactsFile)
	if err := os.WriteFile(path, text, 0o600); err != nil {
		t.Fatal(err)
	}
	if pairs, ok := PriorApprovalPairs(path); !ok || !slices.Equal(pairs, ApprovalPairs(facts)) {
		t.Errorf("prior pairs = %v, %v", pairs, ok)
	}
	// f0588: changing a theme's project key (e.g. legacy ".trackers/p" vs "p") changes ApprovalPairs.
	stale := strings.ReplaceAll(string(text), `"project":"p"`, `"project":".trackers/p"`)
	stalePath := filepath.Join(t.TempDir(), FactsFile)
	if err := os.WriteFile(stalePath, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	if pairs, ok := PriorApprovalPairs(stalePath); !ok || slices.Equal(pairs, ApprovalPairs(facts)) {
		t.Errorf("project-key change went unseen: pairs=%v ok=%v", pairs, ok)
	}
}

// TestEmptyObjectIsAnEmptyList holds the files the Luau engine wrote: it writes an empty list as {}.
func TestEmptyObjectIsAnEmptyList(t *testing.T) {
	t.Parallel()
	if w, err := WaitingFromJSON([]byte(`{"version":1,"themes":{},"at":7,"scope":"R0002"}`)); err != nil || w.At != 7 || w.Scope != "R0002" {
		t.Errorf("waiting = %+v, %v", w, err)
	}
	for _, bad := range []string{`{"version":2}`, `{"version":3,"themes":[]}`, `{"version":2,"themes":{"a":1}}`, `x`} {
		if _, err := WaitingFromJSON([]byte(bad)); err == nil {
			t.Errorf("%s was read as facts", bad)
		}
	}
	dir := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	scoped := write("scoped", `{"version":2,"scope":"R0002","themes":{}}`)
	if _, ok := PriorApprovalPairs(scoped); ok {
		t.Error("the pairs of a scoped run were taken for every project's")
	}
	units := write("units", `{"sig":"s","pre":"p","units":{}}`)
	if sig, pre, ok := PriorOf(units); !ok || sig != "s" || pre != "p" {
		t.Errorf("prior = %q %q %v", sig, pre, ok)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(units, link); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := PriorOf(link); ok {
		t.Error("a link was read as the index")
	}
}

func themeModel() TrackerModel {
	at := 9.0
	item := func(id, state, stage string, themes ...string) ItemFact {
		return ItemFact{ID: id, Title: id, Project: "p", State: state, Stage: stage, Tributary: themes[0], Themes: themes, Work: state != "done"}
	}
	coded := item("R0001", "active", "active", "a", "b")
	coded.InFlight, coded.Holders = true, []string{"claude w1"}
	claimed := item("c0003", "backlog", "preparing", query.TributaryUnsorted)
	claimed.Claimed, claimed.ClaimedAt = true, "2026-12-01"
	asks := item("c0004", "backlog", "new", "a")
	asks.Asks = true
	empty := item("R0002", "backlog", "new", "a")
	empty.Work = false
	return TrackerModel{
		Themes: []ThemeDef{{Project: "p", Name: "a"}, {Project: "p", Name: "b"}, {Project: "p", Name: "nothing"}},
		Rafts:  []RaftItemFact{{ItemFact: coded, Issues: []string{"c0001"}, ActiveAt: &at}, {ItemFact: empty}},
		Issues: []IssueFact{
			{ItemFact: item("c0001", "active", "active", "a"), Raft: "R0001"},
			{ItemFact: claimed}, {ItemFact: asks},
			{ItemFact: item("c0005", "done", "done", query.TributaryEarlier)},
			{ItemFact: item("c0006", "backlog", "prepared", "a")},
		},
	}
}

func TestThemeFacts(t *testing.T) {
	t.Parallel()
	m := themeModel()
	facts := BuildThemeFacts(ThemeInput{Themes: m.Themes, Units: ThemeUnits(m, map[string]bool{"c0006": true})})
	if len(facts.Themes) != 4 || facts.Themes[2].ID != "nothing" || facts.Themes[3].ID != query.TributaryUnsorted {
		t.Fatalf("themes = %+v", facts.Themes)
	}
	a := facts.Themes[0]
	if a.Counts != (ThemeCounts{Flight: 1, Approval: 1, Owner: 1}) {
		t.Errorf("counts = %+v: a member is counted with its raft, a raft with no members not at all", a.Counts)
	}
	if len(a.Units) != 2 || a.Units[0].Stage != "code" || a.Units[0].Since == nil || a.Units[0].Holder != "claude w1" || a.Units[1].Phase != "owner" {
		t.Errorf("units = %+v", a.Units)
	}
	if !slices.Equal(a.Units[0].IDs, []string{"R0001", "c0001"}) || !slices.Equal(a.Workers, []string{"claude w1"}) {
		t.Errorf("ids %v, workers %v", a.Units[0].IDs, a.Workers)
	}
	unsorted := facts.Themes[3]
	if unsorted.Counts != (ThemeCounts{Open: 1}) || len(unsorted.Units) != 1 || unsorted.Units[0].Phase != "claimed" || unsorted.Units[0].ClaimedAt != "2026-12-01" {
		t.Errorf("a claim nobody holds counts as not started, and says so: %+v", unsorted)
	}
	if facts.ApprovalsAt != nil {
		t.Error("no approval facts were read, and the facts name a time for them")
	}
}

func TestParseWithdrawn(t *testing.T) {
	t.Parallel()
	log := strings.Join([]string{
		"@@\t2026-12-02\tWithdraw c0001", "", ".trackers/p/issues/c0001/c0001.md", ".trackers/p/issues/c0001/review-001.md", "tests/fix/issues/c0009/c0009.md",
		"@@\t2026-12-01\tmove", "", "a/.tracker/issues/c0002/c0002.md", "tracker/rafts/R0003/R0003.md", "tracker/issues/c0004/c0004.md", ".trackers/p/issues/c0001/c0001.md",
	}, "\n")
	got := ParseWithdrawn(log, map[string]bool{"c0002": true}, map[string]string{"c0004": "c0014"})
	want := []Withdrawn{
		{ID: "R0003", When: "2026-12-01", Subject: "move", Fate: "removed"},
		{ID: "c0001", When: "2026-12-02", Subject: "Withdraw c0001", Fate: "withdrawn"},
		{ID: "c0004", When: "2026-12-01", Subject: "move", Fate: "renumbered", To: "c0014"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("withdrawn = %+v, want %+v", got, want)
	}
}

func TestWriteUnits(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "live")
	m := themeModel()
	m.Issues[1].Body = "## Problem\n" + strings.Repeat("p", ProblemCap+1) + "\n\n## Design\n### One\n" + strings.Repeat("d", DesignCap) + "\n### Two\nlate\n"
	m.Dropped = []Dropped{{ID: "c0007", Kind: "issue", State: "closed"}}
	in := UnitsInput{Model: m, Withdrawn: []Withdrawn{{ID: "c0008", Fate: "removed"}}}
	in.Pre = InputsSig(m, "head", "", "")
	if wrote, err := WriteUnits(dir, in); err != nil || !wrote {
		t.Fatalf("wrote %v, %v", wrote, err)
	}
	in.At, in.Commit = 99, "abc"
	if wrote, err := WriteUnits(dir, in); err != nil || wrote {
		t.Errorf("the index was written again for a new time and commit alone (%v, %v)", wrote, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, UnitsFile))
	if err != nil {
		t.Fatal(err)
	}
	var facts UnitsFacts
	if err := json.Unmarshal(raw, &facts); err != nil {
		t.Fatal(err)
	}
	units := make(map[string]UnitFact)
	for _, u := range facts.Units {
		units[u.ID] = u
	}
	open := units["c0003"]
	if open.UnitPreview == nil || !open.Clipped || open.ProblemSize != ProblemCap+1 || len(open.Design) != 2 {
		t.Fatalf("preview = %+v", open.UnitPreview)
	}
	if late := open.Design[1]; late.Text != "" || late.Heading != "Two" || late.Size != 4 {
		t.Errorf("a part past the budget keeps its heading and size alone: %+v", late)
	}
	if units["c0005"].UnitPreview != nil || units["c0007"].State != "closed" || units["c0008"].Withdrawn == nil {
		t.Errorf("done, closed and withdrawn units = %+v %+v %+v", units["c0005"], units["c0007"], units["c0008"])
	}
	changed := themeModel()
	changed.Issues[1].Body = m.Issues[1].Body + "x"
	changed.Dropped = m.Dropped
	if InputsSig(changed, "head", "", "") == in.Pre {
		t.Error("the inputs' signature missed a changed body")
	}
}

func TestUnitsRiskSinceAndInputsSig(t *testing.T) {
	t.Parallel()
	since := 1796292000.0
	activeAt := 1796378400.0
	m := TrackerModel{
		Issues: []IssueFact{
			{ItemFact: ItemFact{ID: "c0001", State: "backlog", Project: "z-nile", Tributary: "alpha", Themes: []string{"alpha"}}, Risk: "normal", Since: &since},
			{ItemFact: ItemFact{ID: "c0002", State: "active", Project: "z-nile", Tributary: "alpha", Themes: []string{"alpha"}}, Raft: "R0010", Risk: "easy"},
			{ItemFact: ItemFact{ID: "c0005", State: "backlog", Project: "z-nile", Tributary: "alpha", Themes: []string{"alpha"}}, Raft: "R0010", Risk: "risky"},
		},
		Rafts: []RaftItemFact{
			{ItemFact: ItemFact{ID: "R0010", State: "backlog", Project: "z-nile", Tributary: "alpha", Themes: []string{"alpha"}}, Issues: []string{"c0002", "c0005"}, ActiveAt: &activeAt},
		},
	}
	byID := func(tm TrackerModel) map[string]UnitFact {
		t.Helper()
		f, err := BuildUnits(UnitsInput{Model: tm})
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[string]UnitFact, len(f.Units))
		for _, u := range f.Units {
			out[u.ID] = u
		}
		return out
	}
	got := byID(m)
	if got["c0001"].Risk != "normal" || got["c0001"].Since == nil || *got["c0001"].Since != since {
		t.Fatalf("c0001 = %+v", got["c0001"])
	}
	if got["R0010"].Risk != "risky" || got["R0010"].Since != nil {
		t.Fatalf("backlog R0010 = %+v", got["R0010"])
	}
	m.Issues[2].Risk = "easy"
	if got := byID(m)["R0010"]; got.Risk != "easy" {
		t.Fatalf("all-easy raft risk = %q, want easy", got.Risk)
	}
	m.Issues[2].Risk = "" // invalid member risk leaves raft risk unknown
	if got := byID(m)["R0010"]; got.Risk != "" {
		t.Fatalf("unknown member risk raft = %q, want empty", got.Risk)
	}
	m.Rafts[0].Issues = []string{"c0002", "c0999"} // missing member counts as unreadable -> at least normal
	if got := byID(m)["R0010"]; got.Risk != "normal" {
		t.Fatalf("missing member raft risk = %q, want normal", got.Risk)
	}
	m.Rafts[0].State = "active"
	if got := byID(m)["R0010"]; got.Since == nil || *got.Since != activeAt {
		t.Fatalf("active raft since = %v, want %v", got.Since, activeAt)
	}

	// InputsSig detects changes to issue Risk, issue Since, issue DoneAt, raft ActiveAt, and raft DoneAt.
	sig0 := InputsSig(m, "head", "", "")
	m.Issues[0].Risk = "risky"
	sig1 := InputsSig(m, "head", "", "")
	later := since + 60
	m.Issues[0].Since = &later
	sig2 := InputsSig(m, "head", "", "")
	laterActive := activeAt + 60
	m.Rafts[0].ActiveAt = &laterActive
	sig3 := InputsSig(m, "head", "", "")
	if sig0 == sig1 || sig1 == sig2 || sig2 == sig3 {
		t.Errorf("InputsSig missed risk/since/activeAt change: %q %q %q %q", sig0, sig1, sig2, sig3)
	}

	// Done issues and rafts emit Since from DoneAt; legacy done units lacking DoneAt omit Since.
	doneAt := 1796464800.0
	doneRaftAt := 1796551200.0
	dm := TrackerModel{
		Issues: []IssueFact{
			{ItemFact: ItemFact{ID: "c0010", State: "done", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}}, Since: &since, DoneAt: &doneAt},
			{ItemFact: ItemFact{ID: "c0011", State: "done", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}}, Since: &since},
		},
		Rafts: []RaftItemFact{
			{ItemFact: ItemFact{ID: "R0011", State: "done", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}}, ActiveAt: &activeAt, DoneAt: &doneRaftAt},
			{ItemFact: ItemFact{ID: "R0012", State: "done", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}}, ActiveAt: &activeAt},
		},
	}
	dgot := byID(dm)
	if dgot["c0010"].Since == nil || *dgot["c0010"].Since != doneAt {
		t.Fatalf("done issue c0010 since = %v, want %v", dgot["c0010"].Since, doneAt)
	}
	if dgot["c0011"].Since != nil {
		t.Fatalf("undated done issue c0011 since = %v, want nil", dgot["c0011"].Since)
	}
	if dgot["R0011"].Since == nil || *dgot["R0011"].Since != doneRaftAt {
		t.Fatalf("done raft R0011 since = %v, want %v", dgot["R0011"].Since, doneRaftAt)
	}
	if dgot["R0012"].Since != nil {
		t.Fatalf("undated done raft R0012 since = %v, want nil", dgot["R0012"].Since)
	}
	dsig0 := InputsSig(dm, "head", "", "")
	laterDone := doneAt + 60
	dm.Issues[0].DoneAt = &laterDone
	dsig1 := InputsSig(dm, "head", "", "")
	laterRaftDone := doneRaftAt + 60
	dm.Rafts[0].DoneAt = &laterRaftDone
	dsig2 := InputsSig(dm, "head", "", "")
	if dsig0 == dsig1 || dsig1 == dsig2 {
		t.Errorf("InputsSig missed DoneAt change: %q %q %q", dsig0, dsig1, dsig2)
	}
}

func TestLiveDir(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		env  []string
		want string
	}{
		{[]string{}, "/r/.cache/live"},
		{[]string{"ZN_LIVE=off"}, ""},
		{[]string{"ZN_LIVE=off", "ZN_LIVE_DIR=/named"}, "/named"},
		{[]string{"ZN_LIVE_DIR=relative"}, "/r/.cache/live"},
	} {
		if got := LiveDir("/r", c.env); got != c.want {
			t.Errorf("LiveDir(%v) = %q, want %q", c.env, got, c.want)
		}
	}
}

// A string that is not valid UTF-8 (a title holding byte 255) is refused, never written as U+FFFD, and the earlier file
// stays byte for byte: the caller warns and keeps it (R0319 final-review-001 F2, f0481/refresh-approvals step 5).
func TestFactsRefuseInvalidUTF8(t *testing.T) {
	t.Parallel()
	bad := "Second waiting \xff"
	if _, err := EncodeApprovals(ApprovalFacts{Version: FactsVersion, Scope: bad, Themes: []ApprovalTheme{}}); err == nil {
		t.Error("approvals: a title with byte 255 encoded")
	}
	if _, err := EncodeThemeFacts(ThemeFacts{Version: 1, Themes: []ThemeFact{{ID: "a", Title: bad}}}); err == nil {
		t.Error("themes: a title with byte 255 encoded")
	}
	if _, err := EncodeUnits(UnitsFacts{Version: UnitsVersion, Units: []UnitFact{{ID: "c0001", Title: bad, Themes: []string{}}}}); err == nil {
		t.Error("units: a title with byte 255 encoded")
	}
	dir := t.TempDir()
	prior := []byte(`{"version":1,"at":1,"run":"","scope":"R0002","themes":[]}`)
	if err := os.WriteFile(filepath.Join(dir, FactsFile), prior, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteApprovals(dir, ApprovalFacts{Version: FactsVersion, Scope: "", Themes: []ApprovalTheme{}, Run: bad}); err == nil {
		t.Error("WriteApprovals wrote facts holding byte 255")
	}
	if got, err := os.ReadFile(filepath.Join(dir, FactsFile)); err != nil || !bytes.Equal(got, prior) {
		t.Errorf("the earlier approvals.json changed: %q, %v", got, err)
	}
	// text that is UTF-8, however far from ASCII, still encodes as itself
	text, err := EncodeUnits(UnitsFacts{Version: UnitsVersion, Units: []UnitFact{{ID: "c0001", Title: "café — ok", Themes: []string{}}}})
	if err != nil || !strings.Contains(string(text), "café — ok") {
		t.Errorf("a UTF-8 title: %s, %v", text, err)
	}
}

func TestBuildUnitsDesignStageAndOpenHuman(t *testing.T) {
	t.Parallel()
	many := make([]string, 12)
	for i := range many {
		many[i] = "Open item " + string(rune('A'+i))
	}
	m := TrackerModel{
		Issues: []IssueFact{
			{ItemFact: ItemFact{ID: "c0001", State: "backlog", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}, DesignStage: "ready", Asks: true, OpenHuman: many}},
			{ItemFact: ItemFact{ID: "c0002", State: "backlog", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}, DesignStage: "invalid", OpenHuman: []string{"  "}}},
			{ItemFact: ItemFact{ID: "c0003", State: "done", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}, DesignStage: "ready", Asks: true, OpenHuman: []string{"ignored on done"}}},
		},
	}
	facts, err := BuildUnits(UnitsInput{At: 1, Model: m})
	if err != nil {
		t.Fatal(err)
	}
	byID := map[string]UnitFact{}
	for _, u := range facts.Units {
		byID[u.ID] = u
	}
	u1 := byID["c0001"]
	if u1.DesignStage != "ready" || !u1.HasQuestions || !u1.HasOpenHuman || len(u1.OpenHuman) != OpenHumanMax {
		t.Fatalf("c0001 = %+v", u1)
	}
	u2 := byID["c0002"]
	if u2.DesignStage != "" || u2.HasQuestions || u2.HasOpenHuman || len(u2.OpenHuman) != 0 {
		t.Fatalf("c0002 should drop invalid design_stage and blank open_human: %+v", u2)
	}
	u3 := byID["c0003"]
	if u3.DesignStage != "" || u3.HasQuestions || u3.HasOpenHuman || len(u3.OpenHuman) != 0 {
		t.Fatalf("done unit c0003 should omit open-only fields: %+v", u3)
	}

	// InputsSig changes when DesignStage, Asks, or OpenHuman changes.
	sig0 := InputsSig(m, "head", "", "")
	m.Issues[0].DesignStage = "reviewed"
	sig1 := InputsSig(m, "head", "", "")
	m.Issues[0].Asks = false
	sig2 := InputsSig(m, "head", "", "")
	m.Issues[0].OpenHuman = []string{"Different ruling"}
	sig3 := InputsSig(m, "head", "", "")
	if sig0 == sig1 || sig1 == sig2 || sig2 == sig3 {
		t.Errorf("InputsSig missed design_stage/asks/open_human change: %q %q %q %q", sig0, sig1, sig2, sig3)
	}
}

func TestOwnershipFieldsAndInputsSig(t *testing.T) {
	t.Parallel()
	th := BuildThemeFacts(ThemeInput{
		At: 1,
		Themes: []ThemeDef{
			{Project: "z-nile", Name: "ui", Purpose: "p", Deadline: "2027-01-15", POC: "philip", Assignees: []string{"alice", "bob"}},
			{Project: "z-nile", Name: "gate", Purpose: "p"},
		},
	})
	if th.Themes[0].Deadline != "2027-01-15" || th.Themes[0].POC != "philip" || !slices.Equal(th.Themes[0].Assignees, []string{"alice", "bob"}) {
		t.Fatalf("theme[0] = %+v", th.Themes[0])
	}
	if th.Themes[1].Deadline != "" || th.Themes[1].POC != "" || th.Themes[1].Assignees != nil {
		t.Fatalf("theme[1] should have empty ownership: %+v", th.Themes[1])
	}

	m := TrackerModel{
		Issues: []IssueFact{
			{ItemFact: ItemFact{ID: "f0001", State: "backlog", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}}, Assignees: []string{" alice ", "alice", ""}},
		},
	}
	uf, err := BuildUnits(UnitsInput{At: 1, Model: m})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(uf.Units[0].Assignees, []string{"alice"}) {
		t.Fatalf("unit assignees = %v, want [alice]", uf.Units[0].Assignees)
	}
	sig0 := InputsSig(m, "head", "", "")
	m.Issues[0].Assignees = []string{"bob"}
	sig1 := InputsSig(m, "head", "", "")
	if sig0 == sig1 {
		t.Fatalf("InputsSig did not change when Assignees changed: %q", sig0)
	}
}

func TestUnitFactIdeaAndInputsSig(t *testing.T) {
	t.Parallel()
	m := TrackerModel{
		Issues: []IssueFact{
			{ItemFact: ItemFact{ID: "f0010", State: "backlog", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}, Idea: "queued", IdeaStage: "queued"}},
			{ItemFact: ItemFact{ID: "f0011", State: "done", Project: "z-nile", Tributary: "ui", Themes: []string{"ui"}, Idea: "challenged", IdeaStage: "challenged"}},
		},
	}
	uf, err := BuildUnits(UnitsInput{At: 1, Model: m})
	if err != nil {
		t.Fatalf("BuildUnits: %v", err)
	}
	byID := map[string]UnitFact{}
	for _, u := range uf.Units {
		byID[u.ID] = u
	}
	if byID["f0010"].Idea != "queued" || byID["f0010"].IdeaStage != "queued" {
		t.Fatalf("f0010 idea fields = %+v", byID["f0010"])
	}
	if byID["f0011"].Idea != "" || byID["f0011"].IdeaStage != "" {
		t.Fatalf("done f0011 should omit idea fields: %+v", byID["f0011"])
	}
	sig0 := InputsSig(m, "head", "", "")
	m.Issues[0].Idea = "challenged"
	sig1 := InputsSig(m, "head", "", "")
	m.Issues[0].IdeaStage = "needs-ruling"
	sig2 := InputsSig(m, "head", "", "")
	if sig0 == sig1 || sig1 == sig2 {
		t.Errorf("InputsSig missed Idea/IdeaStage change: %q %q %q", sig0, sig1, sig2)
	}
}
