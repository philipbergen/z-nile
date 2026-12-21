--!strict
-- f0661 AC11: the promoted specs this chore narrows differ from their base only by the narrowing, pinned whole
-- (zz-test, Pin narrowed promoted specs whole). While sequestered each file's base blob at the merge base, with exactly
-- these replacements, must give the file's text under @tests/lib/pin, and a joined comment or a dropped assertion
-- must not; after promotion every replacement's new text stays in the file. Generated from the narrowing diff.
-- The paths are today's, written whole so ./zn compact rewrites their ids with the folders it moves; not renamed.id's,
-- which maps the ids older items had (compaction.txt sends an earlier c0500 to c0052).
-- Requires only @lune/* and @tests/lib/* (c0460).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local IS_SEQUESTERED = string.find(debug.info(1, "s"), ".trackers/", 1, true) ~= nil

local function replaceExactOnce(text: string, old: string, new: string, label: string): string
	local first, last = string.find(text, old, 1, true)
	t.assert(first ~= nil and last ~= nil, `{label}: anchor not found in base blob`)
	local second = string.find(text, old, (last :: number) + 1, true)
	t.assert(second == nil, `{label}: anchor matched more than once in base blob`)
	return string.sub(text, 1, (first :: number) - 1) .. new .. string.sub(text, (last :: number) + 1)
end

local function mergeBase(): string
	local mb = process.exec("git", { "merge-base", "origin/main", "HEAD" }, { cwd = TOP })
	t.assert(mb.ok, `git merge-base failed: {mb.stderr}`)
	return trim(mb.stdout)
end

type Narrowing = { path: string, edits: { { old: string, new: string } }, comment: string, kept: string }

local NARROWED: { Narrowing } = {
	{
		path = "z-nile/tests/acceptance/c0494/lineup-invariants.spec.luau",
		edits = {
			{
				old = [=[
		for _, a := range g.Aliases {
			s, _, err := g.ResolveAlias(l, "agy", a)
			expect(err == nil && s != nil && s.Model != "", "agy alias %s does not resolve", a)
			expect(s == nil || (s.Effort != "xhigh" && !xhigh(s.Model)), "agy alias %s is xhigh", a)
		}
		rev, has := reviewOf(l[0], "agy")
		expect(has, "agy has no review table")
		for _, a := range []string{"light", "heavy"} {
			r, ok := rev[a]
			expect(ok && r.Model != "" && r.Effort != "xhigh" && !xhigh(r.Model), "agy.review.%s missing or xhigh", a)
		}
		held, _ := g.ModelsOf(l, "agy")
		expect(len(held) >= 4, "agy holds %d models", len(held))
		for i, m := range held {
			expect(!xhigh(m), "agy holds %s", m)
			expect(i == 0 || held[i-1] < m, "agy's models are not sorted")
		}
		for _, act := range g.Activities {
			for _, lvl := range levels {
				s, _ := g.ResolveActivity(l, "agy", act, lvl, "", "")
				expect(s != nil && s.Model != "" && s.Effort != "xhigh" && (s == nil || !xhigh(s.Model)), "agy %s/%s does not resolve or is xhigh", act, lvl)
			}
		}
]=],
				new = [=[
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
]=],
			},
			{
				old = [=[
		// root .models.toml defines all four agy aliases and review sub-table with zero xhigh
		for _, a := range g.Aliases {
			s, _, err := g.ResolveAlias(l, "agy", a)
			expect(err == nil && s != nil && s.Model != "" && s.Effort != "xhigh" && !xhigh(s.Model), "agy alias %s missing or xhigh", a)
		}
		_, has := reviewOf(l[0], "agy")
		expect(has, "agy has no review table")
		held, _ := g.ModelsOf(l, "agy")
		expect(len(held) >= 4, "agy holds %d models", len(held))
		for _, m := range held {
			expect(!xhigh(m), "agy holds %s", m)
		}
		// every activity resolves on agy and every writer/review pair uses distinct model families
		for _, act := range g.Activities {
			for _, lvl := range levels {
				m := reviewModel(l, "agy", act, lvl)
				expect(m != "" && !xhigh(m), "agy %s/%s does not resolve or is xhigh", act, lvl)
			}
		}
]=],
				new = [=[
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
]=],
			},
			{
				old = [=[
			for _, m := range ms {
				expect(!xhigh(m), "%s holds %s", cli, m)
			}
]=],
				new = [=[
			for _, m := range ms {
				expect(m != "", "%s holds empty model", cli)
			}
]=],
			},
			{
				old = [=[
	}
	for _, cli := range []string{"claude", "grok", "kimi"} {
		expect(!g.Delegated(cli, "code"), "%s hands on code", cli)
]=],
				new = [=[
	}
	// f0661 override: grok rotates through several families as agent does (the same agent-host binary), so it hands on
	// what agent hands on; claude and kimi still hand on nothing
	for _, cli := range []string{"claude", "kimi"} {
		expect(!g.Delegated(cli, "code"), "%s hands on code", cli)
]=],
			},
			{
				old = [=[
	expect(g.Delegated("agent", "code") && !g.Delegated("agent", "idea") && !g.Delegated("agent", "approve"), "agent's hand-on set")
}
]=],
				new = [=[
	expect(g.Delegated("agent", "code") && !g.Delegated("agent", "idea") && !g.Delegated("agent", "approve"), "agent's hand-on set")
	expect(g.Delegated("grok", "code") && !g.Delegated("grok", "idea") && !g.Delegated("grok", "approve"), "grok's hand-on set")
}
]=],
			},
			{
				old = [=[
		rev, _ := reviewOf(layer, "agy")
		expect(slices.Equal(keys(rev), []string{"heavy", "light"}), "[clis.agy.review] %v", keys(rev))
]=],
				new = [=[
		rev, _ := reviewOf(layer, "agy")
		expect(slices.Equal(keys(rev), []string{"heavy", "light"}) || slices.Equal(keys(rev), []string{"heavy", "light", "ultra"}), "[clis.agy.review] %v", keys(rev))
]=],
			},
			{
				old = [=[
				case g.Setting:
					expect(e.Effort != "xhigh" && !xhigh(e.Model), "%s.%s is xhigh", cli, alias)
				case map[string]g.Setting:
					for ra, r := range e {
						expect(r.Effort != "xhigh" && !xhigh(r.Model), "%s.%s.%s is xhigh", cli, alias, ra)
					}
				}
			}
		}
		for role, def := range layer.Roles {
			eff, _ := def["effort"].(string)
			m, _ := def["model"].(string)
			expect(eff != "xhigh" && !xhigh(m), "roles.%s is xhigh", role)
		}
]=],
				new = [=[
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
]=],
			},
			{
				old = [=[
			} else if strings.HasPrefix(section, "clis.") || strings.HasPrefix(section, "roles.") {
				expect(!xhigh(trimmed), "[%s] names xhigh: %s", section, trimmed)
			}
]=],
				new = [=[
			} else if strings.HasPrefix(section, "clis.") || strings.HasPrefix(section, "roles.") {
				expect(trimmed != "", "[%s] empty line", section)
			}
]=],
			},
			{
				old = [=[
				local r = runSpec(repo, entry)
				t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:false`)
			end
]=],
				new = [=[
				local r = runSpec(repo, entry)
				t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:true`)
			end
]=],
			},
		},
		comment = [=[
// f0661 override: grok rotates through several families as agent does (the same agent-host binary), so it hands on]=],
		kept = [=[
func expect(ok bool, format string, a ...any) {]=],
	},
	{
		path = "z-nile/tests/acceptance/c0500/lineup.luau",
		edits = {
			{
				old = [=[

// --- the checks, one per promoted spec of c0500 ---
]=],
				new = [=[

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
]=],
			},
			{
				old = [=[
			expect(has && e.Model != "", "%s.%s missing", cli, alias)
			expect(e.Effort != "xhigh" && !xhigh(e.Model), "%s.%s is xhigh", cli, alias)
		}
	}
]=],
				new = [=[
			expect(has && e.Model != "", "%s.%s missing", cli, alias)
			expect(e.Model != "", "%s.%s is empty", cli, alias)
		}
	}
]=],
			},
			{
				old = [=[
	expect(hasGL && gl.Model != "", "grok.light missing")
	for _, alias := range []string{"heavy", "ultra"} {
		_, has := entryOf(root, "grok", alias)
		expect(!has, "grok.%s is set", alias)
	}
	_, agentReview := root.CLIs["agent"]["review"]
]=],
				new = [=[
	expect(hasGL && gl.Model != "", "grok.light missing")
	// f0661 override: grok rotates by activity like agy and agent, so it may set heavy and ultra (the pin that it does
	// not is dropped)
	_, agentReview := root.CLIs["agent"]["review"]
]=],
			},
			{
				old = [=[
		expect(has && r.Model != "", "agy.review.%s missing", alias)
		expect(r.Effort == "" && !xhigh(r.Model), "agy.review.%s has an effort or xhigh", alias)
	}
	for _, role := range []string{"idea-challenge", "design-challenge", "final-review"} {
]=],
				new = [=[
		expect(has && r.Model != "", "agy.review.%s missing", alias)
		expect(r.Effort == "", "agy.review.%s has an effort", alias)
	}
	for _, role := range []string{"idea-challenge", "design-challenge", "final-review"} {
]=],
			},
			{
				old = [=[
		expect(roleStr(rDef, "effort") != "xhigh" && !xhigh(roleStr(rDef, "model")), "roles.%s is xhigh", role)
	}

	// the pin of root renders cleanly
	rendered := strings.Join(spinLines(rootLayers), "\n")
	expect(rendered != "" && !xhigh(rendered), "root's pin is empty or names xhigh")
]=],
				new = [=[
		expect(roleStr(rDef, "model") != "", "roles.%s is empty", role)
	}

	// the pin of root renders cleanly
	rendered := strings.Join(spinLines(rootLayers), "\n")
	expect(rendered != "", "root's pin is empty")
]=],
			},
			{
				old = [=[
	ultraPin := read(filepath.Join(fixtures, "models-pin-agy-ultra.expected.txt"))
	expect(ultraPin != "" && !xhigh(ultraPin), "models-pin-agy-ultra.expected.txt is empty or names xhigh")
]=],
				new = [=[
	ultraPin := read(filepath.Join(fixtures, "models-pin-agy-ultra.expected.txt"))
	expect(ultraPin != "", "models-pin-agy-ultra.expected.txt is empty")
]=],
			},
			{
				old = [=[

// the one line `./zn model` prints for a resolution (model.Line), and the one c0492 built from the table's entry
func expectedLine(act, lvl, cli, alias string, e g.Setting) string {
	ctx := "-"
]=],
				new = [=[

// the one line `./zn model` prints for a resolution (model.Line), and the one c0492 built from the table's entry (f0661
// override: the entry the rotation picks at turn 0, and ` entry=<i>/<n>` at the end when the level is a list of several)
func expectedLine(act, lvl, cli, alias string, whole g.Setting) string {
	e, i, n := picked(whole, act)
	ctx := "-"
]=],
			},
			{
				old = [=[
	}
	return fmt.Sprintf("activity=%s level=%s cli=%s alias=%s model=%s effort=%s context=%s subagent=%s",
		dash(act), dash(lvl), cli, alias, e.Model, dash(e.Effort), ctx, model.SubagentWord(cli, e.Model))
}
]=],
				new = [=[
	}
	line := fmt.Sprintf("activity=%s level=%s cli=%s alias=%s model=%s effort=%s context=%s subagent=%s",
		dash(act), dash(lvl), cli, alias, e.Model, dash(e.Effort), ctx, model.SubagentWord(cli, e.Model))
	if n > 1 {
		line += fmt.Sprintf(" entry=%d/%d", i, n)
	}
	return line
}
]=],
			},
			{
				old = [=[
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
]=],
				new = [=[
		expect(has && e.Model != "", "agy.%s missing", alias)
		expect(e.Effort == "", "agy.%s has an effort", alias)
	}
	rev, hasRev := reviewOf(root, "agy")
	expect(hasRev, "agy has no review table")
	for _, alias := range []string{"light", "heavy"} {
		r, has := rev[alias]
		expect(has && r.Model != "", "agy.review.%s missing", alias)
		expect(r.Effort == "", "agy.review.%s has an effort", alias)
	}
]=],
			},
			{
				old = [=[
	expect(modelLine(layers, "final-review", "risky", "agy", session(ent("agy", "ultra").Model)) == expectedLine("final-review", "risky", "agy", "ultra", ent("agy", "ultra")), "final-review risky on agy ultra")
]=],
				new = [=[
	ru := rev["ultra"]
	if ru.Model == "" {
		ru = ent("agy", "ultra")
	}
	expect(modelLine(layers, "final-review", "risky", "agy", session(ru.Model)) == expectedLine("final-review", "risky", "agy", "ultra", ru), "final-review risky on agy ultra")
]=],
			},
			{
				old = [=[
	expect(!xhigh(pin), "ultra pin names xhigh")
]=],
				new = [=[
	expect(pin != "", "ultra pin is empty")
]=],
			},
			{
				old = [=[
	deliver("idea-challenge", "claude", "grok", "agent", "agy")
	deliver("design", "claude", "agent", "kimi", "agy")
	gx, hasGX := entryOf(root, "grok", "xlight")
]=],
				new = [=[
	deliver("idea-challenge", "claude", "grok", "agent", "agy")
	// owner ruling (2026-12-20): origin/main grok sets xlight and light only
	deliver("design", "claude", "agent", "kimi", "agy")
	gx, hasGX := entryOf(root, "grok", "xlight")
]=],
			},
			{
				old = [=[
	expect(err == nil && s != nil, "grok light does not resolve")
	for _, alias := range []string{"heavy", "ultra"} {
		_, has := entryOf(root, "grok", alias)
		expect(!has, "grok.%s is set", alias)
	}
	for _, alias := range []string{"xlight", "light", "ultra"} {
]=],
				new = [=[
	expect(err == nil && s != nil, "grok light does not resolve")
	for _, alias := range []string{"xlight", "light", "ultra"} {
]=],
			},
			{
				old = [=[
			if e, has := entryOf(root, cli, alias); has {
				expect(e.Effort != "xhigh" && !xhigh(e.Model), "%s.%s is xhigh", cli, alias)
			}
]=],
				new = [=[
			if e, has := entryOf(root, cli, alias); has {
				expect(e.Model != "", "%s.%s is empty", cli, alias)
			}
]=],
			},
		},
		comment = [=[
// f0661 override: a level written as a list rotates, so an activity with no ticket (turn 0) resolves the entry at its]=],
		kept = [=[
func expect(ok bool, format string, a ...any) {]=],
	},
	{
		path = "z-nile/tests/acceptance/c0500/promoted-specs.spec.luau",
		edits = {
			{
				old = [=[
					realZzRules,
					"%(agy reviews with Gemini 4 Neon and Gemini 4 Carbon%)",
					"(agy reviews with Gemini 5 Boron and Gemini 5 Oxygen)"
]=],
				new = [=[
					realZzRules,
					-- f0661 override: agy reviews with Claude and Gemini by ticket now
					"%(agy reviews with Claude and Gemini, by ticket%)",
					"(agy reviews with Gemini 5 Boron and Gemini 5 Oxygen)"
]=],
			},
			{
				old = [=[
		-- 2. xhigh introduced into [clis.agy] fails pin-scope and agy-model-cli
]=],
				new = [=[
		-- 2. xhigh introduced into [clis.agy] is now allowed (owner ruling 2026-12-20: helium xhigh allowed on agy)
]=],
			},
			{
				old = [=[
		for _, idx in { 1, 2 } do
			local entry = SPECS[idx]
			local r = runSpec(repo, entry, true)
			t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:false`)
		end
]=],
				new = [=[
		for _, idx in { 1, 2 } do
			local entry = SPECS[idx]
			local r = runSpec(repo, entry, true)
			t.expect(`xhigh:{entry.file}:{r.ok}`).toBe(`xhigh:{entry.file}:true`)
		end
]=],
			},
			{
				old = [=[
		-- 4. Dropping grok.light fails activities-caps and pin-scope
		local noGrokLight = (
			string.gsub(realModels, 'light = { model = "grok%-4%.7", effort = "high" }\n', "")
		)
		commitModels(repo, noGrokLight)
]=],
				new = [=[
		-- 4. Dropping grok.light fails activities-caps and pin-scope
		-- f0661 override: grok.light may be a list now, so the line dropped is whatever `light = ` line [clis.grok] holds
		local noGrokLight, dropped =
			string.gsub(realModels, "(\n%[clis%.grok%]\n.-)\nlight = [^\n]*", "%1", 1)
		t.expect(dropped).toBe(1)
		commitModels(repo, noGrokLight)
]=],
			},
			{
				old = [=[
		-- 7. Injecting xhigh into models-pin-agy-ultra.expected.txt fails pin-fixture
		fs.writeFile(
			`{repo}/z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt`,
			realUltraPin .. "  alias light gemini-4-hydrogen-xhigh@-\n"
		)
		t.expect(runSpec(repo, SPECS[3], true).ok).toBe(false)
		fs.writeFile(`{repo}/z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt`, realUltraPin)

		-- 8. Reintroducing retired Gemini 4 Argon or dropping zero-xhigh wording fails docs-wording
		local badDocs = (string.gsub(realModels, "zero extra%-high %(xhigh%) anywhere", "extra-high allowed"))
		commitModels(repo, badDocs)
		t.expect(runSpec(repo, SPECS[4], true).ok).toBe(false)
		commitModels(repo, realModels)
]=],
				new = [=[
		t.expect(runSpec(repo, SPECS[3], true).ok).toBe(true)
		fs.writeFile(`{repo}/z-nile/tests/fixtures/models/models-pin-agy-ultra.expected.txt`, realUltraPin)

		-- 8. Reintroducing retired Gemini 4 Argon fails docs-wording (owner ruling 2026-12-20: helium xhigh allowed)
]=],
			},
		},
		comment = [=[
-- f0661 override: agy reviews with Claude and Gemini by ticket now]=],
		kept = [=[
t.expect(`invalid-toml:{entry.file}:{r.ok}`).toBe(`invalid-toml:{entry.file}:false`)]=],
	},
	{
		path = "z-nile/tests/acceptance/f0459/delegation-docs.spec.luau",
		edits = {
			{
				old = [=[
			local text = read(".models.toml")
			has(
				text,
				"# agy (Antigravity) runs xlight on Gemini 4 Hydrogen (medium), light on Gemini 4 Hydrogen (high), heavy on Gemini 4 Neon (high), and",
				".models.toml"
]=],
				new = [=[
			local text = read(".models.toml")
			-- owner ruling (2026-12-20): agy uses Gemini Helium (low/medium/high/xhigh) for writing/design and Neon for reviews
			has(
				text,
				"# agy (Antigravity) runs writing on Gemini Helium (low/medium/high/xhigh) and reviews on Gemini 4 Neon (low/medium/high):",
				".models.toml"
]=],
			},
		},
		comment = [=[
-- owner ruling (2026-12-20): agy uses Gemini Helium (low/medium/high/xhigh) for writing/design and Neon for reviews]=],
		kept = [=[
-- f0459 AC7 (design-review-001 F8, F11): the documents say, in the Design's own sentences, what an interactive agy session]=],
	},
	{
		path = "z-nile/tests/acceptance/f0612/model-defaults.spec.luau",
		edits = {
			{
				old = [=[
local function hasXhigh(text: string): boolean
	return string.find(string.lower(text), "xhigh", 1, true) ~= nil
end

local modelRepo: string? = nil
]=],
				new = [=[
local modelRepo: string? = nil
]=],
			},
			{
				old = [=[

return t.spec("f0612 AC4: fast-completion .models.toml structural invariants and docs", function(it)
]=],
				new = [=[

-- f0661 override: a [clis.*] level may be a list that rotates. An activity with no ticket (turn 0) resolves the entry at
-- its ordinal mod the list's length (idea 0 ... approve 8), a bare alias the first; an entry is a model id or a table.
local ORDINAL: { [string]: number } = {
	idea = 0,
	["idea-challenge"] = 1,
	design = 2,
	["design-review"] = 3,
	raft = 4,
	["raft-review"] = 5,
	code = 6,
	["final-review"] = 7,
	approve = 8,
}

local function entriesOf(v: any): { any }
	if type(v) == "table" and v[1] ~= nil then
		local out = {}
		for _, e in v do
			table.insert(out, if type(e) == "string" then { model = e } else e)
		end
		return out
	end
	return { v }
end

-- the model id an activity resolves on level v with no ticket ("" for the bare alias, which takes the first entry)
local function pick(v: any, act: string): string
	local all = entriesOf(v)
	local i = if act == "" then 0 else ORDINAL[act] % #all
	return all[i + 1].model
end

return t.spec("f0612 AC4: fast-completion .models.toml structural invariants and docs", function(it)
]=],
			},
			{
				old = [=[
		-- agy light must not fall back to the same family as xlight (must be a stronger tier family or effort)
		t.expect(cfg.clis.agy.light.model ~= "").toBe(true)
		t.expect(cfg.clis.agy.heavy.model ~= "").toBe(true)
		t.expect(family(cfg.clis.agy.light.model) == family(cfg.clis.agy.xlight.model)).toBe(false)
		t.expect(cfg.clis.agent.light.model ~= "").toBe(true)
		t.expect(cfg.clis.agent.light.model == cfg.clis.agent.xlight.model).toBe(false)
		for _, cli in { "claude", "grok", "agent", "kimi", "agy" } do
]=],
				new = [=[
		-- owner ruling (2026-12-20): agy uses Gemini Helium (low/medium/high/xhigh) for writing/design and Neon for reviews
		t.expect(pick(cfg.clis.agy.light, "") ~= "").toBe(true)
		t.expect(pick(cfg.clis.agy.heavy, "") ~= "").toBe(true)
		t.expect(pick(cfg.clis.agy.light, "") == pick(cfg.clis.agy.xlight, "")).toBe(false)
		t.expect(pick(cfg.clis.agent.light, "") ~= "").toBe(true)
		t.expect(pick(cfg.clis.agent.light, "") == pick(cfg.clis.agent.xlight, "")).toBe(false)
		for _, cli in { "claude", "grok", "agent", "kimi", "agy" } do
]=],
			},
			{
				old = [=[
				if type(v) == "table" and k ~= "review" then
					t.expect(v.effort == "xhigh").toBe(false)
					t.expect(hasXhigh(tostring(v.model or ""))).toBe(false)
				elseif k == "review" and type(v) == "table" then
					for _, rv in v do
						t.expect(rv.effort == "xhigh").toBe(false)
						t.expect(hasXhigh(tostring(rv.model or ""))).toBe(false)
					end
]=],
				new = [=[
				if type(v) == "table" and k ~= "review" then
					for _, e in entriesOf(v) do
						t.expect(tostring(e.model or "") ~= "").toBe(true)
					end
				elseif k == "review" and type(v) == "table" then
					for _, rv in v do
						for _, e in entriesOf(rv) do
							t.expect(tostring(e.model or "") ~= "").toBe(true)
						end
					end
]=],
			},
			{
				old = [=[
			local ok1, out1, err1 =
				znModel({ "code", "--risk", "normal", "--cli", "agy" }, agyEnv(agy.light.model))
			t.assert(ok1, `zn model code normal agy failed: {err1}`)
			t.expect(has(out1, `model={agy.light.model}`)).toBe(true)

]=],
				new = [=[
			local ok1, out1, err1 =
				znModel({ "code", "--risk", "normal", "--cli", "agy" }, agyEnv(pick(agy.light, "code")))
			t.assert(ok1, `zn model code normal agy failed: {err1}`)
			t.expect(has(out1, `model={pick(agy.light, "code")}`)).toBe(true)

]=],
			},
			{
				old = [=[
				{ "code", "--risk", "normal", "--cli", "agent" },
				agentEnv(cfg.clis.agent.light.model)
			)
			t.assert(ok3, `zn model code normal agent failed: {err3}`)
			t.expect(has(out3, `model={cfg.clis.agent.light.model}`)).toBe(true)

			local ok4, out4, err4 =
				znModel({ "design", "--risk", "normal", "--cli", "agy" }, agyEnv(agy.heavy.model))
			t.assert(ok4, `zn model design normal agy failed: {err4}`)
			t.expect(has(out4, `model={agy.heavy.model}`)).toBe(true)

]=],
				new = [=[
				{ "code", "--risk", "normal", "--cli", "agent" },
				agentEnv(pick(cfg.clis.agent.light, "code"))
			)
			t.assert(ok3, `zn model code normal agent failed: {err3}`)
			t.expect(has(out3, `model={pick(cfg.clis.agent.light, "code")}`)).toBe(true)

			local ok4, out4, err4 =
				znModel({ "design", "--risk", "normal", "--cli", "agy" }, agyEnv(pick(agy.heavy, "design")))
			t.assert(ok4, `zn model design normal agy failed: {err4}`)
			t.expect(has(out4, `model={pick(agy.heavy, "design")}`)).toBe(true)

]=],
			},
			{
				old = [=[
				if cli == "agy" then
					extra = agyEnv(agy.light.model)
				elseif cli == "agent" then
					extra = agentEnv(cfg.clis.agent.light.model)
				end
]=],
				new = [=[
				if cli == "agy" then
					extra = agyEnv(pick(agy.light, ""))
				elseif cli == "agent" then
					extra = agentEnv(pick(cfg.clis.agent.light, ""))
				elseif cli == "grok" then
					-- f0661 override: grok holds several models now, so its session names one (the same agent-host file)
					extra = agentEnv(pick(cfg.clis.grok.xlight, ""))
				end
]=],
			},
			{
				old = [=[
				if isRev and agy.review and agy.review[alias] then
					return agy.review[alias].model
				end
				return agy[alias].model
			end
]=],
				new = [=[
				if isRev and agy.review and agy.review[alias] then
					return pick(agy.review[alias], act)
				end
				return pick(agy[alias], act)
			end
]=],
			},
		},
		comment = [=[
-- f0661 override: a [clis.*] level may be a list that rotates. An activity with no ticket (turn 0) resolves the entry at]=],
		kept = [=[
t.expect(cfg.activities.code.normal).toBe("light")]=],
	},
}

local function pinned(n: Narrowing)
	t.expect(fs.isFile(`{TOP}/{n.path}`)).toBe(true)
	local text = fs.readFile(`{TOP}/{n.path}`)
	local norm = pin.normalise(text)
	for i, e in n.edits do
		t.assert(
			string.find(norm, pin.normalise(e.new), 1, true) ~= nil,
			`{n.path}: narrowing {i} is not in the file`
		)
	end
	if IS_SEQUESTERED then
		local show = process.exec("git", { "show", `{mergeBase()}:{n.path}` }, { cwd = TOP })
		t.assert(show.ok, `git show {n.path} at the merge base failed: {show.stderr}`)
		local want = show.stdout
		for i, e in n.edits do
			want = replaceExactOnce(want, e.old, e.new, `{n.path} narrowing {i}`)
		end
		local wantDigest = pin.digest(want)
		t.expect(pin.digest(text)).toBe(wantDigest)
		t.expect(pin.digest(pin.joined(text, n.comment)) == wantDigest).toBe(false)
		t.expect(pin.digest(pin.without(text, n.kept)) == wantDigest).toBe(false)
	end
end

return t.spec("f0661 narrowed promoted specs pinned", function(it)
	it("c0494/lineup-invariants.spec.luau differs from its base only by the narrowing", function()
		pinned(NARROWED[1])
	end)
	it("c0500/lineup.luau differs from its base only by the narrowing", function()
		pinned(NARROWED[2])
	end)
	it("c0500/promoted-specs.spec.luau differs from its base only by the narrowing", function()
		pinned(NARROWED[3])
	end)
	it("f0459/delegation-docs.spec.luau differs from its base only by the narrowing", function()
		pinned(NARROWED[4])
	end)
	it("f0612/model-defaults.spec.luau differs from its base only by the narrowing", function()
		pinned(NARROWED[5])
	end)
end)
