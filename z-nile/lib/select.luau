--!strict
-- Which paths force a static stage, and which specs a set of changed paths reaches.
-- Spec selection is the watch map (z-nile/lib/watch.luau): a change runs a spec only when it touches that spec,
-- its watch file, or a path the watch file names (plus z-nile/tests/acceptance/c0049/spec-isolation.spec.luau
-- whenever any non-sequestered *.spec.luau is added or modified). Nothing falls back to every spec. `forces` and `staticProjects`
-- are unchanged: they decide static stages, not which specs run.
-- Pure: the caller builds the context (the watch files) and reads the changed paths.

local graph = require("./graph")
local projects = require("../engine/projects")
local watch = require("./watch")

local sel = {}

sel.SPEC_ISOLATION = "z-nile/tests/acceptance/c0049/spec-isolation.spec.luau"

export type Home = { name: string, prefix: string } -- prefix "pickman/", "z-nile/", "" (root)
export type Rules = {
	homes: { Home },
	roots: { string },
	rootHome: string?,
	rootOwners: { [string]: string }?,
} -- roots: every project root (".trackers/pickman", ...)
export type Inputs = { [string]: { string } } -- repo-relative spec -> extra inputs
export type Context = {
	rules: Rules,
	graph: graph.Graph,
	inputs: Inputs,
	places: { [string]: { string } }, -- home prefix -> its place inputs (kept for callers; selection does not read it)
	watches: { [string]: { string } }?, -- repo-relative spec -> the paths in its watch file
	-- the current layer's (or old raft branch's) acceptance specs, when the change includes a source file; sel.affected
	-- drops the sequestered ones among them unless `own` names them
	current: { string }?,
	own: { string }?, -- sequestered specs the caller names (./zn finish's own ticket, --own-acceptance); no other is kept
}

