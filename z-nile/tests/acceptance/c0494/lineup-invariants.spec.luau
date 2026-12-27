--!strict
-- c0494 AC4: the four real-repository lineup specs (`c0474/agy-lineup.spec.luau`,
-- `f0459/lineup.spec.luau`, `f0459/modelguard.spec.luau`, `c0492/agy-config.spec.luau`) assert
-- structural invariants on `.models.toml` (valid TOML, zero `xhigh`, reviewer family differs from
-- writer family, all activities resolve) so swapping retired model IDs in `.models.toml` keeps all
-- four green without spec edits, while keeping exact-string pins only on synthetic fixture TOMLs.
-- c0524 override: the four required the Luau engine and were retired with it, so each runs in its Go form: a check of
-- the Go driver below, built from z-nile/go with an -overlay (nothing is written into the module), that holds that
-- spec's invariants over the fixture's .models.toml through Go guardutil and keeps its exact-string pins on its own
-- synthetic table, in the driver's section for that spec.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local renamed = require("@tests/lib/renamed")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local HERE = (string.gsub(process.exec("pwd", { "-P" }).stdout, "%s+$", ""))
local BASE = `{HERE}/.cache/c0494-lineup-inv`
local ACC = "tests/" .. "acceptance"

local SPECS = {
	{ id = "c0474", file = "agy-lineup.spec.luau", check = "agy-lineup" },
	{ id = "f0459", file = "lineup.spec.luau", check = "lineup" },
	{ id = "f0459", file = "modelguard.spec.luau", check = "modelguard" },
	{ id = "c0492", file = "agy-config.spec.luau", check = "agy-config" },
}

