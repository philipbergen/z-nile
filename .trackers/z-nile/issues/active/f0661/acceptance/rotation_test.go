package guardutil_test

// f0661 (sequestered): model rotation in the one resolver, z-nile/go/internal/cmd/guardutil. check.sh runs this file
// overlaid into that package (`go test -overlay`; nothing is written into the module), so it uses only the package's
// exported API. Each test's name starts with the criterion it proves (TestF0661AC<n>...).

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	g "znile/internal/cmd/guardutil"
)

const activities = `
[activities.idea]
max_tokens = 500000
all = "xlight"
[activities.idea-challenge]
max_tokens = 500000
all = "light"
[activities.design]
max_tokens = 3000000
easy = "xlight"
normal = "heavy"
risky = "heavy"
[activities.design-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.raft]
max_tokens = 3000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.raft-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.code]
max_tokens = 12000000
easy = "xlight"
normal = "light"
risky = "heavy"
[activities.final-review]
max_tokens = 3000000
easy = "light"
normal = "heavy"
risky = "ultra"
[activities.approve]
max_tokens = 3000000
all = "heavy"
`

// the synthetic table: lists of several lengths, the user's two patterns (agy xlight hydrogen:sonnet:hydrogen, agent heavy
// neon:opus:opus:neon), repeats, and grok on other families
const rotating = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = ["claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"]
ultra = { model = "claude-fable-5-2", effort = "high" }
[clis.grok]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["grok-4.7-high", "gemini-4-neon"]
heavy = ["claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
[clis.agent]
xlight = ["grok-4.7", "gemini-4-hydrogen"]
light = ["claude-sonnet-5-5", "gemini-4-neon"]
heavy = ["gemini-4-neon", "claude-opus-5-5", "claude-opus-5-5", "gemini-4-neon"]
ultra = ["claude-fable-5-2", "gemini-4-carbon"]
max_calls = 200
max_minutes = 240
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
xlight = ["gemini-4-hydrogen-medium", "claude-sonnet-5-5-low", "gemini-4-hydrogen-medium"]
light = ["claude-sonnet-5-5-medium", "gemini-4-hydrogen-high"]
heavy = ["claude-opus-5-5-high", "gemini-4-neon-high"]
ultra = ["claude-opus-5-5-high", "gemini-4-carbon-high"]
[clis.agy.review]
light = ["claude-sonnet-5-5-medium", "claude-sonnet-5-5-medium", "gemini-4-neon-medium"]
heavy = ["claude-opus-5-5-high", "gemini-4-carbon-high"]
` + activities

// the same table with every level written as one model (a table), and as a one-entry list
const single = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "claude-sonnet-5-5-medium" }
heavy = { model = "claude-opus-5-5-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-high" }
` + activities

const singleListed = `
[clis.claude]
xlight = [{ model = "claude-haiku-5-5", effort = "low" }]
light = [{ model = "claude-sonnet-5-5", effort = "medium" }]
heavy = [{ model = "claude-opus-5-5", effort = "high" }]
ultra = [{ model = "claude-fable-5-2", effort = "high", context = 1000000 }]
[clis.agy]
xlight = ["gemini-4-hydrogen-medium"]
light = ["claude-sonnet-5-5-medium"]
heavy = ["claude-opus-5-5-high"]
ultra = ["gemini-4-carbon-high"]
[clis.agy.review]
light = ["gemini-4-neon-medium"]
heavy = ["gemini-4-carbon-high"]
` + activities

// the same table with every level that can be written as a plain id written so ("claude-haiku-5-5-low" is claude-haiku-5-5 at
// effort low on claude, which takes its effort as a flag; ultra keeps its context, which a plain id cannot carry)
const singlePlain = `
[clis.claude]
xlight = "claude-haiku-5-5-low"
light = "claude-sonnet-5-5-medium"
heavy = "claude-opus-5-5-high"
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.agy]
xlight = "gemini-4-hydrogen-medium"
light = "claude-sonnet-5-5-medium"
heavy = "claude-opus-5-5-high"
ultra = "gemini-4-carbon-high"
[clis.agy.review]
light = "gemini-4-neon-medium"
heavy = "gemini-4-carbon-high"
` + activities

var (
	levels  = []string{"easy", "normal", "risky"}
	answers = map[string]string{"design-answer": "design", "final-answer": "code", "trace": "code", "fix": "code"}
)

func layersOf(t *testing.T, text string) []g.ModelsLayer {
	t.Helper()
	l, err := g.Parse(text, ".models.toml")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	layers := []g.ModelsLayer{l}
	if _, err := g.Config(layers); err != nil {
		t.Fatalf("config: %v", err)
	}
	return layers
}

func at(t *testing.T, l []g.ModelsLayer, cli, act, lvl string, turn int) *g.Spec {
	t.Helper()
	s, why, err := g.ResolveActivityAt(l, cli, act, lvl, "", "", turn)
	if err != nil || s == nil {
		t.Fatalf("%s %s/%s turn %d: %v %s", cli, act, lvl, turn, err, why)
	}
	return s
}

func review(t *testing.T, l []g.ModelsLayer, cli, act, lvl string, authors []string, turn int) *g.Spec {
	t.Helper()
	s, why, err := g.ResolveReviewAt(l, cli, act, lvl, authors, "", turn)
	if err != nil || s == nil {
		t.Fatalf("%s %s/%s turn %d review: %v %s", cli, act, lvl, turn, err, why)
	}
	return s
}

func TestF0661AC1Ordinals(t *testing.T) {
	for i, act := range g.Activities {
		if got := g.Ordinal(act); got != i {
			t.Errorf("Ordinal(%s) = %d, want %d", act, got, i)
		}
	}
	want := []string{"idea", "idea-challenge", "design", "design-review", "raft", "raft-review", "code", "final-review", "approve"}
	if !slices.Equal(g.Activities, want) {
		t.Errorf("activities %v, want %v", g.Activities, want)
	}
	for answer, writer := range answers {
		if g.Ordinal(answer) != g.Ordinal(writer) {
			t.Errorf("Ordinal(%s) = %d, want %s's %d", answer, g.Ordinal(answer), writer, g.Ordinal(writer))
		}
	}
	if g.Ordinal("") != -1 || g.Ordinal("no-such") != -1 {
		t.Errorf("an unknown activity has an ordinal")
	}
}

func TestF0661AC1PickIndex(t *testing.T) {
	cases := []struct {
		act        string
		turn, n, i int
	}{
		{"design", 661, 3, (2 + 661) % 3},
		{"design-review", 661, 3, (3 + 661) % 3},
		{"approve", 0, 4, 0},
		{"code", 0, 4, 2},
		{"final-review", 5, 4, 0},
		{"idea", 7, 1, 0},
		{"idea", 7, 0, 0},
		{"", 7, 3, 0},
		{"final-answer", 1, 4, 3},
	}
	for _, c := range cases {
		if got := g.PickIndex(c.act, c.turn, c.n); got != c.i {
			t.Errorf("PickIndex(%q, %d, %d) = %d, want %d", c.act, c.turn, c.n, got, c.i)
		}
	}
}

func TestF0661AC1TurnOf(t *testing.T) {
	cases := []struct {
		id      string
		members []string
		want    int
	}{
		{"f0661", nil, 661},
		{"c0005", nil, 5},
		{"d0603", []string{"f0001"}, 603},
		{"R0336", []string{"f0700", "c0617", "d0650"}, 617},
		{"R0001", nil, 0},
		{"", nil, 0},
		{"zz", nil, 0},
	}
	for _, c := range cases {
		if got := g.TurnOf(c.id, c.members); got != c.want {
			t.Errorf("TurnOf(%q, %v) = %d, want %d", c.id, c.members, got, c.want)
		}
	}
}

func TestF0661AC1Resolution(t *testing.T) {
	l := layersOf(t, rotating)
	heavy := []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}
	for turn := 0; turn < 9; turn++ {
		for _, act := range []string{"design", "approve", "design-answer"} {
			s := at(t, l, "claude", act, "normal", turn)
			i := (g.Ordinal(act) + turn) % 3
			if s.Model != heavy[i] || s.Entry != i+1 || s.Entries != 3 {
				t.Errorf("claude %s turn %d: %s entry %d/%d, want %s entry %d/3", act, turn, s.Model, s.Entry, s.Entries, heavy[i], i+1)
			}
		}
	}
	// no ticket is turn 0, through the functions that take none
	for _, act := range g.Activities {
		for _, lvl := range levels {
			a, _ := g.ResolveActivity(l, "agy", act, lvl, "", "")
			b := at(t, l, "agy", act, lvl, 0)
			if a == nil || a.Model != b.Model || a.Entry != b.Entry {
				t.Errorf("agy %s/%s with no ticket is not turn 0", act, lvl)
			}
		}
	}
	// a bare alias takes the first entry
	for _, cli := range []string{"agy", "agent", "grok", "claude"} {
		for _, alias := range g.Aliases {
			s, why, err := g.ResolveAlias(l, cli, alias)
			if err != nil || s == nil {
				t.Fatalf("alias %s on %s: %v %s", alias, cli, err, why)
			}
			if s.Entries > 1 && s.Entry != 1 {
				t.Errorf("alias %s on %s is entry %d", alias, cli, s.Entry)
			}
		}
	}
	if s, _, _ := g.ResolveAlias(l, "agent", "heavy"); s == nil || s.Model != "gemini-4-neon" || s.Entries != 4 {
		t.Errorf("alias heavy on agent: %+v", s)
	}
	// a writer's answer resolves the writer's entry on every turn
	for turn := 0; turn < 12; turn++ {
		for answer, writer := range answers {
			for _, lvl := range levels {
				if a, w := at(t, l, "agent", answer, lvl, turn), at(t, l, "agent", writer, lvl, turn); a.Model != w.Model {
					t.Errorf("agent %s/%s turn %d: %s, writer %s on %s", answer, lvl, turn, a.Model, writer, w.Model)
				}
			}
		}
	}
	// grok splits a list entry's effort off as it does a table's
	if s := at(t, l, "grok", "code", "normal", 0); s.Model != "grok-4.7" || s.Effort != "high" {
		t.Errorf("grok code normal turn 0: %s@%s", s.Model, s.Effort)
	}
}

