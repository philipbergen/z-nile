--!strict
-- c0500's Go lineup driver (c0524): the root-.models.toml invariants of the lineup specs the cutover deleted, as checks
-- of one Go program built from z-nile/go with an -overlay (the module is only read, nothing is written into it).
-- promoted-specs (AC1), tooling-specs (AC2) and isolated-pins (AC3) run its checks; its synthetic-table cases are Go
-- unit tests of guardutil and model.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")

local lineup = {}

lineup.SOURCE = [==[
// c0500's Go-form checks (c0524): the root-.models.toml invariants of the lineup specs the Luau engine took with it
// (the promoted ones of AC1, the tooling ones of AC2), read through Go guardutil, and modelspin's pin, rendered by the
// same queries in Go. Usage: driver <check> <repo>, where <repo> holds .models.toml and z-nile/tests/fixtures/models.
// Prints each broken invariant; exits 1 when any is.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	g "znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
)

const (
	frozenTomlSHA256 = "10ef778b859b72230687aaaf0909e4f521d11ed18b6de0052797a42b0e4024be"
	frozenPinSHA256  = "f590901e79eedce49103cc523c929420cb2ac229120e05be8a68da72dba233dd"
)

var (
	levels  = []string{"easy", "normal", "risky"}
	answers = []string{"design-answer", "final-answer", "trace", "fix"}
	reviews = []string{"idea-challenge", "design-review", "raft-review", "final-review"}
	cross   = []string{"claude-opus-5-5-high", "gemini-4-neon-medium"}
	failed  []string
)

func expect(ok bool, format string, a ...any) {
	if !ok {
		failed = append(failed, fmt.Sprintf(format, a...))
	}
}

func xhigh(s string) bool { return strings.Contains(strings.ToLower(s), "xhigh") }

func sum(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

func read(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		expect(false, "read %s: %v", path, err)
		return ""
	}
	return string(raw)
}

// load parses one .models.toml text and runs Config over it, as models.parse and models.config did
func load(text string) ([]g.ModelsLayer, g.ModelsConfig, bool) {
	l, err := g.Parse(text, ".models.toml")
	if err != nil {
		expect(false, "parse: %v", err)
		return nil, g.ModelsConfig{}, false
	}
	layers := []g.ModelsLayer{l}
	cfg, err := g.Config(layers)
	if err != nil {
		expect(false, "config: %v", err)
		return nil, g.ModelsConfig{}, false
	}
	return layers, cfg, true
}

// --- modelspin.lines, in Go: every answer the models code gives for one walk, one line each, in a fixed order ---

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func num(n int) string {
	if n == 0 {
		return "-"
	}
	return strconv.Itoa(n)
}

func spec(s g.Spec) string {
	same := "-"
	if s.SameAsAuthor {
		same = "true"
	}
	return fmt.Sprintf("%s@%s alias=%s ctx=%s rank=%d runtime=%s tokens=%d calls=%s minutes=%s same=%s writer=%s",
		s.Model, dash(s.Effort), dash(s.Alias), num(s.Context), s.Rank, s.Runtime, s.MaxTokens, num(s.MaxCalls), num(s.MaxMinutes), same, dash(s.Writer))
}

func resolved(s *g.Spec, why string, err error) string {
	if err != nil {
		return "error " + err.Error()
	}
	if s != nil {
		return spec(*s)
	}
	return "- " + dash(why)
}

func shown(v string, err error) string {
	if err != nil {
		return "error " + err.Error()
	}
	return dash(v)
}

func joined(v []string, err error) string {
	if err != nil {
		return "error " + err.Error()
	}
	return strings.Join(v, ",")
}

func spinLines(layers []g.ModelsLayer) []string {
	var out []string
	add := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	acts := append(append([]string{}, g.Activities...), answers...)
	for _, cli := range g.CLIs {
		add("cli %s subagents=%t", cli, g.HasSubagents(cli))
		ns, nerr := g.NeedsSession(layers, cli)
		nsText := strconv.FormatBool(ns)
		if nerr != nil {
			nsText = "error " + nerr.Error()
		}
		add("  models %s needsSession=%s", joined(g.ModelsOf(layers, cli)), nsText)
		sessions := []string{""}
		if held, err := g.ModelsOf(layers, cli); err == nil {
			sessions = append(sessions, held...)
		}
		for _, s := range sessions {
			add("  session %s", dash(s))
			add("    can %s", joined(g.CanList(layers, cli, s)))
			for _, act := range acts {
				for _, lvl := range levels {
					add("    %s/%s %s", act, lvl, resolved(g.ResolveActivityErr(layers, cli, act, lvl, "", s)))
				}
			}
		}
		for _, act := range reviews {
			for _, lvl := range levels {
				for _, author := range cross {
					add("  author %s %s/%s %s", author, act, lvl, resolved(g.ResolveActivityErr(layers, cli, act, lvl, author, "")))
				}
				add("  writers %s/%s %s", act, lvl, resolved(g.ResolveReview(layers, cli, act, lvl, cross, "")))
			}
		}
		for _, alias := range g.Aliases {
			add("  alias %s %s", alias, resolved(g.ResolveAlias(layers, cli, alias)))
		}
		for _, lvl := range levels {
			add("  builder %s %s", lvl, shown(g.BuilderGuess(layers, cli, lvl)))
			for _, act := range acts {
				add("  refusal %s/%s %s", act, lvl, shown(g.Refusal(layers, cli, act, lvl, "why")))
			}
		}
	}
	for _, act := range acts {
		if c, p, err := g.CLIFor(layers, act, "", "", "pin"); err != nil {
			add("activity %s cliFor=error %s", act, err.Error())
		} else {
			add("activity %s cliFor=%s %s", act, dash(c), dash(p))
		}
		for _, lvl := range levels {
			add("  %s need=%s deliverers=%s", lvl, shown(g.Need(layers, act, lvl)), joined(g.Deliverers(layers, act, lvl)))
			add("  %s waiting=%s", lvl, shown(g.Waiting(layers, act, lvl)))
		}
	}
	return out
}

func linesOf(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func roleStr(role map[string]any, k string) string {
	s, _ := role[k].(string)
	return s
}

func roleInt(role map[string]any, k string) int {
	n, _ := role[k].(int)
	return n
}

func cliInt(layer g.ModelsLayer, cli, k string) int {
	n, _ := layer.CLIs[cli][k].(int)
	return n
}

// an alias's setting in one CLI's table of the layer, and whether it is there
func entryOf(layer g.ModelsLayer, cli, alias string) (g.Setting, bool) {
	s, ok := layer.CLIs[cli][alias].(g.Setting)
	return s, ok
}

func reviewOf(layer g.ModelsLayer, cli string) (map[string]g.Setting, bool) {
	r, ok := layer.CLIs[cli]["review"].(map[string]g.Setting)
	return r, ok
}

// f0661 override: a level written as a list rotates, so an activity with no ticket (turn 0) resolves the entry at its
// ordinal (its index in g.Activities) mod the list's length, and an alias resolves the first; picked returns that entry,
// its 1-based place and the list's length
func picked(e g.Setting, act string) (g.Setting, int, int) {
	all := append([]g.Setting{e}, e.Rest...)
	i := 0
	if act != "" {
		i = slices.Index(g.Activities, act) % len(all)
	}
	one := all[i]
	one.Rest = nil
	return one, i + 1, len(all)
}

// --- the checks, one per promoted spec of c0500 ---

// c0474/pin-scope: the frozen snapshot and its pin, the pin rendered again from it, root's structural scope, and the
// pin of root rendering cleanly
func pinScope(repo string) {
	fixtures := filepath.Join(repo, "z-nile/tests/fixtures/models")
	frozenRaw := read(filepath.Join(fixtures, "root-5e8f5eaa4.models.toml"))
	wantRaw := read(filepath.Join(fixtures, "models-pin.expected.txt"))
	expect(sum(frozenRaw) == frozenTomlSHA256, "root-5e8f5eaa4.models.toml changed")
	expect(sum(wantRaw) == frozenPinSHA256, "models-pin.expected.txt changed")
	frozenLayers, _, ok := load(frozenRaw)
	if !ok {
		return
	}
	got, want := spinLines(frozenLayers), linesOf(wantRaw)
	for i := 0; i < max(len(got), len(want)); i++ {
		var a, b string
		if i < len(got) {
			a = got[i]
		}
		if i < len(want) {
			b = want[i]
		}
		if a != b {
			expect(false, "pin line %d: got %q; want %q", i+1, a, b)
			break
		}
	}
	expect(len(got) == len(want), "pin has %d lines, want %d", len(got), len(want))

	rootLayers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	root, frozen := rootLayers[0], frozenLayers[0]
	rs, fs := g.SettingsOf(rootLayers), g.SettingsOf(frozenLayers)
	expect(slices.Equal(rs.AutoMerge, fs.AutoMerge), "auto_merge %v, frozen %v", rs.AutoMerge, fs.AutoMerge)
	expect(rs.StallSeconds > 0, "stall_seconds %d", rs.StallSeconds)
	expect(rs.ToolSeconds >= rs.StallSeconds, "tool_seconds %d below stall_seconds %d", rs.ToolSeconds, rs.StallSeconds)
	expect(cliInt(root, "agent", "max_calls") == cliInt(frozen, "agent", "max_calls"), "agent max_calls changed")
	expect(cliInt(root, "agent", "max_minutes") == cliInt(frozen, "agent", "max_minutes"), "agent max_minutes changed")
	for _, cli := range []string{"claude", "agy", "agent"} {
		for _, alias := range g.Aliases {
			e, has := entryOf(root, cli, alias)
			expect(has && e.Model != "", "%s.%s missing", cli, alias)
			expect(e.Effort != "xhigh" && !xhigh(e.Model), "%s.%s is xhigh", cli, alias)
		}
	}
	ultra, _ := entryOf(root, "claude", "ultra")
	expect(ultra.Effort == "high", "claude.ultra effort %q", ultra.Effort)
	expect(ultra.Context == 1000000, "claude.ultra context %d", ultra.Context)
	gx, hasGX := entryOf(root, "grok", "xlight")
	ax, _ := entryOf(root, "agent", "xlight")
	expect(hasGX && gx.Model != "" && gx.Model == ax.Model, "grok.xlight %q is not agent's %q", gx.Model, ax.Model)
	gl, hasGL := entryOf(root, "grok", "light")
	expect(hasGL && gl.Model != "", "grok.light missing")
	// f0661 override: grok rotates by activity like agy and agent, so it may set heavy and ultra (the pin that it does
	// not is dropped)
	_, agentReview := root.CLIs["agent"]["review"]
	expect(!agentReview, "agent has a review table")
	for _, alias := range []string{"xlight", "light", "ultra"} {
		_, has := entryOf(root, "kimi", alias)
		expect(!has, "kimi.%s is set", alias)
	}
	kh, hasKH := entryOf(root, "kimi", "heavy")
	expect(hasKH && kh.Model != "", "kimi.heavy missing")
	rev, hasRev := reviewOf(root, "agy")
	expect(hasRev, "agy has no review table")
	for _, alias := range []string{"light", "heavy"} {
		r, has := rev[alias]
		expect(has && r.Model != "", "agy.review.%s missing", alias)
		expect(r.Effort == "" && !xhigh(r.Model), "agy.review.%s has an effort or xhigh", alias)
	}
	for _, role := range []string{"idea-challenge", "design-challenge", "final-review"} {
		expect(roleStr(root.Roles[role], "effort") == "high", "roles.%s effort %q", role, roleStr(root.Roles[role], "effort"))
	}
	for role, fDef := range frozen.Roles {
		rDef, has := root.Roles[role]
		expect(has, "roles.%s missing", role)
		for _, k := range []string{"rank", "max_tokens"} {
			expect(roleInt(rDef, k) == roleInt(fDef, k), "roles.%s %s changed", role, k)
		}
		for _, k := range []string{"cli", "runtime"} {
			expect(roleStr(rDef, k) == roleStr(fDef, k), "roles.%s %s changed", role, k)
		}
		expect(roleStr(rDef, "effort") != "xhigh" && !xhigh(roleStr(rDef, "model")), "roles.%s is xhigh", role)
	}

	// the pin of root renders cleanly
	rendered := strings.Join(spinLines(rootLayers), "\n")
	expect(rendered != "" && !xhigh(rendered), "root's pin is empty or names xhigh")
	for _, cli := range g.CLIs {
		expect(strings.Contains(rendered, "cli "+cli+" "), "root's pin has no cli %s", cli)
	}
	agyModels, _ := g.ModelsOf(rootLayers, "agy")
	expect(len(agyModels) > 0, "agy holds no model")
	expect(strings.Contains(rendered, "  models "+strings.Join(agyModels, ",")+" needsSession=true"), "root's pin has no agy models line")
	for _, m := range agyModels {
		expect(strings.Contains(rendered, "  session "+m), "root's pin has no session %s", m)
	}
	for _, act := range g.Activities {
		expect(strings.Contains(rendered, "activity "+act+" "), "root's pin has no activity %s", act)
	}
	au, _ := entryOf(root, "agy", "ultra")
	expect(strings.Contains(rendered, "  alias ultra "+au.Model+"@-"), "root's pin has no agy alias ultra %s", au.Model)
	ultraPin := read(filepath.Join(fixtures, "models-pin-agy-ultra.expected.txt"))
	expect(ultraPin != "" && !xhigh(ultraPin), "models-pin-agy-ultra.expected.txt is empty or names xhigh")
	for _, cli := range g.CLIs {
		expect(strings.Contains(ultraPin, "cli "+cli+" "), "ultra pin has no cli %s", cli)
	}
	for _, act := range g.Activities {
		expect(strings.Contains(ultraPin, "activity "+act+" "), "ultra pin has no activity %s", act)
	}
}

// the one line `./zn model` prints for a resolution (model.Line), and the one c0492 built from the table's entry (f0661
// override: the entry the rotation picks at turn 0, and ` entry=<i>/<n>` at the end when the level is a list of several)
func expectedLine(act, lvl, cli, alias string, whole g.Setting) string {
	e, i, n := picked(whole, act)
	ctx := "-"
	if e.Context > 0 {
		ctx = strconv.Itoa(e.Context)
	}
	line := fmt.Sprintf("activity=%s level=%s cli=%s alias=%s model=%s effort=%s context=%s subagent=%s",
		dash(act), dash(lvl), cli, alias, e.Model, dash(e.Effort), ctx, model.SubagentWord(cli, e.Model))
	if n > 1 {
		line += fmt.Sprintf(" entry=%d/%d", i, n)
	}
	return line
}

// what `./zn model <activity> --risk <level>` prints on cli for a session on session (no item, so no authors)
func modelLine(layers []g.ModelsLayer, act, lvl, cli, session string) string {
	if lvl == "" {
		s, why, err := g.ResolveAlias(layers, cli, act)
		if err != nil || s == nil {
			return fmt.Sprintf("refused: %v %s", err, why)
		}
		return model.Line("", "", *s, nil)
	}
	s, why, err := g.ResolveReview(layers, cli, act, lvl, nil, session)
	if err != nil || s == nil {
		return fmt.Sprintf("refused: %v %s", err, why)
	}
	return model.Line(act, lvl, *s, nil)
}

// an agy session's environment as a transcript names it, under scratch
func agyOn(scratch, m string) map[string]string {
	dir := filepath.Join(scratch, "agy-data", m)
	logs := filepath.Join(dir, "brain", "c0500-conv", ".system_generated", "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		expect(false, "mkdir %s: %v", logs, err)
	}
	line := fmt.Sprintf(`{"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-11-30T10:00:00Z","model":%q,"input_tokens":10,"output_tokens":2,"cache_read_tokens":0}`+"\n", m)
	if err := os.WriteFile(filepath.Join(logs, "transcript.jsonl"), []byte(line), 0o644); err != nil {
		expect(false, "write transcript: %v", err)
	}
	return map[string]string{"ANTIGRAVITY_APP_DATA_DIR": dir, "ANTIGRAVITY_CONVERSATION_ID": "c0500-conv"}
}

// c0492/agy-model-cli: agy's lineup with zero xhigh and distinct writer/review families, `./zn model`'s resolutions
// against the loaded table, and a retired or unconfigured agy id refused naming the configured list
func agyModelCLI(repo, scratch string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	root := layers[0]
	ent := func(cli, alias string) g.Setting { e, _ := entryOf(root, cli, alias); return e }
	for _, alias := range g.Aliases {
		e, has := entryOf(root, "agy", alias)
		expect(has && e.Model != "", "agy.%s missing", alias)
		expect(e.Effort == "" && !xhigh(e.Model), "agy.%s has an effort or xhigh", alias)
	}
	rev, hasRev := reviewOf(root, "agy")
	expect(hasRev, "agy has no review table")
	for _, alias := range []string{"light", "heavy"} {
		r, has := rev[alias]
		expect(has && r.Model != "", "agy.review.%s missing", alias)
		expect(r.Effort == "" && !xhigh(r.Model), "agy.review.%s has an effort or xhigh", alias)
	}
	for _, pair := range g.Pairs {
		for _, lvl := range levels {
			w, _ := g.ResolveActivity(layers, "agy", pair[0], lvl, "", "")
			r, _ := g.ResolveActivity(layers, "agy", pair[1], lvl, "", "")
			expect(w != nil && r != nil && !g.SameModel(w.Model, r.Model), "%s/%s and %s/%s share a family", pair[0], lvl, pair[1], lvl)
		}
	}
	session := func(m string) string {
		named, why, err := model.SessionModel(agyOn(scratch, m), layers, "agy")
		expect(err == nil && why == "" && named == m, "session on %s: %q %v", m, why, err)
		return named
	}
	xl := ent("agy", "xlight")
	s := session(xl.Model)
	expect(modelLine(layers, "xlight", "", "agy", s) == expectedLine("", "", "agy", "xlight", xl), "model xlight")
	for _, al := range [][2]string{{"idea", "normal"}, {"design", "easy"}, {"raft", "easy"}, {"code", "easy"}} {
		expect(modelLine(layers, al[0], al[1], "agy", s) == expectedLine(al[0], al[1], "agy", "xlight", xl), "model %s --risk %s", al[0], al[1])
	}
	rh := rev["heavy"]
	s = session(rh.Model)
	for _, act := range []string{"design-review", "raft-review", "final-review"} {
		expect(modelLine(layers, act, "normal", "agy", s) == expectedLine(act, "normal", "agy", "heavy", rh), "model %s --risk normal", act)
	}
	expect(modelLine(layers, "code", "normal", "agy", session(ent("agy", "light").Model)) == expectedLine("code", "normal", "agy", "light", ent("agy", "light")), "code normal on agy light")
	expect(modelLine(layers, "code", "risky", "agy", session(ent("agy", "heavy").Model)) == expectedLine("code", "risky", "agy", "heavy", ent("agy", "heavy")), "code risky on agy heavy")
	expect(modelLine(layers, "final-review", "easy", "agy", session(rev["light"].Model)) == expectedLine("final-review", "easy", "agy", "light", rev["light"]), "final-review easy on agy review.light")
	expect(modelLine(layers, "final-review", "risky", "agy", session(ent("agy", "ultra").Model)) == expectedLine("final-review", "risky", "agy", "ultra", ent("agy", "ultra")), "final-review risky on agy ultra")
	for _, c := range []struct{ act, lvl, cli, alias string }{
		{"design", "easy", "claude", "xlight"},
		{"final-review", "normal", "claude", "heavy"},
		{"code", "normal", "grok", "light"},
		{"design", "normal", "agent", "heavy"},
		{"final-review", "normal", "kimi", "heavy"},
	} {
		expect(modelLine(layers, c.act, c.lvl, c.cli, "") == expectedLine(c.act, c.lvl, c.cli, c.alias, ent(c.cli, c.alias)), "%s %s on %s", c.act, c.lvl, c.cli)
	}
	held, _ := g.ModelsOf(layers, "agy")
	list := "(" + strings.Join(held, ", ") + ")"
	for _, retired := range []string{"gemini-3.8-flash-high", "gemini-4-argon-high", "gemini-0-unconfigured-high"} {
		named, why, err := model.SessionModel(agyOn(scratch, retired), layers, "agy")
		expect(err == nil && named == "" && strings.Contains(why, retired+" is not a model of agy "+list), "%s not refused: %q", retired, why)
	}
}

// c0492/pin-fixture: the frozen pair unchanged, and models-pin-agy-ultra.expected.txt a valid zero-xhigh lineup's pin
func pinFixture(repo string) {
	fixtures := filepath.Join(repo, "z-nile/tests/fixtures/models")
	expect(sum(read(filepath.Join(fixtures, "root-5e8f5eaa4.models.toml"))) == frozenTomlSHA256, "root-5e8f5eaa4.models.toml changed")
	expect(sum(read(filepath.Join(fixtures, "models-pin.expected.txt"))) == frozenPinSHA256, "models-pin.expected.txt changed")
	pin := read(filepath.Join(fixtures, "models-pin-agy-ultra.expected.txt"))
	expect(pin != "", "the ultra pin is empty")
	for _, cli := range g.CLIs {
		expect(strings.Contains(pin, "cli "+cli+" "), "ultra pin has no cli %s", cli)
	}
	for _, act := range g.Activities {
		expect(strings.Contains(pin, "activity "+act+" "), "ultra pin has no activity %s", act)
	}
	at := strings.Index(pin, "cli agy subagents=false\n")
	expect(at >= 0, "ultra pin has no agy block")
	if at >= 0 {
		rest := pin[at:]
		csv := ""
		if i := strings.Index(rest, "  models "); i >= 0 {
			line := rest[i+len("  models "):]
			if j := strings.Index(line, " needsSession=true\n"); j >= 0 && !strings.ContainsAny(line[:j], " \n") {
				csv = line[:j]
			}
		}
		list := strings.Split(csv, ",")
		expect(csv != "" && len(list) >= 2 && sort.StringsAreSorted(list), "agy's models line %q is not a sorted list of two or more", csv)
	}
	expect(!xhigh(pin), "ultra pin names xhigh")
	for _, retired := range []string{"gemini-3.8-flash-high", "gemini-4-argon-high"} {
		expect(!strings.Contains(pin, retired), "ultra pin names %s", retired)
	}
}

// c0474/activities-caps: the activity tiers and token caps, the deliverers, and no CLI gaining or losing a tier
func activitiesCaps(repo string) {
	layers, cfg, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	root := layers[0]
	tier := func(act, lvl, want string) {
		got := cfg.Activities[act].Settings[lvl].Alias
		expect(got == want, "activities.%s.%s is %q, want %q", act, lvl, got, want)
	}
	caps := func(act string, want int) {
		expect(cfg.Activities[act].MaxTokens == want, "activities.%s max_tokens %d, want %d", act, cfg.Activities[act].MaxTokens, want)
	}
	tier("idea", "all", "xlight")
	caps("idea", 500000)
	tier("idea-challenge", "all", "light")
	caps("idea-challenge", 500000)
	tier("design", "easy", "xlight")
	tier("design", "normal", "heavy")
	tier("design", "risky", "heavy")
	caps("design", 3000000)
	tier("final-review", "easy", "light")
	tier("final-review", "normal", "heavy")
	tier("final-review", "risky", "ultra")
	caps("final-review", 3000000)
	tier("raft", "normal", "light")
	tier("code", "normal", "light")
	caps("code", 12000000)
	tier("design-review", "normal", "heavy")
	tier("raft-review", "normal", "heavy")
	tier("approve", "all", "heavy")

	deliver := func(act string, want ...string) {
		got, err := g.Deliverers(layers, act, "normal")
		expect(err == nil && slices.Equal(got, want), "deliverers of %s %v, want %v", act, got, want)
	}
	deliver("idea", "claude", "grok", "agent", "agy")
	deliver("idea-challenge", "claude", "grok", "agent", "agy")
	// f0661 override: grok sets heavy and ultra (it rotates by activity like agy and agent), so it delivers design too
	deliver("design", "claude", "grok", "agent", "kimi", "agy")
	gx, hasGX := entryOf(root, "grok", "xlight")
	ax, _ := entryOf(root, "agent", "xlight")
	expect(hasGX && gx.Model != "" && gx.Model == ax.Model, "grok.xlight %q is not agent's %q", gx.Model, ax.Model)
	gl, hasGL := entryOf(root, "grok", "light")
	expect(hasGL && gl.Model != "", "grok.light missing")
	s, _, err := g.ResolveAlias(layers, "grok", "light")
	expect(err == nil && s != nil, "grok light does not resolve")
	for _, alias := range []string{"xlight", "light", "ultra"} {
		_, has := entryOf(root, "kimi", alias)
		expect(!has, "kimi.%s is set", alias)
	}
	kh, hasKH := entryOf(root, "kimi", "heavy")
	expect(hasKH && kh.Model != "", "kimi.heavy missing")
	for _, cli := range []string{"agent", "claude", "agy"} {
		for _, alias := range g.Aliases {
			e, has := entryOf(root, cli, alias)
			expect(has && e.Model != "", "%s.%s missing", cli, alias)
		}
	}
	_, agentReview := root.CLIs["agent"]["review"]
	expect(!agentReview, "agent has a review table")
	rev, hasRev := reviewOf(root, "agy")
	_, hasL := rev["light"]
	_, hasH := rev["heavy"]
	expect(hasRev && hasL && hasH, "agy's review table lacks light or heavy")
}

// c0117/models: the root .models.toml resolves every model step, and a fallback carries the role's cap
func models117(repo string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	root := layers[0]
	resolve := func(role string) g.Resolved {
		r, err := g.ResolveRole(layers, role, "")
		expect(err == nil, "roles.%s does not resolve: %v", role, err)
		return r
	}
	for _, role := range []string{"idea", "design", "raft", "implementation", "final-review"} {
		r := resolve(role)
		for _, cli := range []string{"claude", "kimi", "grok", "agent"} {
			_, has := r.Specs[cli]
			expect(has, "roles.%s has no %s try", role, cli)
		}
		expect(len(r.Order) == 4, "roles.%s has %d tries", role, len(r.Order))
	}
	idea := resolve("idea")
	expect(idea.Specs["claude"].Model == roleStr(root.Roles["idea"], "model") && idea.Specs["claude"].Model != "", "idea's claude model")
	expect(idea.Specs["claude"].Effort == "medium", "idea's effort %q", idea.Specs["claude"].Effort)
	run := resolve("implementation")
	expect(run.Specs["claude"].Model == roleStr(root.Roles["implementation"], "model") && run.Specs["claude"].Model != "", "implementation's claude model")
	fb := func(cli string) string { s, _ := root.Fallbacks[cli]["model"].(string); return s }
	kimi := run.Specs["kimi"]
	expect(kimi.Model == fb("kimi") && kimi.MaxTokens == 12000000 && kimi.Effort == "high" && kimi.Rank == 3, "implementation's kimi try %+v", kimi)
	grok := run.Specs["grok"]
	expect(grok.Model == fb("grok") && grok.MaxTokens == 12000000, "implementation's grok try %+v", grok)
	agent := run.Specs["agent"]
	expect(agent.Model == fb("agent") && agent.MaxCalls == 200, "implementation's agent try %+v", agent)
	review := resolve("final-review").Specs["grok"]
	expect(review.Effort == "high" && review.MaxTokens == 2000000 && review.Rank == 4, "final-review's grok try %+v", review)
	expect(g.ActivityFor("zz-review", "raft") == "raft-review", "zz-review raft")
	expect(g.ActivityFor("zz-review", "design") == "design-review", "zz-review design")
}

// --- the six tests/tooling lineup specs (c0500 AC2), white-box Luau the cutover deleted: each check holds the cases
// that read the root .models.toml, in Go over guardutil and model; their cases on synthetic tables are Go unit tests ---

// noXhigh: no [clis.*] entry, review entry, [roles.*] model or effort names xhigh (models-review-table's c0474 case)
func noXhigh(root g.ModelsLayer) {
	for _, cli := range g.CLIs {
		for _, alias := range g.Aliases {
			if e, has := entryOf(root, cli, alias); has {
				expect(e.Effort != "xhigh" && !xhigh(e.Model), "%s.%s is xhigh", cli, alias)
			}
		}
		if rev, has := reviewOf(root, cli); has {
			for alias, r := range rev {
				expect(r.Effort != "xhigh" && !xhigh(r.Model), "%s.review.%s is xhigh", cli, alias)
			}
		}
	}
	for role, def := range root.Roles {
		expect(roleStr(def, "effort") != "xhigh" && !xhigh(roleStr(def, "model")), "roles.%s is xhigh", role)
	}
}

// agyPairs: every same-risk writer/review pair on agy resolves, on two models of different families
func agyPairs(layers []g.ModelsLayer) {
	for _, pair := range g.Pairs {
		for _, lvl := range levels {
			w, _ := g.ResolveActivity(layers, "agy", pair[0], lvl, "", "")
			r, _ := g.ResolveActivity(layers, "agy", pair[1], lvl, "", "")
			expect(w != nil && r != nil && !g.SameModel(w.Model, r.Model), "agy %s/%s and %s/%s do not resolve same-model=no", pair[0], lvl, pair[1], lvl)
		}
	}
}

// everyActivity: cli resolves every activity at every level, to a model the table holds for it
func everyActivity(layers []g.ModelsLayer, cli string) {
	held, err := g.ModelsOf(layers, cli)
	expect(err == nil, "models of %s: %v", cli, err)
	for _, act := range g.Activities {
		for _, lvl := range levels {
			s, why := g.ResolveActivity(layers, cli, act, lvl, "", "")
			expect(s != nil, "%s cannot deliver %s at %s: %s", cli, act, lvl, why)
			if s != nil {
				expect(slices.Contains(held, s.Model), "%s %s/%s resolves to %s, not one of its models %v", cli, act, lvl, s.Model, held)
			}
		}
	}
}

// tooling/models-pin: the frozen root table gives every pinned answer line for line, and the root's own pin is whole
func modelsPin(repo string) { pinScope(repo) }

// tooling/models-review-table: zero xhigh in [clis.*] and [roles.*], every agy writer/review pair on two families, and
// every review activity resolving on each CLI that has the whole alias set
func modelsReviewTable(repo string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	noXhigh(layers[0])
	agyPairs(layers)
	for _, cli := range []string{"claude", "agy"} {
		for _, act := range reviews {
			for _, lvl := range levels {
				s, why := g.ResolveActivity(layers, cli, act, lvl, "", "")
				expect(s != nil, "%s has no %s at %s: %s", cli, act, lvl, why)
			}
		}
	}
}

// tooling/work-can (the repository's own table): every activity at every level has a deliverer, and claude and agy,
// the CLIs with the whole alias set, deliver every one of them (a risky review needs ultra)
func workCan(repo string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	for _, act := range g.Activities {
		for _, lvl := range levels {
			got, err := g.Deliverers(layers, act, lvl)
			expect(err == nil && len(got) > 0, "no CLI delivers %s at %s: %v", act, lvl, err)
		}
	}
	for _, cli := range []string{"claude", "agy"} {
		everyActivity(layers, cli)
	}
}

// tooling/model-cmd (the live root): `./zn model <activity> --risk <level>` prints one line naming the resolved
// model for every CLI that delivers it, and no line names xhigh
func modelCmd(repo string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	noXhigh(layers[0])
	for _, act := range g.Activities {
		for _, lvl := range levels {
			clis, err := g.Deliverers(layers, act, lvl)
			expect(err == nil, "deliverers of %s at %s: %v", act, lvl, err)
			for _, cli := range clis {
				s, why := g.ResolveActivity(layers, cli, act, lvl, "", "")
				if s == nil {
					expect(false, "%s delivers %s at %s but does not resolve it: %s", cli, act, lvl, why)
					continue
				}
				line := model.Line(act, lvl, *s, nil)
				expect(strings.Contains(line, " model="+s.Model+" ") && !xhigh(line), "model %s --risk %s on %s: %q", act, lvl, cli, line)
			}
		}
	}
}

// tooling/models-activities: the legacy lookups still answer on the root file, the activity table resolves on agy at
// every level with zero xhigh, and agy's writer and reviewer are of different families
func modelsActivities(repo string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	root := layers[0]
	for role := range root.Roles {
		_, err := g.ResolveRole(layers, role, "")
		expect(err == nil, "roles.%s does not resolve: %v", role, err)
	}
	noXhigh(root)
	everyActivity(layers, "agy")
	agyPairs(layers)
}

// tooling/review-record (a dispatched review): the model a review resolves to on each CLI is one the table holds for
// that CLI, so the review's record can name the writer it matches
func reviewRecord(repo string) {
	layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
	if !ok {
		return
	}
	for _, act := range reviews {
		for _, lvl := range levels {
			clis, err := g.Deliverers(layers, act, lvl)
			expect(err == nil && len(clis) > 0, "no CLI delivers %s at %s: %v", act, lvl, err)
			for _, cli := range clis {
				held, _ := g.ModelsOf(layers, cli)
				s, why := g.ResolveActivity(layers, cli, act, lvl, "", "")
				expect(s != nil && slices.Contains(held, s.Model), "%s %s/%s: %v %s", cli, act, lvl, s, why)
			}
		}
	}
}

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintln(os.Stderr, "usage: driver <check> <repo> [<scratch>]")
		os.Exit(2)
	}
	check, repo := os.Args[1], os.Args[2]
	scratch := filepath.Join(repo, ".scratch")
	if len(os.Args) > 3 {
		scratch = os.Args[3]
	}
	switch check {
	case "pin-scope":
		pinScope(repo)
	case "agy-model-cli":
		agyModelCLI(repo, scratch)
	case "pin-fixture":
		pinFixture(repo)
	case "activities-caps":
		activitiesCaps(repo)
	case "models":
		models117(repo)
	case "models-pin":
		modelsPin(repo)
	case "models-review-table":
		modelsReviewTable(repo)
	case "work-can":
		workCan(repo)
	case "model-cmd":
		modelCmd(repo)
	case "models-activities":
		modelsActivities(repo)
	case "review-record":
		reviewRecord(repo)
	case "regen":
		layers, _, ok := load(read(filepath.Join(repo, ".models.toml")))
		if ok {
			out := filepath.Join(repo, "z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt")
			if err := os.WriteFile(out, []byte(strings.Join(spinLines(layers), "\n")+"\n"), 0o644); err != nil {
				expect(false, "write %s: %v", out, err)
			}
		}
	default:
		fmt.Fprintf(os.Stderr, "no check %s\n", check)
		os.Exit(2)
	}
	for _, f := range failed {
		fmt.Fprintln(os.Stderr, "FAIL "+f)
	}
	if len(failed) > 0 {
		os.Exit(1)
	}
}
]==]

