--!strict
-- Thin CLI adapter for content-addressed blast-radius tree-SHA proof receipts (c0613).
-- Usage:
--   lune run z-nile/proof-cache -- check-gate --projects <csv> [--base <ref>] [--defs <path>] [--go-checks <0|1>] [--app-page <0|1>]
--   lune run z-nile/proof-cache -- record-gate --key <hex64> --head <sha40> --blast-sha <hex64>
--   lune run z-nile/proof-cache -- check-item --script <repo-rel-check.sh>   (exit 3: the check.sh lint refused it)
--   lune run z-nile/proof-cache -- record-item --key <hex64> --head <sha40> --blast-sha <hex64>
--   lune run z-nile/proof-cache -- validate-done --json <path>
--   lune run z-nile/proof-cache -- parity-key --json <path>
-- Zero while/repeat loops (zz-arch Rule 9).

local checkpaths = require("./engine/checkpaths")
local fs = require("@lune/fs")
local gateLib = require("./engine/gate")
local process = require("@lune/process")
local proofcache = require("./lib/proofcache")
local serde = require("@lune/serde")
local stdio = require("@lune/stdio")
local store = require("./engine/store")

local USAGE = table.concat({
	"usage:",
	"  lune run z-nile/proof-cache -- check-gate --projects <csv> [--base <ref>] [--defs <path>] [--go-checks <0|1>] [--app-page <0|1>]",
	"  lune run z-nile/proof-cache -- record-gate --key <hex64> --head <sha40> --blast-sha <hex64>",
	"  lune run z-nile/proof-cache -- check-item --script <repo-rel-check.sh>",
	"  lune run z-nile/proof-cache -- record-item --key <hex64> --head <sha40> --blast-sha <hex64>",
	"  lune run z-nile/proof-cache -- validate-done --json <path>",
	"  lune run z-nile/proof-cache -- parity-key --json <path>",
}, "\n")

local function failUsage(msg: string): never
	stdio.ewrite(`proof-cache: {msg}\n{USAGE}\n`)
	return process.exit(2)
end

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function envMapNow(): { [string]: string }
	local out: { [string]: string } = {}
	for k, v in process.env do
		if type(v) == "string" then
			out[k] = v
		end
	end
	return out
end

local function cachingAllowed(env: { [string]: string }): boolean
	return gateLib.doneGate(env) ~= "promoted" or (env.ZN_PROOF_CACHE_DIR or "") ~= ""
end

local function currentHead(root: string): string?
	local r = process.exec("git", { "rev-parse", "--verify", "-q", "HEAD" }, { cwd = root })
	if not r.ok then
		return nil
	end
	local sha = trim(r.stdout)
	return if #sha == 40 and string.match(sha, "^[0-9a-f]+$") ~= nil then sha else nil
end

local function parseBoolFlag(name: string, val: string): boolean
	if val == "1" or val == "true" then
		return true
	elseif val == "0" or val == "false" then
		return false
	end
	failUsage(`{name} must be 0 or 1`)
	return false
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
local env = envMapNow()

if sub == "check-gate" then
	local projectsCsv: string? = nil
	local baseRef: string? = nil
	local defsPath: string? = nil
	local goChecksOpt: boolean? = nil
	local appPageOpt: boolean? = nil
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if a == "--projects" then
			if args[i + 1] == nil then
				failUsage("missing value for --projects")
			end
			projectsCsv = args[i + 1]
			i += 2
		elseif a == "--base" then
			if args[i + 1] == nil then
				failUsage("missing value for --base")
			end
			baseRef = args[i + 1]
			i += 2
		elseif a == "--defs" then
			if args[i + 1] == nil then
				failUsage("missing value for --defs")
			end
			defsPath = args[i + 1]
			i += 2
		elseif a == "--go-checks" then
			if args[i + 1] == nil then
				failUsage("missing value for --go-checks")
			end
			goChecksOpt = parseBoolFlag("--go-checks", args[i + 1])
			i += 2
		elseif a == "--app-page" then
			if args[i + 1] == nil then
				failUsage("missing value for --app-page")
			end
			appPageOpt = parseBoolFlag("--app-page", args[i + 1])
			i += 2
		else
			failUsage(`unknown flag {a}`)
		end
	end
	if projectsCsv == nil or projectsCsv == "" then
		failUsage("check-gate requires --projects <csv>")
	end
	local picked: { string } = {}
	for tok in string.gmatch(projectsCsv :: string, "[^,]+") do
		local clean = trim(tok)
		if clean ~= "" then
			table.insert(picked, clean)
		end
	end
	if #picked == 0 then
		failUsage("check-gate --projects is empty")
	end
	local dir = proofcache.proofDir(env)
	if dir == nil or not cachingAllowed(env) then
		print("SKIP")
		process.exit(0)
	end
	if not proofcache.isCleanTree(root) then
		print("DIRTY")
		process.exit(0)
	end
	local head = currentHead(root)
	if head == nil then
		print("SKIP")
		process.exit(0)
	end
	local input, why = proofcache.computeGateInput(root, picked, baseRef, defsPath, env, {
		goChecks = goChecksOpt,
		appPageWanted = appPageOpt,
	})
	if input == nil then
		-- the reason goes to stderr: check.sh reads only the first line of stdout
		stdio.ewrite(`proof-cache: no gate key ({why or "unknown"}): the gate runs uncached\n`)
		print("SKIP")
		process.exit(0)
	end
	local gInput = input :: proofcache.GateKeyInput
	local key = proofcache.gateKey(gInput)
	if key == nil then
		print("SKIP")
		process.exit(0)
	end
	local hit = proofcache.readReceipt(dir :: string, key :: string, "gate-affected")
	if hit ~= nil then
		print(`HIT {key} {head} {gInput.blastDigest}`)
	else
		print(`MISS {key} {head} {gInput.blastDigest}`)
	end
