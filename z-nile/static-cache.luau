--!strict
-- Thin CLI adapter for incremental stylua/selene planning and per-home rojo/luau-lsp static cache (c0614).
-- Usage:
--   lune run z-nile/static-cache -- luau-targets --mode <mode> [--base <ref>] --dirs <d1>...
--   lune run z-nile/static-cache -- check --kind <roblox|build|lune> --home <h> [--project-file <f>] [--defs <path>]
--   lune run z-nile/static-cache -- record --kind <roblox|build|lune> --home <h> [--project-file <f>] --key <hex64>

local process = require("@lune/process")
local staticcache = require("./lib/staticcache")
local stdio = require("@lune/stdio")

local USAGE = table.concat({
	"usage:",
	"  lune run z-nile/static-cache -- luau-targets --mode <mode> [--base <ref>] --dirs <d1>...",
	"  lune run z-nile/static-cache -- check --kind <roblox|build|lune> --home <h> [--project-file <f>] [--defs <path>]",
	"  lune run z-nile/static-cache -- record --kind <roblox|build|lune> --home <h> [--project-file <f>] --key <hex64>",
}, "\n")

local function failUsage(msg: string): never
	stdio.ewrite(`static-cache: {msg}\n{USAGE}\n`)
	return process.exit(2)
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local args = table.clone(process.args)
if args[1] == "--" then
	table.remove(args, 1)
end

local sub = args[1]
if not sub then
	failUsage("missing subcommand")
end

local rootRes = process.exec("git", { "rev-parse", "--show-toplevel" })
local root = if rootRes.ok and trim(rootRes.stdout) ~= "" then trim(rootRes.stdout) else "."

if sub == "luau-targets" then
	local mode: string? = nil
	local baseRef: string? = nil
	local dirs: { string } = {}
	local inDirs = false
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if inDirs then
			if string.sub(a, 1, 2) == "--" then
				inDirs = false
			else
				table.insert(dirs, a)
				i += 1
				continue
			end
		end
		if a == "--mode" then
			if args[i + 1] == nil then
				failUsage("missing value for --mode")
			end
			mode = args[i + 1]
			i += 2
		elseif a == "--base" then
			if args[i + 1] == nil then
				failUsage("missing value for --base")
			end
			baseRef = args[i + 1]
			i += 2
		elseif a == "--dirs" then
			inDirs = true
			i += 1
		else
			failUsage(`unknown flag {a}`)
		end
	end
	if mode == nil or #dirs == 0 then
		failUsage("luau-targets requires --mode and --dirs")
	end
	local input = staticcache.gatherLuauInputs(root, baseRef, dirs)
	input.mode = mode :: string
	local plan = staticcache.planLuau(input)
	local function emit(tool: string, scope: staticcache.ToolScope)
		if #scope.targets == 0 then
			print(`{tool}\tempty`)
			return
		end
		local kindLabel = if scope.full then "full" else "files"
		for _, target in scope.targets do
			print(`{tool}\t{kindLabel}\t{target}`)
		end
	end
	emit("stylua", plan.stylua)
	emit("selene", plan.selene)
elseif sub == "check" or sub == "record" then
	local kindStr: string? = nil
	local home: string? = nil
	local projectFile = ""
	local defsPath: string? = nil
	local keyArg: string? = nil
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if a == "--kind" then
			if args[i + 1] == nil then
				failUsage("missing value for --kind")
			end
			kindStr = args[i + 1]
			i += 2
		elseif a == "--home" then
			if args[i + 1] == nil then
				failUsage("missing value for --home")
			end
			home = args[i + 1]
			i += 2
		elseif a == "--project-file" then
			if args[i + 1] == nil then
				failUsage("missing value for --project-file")
			end
			projectFile = args[i + 1]
			i += 2
		elseif a == "--defs" then
			if args[i + 1] == nil then
				failUsage("missing value for --defs")
			end
			defsPath = args[i + 1]
			i += 2
		elseif a == "--key" then
			if args[i + 1] == nil then
				failUsage("missing value for --key")
			end
			keyArg = args[i + 1]
			i += 2
		else
			failUsage(`unknown flag {a}`)
		end
	end
	local kind: "roblox" | "build" | "lune"
	if kindStr == "roblox" then
		kind = "roblox"
	elseif kindStr == "build" then
		kind = "build"
	elseif kindStr == "lune" then
		kind = "lune"
	else
		failUsage("--kind must be roblox, build, or lune")
	end
	if home == nil or home == "" then
		failUsage("missing --home")
	end
	local envMap: { [string]: string } = {}
	for k, v in process.env do
		if type(v) == "string" then
			envMap[k] = v
		end
	end
	local dir = staticcache.cacheDir(envMap)
	if sub == "check" then
		if dir == nil then
			print("MISS")
			process.exit(0)
		end
		local versions = staticcache.toolVersions(root, kind)
		if versions == nil then
			print("MISS")
			process.exit(0)
		end
		local key = staticcache.computeKey(
			root,
			kind,
			home :: string,
			if projectFile ~= "" then projectFile else nil,
			defsPath,
			versions :: { [string]: string }
		)
		if key == nil then
			print("MISS")
			process.exit(0)
		end
		if staticcache.readHit(dir :: string, key :: string, kind, home :: string, projectFile) then
			print(`HIT {key}`)
		else
			print(`MISS {key}`)
		end
	else
		if
			keyArg == nil
			or #(keyArg :: string) ~= 64
			or not string.match(keyArg :: string, "^[0-9a-f]+$")
		then
			failUsage("record requires 64-hex --key")
		end
		if dir == nil then
			process.exit(0)
		end
		staticcache.writePass(dir :: string, keyArg :: string, kind, home :: string, projectFile)
	end
else
	failUsage(`unknown subcommand {sub}`)
end