func TestF0661AC2SingleIsUnchanged(t *testing.T) {
	plain, listed, ids := layersOf(t, single), layersOf(t, singleListed), layersOf(t, singlePlain)
	acts := append([]string{}, g.Activities...)
	for a := range answers {
		acts = append(acts, a)
	}
	for _, cli := range []string{"claude", "agy"} {
		for _, act := range acts {
			for _, lvl := range levels {
				for _, turn := range []int{0, 1, 2, 661, 9999} {
					a, _ := g.ResolveActivity(plain, cli, act, lvl, "", "")
					b, _, errB := g.ResolveActivityAt(plain, cli, act, lvl, "", "", turn)
					c, _, errC := g.ResolveActivityAt(listed, cli, act, lvl, "", "", turn)
					d, _, errD := g.ResolveActivityAt(ids, cli, act, lvl, "", "", turn)
					if errB != nil || errC != nil || errD != nil || !reflect.DeepEqual(a, b) || !reflect.DeepEqual(a, c) || !reflect.DeepEqual(a, d) {
						t.Errorf("%s %s/%s turn %d: table %+v, turned %+v, one-entry list %+v, plain id %+v", cli, act, lvl, turn, a, b, c, d)
					}
					if a != nil && a.Entries > 1 {
						t.Errorf("%s %s/%s: one model has %d entries", cli, act, lvl, a.Entries)
					}
				}
			}
		}
		for _, alias := range g.Aliases {
			a, _, _ := g.ResolveAlias(plain, cli, alias)
			c, _, _ := g.ResolveAlias(listed, cli, alias)
			d, _, _ := g.ResolveAlias(ids, cli, alias)
			if !reflect.DeepEqual(a, c) || !reflect.DeepEqual(a, d) {
				t.Errorf("%s alias %s: table %+v, one-entry list %+v, plain id %+v", cli, alias, a, c, d)
			}
		}
	}
	pm, _ := g.ModelsOf(plain, "agy")
	lm, _ := g.ModelsOf(listed, "agy")
	im, _ := g.ModelsOf(ids, "agy")
	if !slices.Equal(pm, lm) || !slices.Equal(pm, im) {
		t.Errorf("models of agy: %v, %v and %v", pm, lm, im)
	}
	// grok splits a plain id's effort as it does a list entry's
	grok := func(light string) *g.Spec {
		l := layersOf(t, "[clis.grok]\nxlight = \"grok-4.7\"\nlight = "+light+"\nheavy = \"grok-4.7\"\nultra = \"grok-4.7\"\n"+activities)
		return at(t, l, "grok", "code", "normal", 5)
	}
	tbl, id, list := grok(`{ model = "grok-4.7", effort = "high" }`), grok(`"grok-4.7-high"`), grok(`["grok-4.7-high"]`)
	if !reflect.DeepEqual(tbl, id) || !reflect.DeepEqual(tbl, list) || id.Model != "grok-4.7" || id.Effort != "high" {
		t.Errorf("grok light: table %+v, plain id %+v, list %+v", tbl, id, list)
	}
}

