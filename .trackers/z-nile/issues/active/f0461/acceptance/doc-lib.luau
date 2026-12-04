--!strict
-- f0461: builders for the specs of checkdesign: a ticket document, its check.sh, and an Input, from a few options.
local doc = {}

export type Opts = {
	type: string?,
	risk: string?,
	short: boolean?, -- an easy ticket's `### Short note`
	checked: { string }?, -- the lines under `### Checked`
	plan: { string }?, -- the lines of `## Test plan`
	overrides: string?, -- the whole line under Regression guard; nil writes the template's
	unknowns: { string }?, -- the lines of `## Unknowns & experiments`
	table: { string }?, -- the lines of a `### Rules and mutants` subsection inside `## Test plan`
}

function doc.text(o: Opts?): string
	local opts: Opts = o or {}
	local out = {
		"---",
		"id: c9999",
		`type: {opts.type or "feature"}`,
		"title: Fixture",
		"slug: fixture",
		"raft: ",
		"depends_on: []",
		`risk: {opts.risk or "normal"}`,
		"design: ready",
		"status: preparing-quiet-copper-falcon",
		"---",
		"",
		"# c9999: Fixture",
		"",
		"## Design",
	}
	if opts.short then
		for _, l in
			{
				"### Short note",
				"Problem: p",
				"Change: c",
				"Files: `z-nile/engine/x.luau`",
				"Test: `acceptance/x.spec.luau`",
				"Risk: none",
			}
		do
			table.insert(out, l)
		end
	end
	table.insert(out, "")
	table.insert(out, "## Unknowns & experiments")
	table.insert(out, "<!-- Per unknown: E1 question (pass/fail) -->")
	for _, l in (opts.unknowns or {} :: { string }) do
		table.insert(out, l)
	end
	table.insert(out, "")
	table.insert(out, "## Regression guard")
	table.insert(out, "<!-- Existing behavior/specs that must stay green. -->")
	table.insert(
		out,
		opts.overrides
			or "Overrides: <promoted specs (tests/acceptance/) this issue deliberately changes, or none>"
	)
	table.insert(out, "")
	table.insert(out, "## Test plan")
	table.insert(out, "<!-- Spec file :: case -> AC number. -->")
	for _, l in (opts.plan or {} :: { string }) do
		table.insert(out, l)
	end
	if opts.table then
		table.insert(out, "")
		table.insert(out, "### Rules and mutants")
		for _, l in opts.table :: { string } do
			table.insert(out, l)
		end
	end
	table.insert(out, "")
	table.insert(out, "## Acceptance criteria")
	table.insert(out, "")
	table.insert(out, "### Checked")
	table.insert(out, '<!-- ACn: statement. Each maps 1:1 to a `check "ACn: ..."` line in check.sh. -->')
	for _, l in (opts.checked or {} :: { string }) do
		table.insert(out, l)
	end
	table.insert(out, "")
	table.insert(out, "### Judged")
	table.insert(out, "")
	table.insert(out, "### Observed")
	table.insert(out, "")
	return table.concat(out, "\n")
end

-- A check.sh with one `check "<label>: ..."` line per label, in a header and footer like a real one.
function doc.checkSh(labels: { string }): string
	local out =
		{ "#!/usr/bin/env bash", "# Acceptance checks for c9999. SEQUESTERED.", 'A="$HERE/acceptance"' }
	for _, l in labels do
		table.insert(out, `check "{l}: it holds" lune run tests/run -- "$A/x.spec.luau"`)
	end
	table.insert(out, "finish")
	return table.concat(out, "\n") .. "\n"
end

export type Input = {
	id: string,
	doc: string,
	checkSh: string,
	acceptance: { [string]: string },
	basePaths: { string },
	pending: { string },
	home: string,
	homes: { string },
}

function doc.input(o: Opts?, labels: { string }?, acceptance: { [string]: string }?): Input
	return {
		id = "c9999",
		doc = doc.text(o),
		checkSh = doc.checkSh(labels or {}),
		acceptance = acceptance
			or { ["x.spec.luau"] = 'it("case one", function() end)\nit("case two", function() end)\n' },
		basePaths = {
			"z-nile/tests/acceptance/c0131/accept.spec.luau",
			"z-nile/tests/acceptance/c0140/a.spec.luau",
		},
		pending = {},
		home = "z-nile",
		homes = { "z-nile", "pickman", "arcade" },
	}
end

-- `doc` with `text` inserted on the line after the first line that is exactly `heading`.
function doc.after(text: string, heading: string, insert: string): string
	local a, b = string.find(text, "\n" .. heading .. "\n", 1, true)
	assert(a and b, `no heading {heading}`)
	return string.sub(text, 1, b) .. insert .. "\n" .. string.sub(text, b + 1)
end

-- The problem lines that start with `(<kind>)`.
function doc.kind(lines: { string }, kind: string): { string }
	local out = {}
	for _, l in lines do
		if string.sub(l, 1, #kind + 2) == `({kind})` then
			table.insert(out, l)
		end
	end
	return out
end

-- Whether some line holds `needle` (plain).
function doc.has(lines: { string }, needle: string): boolean
	for _, l in lines do
		if string.find(l, needle, 1, true) then
			return true
		end
	end
	return false
end

return doc
