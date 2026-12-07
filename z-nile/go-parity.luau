--!strict
-- Both-form parity runner (c0447): runs engine-Luau-free command specs against both the Luau
-- engine and the Go zn binary (`ZN_GO_BIN`), failing if either form fails or if any given spec
-- reaches engine Luau.
-- Usage:
--   lune run z-nile/go-parity -- --list [--slow | --all]
--   lune run z-nile/go-parity -- [--go-bin <path>] [--slow | --all] [<spec>...]
local fs = require("@lune/fs")
local goreach = require("./engine/goreach")
local process = require("@lune/process")
local projects = require("./engine/projects")
local stdio = require("@lune/stdio")

local USAGE = "usage: lune run z-nile/go-parity -- [--list] [--go-bin <path>] [--slow | --all] [<spec>...]"

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function die(msg: string, code: number?)
	stdio.ewrite(msg .. "\n")
	process.exit(code or 1)
end

local function physicalDir(dir: string): string
	local r = process.exec("pwd", { "-P" }, { cwd = dir })
	if not r.ok then
		die(`go-parity: cannot resolve directory {dir}: {r.stderr}`)
	end
	return trim(r.stdout)
end

local function physicalFile(path: string, cwd: string): string
	local abs = if string.sub(path, 1, 1) == "/" then path else `{cwd}/{path}`
	local dir = string.match(abs, "^(.*)/[^/]+$") or "/"
	local base = string.match(abs, "([^/]+)$") or abs
	if not fs.isDir(dir) then
		return abs
	end
	return `{physicalDir(dir)}/{base}`
end

local function loadSlowSet(root: string): { [string]: boolean }
	local out: { [string]: boolean } = {}
	local p = `{root}/z-nile/tests/slow.tsv`
	if not fs.isFile(p) then
		return out
	end
	for line in string.gmatch(fs.readFile(p), "[^\n]+") do
		local rel = string.match(line, "^[^\t]+\t([^\t]+)$")
		if rel then
			out[`z-nile/{trim(rel)}`] = true
		end
	end
	return out
end

local function filterByTier(specs: { string }, slowSet: { [string]: boolean }, tier: string): { string }
	if tier == "all" then
		return specs
	end
	local out: { string } = {}
	for _, s in specs do
		local isSlow = slowSet[s] == true
		if (tier == "slow" and isSlow) or (tier == "fast" and not isSlow) then
			table.insert(out, s)
		end
	end
	return out
end