func TestF0661AC2RepeatsAreAllowed(t *testing.T) {
	l := layersOf(t, rotating)
	got := at(t, l, "agent", "design", "normal", 0)
	if got.Entries != 4 {
		t.Errorf("agent heavy holds %d entries, want 4 (repeats kept)", got.Entries)
	}
	// [catalog] still refuses a model it places twice
	_, err := g.Parse("[catalog]\nheavy = [\"claude-opus-5-5\", \"claude-opus-5-5\"]\n", ".models.toml")
	if err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("catalog repeat: %v", err)
	}
}

func TestF0661AC3Avoidance(t *testing.T) {
	l := layersOf(t, rotating)
	// claude heavy is [opus, sonnet, haiku]; design-review normal on turn 0 indexes 3 mod 3 = 0 (opus)
	if s := review(t, l, "claude", "design-review", "normal", nil, 0); s.Model != "claude-opus-5-5" || s.SameAsAuthor {
		t.Fatalf("no author: %+v", s)
	}
	s := review(t, l, "claude", "design-review", "normal", []string{"claude-opus-5-5-high"}, 0)
	if s.Model != "claude-sonnet-5-5" || s.SameAsAuthor || s.Entry != 2 {
		t.Errorf("author opus: %s entry %d same %v, want sonnet entry 2", s.Model, s.Entry, s.SameAsAuthor)
	}
	s = review(t, l, "claude", "design-review", "normal", []string{"claude-opus-5-5", "claude-sonnet-5-5-medium"}, 0)
	if s.Model != "claude-haiku-5-5" || s.SameAsAuthor {
		t.Errorf("authors opus and sonnet: %s same %v, want haiku", s.Model, s.SameAsAuthor)
	}
	// the scan wraps: on turn 2 the index is 2 (haiku)
	s = review(t, l, "claude", "design-review", "normal", []string{"claude-haiku-5-5", "claude-opus-5-5"}, 2)
	if s.Model != "claude-sonnet-5-5" {
		t.Errorf("wrap: %s, want sonnet", s.Model)
	}
	// every entry the author's: the indexed entry stays, marked
	s = review(t, l, "claude", "design-review", "normal", []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}, 1)
	if s.Model != "claude-sonnet-5-5" || !s.SameAsAuthor || s.Writer == "" {
		t.Errorf("all the authors': %s same %v writer %q, want sonnet marked", s.Model, s.SameAsAuthor, s.Writer)
	}
	// a writer activity never scans: design normal on turn 2 indexes (2+2) mod 3 = 1 (sonnet), its author's model
	if w, _, _ := g.ResolveActivityAt(l, "claude", "design", "normal", "claude-sonnet-5-5", "", 2); w == nil || w.Model != "claude-sonnet-5-5" {
		t.Errorf("design scanned: %+v", w)
	}
}

