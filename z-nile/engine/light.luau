--!strict
-- f0420 step 3: the light path. An easy ticket that is in no raft (or in the single raft `ready <issue>` made for it)
-- goes from designed to done in one pull request, with ONE review: the final review, which also reviews the code.
-- This is the one place that says what "light" means. Pure: facts in, an answer out. Reads are lightgit's.
--
-- A ticket is light when ALL of these hold:
--   - it is the only ticket of its raft (a raftless ticket is a raft of one in the making);
--   - its `risk:` is easy (absent means normal, so not light; a bad value is not light);
--   - its design is ready and it has no dependency that has not landed;
--   - (c0435) no review says it is not easy (`Level:`), and a ticket with no design review has a short note (easy.luau);
--   - its Regression guard says `Overrides: none` and nothing else about overrides (`light.overridesNone`: fail
--     closed, a change to a finished ticket's promoted spec needs the full design path whatever the risk says);
--   - once built, its own diff (from the merge base, renames counted as add plus delete) touches none of the files
--     that protect the repository and the pipeline (`light.PROTECTED`), no promoted acceptance spec, and changes at
--     most `light.BOUND` lines outside specs, watch files and the tracker.
-- Risk is set by the author's branch, so the last two are what keep "easy" honest.

local easy = require("./easy")
local rounds = require("./rounds")

local light = {}

-- Changed lines (added plus removed) outside specs, watch files and the tracker above which an easy ticket is no
-- longer light. A guess made in the build (f0420 Design, G12): 150 is about a page of engine code, the size of the
-- easy tickets seen so far. c0458: since every raft has one review (the final review), a built raft readied as light that
-- is no longer light is not stopped: the reason reaches its final review (work.lapsedNote, in the walk and the prompt).
light.BOUND = 150

-- The files that protect the repository and the pipeline: a change to any of them is never light, whatever its size,
-- `files` are whole paths, `folders` are path prefixes.
light.PROTECTED = {
	files = {
		"zn",
		".models.toml",
		".claude/settings.json",
		"scripts/check.sh",
		"z-nile/check.sh",
		"z-nile/affected.luau",
		"z-nile/local-limit.luau",
		"z-nile/watch-trace.luau",
		"z-nile/guard-bash.luau",
		"z-nile/specs.luau",
		"z-nile/lib/fence.sh",
		"z-nile/lib/gitpath.sh",
		"z-nile/lib/ac.sh",
		"z-nile/lib/locallimit.luau",
		"z-nile/lib/watch.luau",
		"z-nile/lib/watchrewrite.luau",
		"z-nile/lib/select.luau",
		"z-nile/lib/bounded.pl",
		"z-nile/lib/cpu.sh",
		"z-nile/lib/settings.luau",
		"z-nile/lib/staticcache.luau",
		"z-nile/lib/proofcache.luau",
		"z-nile/settings.luau",
		"z-nile/settings.toml",
		"z-nile/static-cache.luau",
		"z-nile/proof-cache.luau",
		"z-nile/tests/run.luau",
		"z-nile/tests/lib/fence.luau",
		"z-nile/tests/lib/testpool.luau",
		"z-nile/tests/lib/speccache.luau",
		"z-nile/tests/lib/seal.luau",
		"z-nile/tests/lib/suspend.luau",
		"z-nile/tests/lib/fencerules.luau",
		"z-nile/tests/tooling/repo-fence.spec.luau",
		"z-nile/engine/doctor.luau",
		"z-nile/engine/easy.luau",
		"z-nile/engine/gitroot.luau",
		"z-nile/engine/guard.luau",
		"z-nile/engine/guesscheck.luau",
		"z-nile/engine/light.luau",
		"z-nile/engine/lightgit.luau",
		"z-nile/engine/lightready.luau",
		"z-nile/engine/mainguards.luau",
		"z-nile/engine/publish.luau",
		"z-nile/engine/spectrace.luau",
		"z-nile/engine/boundcmd.luau",
		"z-nile/engine/trackerstate.luau",
		"z-nile/engine/bindvet.luau",
		"z-nile/engine/broker.luau",
		"z-nile/engine/closing.luau",
		"z-nile/engine/paths.luau",
		"z-nile/engine/readycheck.luau",
		"z-nile/engine/readyfacts.luau",
		"z-nile/engine/workread.luau",
		"z-nile/engine/rounds.luau",
		"z-nile/engine/models.luau",
		"z-nile/engine/modelcmd.luau",
		"z-nile/engine/ids.luau",
		"z-nile/engine/credential.luau",
		"z-nile/engine/agentenv.luau",
		"z-nile/engine/reap.luau",
		"z-nile/engine/approval.luau",
		"z-nile/engine/contract.luau",
		"z-nile/engine/approvewalk.luau",
		"z-nile/engine/approverun.luau",
		"z-nile/engine/approveplace.luau",
	},
	folders = {
		".agents/",
		"z-nile/lib/git-hooks/",
		"scripts/hooks/",
		"z-nile/bin/",
		".github/workflows/",
		"z-nile/go/",
	},
}
-- Besides these, a `.models.toml` anywhere (a project's, an issue folder's) is protected (`judgeDiff`), and every registered project home's check.sh is protected (the homes come from origin/main's registry:
-- `judgeDiff`'s second argument, `lightgit.homesOf`).

export type Member = {
	risk: string?,
	check: string?, -- c0435: its check.sh text (the short note's Test: path must be in it). Nil: not judged
	doc: string, -- the ticket's document (for its raft: line and its Regression guard)
	designReady: boolean,
}

export type Facts = {
	members: { Member },
	depsMet: boolean,
	changed: number?, -- lines changed outside specs by the ticket's diff, once it is built. Nil: not built yet.
	designReviewed: boolean?, -- c0435: the ticket has a design-review file. Nil: not judged
	reviews: { string }?, -- c0435: the texts of its design and final reviews (a `Level:` line may raise it). Nil: not judged
	diffWhy: string?, -- the protected or acceptance file its diff touches (light.judgeDiff), once it is built
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

export type Overrides = {
	ok: boolean,
	problem: string?,
	none: boolean,
	template: boolean,
	paths: { string },
	rest: string,
}

-- The lines of the Regression guard section at any heading level, to the next heading of the same or higher level
-- outside a code fence. Returns the lines and nil, or nil and the problem when there is no section or more than one.
local function guardLines(doc: string): ({ string }?, string?)
	local out: { string } = {}
	local level = 0
	local sections = 0
	local done = false
	local fenced = false
	for line in string.gmatch(doc .. "\n", "([^\n]*)\n") do
		local fence = string.match(line, "^%s*```") ~= nil or string.match(line, "^%s*~~~") ~= nil
		if fence then
			fenced = not fenced
		end
		local hashes, title = string.match(line, "^(#+)%s+(.-)%s*$")
		if not fenced and hashes and string.lower(title or "") == "regression guard" then
			sections += 1
		end
		if level == 0 then
			if not fenced and hashes and string.lower(title or "") == "regression guard" then
				level = #hashes
			end
		else
			if not fenced and not fence and hashes and #hashes <= level then
				done = true
			end
			if not done then
				table.insert(out, line)
			end
		end
	end
	if level == 0 then
		return nil, "has no Regression guard section"
	end
	-- more than one Regression guard section is a document that says two things: not plain
	if sections > 1 then
		return nil, `Regression guard appears {sections} times`
	end
	return out, nil
end

-- One `Overrides` entry of a line: its value, or nil when the line is not one. A leading list marker and `**`
-- emphasis around the word are allowed.
local function entryOf(line: string): string?
	local plain = trim(line)
	plain = string.gsub(plain, "^[-*+]%s+", "")
	plain = string.gsub(plain, "%*%*", "")
	plain = string.gsub(plain, "__", "")
	local value = string.match(plain, "^Overrides%s*:%s*(.-)%s*$")
	return value
end

local function indentOf(line: string): number
	return #(string.match(line, "^(%s*)") or "")
end

local function isListLine(line: string): boolean
	return string.match(line, "^%s*[-*+]%s") ~= nil or string.match(line, "^%s*%d+[.)]%s") ~= nil
end

-- List or indented continuation lines directly under the Overrides entry at `at`.
local function entrySubLines(lines: { string }, at: number): { string }
	local out: { string } = {}
	local entryLine = lines[at]
	local entryIsList = string.match(entryLine, "^%s*[-*+]%s") ~= nil
	for i = at + 1, #lines do
		local line = lines[i]
		if trim(line) == "" then
			break
		end
		if entryIsList then
			if indentOf(line) > indentOf(entryLine) then
				table.insert(out, line)
			else
				break
			end
		elseif isListLine(line) or indentOf(line) > 0 then
			table.insert(out, line)
		else
			break
		end
	end
	return out
end

local function isNoneValue(value: string): boolean
	local bare = string.lower((string.gsub(trim(value), "%.$", "")))
	return bare == "none" or string.sub(bare, 1, 6) == "none ("
end

-- One reader for the Regression guard's `Overrides:` entry, returning `ok` (with `problem` if missing or repeated),
-- `none`, `template`, path spans (`tests/acceptance/` without whitespace, trailing `:line` stripped), and `rest`
-- (the value with every `/` or whitespace backticked span removed). When the text after `Overrides:` is empty,
-- list lines under the entry provide the value.
local function readOverrides(doc: string): (Overrides, { string }?, number)
	local empty: Overrides =
		{ ok = false, problem = nil, none = false, template = false, paths = {}, rest = "" }
	local lines, secProblem = guardLines(doc)
	if not lines then
		empty.problem = secProblem
		return empty, nil, 0
	end
	local entries = 0
	local value = ""
	local at = 0
	for i, line in lines do
		local v = entryOf(line)
		if v then
			entries += 1
			value = v
			at = i
		end
	end
	if entries == 0 then
		empty.problem = "no Overrides: line"
		return empty, lines, 0
	end
	if entries > 1 then
		empty.problem = `Overrides: appears {entries} times`
		return empty, lines, at
	end
	local subs = entrySubLines(lines, at)
	local effective = if value == "" and #subs > 0 then table.concat(subs, "\n") else value
	local paths: { string } = {}
	for span in string.gmatch(effective, "`([^`]+)`") do
		if not string.find(span, "%s") and string.find(span, "tests/acceptance/", 1, true) then
			table.insert(paths, (string.gsub(span, ":%d+$", "")))
		end
	end
	local rest = string.gsub(effective, "`([^`]*)`", function(span: string): string
		if string.find(span, "/", 1, true) or string.find(span, "%s") then
			return ""
		end
		return "`" .. span .. "`"
	end)
	return {
		ok = true,
		problem = nil,
		none = isNoneValue(value),
		template = string.find(effective, "<promoted specs", 1, true) ~= nil,
		paths = paths,
		rest = rest,
	},
		lines,
		at
end

-- Reads the Regression guard's `Overrides:` entry.
function light.overridesOf(doc: string): Overrides
	local ov = readOverrides(doc)
	return ov
end

-- True only when the document's Regression guard section is found and says, exactly once, `Overrides: none` (or
-- `none (...)`), with no list lines under it and no mention of `tests/acceptance/` anywhere in the section. Every
-- other shape (no section, no entry, several, an empty entry, a list, an emphasis form with another value) is false:
-- a ticket is light on this point only when it is plain.
function light.overridesNone(doc: string): boolean
	local ov, lines, at = readOverrides(doc)
	if not ov.ok or not ov.none or not lines then
		return false
	end
	for _, line in lines do
		if string.find(line, "tests/acceptance/", 1, true) or string.find(line, ".spec.luau", 1, true) then
			return false
		end
		if not entryOf(line) and string.find(string.lower(line), "overrid", 1, true) then
			return false -- another word for it (Override:, a table, prose): not the one plain entry
		end
	end
	return #entrySubLines(lines, at) == 0
end

-- Whether a front-matter block of the document has a `raft:` line (an empty one is fine).
function light.hasRaftLine(doc: string): boolean
	local block = string.match(doc, "^%-%-%-\n(.-)\n%-%-%-")
	return block ~= nil and string.find("\n" .. block .. "\n", "\nraft:[^\n]*\n") ~= nil
end

local function protectedFile(path: string, homes: { string }?): boolean
	if path == "check.sh" or table.find(light.PROTECTED.files, path) then
		return true
	end
	for _, home in homes or {} :: { string } do
		if path == (if home == "." then "check.sh" else `{home}/check.sh`) then
			return true
		end
	end
	for _, folder in light.PROTECTED.folders do
		if string.sub(path, 1, #folder) == folder then
			return true
		end
	end
	return false
end

-- A path whose lines do not count toward the bound: a spec outside any tests/acceptance/ folder, a watch file, or
-- tracker text. Everything else counts, tests/lib helpers and the spec runner included.
local function exempt(path: string): boolean
	if
		string.find(path, "/.tracker/", 1, true)
		or string.sub(path, 1, 9) == ".tracker/"
		or string.find(path, "/.trackers/", 1, true)
		or string.sub(path, 1, 10) == ".trackers/"
	then
		return true
	end
	if string.match(path, "%.watch%.txt$") then
		return true
	end
	-- a spec counts as zero only under a tests/ folder (never tests/acceptance/): a spec anywhere else is code
	local underTests = string.sub(path, 1, 6) == "tests/" or string.find(path, "/tests/", 1, true) ~= nil
	return string.match(path, "%.spec%.luau$") ~= nil
		and underTests
		and not string.find(path, "tests/acceptance/", 1, true)
end

-- The diff of a ticket (`git diff --numstat --no-renames <merge-base>...<tip>`): the changed lines (added plus
-- removed) outside the exempt files, and the reason it is never light, naming the path: a file under a
-- tests/acceptance/ folder (a promoted spec of a finished ticket), or one of the protected files. A binary file
-- counts as the bound plus one.
function light.judgeDiff(numstat: string, homes: { string }?): (number, string?)
	local total = 0
	local why: string? = nil
	for line in string.gmatch(numstat, "[^\n]+") do
		local added, removed, path = string.match(line, "^(%S+)\t(%S+)\t(.+)$")
		if added and removed and path then
			-- c0435: a closer .models.toml (a project's, an issue folder's) sets the final review's model and the round
			-- caps, so it is protected wherever it sits, the tracker's folders included
			if why == nil and (path == ".models.toml" or string.match(path, "/%.models%.toml$")) then
				why =
					`its diff changes {path}, a file that protects the repository and the pipeline (the final review judges it as for any raft)`
			end
			if
				why == nil
				and not string.find(path, "/.tracker/", 1, true)
				and not string.find(path, "/.trackers/", 1, true)
				and string.sub(path, 1, 10) ~= ".trackers/"
			then
				if string.find(path, "tests/acceptance/", 1, true) then
					why =
						`its diff changes {path}, a promoted acceptance spec (the final review judges it as for any raft)`
				elseif protectedFile(path, homes) then
					why =
						`its diff changes {path}, a file that protects the repository and the pipeline (the final review judges it as for any raft)`
				end
			end
			if not exempt(path) then
				total += (tonumber(added) or light.BOUND + 1) + (tonumber(removed) or 0)
			end
		end
	end
	return total, why
end

-- nil when the ticket is light, else the first reason it is not.
function light.reason(f: Facts): string?
	if #f.members ~= 1 then
		return "its raft has more than one ticket"
	end
	local m = f.members[1]
	local level, problem = rounds.level(m.risk)
	if not level then
		return problem :: string
	end
	if level ~= "easy" then
		return `its risk is {level}, not easy`
	end
	if not m.designReady then
		return "its design is not ready"
	end
	if not f.depsMet then
		return "a dependency has not landed"
	end
	-- c0435: a review may say the ticket is not easy (raising is one way: the review's line stands whatever risk: says),
	-- and an easy ticket with no design review needs the short note that stands in for it
	if f.reviews then
		local raised, bad = easy.raised(f.reviews)
		if bad then
			return bad
		end
		if raised then
			return `a review says this is not easy (Level: {raised}): it takes the full path: run ./zn stop on its raft (it publishes the raised risk:, sets design: draft and takes the ticket out of the raft), then z-design in full (every section, acceptance specs, experiments and size; a design review only for a risky ticket), then ./zn ready <id> (it readies the ticket alone)`
		end
	end
	if f.designReviewed == false then
		local found, noteProblem = easy.note(m.doc, m.check)
		if not found then
			return "it has no design review and no short note: an easy ticket's design is a short note (z-design) or a design review"
		end
		if noteProblem then
			return noteProblem
		end
	end
	if not light.hasRaftLine(m.doc) then
		return "its document has no raft: line: add an empty one"
	end
	if not light.overridesNone(m.doc) then
		return "its Regression guard does not say Overrides: none"
	end
	if f.diffWhy ~= nil then
		return f.diffWhy
	end
	if f.changed ~= nil and (f.changed :: number) > light.BOUND then
		return `its diff changes {f.changed} lines outside specs, over the bound of {light.BOUND}`
	end
	return nil
end

-- c0458: the two maps `easy.raisedBy` judges a raft's Level lines with, built in one place so the walk (workread),
-- `stop` and `done` (lightgit) agree: each member's current level (`risk:`; absent is normal) and whether it still has
-- only a short note (easy.note finds the `### Short note` heading). A member whose `risk:` is no level is left out of
-- `levels` and named in the third result.
function light.levelsOf(
	members: { { id: string, doc: string } }
): ({ [string]: string }, { [string]: boolean }, string?)
	local levels: { [string]: string } = {}
	local noted: { [string]: boolean } = {}
	local problem: string? = nil
	for _, m in members do
		local front = string.match(m.doc, "^%-%-%-\n(.-)\n%-%-%-") or ""
		local risk = string.match("\n" .. front .. "\n", "\nrisk:[ ]*([^\n]-)[ ]*\n")
		local lvl, bad = rounds.level(risk)
		if lvl then
			levels[m.id] = lvl
		elseif problem == nil then
			problem = `{m.id}: {bad}`
		end
		local found = easy.note(m.doc)
		noted[m.id] = found
	end
	return levels, noted, problem
end

return light