local function normalizeSpecArg(arg: string, top: string): string
	local rel = arg
	if string.sub(rel, 1, #top + 1) == top .. "/" then
		rel = string.sub(rel, #top + 2)
	end
	rel = (string.gsub(rel, "^%./+", ""))
	return rel
end

local function specHomeAndRel(specRel: string, reg: projects.Registry): (string, string)
	for _, p in reg.projects do
		if string.sub(specRel, 1, #p.root + 1) == p.root .. "/" then
			local pathFromHome = if p.home == "." then specRel else `../{specRel}`
			return p.home, pathFromHome
		end
	end
	for _, p in reg.projects do
		if p.home ~= "." and string.sub(specRel, 1, #p.home + 1) == p.home .. "/" then
			return p.home, string.sub(specRel, #p.home + 2)
		end
	end
	local rootProj = projects.rootProject(reg)
	if rootProj then
		return ".", specRel
	end
	die(`go-parity: cannot determine project home for spec {specRel}`)
	return ".", specRel
end

local SKIP_ZNILE: { [string]: boolean } = {
	[".cache"] = true,
	tests = true,
	[".tracker"] = true,
	[".trackers"] = true,
	next = true,
	["compaction.txt"] = true,
	["watch-passed"] = true,
}

local function stageCheckout(top: string, dst: string)
	fs.writeDir(dst)
	local function cp(from: string, to: string)
		local r = process.exec("cp", { "-R", from, to })
		if not r.ok then
			error(`cp {from} -> {to} failed: {r.stderr}`, 0)
		end
	end
	cp(`{top}/zn`, `{dst}/zn`)
	if fs.isDir(`{top}/scripts`) then
		cp(`{top}/scripts`, `{dst}/scripts`)
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, name in fs.readDir(`{top}/z-nile`) do
		if not SKIP_ZNILE[name] then
			cp(`{top}/z-nile/{name}`, `{dst}/z-nile/{name}`)
		end
	end
	local function git(args: { string })
		local full: { string } = { "-C", dst }
		for _, a in args do
			table.insert(full, a)
		end
		local r = process.exec("git", full)
		if not r.ok then
			error(`git {table.concat(args, " ")} failed: {r.stderr}`, 0)
		end
	end
	git({ "init", "-q", "-b", "main" })
	git({ "config", "user.name", "parity" })
	git({ "config", "user.email", "parity@example.invalid" })
	git({ "add", "-A" })
	git({ "commit", "-qm", "seed" })
end

-- Parse CLI arguments
local listOnly = false
local tier = "fast"
local sawTier = false
local goBinArg: string? = nil
local givenSpecs: { string } = {}

local args = process.args
local i = 1
while i <= #args do
	local a = args[i]
	if a == "--" then
		i += 1
	elseif a == "--list" then
		listOnly = true
		i += 1
	elseif a == "--slow" then
		if sawTier and tier ~= "slow" then
			die(`{USAGE}\n--slow and --all conflict`, 2)
		end
		tier = "slow"
		sawTier = true
		i += 1
	elseif a == "--all" then
		if sawTier and tier ~= "all" then
			die(`{USAGE}\n--slow and --all conflict`, 2)
		end
		tier = "all"
		sawTier = true
		i += 1
	elseif a == "--go-bin" then
		if args[i + 1] == nil then
			die(`{USAGE}\n--go-bin needs a path`, 2)
		end
		goBinArg = args[i + 1]
		i += 2
	elseif string.sub(a, 1, 1) == "-" then
		die(`{USAGE}\nunknown argument {a}`, 2)
	else
		table.insert(givenSpecs, a)
		i += 1
	end
end

local top = physicalDir(".")
local reg = projects.load(top, true)
local analysis = goreach.load(top)
local slowSet = loadSlowSet(top)

if listOnly then
	for _, spec in filterByTier(analysis.bothFormSpecs, slowSet, tier) do
		print(spec)
	end
	process.exit(0)
end

local specs: { string } = {}
if #givenSpecs > 0 then
	for _, raw in givenSpecs do
		table.insert(specs, normalizeSpecArg(raw, top))
	end
else
	specs = filterByTier(analysis.bothFormSpecs, slowSet, tier)
end

if #specs == 0 then
	die("go-parity: no specs selected")
end

-- Verify every spec exists and reaches zero engine Luau modules.
for _, specRel in specs do
	local full = `{top}/{specRel}`
	if not fs.isFile(full) then
		die(`go-parity: spec does not exist: {specRel}`)
	end
	local reached = analysis.reachByFile[specRel]
	if reached ~= nil then
		if #reached > 0 then
			die(`go-parity: refusing {specRel}: reaches engine Luau ({table.concat(reached, ", ")})`)
		end
	else
		-- Spec outside walked trees (e.g. a fixture spec): inspect directly.
		local src = fs.readFile(full)
		local direct = goreach.namedAliases(src)
		if #direct > 0 then
			die(`go-parity: refusing {specRel}: reaches engine Luau ({table.concat(direct, ", ")})`)
		end
		for _, ref in goreach.scanRequires(src) do
			if ref.dynamic then
				die(`go-parity: refusing {specRel}: untraceable dynamic require at line {ref.line}`)
			end
			if
				string.sub(ref.spec, 1, 14) == "@znile/engine/"
				or string.sub(ref.spec, 1, 11) == "@znile/lib/"
				or string.sub(ref.spec, 1, 9) == "@scripts/"
			then
				die(`go-parity: refusing {specRel}: reaches engine Luau ({ref.spec})`)
			end
			local home = specHomeAndRel(specRel, reg)
			local testPrefix = if home == "." then "tests/" else `{home}/tests/`
			if string.sub(ref.spec, 1, 7) == "@tests/" then
				local target = testPrefix .. string.sub(ref.spec, 8) .. ".luau"
				local via = analysis.reachByFile[target]
				if via and #via > 0 then
					die(
						`go-parity: refusing {specRel}: reaches engine Luau ({table.concat(via, ", ")}) via {target}`
					)
				end
			end
		end
	end
end

-- Create fresh temp directory outside the checkout for Go build and pre-warmed ZN_CACHE.
local tmpBase = (string.gsub(process.env.TMPDIR or "", "/+$", ""))
if tmpBase == "" then
	tmpBase = "/tmp"
end
local mk = process.exec("mktemp", { "-d", `{tmpBase}/zn-parity.XXXXXX` })
if not mk.ok then
	die(`go-parity: mktemp failed: {mk.stderr}`)
end
local tmpDir = trim(mk.stdout)
local cacheDir = `{tmpDir}/cache`

local function cleanup()
	process.exec("chmod", { "-R", "u+w", tmpDir })
	pcall(fs.removeDir, tmpDir)
end

local luauOk = true
local goOk = true

local ok, runErr = pcall(function()
	local mkCache = process.exec("mkdir", { "-p", "-m", "0700", cacheDir })
	if not mkCache.ok then
		error(`mkdir {cacheDir} failed: {mkCache.stderr}`, 0)
	end

	local absGoBin: string
	if goBinArg ~= nil then
		absGoBin = physicalFile(goBinArg :: string, top)
		if
			not process.exec("test", { "-f", absGoBin }).ok or not process.exec("test", { "-x", absGoBin }).ok
		then
			error(`--go-bin is not an executable regular file: {absGoBin}`, 0)
		end
	else
		local srcDir = `{tmpDir}/src`
		local goCache = `{tmpDir}/gocache`
		absGoBin = `{tmpDir}/zn`
		stageCheckout(top, srcDir)
		local build = process.exec("bash", {
			`{srcDir}/z-nile/lib/znbuild.sh`,
			"--checkout",
			srcDir,
			"--go-dir",
			`{srcDir}/z-nile/go`,
			"--out",
			absGoBin,
		}, {
			env = { GOCACHE = goCache },
		})
		if not build.ok then
			error(`znbuild.sh failed (code {build.code}):\n{build.stdout}{build.stderr}`, 0)
		end
	end

	-- Pre-warm ZN_CACHE once so jailed specs read it without writing outside their home .cache.
	pcall(process.exec, absGoBin, { "--help" }, { env = { ZN_CACHE = cacheDir } })

	-- Group specs by owning project home in deterministic order.
	local byHome: { [string]: { string } } = {}
	local homes: { string } = {}
	for _, specRel in specs do
		local home, rel = specHomeAndRel(specRel, reg)
		if not byHome[home] then
			byHome[home] = {}
			table.insert(homes, home)
		end
		table.insert(byHome[home], rel)
	end
	table.sort(homes)

	local function runForm(formName: string, env: { [string]: string }): boolean
		local formOk = true
		for _, home in homes do
			local homeCwd = if home == "." then top else `{top}/{home}`
			local runner = if fs.isFile(`{homeCwd}/tests/run.luau`) then "tests/run" else "z-nile/tests/run"
			local runArgs: { string } = { "run", runner, "--" }
			for _, rel in byHome[home] do
				table.insert(runArgs, rel)
			end
			local r = process.exec("lune", runArgs, {
				cwd = homeCwd,
				env = env,
				stdio = "forward",
			})
			if not r.ok then
				stdio.ewrite(`go-parity: {formName} failed in {home} (exit {r.code})\n`)
				formOk = false
			end
		end
		return formOk
	end

	luauOk = runForm("luau", {
		ZN_SPEC_CACHE = "off",
		ZN_GO_BIN = "",
	})
	goOk = runForm("go", {
		ZN_SPEC_CACHE = "off",
		ZN_GO_BIN = absGoBin,
		ZN_CACHE = cacheDir,
	})
end)

cleanup()

if not ok then
	die(`go-parity: {runErr}`)
end

print(`go-parity: luau {if luauOk then "pass" else "fail"}, go {if goOk then "pass" else "fail"}`)
process.exit(if luauOk and goOk then 0 else 1)