// neon:opus:opus:neon on agent's heavy, which agent's design and design-review normal both resolve: the index alone
// gives the reviewer the writer's model on every odd turn, and the avoidance rule makes them take turns on every turn
func TestF0661AC3NeonOpusOpusNeon(t *testing.T) {
	l := layersOf(t, rotating)
	wantWriter := []string{"claude-opus-5-5", "gemini-4-neon", "gemini-4-neon", "claude-opus-5-5"}
	for turn := 0; turn < 16; turn++ {
		for _, pair := range [][2]string{{"design", "design-review"}} {
			w := at(t, l, "agent", pair[0], "normal", turn)
			if w.Model != wantWriter[turn%4] {
				t.Errorf("turn %d writer %s, want %s", turn, w.Model, wantWriter[turn%4])
			}
			raw := review(t, l, "agent", pair[1], "normal", nil, turn)
			if (raw.Model == w.Model) != (turn%2 == 1) {
				t.Errorf("turn %d: index alone gives reviewer %s for writer %s", turn, raw.Model, w.Model)
			}
			r := review(t, l, "agent", pair[1], "normal", []string{w.Model}, turn)
			if r.Model == w.Model || r.SameAsAuthor {
				t.Errorf("turn %d: reviewer %s for writer %s", turn, r.Model, w.Model)
			}
		}
	}
	// over four tickets each model writes twice and reviews twice
	wrote := map[string]int{}
	for turn := 0; turn < 4; turn++ {
		wrote[at(t, l, "agent", "design", "normal", turn).Model]++
	}
	if wrote["gemini-4-neon"] != 2 || wrote["claude-opus-5-5"] != 2 {
		t.Errorf("writers over four turns: %v", wrote)
	}
}