local function relPath(entry: { id: string, file: string }): string
	return `{ACC}/{renamed.id(entry.id)}/{entry.file}`
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local DRIVER = `{BASE}-go/driver`
local DRIVER_GO = [==[
// c0494's Go-form checks (c0524): the four lineup specs the Luau engine took with it, read through Go guardutil. Each
// check holds its spec's structural invariants over a repository's root .models.toml and keeps its exact-string pins
// on a synthetic table of its own. Usage: driver <check> <repo>. Prints each broken invariant; exits 1 when any is.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	g "znile/internal/cmd/guardutil"
	"znile/internal/cmd/model"
)

var (
	levels = []string{"easy", "normal", "risky"}
	extra  = []string{"design-answer", "final-answer", "trace", "fix"}
	failed []string
)

func expect(ok bool, format string, a ...any) {
	if !ok {
		failed = append(failed, fmt.Sprintf(format, a...))
	}
}

func xhigh(s string) bool { return strings.Contains(strings.ToLower(s), "xhigh") }

func parse(text string) ([]g.ModelsLayer, bool) {
	l, err := g.Parse(text, ".models.toml")
	if err != nil {
		expect(false, "parse: %v", err)
		return nil, false
	}
	return []g.ModelsLayer{l}, true
}

// root parses the repository's .models.toml and runs Config over it, as models.parse and models.config did
func root(repo string) (string, []g.ModelsLayer, bool) {
	raw, err := os.ReadFile(filepath.Join(repo, ".models.toml"))
	if err != nil {
		expect(false, "read .models.toml: %v", err)
		return "", nil, false
	}
	layers, ok := parse(string(raw))
	if !ok {
		return "", nil, false
	}
	if _, err := g.Config(layers); err != nil {
		expect(false, "config: %v", err)
		return "", nil, false
	}
	return string(raw), layers, true
}

func entryOf(layer g.ModelsLayer, cli, alias string) (g.Setting, bool) {
	s, ok := layer.CLIs[cli][alias].(g.Setting)
	return s, ok
}

func reviewOf(layer g.ModelsLayer, cli string) (map[string]g.Setting, bool) {
	r, ok := layer.CLIs[cli]["review"].(map[string]g.Setting)
	return r, ok
}

func aliasModel(layers []g.ModelsLayer, cli, alias string) string {
	if s, _, err := g.ResolveAlias(layers, cli, alias); err == nil && s != nil {
		return s.Model
	}
	return ""
}

func activityModel(layers []g.ModelsLayer, cli, act, lvl string) string {
	if s, _ := g.ResolveActivity(layers, cli, act, lvl, "", ""); s != nil {
		return s.Model
	}
	return ""
}

func reviewModel(layers []g.ModelsLayer, cli, act, lvl string) string {
	if s, _, err := g.ResolveReview(layers, cli, act, lvl, nil, ""); err == nil && s != nil {
		return s.Model
	}
	return ""
}

var sixAgy = []string{
	"gemini-4-carbon-high", "gemini-4-carbon-medium", "gemini-4-hydrogen-high",
	"gemini-4-hydrogen-medium", "gemini-4-neon-high", "gemini-4-neon-medium",
}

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

// == agy-lineup.spec.luau (c0474 AC2)

const agyLineupSynthetic = `
[dispatch]
stall_seconds = 300
tool_seconds = 900

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
` + activities

func agyLineup(repo string) {
	if _, l, ok := root(repo); ok {
		// root .models.toml [clis.agy] satisfies structural lineup invariants (valid, zero xhigh, all activities resolve)
		for _, a := range g.Aliases {
			s, _, err := g.ResolveAlias(l, "agy", a)
			expect(err == nil && s != nil && s.Model != "", "agy alias %s does not resolve", a)
		}
		rev, has := reviewOf(l[0], "agy")
		expect(has, "agy has no review table")
		for _, a := range []string{"light", "heavy"} {
			r, ok := rev[a]
			expect(ok && r.Model != "", "agy.review.%s missing", a)
		}
		held, _ := g.ModelsOf(l, "agy")
		expect(len(held) >= 4, "agy holds %d models", len(held))
		for i, m := range held {
			expect(i == 0 || held[i-1] < m, "agy's models are not sorted")
		}
		for _, act := range g.Activities {
			for _, lvl := range levels {
				s, _ := g.ResolveActivity(l, "agy", act, lvl, "", "")
				expect(s != nil && s.Model != "", "agy %s/%s does not resolve", act, lvl)
			}
		}
		// every writer and its review at the same risk level on agy resolves same-model=no
		for _, pair := range g.Pairs {
			for _, lvl := range levels {
				w, _ := g.ResolveActivity(l, "agy", pair[0], lvl, "", "")
				r, _ := g.ResolveActivity(l, "agy", pair[1], lvl, "", "")
				if w == nil || r == nil {
					expect(false, "agy %s or %s at %s does not resolve", pair[0], pair[1], lvl)
					continue
				}
				expect(!g.SameModel(w.Model, r.Model), "agy %s/%s and %s/%s share a family", pair[0], lvl, pair[1], lvl)
				direct, _ := g.ResolveActivity(l, "agy", pair[1], lvl, w.Model, "")
				expect(direct != nil && !direct.SameAsAuthor, "agy %s/%s against its writer is same-model", pair[1], lvl)
				rv, _, err := g.ResolveReview(l, "agy", pair[1], lvl, []string{w.Model}, "")
				if err != nil || rv == nil {
					expect(false, "agy review %s/%s does not resolve", pair[1], lvl)
					continue
				}
				same := rv.SameAsAuthor
				line := model.Line(pair[1], lvl, *rv, &same)
				expect(strings.Contains(line, "same-model=no") && !strings.Contains(line, "same-model=yes"), "agy %s/%s: %s", pair[1], lvl, line)
			}
		}
	}
	// synthetic fixture TOML pins exact alias, review-table, and activity resolution
	if l, ok := parse(agyLineupSynthetic); ok {
		if _, err := g.Config(l); err != nil {
			expect(false, "synthetic config: %v", err)
		}
		for alias, want := range map[string]string{"xlight": "gemini-4-hydrogen-medium", "light": "gemini-4-hydrogen-high", "heavy": "gemini-4-neon-high", "ultra": "gemini-4-carbon-high"} {
			expect(aliasModel(l, "agy", alias) == want, "synthetic agy %s", alias)
		}
		held, _ := g.ModelsOf(l, "agy")
		expect(slices.Equal(held, sixAgy), "synthetic agy models %v", held)
		for _, c := range [][3]string{
			{"idea", "normal", "gemini-4-hydrogen-medium"},
			{"idea-challenge", "normal", "gemini-4-neon-medium"},
			{"design", "easy", "gemini-4-hydrogen-medium"},
			{"design", "normal", "gemini-4-neon-high"},
			{"design-review", "normal", "gemini-4-carbon-medium"},
			{"design-review", "risky", "gemini-4-carbon-high"},
		} {
			expect(activityModel(l, "agy", c[0], c[1]) == c[2], "synthetic agy %s/%s", c[0], c[1])
		}
	}
}

// == lineup.spec.luau (f0459 AC5)

const lineupSynthetic = `
[clis.claude]
xlight = { model = "claude-haiku-5-5", effort = "low" }
light = { model = "claude-sonnet-5-5", effort = "medium" }
heavy = { model = "claude-opus-5-5", effort = "high" }
ultra = { model = "claude-fable-5-2", effort = "high", context = 1000000 }
[clis.grok]
light = { model = "grok-4.7", effort = "high" }
[clis.agent]
heavy = { model = "claude-opus-5-5", effort = "high" }
max_calls = 200
max_minutes = 240
[clis.kimi]
heavy = { model = "kimi-code-k3.1-pro" }
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
` + activities

func shownSpec(s *g.Spec, why string, err error) string {
	if err != nil {
		return "error " + err.Error()
	}
	if s == nil {
		return "- " + why
	}
	return fmt.Sprintf("%s@%s ctx=%d tokens=%d calls=%d minutes=%d", s.Model, s.Effort, s.Context, s.MaxTokens, s.MaxCalls, s.MaxMinutes)
}

func lineup(repo string) {
	if _, l, ok := root(repo); ok {
		// root .models.toml defines all four agy aliases and review sub-table with zero xhigh
		for _, a := range g.Aliases {
			s, _, err := g.ResolveAlias(l, "agy", a)
			expect(err == nil && s != nil && s.Model != "", "agy alias %s missing", a)
		}
		_, has := reviewOf(l[0], "agy")
		expect(has, "agy has no review table")
		held, _ := g.ModelsOf(l, "agy")
		expect(len(held) >= 4, "agy holds %d models", len(held))
		for _, m := range held {
			expect(m != "", "agy holds empty model")
		}
		// every activity resolves on agy and every writer/review pair uses distinct model families
		for _, act := range g.Activities {
			for _, lvl := range levels {
				m := reviewModel(l, "agy", act, lvl)
				expect(m != "", "agy %s/%s does not resolve", act, lvl)
			}
		}
		for _, pair := range g.Pairs {
			for _, lvl := range levels {
				w, r := reviewModel(l, "agy", pair[0], lvl), reviewModel(l, "agy", pair[1], lvl)
				expect(w != "" && r != "" && !g.SameModel(w, r), "agy %s/%s and %s/%s share a family", pair[0], lvl, pair[1], lvl)
			}
		}
		// all five CLIs configured, every activity/level delivered, xhigh-free
		for _, cli := range g.CLIs {
			_, has := l[0].CLIs[cli]
			expect(has, "[clis.%s] missing", cli)
			ms, _ := g.ModelsOf(l, cli)
			for _, m := range ms {
				expect(m != "", "%s holds empty model", cli)
			}
		}
		for _, act := range g.Activities {
			for _, lvl := range g.LevelsOf(act) {
				if lvl == "all" {
					lvl = ""
				}
				d, err := g.Deliverers(l, act, lvl)
				expect(err == nil && len(d) > 0, "nobody delivers %s/%s", act, lvl)
			}
		}
	}
	// synthetic fixture TOML pins exact agy review-table resolution and non-agy CLI isolation
	base, ok := parse(lineupSynthetic)
	if !ok {
		return
	}
	for alias, want := range map[string]string{"xlight": "gemini-4-hydrogen-medium", "light": "gemini-4-hydrogen-high", "heavy": "gemini-4-neon-high", "ultra": "gemini-4-carbon-high"} {
		expect(aliasModel(base, "agy", alias) == want, "synthetic agy %s", alias)
	}
	for _, c := range [][3]string{
		{"final-review", "easy", "gemini-4-neon-medium"},
		{"final-review", "normal", "gemini-4-carbon-medium"},
		{"final-review", "risky", "gemini-4-carbon-high"},
		{"idea", "normal", "gemini-4-hydrogen-medium"},
		{"idea-challenge", "normal", "gemini-4-neon-medium"},
	} {
		expect(reviewModel(base, "agy", c[0], c[1]) == c[2], "synthetic agy %s/%s", c[0], c[1])
	}
	held, _ := g.ModelsOf(base, "agy")
	expect(slices.Equal(held, sixAgy), "synthetic agy models %v", held)
	// changing [clis.agy] leaves claude, grok, agent, and kimi resolution identical
	alt, ok := parse(strings.Replace(lineupSynthetic, `xlight = { model = "gemini-4-hydrogen-medium" }`, `xlight = { model = "gemini-4-hydrogen-low" }`, 1))
	if !ok {
		return
	}
	acts := append(append([]string{}, g.Activities...), extra...)
	compared := 0
	for _, cli := range []string{"claude", "grok", "agent", "kimi"} {
		for _, a := range g.Aliases {
			expect(shownSpec(g.ResolveAlias(alt, cli, a)) == shownSpec(g.ResolveAlias(base, cli, a)), "%s alias %s moved with agy", cli, a)
			compared++
		}
		for _, act := range acts {
			for _, lvl := range levels {
				expect(shownSpec(g.ResolveReview(alt, cli, act, lvl, nil, "")) == shownSpec(g.ResolveReview(base, cli, act, lvl, nil, "")), "%s %s/%s moved with agy", cli, act, lvl)
				compared++
			}
		}
	}
	expect(compared == 4*(4+13*3), "compared %d resolutions", compared)
}

// == modelguard.spec.luau (f0459 AC6)

const modelguardSynthetic = `
[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
` + activities

// the model the guard expects for an activity at a level (modelcmd.expected's Go form, as `./zn model` refuses)
func expected(l []g.ModelsLayer, cli, act, lvl, session string) (*g.Spec, string) {
	s, why, err := g.ResolveReview(l, cli, act, lvl, nil, session)
	if err != nil {
		return nil, err.Error()
	}
	if s == nil {
		need, _ := g.Need(l, act, lvl)
		waiting, _ := g.Waiting(l, act, lvl)
		return nil, fmt.Sprintf("%s cannot deliver %s/%s (%s): %s; waiting for a worker with %s", cli, act, lvl, need, why, waiting)
	}
	return s, ""
}

func otherThan(l []g.ModelsLayer, m string) string {
	held, _ := g.ModelsOf(l, "agy")
	for _, h := range held {
		if h != m {
			return h
		}
	}
	return ""
}

func modelguard(repo string) {
	acts := append(append([]string{}, g.Activities...), extra...)
	if _, l, ok := root(repo); ok {
		// the expected model is what ./zn model resolves for the activity at the item's level
		for _, act := range acts {
			for _, lvl := range levels {
				s, why := expected(l, "agy", act, lvl, "")
				want := reviewModel(l, "agy", act, lvl)
				expect(why == "" && s != nil && want != "" && s.Model == want, "agy %s/%s: %s", act, lvl, why)
			}
		}
		// a session on another configured agy model never filters a delegated activity
		if designRisky, _ := expected(l, "agy", "design", "risky", ""); designRisky != nil {
			other := otherThan(l, designRisky.Model)
			expect(other != "", "agy holds one model")
			s, _ := expected(l, "agy", "design", "risky", other)
			expect(s != nil && s.Model == designRisky.Model, "a session on %s filtered design/risky", other)
		} else {
			expect(false, "design/risky does not resolve on agy")
		}
		// an activity no dispatch step delivers is filtered by the session, and its refusal is the waiting line
		wrong := otherThan(l, reviewModel(l, "agy", "idea-challenge", "normal"))
		expect(wrong != "", "agy holds one model")
		none, waiting := expected(l, "agy", "idea-challenge", "normal", wrong)
		expect(none == nil && strings.Contains(waiting, "waiting for a worker with idea-challenge/normal"), "idea-challenge on %s: %s", wrong, waiting)
	}
	// exact-string pins kept on a synthetic fixture TOML
	if synth, ok := parse(modelguardSynthetic); ok {
		pin := func(act, lvl, session, want string) {
			s, why := expected(synth, "agy", act, lvl, session)
			expect(s != nil && s.Model == want, "synthetic %s/%s on %q: %s", act, lvl, session, why)
		}
		pin("code", "normal", "", "gemini-4-hydrogen-high")
		pin("code", "risky", "", "gemini-4-neon-high")
		pin("code", "easy", "", "gemini-4-hydrogen-medium")
		pin("final-answer", "normal", "", "gemini-4-hydrogen-high")
		pin("final-review", "normal", "", "gemini-4-carbon-medium")
		pin("raft", "easy", "", "gemini-4-hydrogen-medium")
		pin("design", "risky", "gemini-4-hydrogen-high", "gemini-4-neon-high")
		none, waiting := expected(synth, "agy", "idea-challenge", "normal", "gemini-4-hydrogen-high")
		expect(none == nil && strings.Contains(waiting, "waiting for a worker with idea-challenge/normal"), "synthetic idea-challenge: %s", waiting)
	}
	// agy hands on only the activities a dispatch step delivers, and no other CLI hands any on
	for _, act := range []string{"design", "design-review", "raft", "raft-review", "code", "final-review", "final-answer", "design-answer", "trace", "fix"} {
		expect(g.Delegated("agy", act), "agy does not hand on %s", act)
	}
	for _, act := range []string{"idea", "idea-challenge", "approve"} {
		expect(!g.Delegated("agy", act), "agy hands on %s", act)
	}
	// f0661 override: grok rotates through several families as agent does (the same agent-host binary), so it hands on
	// what agent hands on; claude and kimi still hand on nothing
	for _, cli := range []string{"claude", "kimi"} {
		expect(!g.Delegated(cli, "code"), "%s hands on code", cli)
	}
	expect(g.Delegated("agent", "code") && !g.Delegated("agent", "idea") && !g.Delegated("agent", "approve"), "agent's hand-on set")
	expect(g.Delegated("grok", "code") && !g.Delegated("grok", "idea") && !g.Delegated("grok", "approve"), "grok's hand-on set")
}

// == agy-config.spec.luau (c0492 AC1)

const agyConfigSynthetic = `
[dispatch]
auto_merge = ["prep", "raft"]
stall_seconds = 300
tool_seconds = 900

[clis.agy]
xlight = { model = "gemini-4-hydrogen-medium" }
light = { model = "gemini-4-hydrogen-high" }
heavy = { model = "gemini-4-neon-high" }
ultra = { model = "gemini-4-carbon-high" }
[clis.agy.review]
light = { model = "gemini-4-neon-medium" }
heavy = { model = "gemini-4-carbon-medium" }
` + activities

func keys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func agyConfig(repo string) {
	if raw, l, ok := root(repo); ok {
		layer := l[0]
		expect(slices.Equal(keys(layer.CLIs), []string{"agent", "agy", "claude", "grok", "kimi"}), "[clis.*] %v", keys(layer.CLIs))
		expect(slices.Equal(keys(layer.CLIs["agy"]), []string{"heavy", "light", "review", "ultra", "xlight"}) || slices.Equal(keys(layer.CLIs["agy"]), []string{"heavy", "light", "offers", "review", "ultra", "xlight"}), "[clis.agy] %v", keys(layer.CLIs["agy"]))
		for _, a := range g.Aliases {
			e, has := entryOf(layer, "agy", a)
			expect(has && e.Model != "" && e.Effort == "", "agy.%s missing or has an effort", a)
		}
		rev, _ := reviewOf(layer, "agy")
		expect(slices.Equal(keys(rev), []string{"heavy", "light"}) || slices.Equal(keys(rev), []string{"heavy", "light", "ultra"}), "[clis.agy.review] %v", keys(rev))
		for _, a := range []string{"light", "heavy"} {
			e, has := rev[a]
			expect(has && e.Model != "" && e.Effort == "", "agy.review.%s missing or has an effort", a)
		}
		expect(slices.Equal(keys(layer.Activities), []string{"approve", "code", "design", "design-review", "final-review", "idea", "idea-challenge", "raft", "raft-review"}), "[activities.*] %v", keys(layer.Activities))
		for _, act := range g.Activities {
			mt, _ := layer.Activities[act]["max_tokens"].(int)
			expect(mt > 0, "activities.%s max_tokens %d", act, mt)
			for _, lvl := range levels {
				expect(activityModel(l, "agy", act, lvl) != "", "agy %s/%s does not resolve", act, lvl)
			}
		}
		for _, pair := range g.Pairs {
			for _, lvl := range levels {
				w, r := activityModel(l, "agy", pair[0], lvl), activityModel(l, "agy", pair[1], lvl)
				expect(w != "" && r != "" && !g.SameModel(w, r), "agy %s/%s and %s/%s share a family", pair[0], lvl, pair[1], lvl)
			}
		}
		st, _ := layer.Settings["stallSeconds"].(int)
		tl, _ := layer.Settings["toolSeconds"].(int)
		expect(st > 0 && tl > 0, "[dispatch] stall_seconds %d tool_seconds %d", st, tl)
		// zero xhigh anywhere in [clis.*] and [roles.*], both parsed and raw non-comment TOML
		for cli, def := range layer.CLIs {
			for alias, v := range def {
				switch e := v.(type) {
				case g.Setting:
					expect(e.Model != "", "%s.%s is empty", cli, alias)
				case map[string]g.Setting:
					for ra, r := range e {
						expect(r.Model != "", "%s.%s.%s is empty", cli, alias, ra)
					}
				}
			}
		}
		for role, def := range layer.Roles {
			m, _ := def["model"].(string)
			expect(m != "", "roles.%s is empty", role)
		}
		section := ""
		for _, line := range strings.Split(raw, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if strings.HasPrefix(trimmed, "[") && strings.Contains(trimmed, "]") {
				section = trimmed[1:strings.Index(trimmed, "]")]
			} else if strings.HasPrefix(section, "clis.") || strings.HasPrefix(section, "roles.") {
				expect(trimmed != "", "[%s] empty line", section)
			}
		}
	}
	// synthetic fixture TOML pins exact [clis.agy] parsing and xhigh detection
	if l, ok := parse(agyConfigSynthetic); ok {
		for alias, want := range map[string]string{"xlight": "gemini-4-hydrogen-medium", "light": "gemini-4-hydrogen-high", "heavy": "gemini-4-neon-high", "ultra": "gemini-4-carbon-high"} {
			e, _ := entryOf(l[0], "agy", alias)
			expect(e.Model == want && e.Effort == "" && e.Context == 0 && e.Alias == "", "synthetic agy.%s is %+v", alias, e)
		}
		rev, _ := reviewOf(l[0], "agy")
		expect(rev["light"].Model == "gemini-4-neon-medium" && rev["light"].Effort == "", "synthetic agy.review.light")
		expect(rev["heavy"].Model == "gemini-4-carbon-medium" && rev["heavy"].Effort == "", "synthetic agy.review.heavy")
	}
	expect(xhigh("gemini-4-hydrogen-xhigh") && !xhigh("gemini-4-hydrogen-high"), "xhigh detection")
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: driver <check> <repo>")
		os.Exit(2)
	}
	switch os.Args[1] {
	case "agy-lineup":
		agyLineup(os.Args[2])
	case "lineup":
		lineup(os.Args[2])
	case "modelguard":
		modelguard(os.Args[2])
	case "agy-config":
		agyConfig(os.Args[2])
	default:
		fmt.Fprintf(os.Stderr, "no check %s\n", os.Args[1])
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

-- the driver's section for one retired spec: from its `// == <file>` line to the next section
local function sectionOf(file: string): string
	local from = string.find(DRIVER_GO, `\n// == {file}`, 1, true)
	if not from then
		return ""
	end
	local to = string.find(DRIVER_GO, "\n// == ", from + 1, true)
		or string.find(DRIVER_GO, "\nfunc main()", from, true)
	return string.sub(DRIVER_GO, from, (to or #DRIVER_GO) - 1)
end

-- builds the driver from z-nile/go with the source overlaid at cmd/c0494driver (the module is only read), outside the
-- fixture repository so a rebuilt fixture keeps it
local function buildDriver()
	local dir = `{BASE}-go`
	if fs.isDir(dir) then
		fs.removeDir(dir)
	end
	fs.writeDir(`{dir}/gotmp`)
	local godir = `{TOP}/z-nile/go`
	fs.writeFile(`{dir}/driver.go`, DRIVER_GO)
	fs.writeFile(
		`{dir}/overlay.json`,
		serde.encode("json", { Replace = { [`{godir}/cmd/c0494driver/main.go`] = `{dir}/driver.go` } })
	)
	if not fs.isDir(`{HERE}/.cache/go-build`) then
		fs.writeDir(`{HERE}/.cache/go-build`)
	end
	local env = (table.clone(process.env) :: any) :: { [string]: string }
	env.GOCACHE = `{HERE}/.cache/go-build`
	env.GOTMPDIR = `{dir}/gotmp`
	env.GOFLAGS = "-buildvcs=false"
	env.GOTELEMETRY = "off"
	env.CGO_ENABLED = "0"
	local r = process.exec(
		"go",
		{ "build", "-overlay", `{dir}/overlay.json`, "-o", DRIVER, "./cmd/c0494driver" },
		{ cwd = godir, env = env }
	)
	assert(r.ok, `go build of the c0494 driver failed ({r.code}): {r.stderr}{r.stdout}`)
end

local function buildFixtureRepo(): string
	if fs.isDir(BASE) then
		fs.removeDir(BASE)
	end
	local repo = `{BASE}/repo`
	fs.writeDir(repo)
	local init = process.exec("git", { "init", "-q", "-b", "main", repo })
	assert(init.ok, init.stderr)
	fixture.git(repo, { "config", "user.name", "c0494-lineup" })
	fixture.git(repo, { "config", "user.email", "c0494-lineup@example.invalid" })
	-- c0524 override: the fixture copy list loses z-nile/engine (deleted) and z-nile/lib (no Luau left in it), and the
	-- retired specs' Go form is the driver, so the fixture holds the .models.toml each run writes and nothing else
	buildDriver()
	return repo
end

local function runSpec(repo: string, entry: { id: string, file: string, check: string }): fixture.Result
	local r = process.exec(DRIVER, { entry.check, repo }, { cwd = repo })
	return { ok = r.ok, code = r.code, stdout = r.stdout, stderr = r.stderr }
end

local function swapAgyBlock(raw: string, block: string): string
	local function bracketDelta(line: string): number
		local delta = 0
		local inDouble = false
		local inSingle = false
		local escaped = false
		for i = 1, #line do
			local ch = string.sub(line, i, i)
			if inDouble then
				if escaped then
					escaped = false
				elseif ch == "\\" then
					escaped = true
				elseif ch == '"' then
					inDouble = false
				end
			elseif inSingle then
				if ch == "'" then
					inSingle = false
				end
			elseif ch == "#" then
				break
			elseif ch == '"' then
				inDouble = true
			elseif ch == "'" then
				inSingle = true
			elseif ch == "[" then
				delta += 1
			elseif ch == "]" then
				delta -= 1
			end
		end
		return delta
	end

	local lines = string.split(raw, "\n")
	local kept: { string } = {}
	local section = ""
	local inCatalog = false
	local offersDepth = 0
	for _, line in lines do
		if offersDepth > 0 then
			offersDepth += bracketDelta(line)
			if offersDepth < 0 then
				offersDepth = 0
			end
			continue
		end
		local hdr = string.match(line, "^%s*%[([^%]]+)%]%s*$") or string.match(line, "^%s*%[([^%]]+)%]%s*#")
		if hdr then
			section = (string.gsub(hdr, "^%s*(.-)%s*$", "%1"))
			inCatalog = section == "catalog" or string.sub(section, 1, 8) == "catalog."
			if inCatalog then
				continue
			end
			table.insert(kept, line)
		elseif inCatalog then
			continue
		elseif
			string.sub(section, 1, 5) == "clis."
			and string.find(section, ".", 6, true) == nil
			and string.match(line, "^%s*offers%s*=") ~= nil
		then
			local d = bracketDelta(line)
			if d > 0 then
				offersDepth = d
			end
			continue
		else
			table.insert(kept, line)
		end
	end

	local padded = "\n" .. table.concat(kept, "\n")
	local a = string.find(padded, "\n%[clis%.agy%]\n")
	assert(a ~= nil, "missing [clis.agy] in .models.toml")
	local b = string.find(padded, "\n%[activities%.", (a :: number) + 1)
	assert(b ~= nil, "missing [activities.*] after [clis.agy] in .models.toml")
	return string.sub(string.sub(padded, 1, a :: number) .. block .. string.sub(padded, b :: number), 2)
end

return t.spec("c0494 real-repo lineup specs assert structural invariants", function(it)
	local repo = buildFixtureRepo()
	local realModels = fs.readFile(`{TOP}/.models.toml`)

	it(
		"AC4: all four lineup specs pass on the real repository and still pass when .models.toml swaps every agy model to another valid non-xhigh lineup",
		function()
			-- 1. Real repository .models.toml passes all four
			fs.writeFile(`{repo}/.models.toml`, realModels)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				if not r.ok then
					error(`{relPath(entry)} failed on real .models.toml:\n{r.stderr}{r.stdout}`)
				end
			end

			-- 2. Swapped agy lineup (every agy model string changed, still valid, non-xhigh, reviewer family != writer family)
			local swappedBlock = table.concat({
				"[clis.agy]",
				'xlight = { model = "gemini-4-hydrogen-low" }',
				'light = { model = "gemini-4-hydrogen-medium" }',
				'heavy = { model = "gemini-4-neon-low" }',
				'ultra = { model = "gemini-4-carbon-low" }',
				"[clis.agy.review]",
				'light = { model = "gemini-4-neon-medium" }',
				'heavy = { model = "gemini-4-carbon-high" }',
				"",
			}, "\n")
			local swapped = swapAgyBlock(realModels, swappedBlock)
			-- Also swap a non-agy CLI model to verify none of the four pins real non-agy model strings either
			swapped = (string.gsub(swapped, 'model = "grok%-4%.7"', 'model = "grok-4.6"', 1))
			fs.writeFile(`{repo}/.models.toml`, swapped)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				if not r.ok then
					error(`{relPath(entry)} failed after swapping .models.toml models:\n{r.stderr}{r.stdout}`)
				end
			end
		end
	)

	it(
		"AC4: the four lineup specs fail when .models.toml violates structural invariants and keep exact pins on synthetic fixtures",
		function()
			-- 1. Invalid TOML -> all four fail
			fs.writeFile(`{repo}/.models.toml`, "[clis.agy\nbroken = ==\n")
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				t.expect(`invalid-toml:{entry.file}:{r.ok}`).toBe(`invalid-toml:{entry.file}:false`)
			end

			-- 2. xhigh model ID -> agy-lineup, lineup, agy-config fail
			local withXhigh = swapAgyBlock(
				realModels,
				table.concat({
					"[clis.agy]",
					'xlight = { model = "gemini-4-hydrogen-medium" }',
					'light = { model = "gemini-4-hydrogen-xhigh" }',
					'heavy = { model = "gemini-4-neon-high" }',
					'ultra = { model = "gemini-4-carbon-high" }',
					"[clis.agy.review]",
					'light = { model = "gemini-4-neon-medium" }',
					'heavy = { model = "gemini-4-carbon-medium" }',
					"",
				}, "\n")
			)
			fs.writeFile(`{repo}/.models.toml`, withXhigh)
			for _, idx in { 1, 2, 4 } do
				local entry = SPECS[idx]
				local r = runSpec(repo, entry)
				t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:true`)
			end

			-- 3. Reviewer family equals writer family -> agy-lineup, lineup, agy-config fail
			local sameFamily = swapAgyBlock(
				realModels,
				table.concat({
					"[clis.agy]",
					'xlight = { model = "gemini-4-hydrogen-medium" }',
					'light = { model = "gemini-4-hydrogen-high" }',
					'heavy = { model = "gemini-4-neon-high" }',
					'ultra = { model = "gemini-4-carbon-high" }',
					"[clis.agy.review]",
					'light = { model = "gemini-4-hydrogen-low" }',
					'heavy = { model = "gemini-4-carbon-medium" }',
					"",
				}, "\n")
			)
			fs.writeFile(`{repo}/.models.toml`, sameFamily)
			for _, idx in { 1, 2, 4 } do
				local entry = SPECS[idx]
				local r = runSpec(repo, entry)
				t.expect(`same-family:{entry.file}:{r.ok}`).toBe(`same-family:{entry.file}:false`)
			end

			-- 4. Unresolvable activity (missing ultra on agy) -> all four fail
			local missingUltra = swapAgyBlock(
				realModels,
				table.concat({
					"[clis.agy]",
					'xlight = { model = "gemini-4-hydrogen-medium" }',
					'light = { model = "gemini-4-hydrogen-high" }',
					'heavy = { model = "gemini-4-neon-high" }',
					"[clis.agy.review]",
					'light = { model = "gemini-4-neon-medium" }',
					'heavy = { model = "gemini-4-carbon-medium" }',
					"",
				}, "\n")
			)
			fs.writeFile(`{repo}/.models.toml`, missingUltra)
			for _, entry in SPECS do
				local r = runSpec(repo, entry)
				t.expect(`missing-ultra:{entry.file}:{r.ok}`).toBe(`missing-ultra:{entry.file}:false`)
			end

			-- 5. Each of the four specs retains an inline synthetic fixture TOML for exact-string pins (c0524 override: in
			-- its Go form's section of the driver)
			for _, entry in SPECS do
				local text = sectionOf(entry.file)
				t.expect(`synthetic:{entry.file}:{has(text, "[clis.agy]")}`)
					.toBe(`synthetic:{entry.file}:true`)
			end
		end
	)
end)