-- builds the driver into <dir>/driver from <top>/z-nile/go with the source overlaid at cmd/c0500driver, its build cache
-- in <here>/.cache/go-build; returns the driver's path. <dir> is removed first and lies outside any fixture repository,
-- so a rebuilt fixture keeps it.
function lineup.build(top: string, here: string, dir: string): string
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(`{dir}/gotmp`)
	local godir = `{top}/z-nile/go`
	local driver = `{dir}/driver`
	fs.writeFile(`{dir}/driver.go`, lineup.SOURCE)
	fs.writeFile(
		`{dir}/overlay.json`,
		serde.encode("json", { Replace = { [`{godir}/cmd/c0500driver/main.go`] = `{dir}/driver.go` } })
	)
	if not fs.isDir(`{here}/.cache/go-build`) then
		fs.writeDir(`{here}/.cache/go-build`)
	end
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	env.GOCACHE = `{here}/.cache/go-build`
	env.GOTMPDIR = `{dir}/gotmp`
	env.GOFLAGS = "-buildvcs=false"
	env.GOTELEMETRY = "off"
	env.CGO_ENABLED = "0"
	local r = process.exec(
		"go",
		{ "build", "-overlay", `{dir}/overlay.json`, "-o", driver, "./cmd/c0500driver" },
		{ cwd = godir, env = env }
	)
	assert(r.ok, `go build of the c0500 driver failed ({r.code}): {r.stderr}{r.stdout}`)
	return driver
end

return lineup