// hydrogen:sonnet:hydrogen on agy's xlight: hydrogen runs two turns in three for every activity that resolves xlight
func TestF0661AC3HydrogenSonnetHydrogen(t *testing.T) {
	l := layersOf(t, rotating)
	for _, al := range [][2]string{{"idea", "normal"}, {"design", "easy"}, {"raft", "easy"}, {"code", "easy"}} {
		count := map[string]int{}
		for turn := 0; turn < 300; turn++ {
			count[at(t, l, "agy", al[0], al[1], turn).Model]++
		}
		if count["gemini-4-hydrogen-medium"] != 200 || count["claude-sonnet-5-5-low"] != 100 || len(count) != 2 {
			t.Errorf("agy %s/%s over 300 turns: %v", al[0], al[1], count)
		}
	}
}

func TestF0661AC4EveryEntryIsHeld(t *testing.T) {
	l := layersOf(t, rotating)
	want := map[string][]string{
		"agy": {"claude-opus-5-5-high", "claude-sonnet-5-5-low", "claude-sonnet-5-5-medium", "gemini-4-carbon-high",
			"gemini-4-hydrogen-high", "gemini-4-hydrogen-medium", "gemini-4-neon-high", "gemini-4-neon-medium"},
		"agent": {"claude-fable-5-2", "claude-opus-5-5", "claude-sonnet-5-5", "gemini-4-carbon", "gemini-4-hydrogen", "gemini-4-neon", "grok-4.7"},
		"grok":  {"claude-fable-5-2", "claude-opus-5-5", "gemini-4-carbon", "gemini-4-hydrogen", "gemini-4-neon", "grok-4.7"},
	}
	for cli, w := range want {
		got, err := g.ModelsOf(l, cli)
		if err != nil || !slices.Equal(got, w) {
			t.Errorf("ModelsOf(%s) = %v %v, want %v", cli, got, err, w)
		}
		if ns, _ := g.NeedsSession(l, cli); !ns {
			t.Errorf("%s holds several models and needs no session", cli)
		}
	}
}