elseif sub == "record-gate" or sub == "record-item" then
	local keyArg: string? = nil
	local headArg: string? = nil
	local blastArg: string? = nil
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if a == "--key" then
			if args[i + 1] == nil then
				failUsage("missing value for --key")
			end
			keyArg = args[i + 1]
			i += 2
		elseif a == "--head" then
			if args[i + 1] == nil then
				failUsage("missing value for --head")
			end
			headArg = args[i + 1]
			i += 2
		elseif a == "--blast-sha" then
			if args[i + 1] == nil then
				failUsage("missing value for --blast-sha")
			end
			blastArg = args[i + 1]
			i += 2
		else
			failUsage(`unknown flag {a}`)
		end
	end
	if
		keyArg == nil
		or #(keyArg :: string) ~= 64
		or string.match(keyArg :: string, "^[0-9a-f]+$") == nil
		or headArg == nil
		or #(headArg :: string) ~= 40
		or string.match(headArg :: string, "^[0-9a-f]+$") == nil
		or blastArg == nil
		or #(blastArg :: string) ~= 64
		or string.match(blastArg :: string, "^[0-9a-f]+$") == nil
	then
		failUsage(`{sub} requires --key <hex64> --head <sha40> --blast-sha <hex64>`)
	end
	local dir = proofcache.proofDir(env)
	if dir == nil or not cachingAllowed(env) then
		process.exit(0)
	end
	if not proofcache.isCleanTree(root) then
		process.exit(0)
	end
	local head = currentHead(root)
	if head == nil or head ~= headArg then
		process.exit(0)
	end
	local kind: proofcache.Kind = if sub == "record-gate" then "gate-affected" else "item-check"
	proofcache.writeReceipt(dir :: string, {
		version = proofcache.VERSION,
		key = keyArg :: string,
		kind = kind,
		ok = true,
		head = headArg :: string,
		blastSha = blastArg :: string,
	})