-- Changes to these root paths can affect every spec of every project, so they force a full run: ./zn, the root's
-- scripts/ (c0114's shims, which belong to no project) and the root configs (c0120). Tooling paths force z-nile alone.
-- Every project root holds tracker documents, which select nothing.
local SHARED_FULL = {
	"^zn$",
	"^scripts/",
	"^%.luaurc$",
	"^rokit%.toml$",
	"^selene%.toml$",
	"^stylua%.toml$",
}
-- Within a project's home (prefix "" for the root's, "pickman/" for pickman's): these force that project's full run.
-- Every Rojo project file counts (c0185): a place may map folders of another home, and a project file decides how a
-- file's `@game` requires resolve; a change to any of them reruns the project.
local HOME_FULL = {
	"tests/lib/",
	"tests/run%.luau$",
	"tests/meta/",
	"scripts/",
	"%.luaurc$",
	"[^/]*%.project%.json$",
}
-- The rest of z-nile/ (the engine, the gate, the templates) forces z-nile's full run: its specs are the tooling's.
local TOOLING = "z-nile"
-- The old places c0120 emptied (the root's tests/, pickman's src/ and project files, the retired tracker/): anything
-- there again forces z-nile's full run, whose old-roots spec then fails.
local OLD_ROOTS =
	{ "^tests/", "^tracker/", "^src/", "^src$", "^default%.project%.json$", "^lobby%.project%.json$" }

local function escape(s: string): string
	return (string.gsub(s, "[%^%$%(%)%%%.%[%]%*%+%-%?]", "%%%0"))
end

function sel.rules(reg: projects.Registry): Rules
	local list: { Home } = {}
	local owners: { [string]: string } = {}
	local rootProj = projects.rootProject(reg)
	for _, p in reg.projects do
		table.insert(list, { name = p.name, prefix = if p.home == "." then "" else p.home .. "/" })
		if p.root ~= projects.LEGACY then
			owners[p.root] = p.name
		end
	end
	return {
		homes = list,
		roots = projects.roots(reg),
		rootHome = if rootProj then rootProj.name else nil,
		rootOwners = owners,
	}
end

-- the home a repo-relative path lies in: the longest prefix (a path under no project's home has the root's "", which
-- belongs to no project since c0120)
local function homeOf(list: { Home }, path: string): Home?
	local best: Home? = nil
	for _, h in list do
		if
			string.sub(path, 1, #h.prefix) == h.prefix and (best == nil or #h.prefix > #(best :: Home).prefix)
		then
			best = h
		end
	end
	return best
end

-- Whether a path forces a full run: "all" (every project's), a project's name (that project's), or nil. A path
-- under a project root holds tracker documents, which select nothing.
function sel.forces(rules: Rules, path: string): ("all" | string)?
	for _, r in rules.roots do
		if string.match(path, "^" .. escape(r) .. "/") then
			return nil
		end
	end
	for _, pat in SHARED_FULL do
		if string.match(path, pat) then
			return "all"
		end
	end
	if string.sub(path, 1, 8) == ".agents/" or string.sub(path, 1, 8) == ".claude/" then
		return TOOLING
	end
	local h = homeOf(rules.homes, path)
	if h and (h.prefix ~= "" or h.name == rules.rootHome) then
		for _, pat in HOME_FULL do
			if string.match(path, "^" .. escape(h.prefix) .. pat) then
				return h.name
			end
		end
		if
			h.name == TOOLING
			and not string.match(path, "^z%-nile/tests/")
			and not string.match(path, "^z%-nile/skills/")
			and not string.match(path, "^z%-nile/.*%.md$")
		then
			return h.name
		end
	end
	local oldRoots: { string } = if rules.rootHome ~= nil then { "^tracker/" } else OLD_ROOTS
	for _, pat in oldRoots do
		if string.match(path, pat) and not projects.rootOf(path, rules.roots) then
			return TOOLING
		end
	end
	return nil
end

-- Whether the changed paths force a full static run (of every project, or of `only`). Spec selection does not use this.
function sel.forcedAll(rules: Rules, changed: { string }, only: string?): boolean
	local full: { [string]: boolean } = {}
	for _, f in changed do
		local forced = sel.forces(rules, f)
		if forced == "all" then
			return true
		elseif forced then
			full[forced] = true
		end
	end
	if only then
		return full[only] == true
	end
	for _ in full do
		return true
	end
	return false
end

local function rootProject(rules: Rules, path: string): Home?
	local r = projects.rootOf(path, rules.roots)
	if not r then
		return nil
	end
	local owner = if rules.rootOwners then rules.rootOwners[r] else nil
	if owner == nil then
		if r == projects.ROOT_TRACKER and rules.rootHome ~= nil then
			owner = rules.rootHome
		else
			owner = projects.folderOf(r)
		end
	end
	if not owner then
		return nil
	end
	for _, h in rules.homes do
		if h.name == owner then
			return h
		end
	end
	return nil
end

local function isSharedInfra(path: string): boolean
	for _, pat in SHARED_FULL do
		if string.match(path, pat) then
			return true
		end
	end
	if
		string.sub(path, 1, 8) == ".claude/"
		or string.sub(path, 1, 8) == ".agents/"
		or path == ".trackers"
		or string.sub(path, 1, 10) == ".trackers/"
	then
		return true
	end
	return false
end

-- the project a repo-relative path belongs to (nil for shared/infrastructure paths, or root paths when no catch-all root is registered)
local function projectOf(rules: Rules, path: string): string?
	local rh = rootProject(rules, path)
	if rh then
		return rh.name
	end
	if isSharedInfra(path) then
		return nil
	end
	local h = homeOf(rules.homes, path)
	if h and (h.prefix ~= "" or h.name == rules.rootHome) then
		return h.name
	end
	return nil
end

-- The projects whose static stages a change set can affect: "ALL" when a path forces every project, otherwise the
-- projects whose home or tracker root holds a changed path.
-- An empty change set names none. Order is sorted.
function sel.staticProjects(rules: Rules, changed: { string }): { string } | "ALL"
	local names: { [string]: boolean } = {}
	local order: { string } = {}
	local function add(name: string)
		if not names[name] then
			names[name] = true
			table.insert(order, name)
		end
	end
	for _, path in changed do
		local forced = sel.forces(rules, path)
		if forced == "all" then
			return "ALL"
		end
		local owner = projectOf(rules, path)
		if owner then
			add(owner)
		end
		if type(forced) == "string" then
			add(forced)
		end
	end
	table.sort(order)
	return order
end

local function isRefEntry(e: string): boolean
	return string.sub(e, 1, 4) == "ref:"
end

-- Whether a change to `path` can change spec S's result: the spec itself, its watch file, or a path that file names.
local function isNonSequesteredSpec(roots: { string }, path: string): boolean
	return string.sub(path, -10) == ".spec.luau" and projects.rootOf(path, roots) == nil
end

function sel.isInput(ctx: Context, spec: string, path: string): boolean
	if path == spec or path == watch.fileFor(spec) then
		return true
	end
	if spec == sel.SPEC_ISOLATION and isNonSequesteredSpec(ctx.rules.roots, path) then
		return true
	end
	local list = if ctx.watches then ctx.watches[spec] else nil
	if list then
		for _, w in list do
			if w == path then
				return true
			end
		end
	end
	return false
end

-- The specs a set of changed paths reaches. `only` limits the answer to one project's specs, relative to its home.
-- Never "ALL": a change that no watch file names selects nothing. A spec under a project root is sequestered (an
-- item's acceptance/ or proofs/, d0297): it is never selected, whether the change adds it or `current` names it, except
-- the ones `own` names.
function sel.affected(ctx: Context, changed: { string }, only: string?): { string } | "ALL"
	local bindings: { watch.Binding } = {}
	local watches: { [string]: { string } } = ctx.watches or {}
	for spec, paths in watches do
		table.insert(bindings, { spec = spec, watch = watch.fileFor(spec), paths = paths })
	end
	local picked: { string } = {}
	local kept: { [string]: boolean } = {}
	for _, spec in watch.select(bindings, changed, ctx.current) do
		if projects.rootOf(spec, ctx.rules.roots) == nil then
			kept[spec] = true
			table.insert(picked, spec)
		end
	end
	for _, path in changed do
		if isNonSequesteredSpec(ctx.rules.roots, path) then
			if not kept[sel.SPEC_ISOLATION] then
				kept[sel.SPEC_ISOLATION] = true
				table.insert(picked, sel.SPEC_ISOLATION)
			end
			break
		end
	end
	local own: { string } = ctx.own or {}
	for _, spec in own do
		if not kept[spec] then
			kept[spec] = true
			table.insert(picked, spec)
		end
	end
	local out: { string } = {}
	for _, spec in picked do
		if only == nil then
			table.insert(out, spec)
		else
			local h = homeOf(ctx.rules.homes, spec)
			if
				h
				and h.name == only
				and (h.prefix ~= "" or h.name == ctx.rules.rootHome)
				and projects.rootOf(spec, ctx.rules.roots) == nil
			then
				table.insert(out, string.sub(spec, #h.prefix + 1))
			else
				local rh = rootProject(ctx.rules, spec)
				if rh and rh.name == only then
					table.insert(out, if rh.prefix ~= "" then "../" .. spec else spec)
				end
			end
		end
	end
	table.sort(out)
	return out
end

-- The project a change set is confined to (c0239, the stop hook's scope), or "ALL". A project's name only when (1) the
-- selection is not "ALL", (2) it holds a spec, (3) every selected spec lies in that one project's home, and (4) every
-- changed path lies under that project's home (its tracker root is inside it). Anything else is "ALL": a gate scoped
-- to a project is never narrower than the unscoped one.
function sel.scope(ctx: Context, changed: { string }): string
	-- the gate's view: never a caller's own list (d0297)
	local plain = table.clone(ctx)
	plain.own = nil
	local picked = sel.affected(plain, changed)
	if picked == "ALL" or #(picked :: { string }) == 0 then
		return "ALL"
	end
	local name: string? = nil
	for _, spec in picked :: { string } do
		local p = projectOf(ctx.rules, spec)
		if p == nil or (name ~= nil and p ~= name) then
			return "ALL"
		end
		name = p
	end
	for _, path in changed do
		if projectOf(ctx.rules, path) ~= name then
			return "ALL"
		end
	end
	return name :: string
end

-- the root list graph.build is given for a set of rules: each home's src and tests
function sel.graphRoots(rules: Rules): { string }
	local roots: { string } = {}
	for _, h in rules.homes do
		table.insert(roots, h.prefix .. "src")
		table.insert(roots, h.prefix .. "tests")
	end
	return roots
end

-- A full ref name `git check-ref-format` accepts (the component rules), under refs/.
local function refOk(ref: string): boolean
	if string.sub(ref, 1, 5) ~= "refs/" or #ref <= 5 then
		return false
	end
	if
		string.find(ref, "[%c%s~%^:%?%*%[\\]")
		or string.find(ref, "..", 1, true)
		or string.find(ref, "@{", 1, true)
	then
		return false
	end
	if string.sub(ref, -1) == "/" or string.sub(ref, -1) == "." or string.find(ref, "//", 1, true) then
		return false
	end
	for comp in string.gmatch(ref, "[^/]+") do
		if string.sub(comp, 1, 1) == "." or string.sub(comp, -5) == ".lock" then
			return false
		end
	end
	return ref ~= "@"
end

-- The declarations of one home's tests/inputs.tsv: `#` comments and blank lines are skipped; every other line is
-- `<home-relative spec path>\t<input>`: a repo-relative file, a folder ending `/`, `*`, or `ref:<full ref>`. Any
-- malformed line refuses the whole file with "line N: <reason>" (N counted from 1).
function sel.parseInputs(text: string, homePrefix: string, roots: { string }?): (Inputs?, string?)
	local out: Inputs = {}
	local n = 0
	for line in string.gmatch(text .. "\n", "([^\n]*)\n") do
		n += 1
		if line ~= "" and string.sub(line, 1, 1) ~= "#" then
			local fields = string.split(line, "\t")
			if #fields ~= 2 then
				return nil, `line {n}: expected <spec><TAB><input>`
			end
			local spec, input = fields[1] :: string, fields[2] :: string
			if string.sub(spec, -10) ~= ".spec.luau" then
				return nil, `line {n}: {spec} is not a .spec.luau path`
			end
			if input == "" then
				return nil, `line {n}: empty input`
			end
			if isRefEntry(input) then
				if not refOk(string.sub(input, 5)) then
					return nil, `line {n}: {input} is not a full ref name`
				end
			elseif input ~= "*" then
				if string.sub(input, 1, 1) == "/" then
					return nil, `line {n}: {input} is absolute`
				end
				for comp in string.gmatch(input, "[^/]+") do
					if comp == ".." then
						return nil, `line {n}: {input} contains ..`
					end
				end
				local bare = if string.sub(input, -1) == "/" then string.sub(input, 1, -2) else input
				for _, r in (roots :: { string }?) or ({} :: { string }) do
					if bare == r then
						return nil, `line {n}: {input} is a project root`
					end
				end
				if
					string.sub(bare, -8) == ".tracker"
					or bare == ".trackers"
					or (string.sub(bare, 1, 10) == ".trackers/" and projects.shapeOk(bare))
				then
					return nil, `line {n}: {input} is a project root`
				end
				if string.match(bare, "[^/]*$") == "spend.md" then
					return nil, `line {n}: {input} is a spend.md`
				end
			end
			local key = homePrefix .. spec
			local list = out[key]
			if list == nil then
				list = {}
				out[key] = list
			end
			table.insert(list, input)
		end
	end
	return out, nil
end

return sel