func TestF0661AC4SessionFilter(t *testing.T) {
	l := layersOf(t, rotating)
	// idea-challenge has no dispatch step: a session runs it only on the entry its ticket picks
	for turn := 0; turn < 6; turn++ {
		pick := at(t, l, "agy", "idea-challenge", "normal", turn).Model
		if s, _, _ := g.ResolveActivityAt(l, "agy", "idea-challenge", "normal", "", pick, turn); s == nil || s.Model != pick {
			t.Errorf("turn %d: a session on the pick %s is refused", turn, pick)
		}
		other := "gemini-4-neon-medium"
		if pick == other {
			other = "claude-sonnet-5-5-medium"
		}
		if s, why, _ := g.ResolveActivityAt(l, "agy", "idea-challenge", "normal", "", other, turn); s != nil || why == "" {
			t.Errorf("turn %d: a session on %s ran %s's idea-challenge", turn, other, pick)
		}
		// design has a dispatch step: any session is handed its pick (to dispatch)
		d := at(t, l, "agy", "design", "normal", turn)
		if s, _, _ := g.ResolveActivityAt(l, "agy", "design", "normal", "", "gemini-4-hydrogen-high", turn); s == nil || s.Model != d.Model {
			t.Errorf("turn %d: design filtered by the session", turn)
		}
	}
	// --can counts a pair when any entry of its level is the session's
	can, err := g.CanList(l, "agy", "gemini-4-neon-medium")
	if err != nil || !slices.Contains(can, "idea-challenge/normal") || !slices.Contains(can, "design/normal") {
		t.Errorf("can on neon-medium: %v %v", can, err)
	}
	can, _ = g.CanList(l, "agy", "gemini-4-carbon-high")
	if slices.Contains(can, "idea-challenge/normal") || !slices.Contains(can, "code/risky") {
		t.Errorf("can on carbon-high: %v", can)
	}
	// the waiting line names the ticket's pick
	for turn := 0; turn < 3; turn++ {
		pick := at(t, l, "agy", "idea-challenge", "normal", turn).Model
		w, err := g.WaitingAt(l, "idea-challenge", "normal", turn)
		if err != nil || !strings.Contains(w, "agy running "+pick) {
			t.Errorf("turn %d waiting %q, want agy running %s", turn, w, pick)
		}
	}
}

// an activity that names a model, not an alias, finds it in any entry of the CLI's lists
func TestF0661AC4DirectModelInAnyEntry(t *testing.T) {
	text := strings.Replace(rotating, "[activities.design]\nmax_tokens = 3000000\neasy = \"xlight\"\nnormal = \"heavy\"",
		"[activities.design]\nmax_tokens = 3000000\neasy = \"xlight\"\nnormal = { model = \"gemini-4-neon-high\" }", 1)
	if text == rotating {
		t.Fatal("the design normal line moved")
	}
	l := layersOf(t, text)
	s := at(t, l, "agy", "design", "normal", 3)
	if s.Model != "gemini-4-neon-high" {
		t.Errorf("agy design normal: %s, want gemini-4-neon-high (heavy's second entry)", s.Model)
	}
}

func TestF0661AC4FallbackAndBuilder(t *testing.T) {
	l := layersOf(t, rotating)
	for turn := 0; turn < 4; turn++ {
		fb, err := g.FallbackSpecsAt(l, "claude", "design", "normal", nil, turn)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range fb {
			if want := at(t, l, s.CLI, "design", "normal", turn); s.Model != want.Model {
				t.Errorf("turn %d fallback %s: %s, want %s", turn, s.CLI, s.Model, want.Model)
			}
		}
		b, err := g.BuilderGuessAt(l, "agent", "normal", turn)
		if want := at(t, l, "agent", "code", "normal", turn); err != nil || b != want.Model {
			t.Errorf("turn %d builder %q %v, want %s", turn, b, err, want.Model)
		}
	}
}