elseif sub == "check-item" then
	local scriptRel: string? = nil
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if a == "--script" then
			if args[i + 1] == nil then
				failUsage("missing value for --script")
			end
			scriptRel = args[i + 1]
			i += 2
		else
			failUsage(`unknown flag {a}`)
		end
	end
	if scriptRel == nil or scriptRel == "" then
		failUsage("check-item requires --script <repo-rel-check.sh>")
	end
	local itemId = string.match(scriptRel :: string, "/([fdcR]%d%d%d%d)/check%.sh$")
	if itemId == nil then
		print("SKIP")
		process.exit(0)
	end
	local item = store.find(itemId :: string)
	if item == nil then
		print("SKIP")
		process.exit(0)
	end
	local found = item :: store.Item
	local members = if found.kind == "raft" then store.members(found.id) else nil
	local lintProblems = checkpaths.lintItem(".", found, members)
	if #lintProblems > 0 then
		for _, p in lintProblems do
			stdio.ewrite(`check.sh lint: {p}\n`)
		end
		-- exit 3 is the lint's own refusal; ac.sh reads any other failure of this command as a miss (R0310 final-review-001 F9)
		process.exit(3)
	end
	local dir = proofcache.proofDir(env)
	if dir == nil or not cachingAllowed(env) then
		print("SKIP")
		process.exit(0)
	end
	if not proofcache.isCleanTree(root) then
		print("DIRTY")
		process.exit(0)
	end
	local head = currentHead(root)
	if head == nil then
		print("SKIP")
		process.exit(0)
	end
	local memberDirs: { string }? = nil
	local memberIds: { string }? = nil
	if members then
		local dirs: { string } = {}
		local ids: { string } = {}
		for _, m in members do
			table.insert(dirs, m.dir)
			table.insert(ids, m.id)
		end
		memberDirs = dirs
		memberIds = ids
	end
	local input, _ =
		proofcache.computeItemInput(root, found.id, found.kind, found.dir, memberDirs, memberIds, env)
	if input == nil then
		print("SKIP")
		process.exit(0)
	end
	local iInput = input :: proofcache.ItemCheckKeyInput
	local key = proofcache.itemCheckKey(iInput)
	if key == nil then
		print("SKIP")
		process.exit(0)
	end
	local hit = proofcache.readReceipt(dir :: string, key :: string, "item-check")
	if hit ~= nil then
		print(`HIT {key} {head} {iInput.blastDigest}`)
	else
		print(`MISS {key} {head} {iInput.blastDigest}`)
	end
elseif sub == "validate-done" then
	local jsonPath: string? = nil
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if a == "--json" then
			if args[i + 1] == nil then
				failUsage("missing value for --json")
			end
			jsonPath = args[i + 1]
			i += 2
		else
			failUsage(`unknown flag {a}`)
		end
	end
	if jsonPath == nil or jsonPath == "" or not fs.isFile(jsonPath :: string) then
		failUsage("validate-done requires existing --json <path>")
	end
	local okDec, payload = pcall(serde.decode, "json" :: "json", fs.readFile(jsonPath :: string))
	if not okDec or type(payload) ~= "table" then
		failUsage("validate-done --json is not valid JSON object")
	end
	-- the rules come from their owners, evaluated from this tree (the done tree when ./zn done runs this): the fence's
	-- one module and cachepaths' shared folders, never a copy parsed from their text (R0310 final-review-001 F3, F5)
	local fencerules = require("./tests/lib/fencerules")
	local cachepaths = require("./tests/lib/cachepaths")
	local projectsLib = require("./engine/projects")
	local input = payload :: proofcache.DoneValidateInput
	local okReg, reg = pcall(projectsLib.load, input.root)
	local roots: { string } = if okReg and reg ~= nil then projectsLib.roots(reg) else {}
	local exemptSet = fencerules.exemptSet(roots)
	local problems = proofcache.validateDoneFast(input, {
		fenceProblems = function(path: string, text: string): { string }
			return fencerules.problemsIn(path, text, exemptSet)
		end,
		sharedCacheDirs = cachepaths.SHARED_BY_DESIGN,
	})
	if #problems > 0 then
		for _, p in problems do
			stdio.ewrite(p .. "\n")
		end
		process.exit(1)
	end
elseif sub == "parity-key" then
	local jsonPath: string? = nil
	local i = 2
	for _ = 2, #args do
		if i > #args then
			break
		end
		local a = args[i]
		if a == "--json" then
			if args[i + 1] == nil then
				failUsage("missing value for --json")
			end
			jsonPath = args[i + 1]
			i += 2
		else
			failUsage(`unknown flag {a}`)
		end
	end
	if jsonPath == nil or jsonPath == "" or not fs.isFile(jsonPath :: string) then
		failUsage("parity-key requires existing --json <path>")
	end
	local okDec, payload = pcall(serde.decode, "json" :: "json", fs.readFile(jsonPath :: string))
	if not okDec or type(payload) ~= "table" then
		failUsage("parity-key --json is not valid JSON object")
	end
	local d = payload :: { [string]: any }
	local kind = d.kind
	local key: string? = nil
	if kind == "gate-affected" then
		key = proofcache.gateKey(d :: any)
	elseif kind == "item-check" then
		key = proofcache.itemCheckKey(d :: any)
	elseif kind == "finish" then
		key = proofcache.finishKey(d :: any)
	elseif kind == "promote-check" then
		key = proofcache.promoteCheckKey(d :: any)
	else
		failUsage(`parity-key: unknown kind {tostring(kind)}`)
	end
	if key == nil then
		stdio.ewrite("proof-cache: parity-key failed to compute key\n")
		process.exit(1)
	end
	print(key)
else
	failUsage(`unknown subcommand {sub}`)
end