func TestF0661AC5Validation(t *testing.T) {
	base := strings.Replace(single, `heavy = { model = "claude-opus-5-5-high" }`, "HEAVY", 1)
	for _, c := range []struct{ heavy, want string }{
		{"heavy = []", "clis.agy.heavy is empty"},
		{"heavy = [3]", "clis.agy.heavy[1]"},
		{`heavy = ["claude-opus-5-5-high", true]`, "clis.agy.heavy[2]"},
		{`heavy = ["claude-opus-5-5-high", ["gemini-4-neon-high"]]`, "clis.agy.heavy[2]"},
		{`heavy = ["claude-opus-5-5-high", { id = "gemini-4-neon-high" }]`, "clis.agy.heavy[2]"}, // [catalog]'s entry shape
		{`heavy = ["claude-opus-5-5-high", { model = "gemini-4-neon-high", colour = "red" }]`, "clis.agy.heavy[2]"},
		{`heavy = 3`, "clis.agy.heavy"},
		{`heavy = "not an id!"`, "clis.agy.heavy"},
	} {
		_, err := g.Parse(strings.Replace(base, "HEAVY", c.heavy, 1), "z-nile/.models.toml")
		if err == nil || !strings.Contains(err.Error(), "z-nile/.models.toml") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want the file and %q", c.heavy, err, c.want)
		}
	}
	// every entry is held to its CLI's offers
	offered := strings.Replace(rotating, "[clis.agy]\n", "[clis.agy]\noffers = [\"claude-\", \"gemini-4-hydrogen-\", \"gemini-4-carbon-\", \"gemini-4-neon-medium\"]\n", 1)
	l, err := g.Parse(offered, ".models.toml")
	if err == nil {
		_, err = g.Config([]g.ModelsLayer{l})
	}
	if err == nil || !strings.Contains(err.Error(), "gemini-4-neon-high") {
		t.Errorf("an entry outside offers: %v", err)
	}
}

func TestF0661AC5Preflight(t *testing.T) {
	l := layersOf(t, rotating)
	entries, err := g.ConfiguredEntries(l, "agy")
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]string{}
	for _, e := range entries {
		keys[e.Key] = e.Model
	}
	for key, m := range map[string]string{
		"[clis.agy].xlight": "gemini-4-hydrogen-medium", "[clis.agy].xlight[2]": "claude-sonnet-5-5-low",
		"[clis.agy].xlight[3]": "gemini-4-hydrogen-medium", "[clis.agy].heavy[2]": "gemini-4-neon-high",
		"[clis.agy.review].light[3]": "gemini-4-neon-medium",
	} {
		if keys[key] != m {
			t.Errorf("%s = %q, want %s", key, keys[key], m)
		}
	}
	catalog := "gemini-4-hydrogen-medium\tH\nclaude-sonnet-5-5-low\tS\nclaude-sonnet-5-5-medium\tS\ngemini-4-hydrogen-high\tH\n" +
		"claude-opus-5-5-high\tO\ngemini-4-carbon-high\tC\ngemini-4-neon-medium\tN\n"
	check := g.EvaluateCLI("agy", entries, true, &g.ProbeResult{OK: true, Stdout: catalog})
	if check.Status != "fail" || !strings.Contains(check.Detail, "[clis.agy].heavy[2]=gemini-4-neon-high") {
		t.Errorf("a second entry missing from the live catalog: %s %s", check.Status, check.Detail)
	}
	check = g.EvaluateCLI("agy", entries, true, &g.ProbeResult{OK: true, Stdout: catalog + "gemini-4-neon-high\tN\n"})
	if check.Status != "ok" {
		t.Errorf("every entry present: %s %s", check.Status, check.Detail)
	}
}

func TestF0661AC6GrokRotates(t *testing.T) {
	l := layersOf(t, rotating)
	if s := at(t, l, "grok", "design", "normal", 1); s.Model != "gemini-4-neon" {
		t.Errorf("grok design normal turn 1: %s", s.Model)
	}
	for _, act := range []string{"design", "design-review", "raft", "raft-review", "code", "final-review", "design-answer", "final-answer", "trace", "fix"} {
		if !g.Delegated("grok", act) {
			t.Errorf("grok does not hand on %s", act)
		}
	}
	for _, act := range []string{"idea", "idea-challenge", "approve"} {
		if g.Delegated("grok", act) {
			t.Errorf("grok hands on %s", act)
		}
	}
	if !g.DelegatingSession(map[string]string{"GROK_SESSION_ID": "s1"}) {
		t.Errorf("a grok session does not hand on")
	}
	if g.DelegatingSession(map[string]string{"GROK_SESSION_ID": "s1", "ZN_DISPATCH": "1"}) {
		t.Errorf("a dispatched grok step hands on")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".grok", "agent-host", "sessions", "s1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "grok-session-model"), []byte("gemini-4-neon\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m, why := g.GrokModel(map[string]string{"HOME": home, "GROK_SESSION_ID": "s1"}); m != "gemini-4-neon" || why != "" {
		t.Errorf("GrokModel: %q %q", m, why)
	}
	if m, why := g.GrokModel(map[string]string{"HOME": home}); m != "" || !strings.Contains(why, "GROK_SESSION_ID") {
		t.Errorf("GrokModel without a session: %q %q", m, why)
	}
	if m, why := g.GrokModel(map[string]string{"HOME": home, "GROK_SESSION_ID": "s2"}); m != "" || why == "" {
		t.Errorf("GrokModel without a file: %q %q", m, why)
	}
}

// the checked-in table: rotation is on for agy, agent and grok, and on every turn a writer and its reviewer at the same
// risk level are two models (by the index alone, and with the writer passed as the author)
func TestF0661AC10RootTable(t *testing.T) {
	dir, _ := os.Getwd()
	path := ""
	for ; dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, ".models.toml")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "z-nile", "projects.toml")); err == nil {
				path = filepath.Join(dir, ".models.toml")
				break
			}
		}
	}
	if path == "" {
		t.Fatal("no root .models.toml above the package")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l := layersOf(t, string(raw))
	cfg, err := g.Config(l)
	if err != nil {
		t.Fatal(err)
	}
	listed := func(cli, label string, s g.Setting) {
		all := g.EntriesOf(s)
		fams := map[string]bool{}
		for _, e := range all {
			fams[g.IdentityOf(e.Model).Family] = true
			if e.Effort == "xhigh" || strings.Contains(strings.ToLower(e.Model), "xhigh") {
				t.Errorf("%s %s names xhigh", cli, label)
			}
		}
		if len(all) < 2 || len(fams) < 2 {
			t.Errorf("%s %s is not a rotation of two models or more: %d entries, %d models", cli, label, len(all), len(fams))
		}
	}
	for _, cli := range []string{"agy", "agent", "grok"} {
		for _, alias := range g.Aliases {
			s, ok := cfg.CLIs[cli].Aliases[alias]
			if !ok {
				t.Errorf("[clis.%s] has no %s", cli, alias)
				continue
			}
			listed(cli, alias, s)
		}
	}
	keys := []string{}
	for k, s := range cfg.CLIs["agy"].Review {
		keys = append(keys, k)
		listed("agy", "review."+k, s)
	}
	slices.Sort(keys)
	if !slices.Equal(keys, []string{"heavy", "light"}) {
		t.Errorf("[clis.agy.review] sets %v", keys)
	}
	// the owner's call (2026-12-18): agy rotates Gemini Helium in too
	helium := false
	for _, s := range cfg.CLIs["agy"].Aliases {
		for _, e := range g.EntriesOf(s) {
			helium = helium || g.IdentityOf(e.Model).Family == "gemini-helium"
		}
	}
	if !helium {
		t.Error("[clis.agy] names no Gemini Helium entry")
	}
	for _, cli := range []string{"agy", "agent", "grok"} {
		for turn := 0; turn < 60; turn++ {
			for _, pair := range g.Pairs {
				for _, lvl := range levels {
					w, _, _ := g.ResolveActivityAt(l, cli, pair[0], lvl, "", "", turn)
					r, _, _ := g.ResolveReviewAt(l, cli, pair[1], lvl, nil, "", turn)
					if w == nil || r == nil {
						t.Errorf("%s %s or %s at %s does not resolve", cli, pair[0], pair[1], lvl)
						continue
					}
					if g.SameModel(w.Model, r.Model) {
						t.Errorf("%s turn %d: %s/%s and %s/%s are both %s", cli, turn, pair[0], lvl, pair[1], lvl, r.Model)
					}
					if a, _, _ := g.ResolveReviewAt(l, cli, pair[1], lvl, []string{g.SpecID(*w)}, "", turn); a == nil || a.SameAsAuthor {
						t.Errorf("%s turn %d: %s/%s reviews its writer's model", cli, turn, pair[1], lvl)
					}
				}
			}
		}
	}
	fmt.Fprintln(os.Stderr, "f0661: root table checked over 60 turns")
}
