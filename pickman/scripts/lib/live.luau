--!strict
-- What the live production publish does, as pure data plus dependency-injected deploy and runtime drivers
-- (f0169): which places get which build, the Rojo project copy with live paid-play attributes written onto
-- ServerScriptService, and fail-closed validation that isolates live from Beta.
local OpenCloud = require("@pickman_scripts/lib/opencloud")
local serde = require("@lune/serde")

export type Place = "game" | "lobby"
export type AttrValue = number | string
export type Target = {
	place: Place,
	project: string,
	placeId: string,
	attributes: { [string]: AttrValue },
	output: string,
	runtime: { string },
}
export type Plan = {
	config: OpenCloud.Config,
	split: boolean,
	targets: { Target },
	notice: string?,
}
export type DeployDeps = {
	root: string,
	mktemp: () -> string,
	removeDir: (string) -> (),
	isFile: (string) -> boolean,
	readFile: (string) -> string,
	writeFile: (string, string) -> (),
	rojoBuild: (string, string) -> (boolean, string),
	publish: (OpenCloud.Config, string) -> string,
	log: (string) -> (),
}
export type RuntimeDeps = {
	isDir: (string) -> boolean,
	readDir: (string) -> { string },
	readFile: (string) -> string,
	runSuite: (OpenCloud.Config, string, { OpenCloud.Script }) -> OpenCloud.Suite,
	log: (string) -> (),
}

local Live = {}
Live.API_KEY_VAR = "ROBLOX_LIVE_API_KEY"
Live.UNIVERSE_VAR = "ROBLOX_LIVE_UNIVERSE_ID"
Live.PLACE_VAR = "ROBLOX_LIVE_PLACE_ID"
Live.GAME_PLACE_VAR = "ROBLOX_LIVE_GAME_PLACE_ID"
Live.PLAY_PRODUCT_VAR = "ROBLOX_LIVE_PLAY_PRODUCT_ID"
Live.CONTINUE_PRODUCT_VAR = "ROBLOX_LIVE_CONTINUE_PRODUCT_ID"
Live.BETA_UNIVERSE_VAR = "ROBLOX_BETA_UNIVERSE_ID"
Live.MAX_ID = 2 ^ 53 - 1

local function parseId(value: string?, name: string): (string, number)
	if value == nil or value == "" then
		error(`live: {name} must be set (digits, 1 to 2^53-1)`, 0)
	end
	local n = tonumber(value)
	if not string.match(value, "^[1-9]%d*$") or n == nil or n > Live.MAX_ID then
		error(`live: {name} must be a positive integer id (digits, 1 to 2^53-1)`, 0)
	end
	return value, n
end

-- The live publish plan from the environment, or nil when live publishing is not configured.
-- Fails closed on invalid/missing/duplicate ids or a live universe matching ROBLOX_BETA_UNIVERSE_ID,
-- never including the API key in any error.
function Live.plan(env: { [string]: string? }): Plan?
	local key = env[Live.API_KEY_VAR]
	local universe = env[Live.UNIVERSE_VAR]
	local place = env[Live.PLACE_VAR]
	if key == nil or key == "" or universe == nil or universe == "" or place == nil or place == "" then
		return nil
	end

	local universeStr, universeNum = parseId(universe, Live.UNIVERSE_VAR)
	local betaUniverse = env[Live.BETA_UNIVERSE_VAR]
	if
		betaUniverse ~= nil
		and betaUniverse ~= ""
		and (universeStr == betaUniverse or tonumber(betaUniverse) == universeNum)
	then
		error(`live: {Live.UNIVERSE_VAR} must differ from {Live.BETA_UNIVERSE_VAR}`, 0)
	end

	local startStr, startNum = parseId(place, Live.PLACE_VAR)
	local _, playId = parseId(env[Live.PLAY_PRODUCT_VAR], Live.PLAY_PRODUCT_VAR)
	local _, contId = parseId(env[Live.CONTINUE_PRODUCT_VAR], Live.CONTINUE_PRODUCT_VAR)
	if playId == contId then
		error(`live: {Live.PLAY_PRODUCT_VAR} and {Live.CONTINUE_PRODUCT_VAR} must be distinct`, 0)
	end

	local cfg: OpenCloud.Config = {
		apiKey = key,
		universeId = universeStr,
		placeId = startStr,
	}
	local override = env.OPENCLOUD_BASE
	if override ~= nil and override ~= "" then
		if
			not (
				string.match(override, "^http://127%.0%.0%.1:%d+$")
				or string.match(override, "^http://localhost:%d+$")
			)
		then
			error("live: OPENCLOUD_BASE may only be a loopback address", 0)
		end
		cfg.base = override
	end

	local baseAttrs: { [string]: AttrValue } = {
		PaidPlay = "live",
		PlayProductId = playId,
		ContinueProductId = contId,
	}

	local gamePlace = env[Live.GAME_PLACE_VAR]
	if gamePlace == nil or gamePlace == "" then
		return {
			config = cfg,
			split = false,
			targets = {
				{
					place = "game",
					project = "default.project.json",
					placeId = startStr,
					attributes = table.clone(baseAttrs),
					output = "version",
					runtime = { "tests/runtime", "tests/runtime/live" },
				},
			},
			notice = `the lobby is not published: set {Live.GAME_PLACE_VAR} to the game place's id`,
		}
	end

	local gameStr, gameNum = parseId(gamePlace, Live.GAME_PLACE_VAR)
	if gameNum == startNum then
		error(`live: {Live.GAME_PLACE_VAR} must differ from {Live.PLACE_VAR} (the lobby, the start place)`, 0)
	end

	local gameAttrs = table.clone(baseAttrs)
	gameAttrs.LobbyPlaceId = startNum
	local lobbyAttrs = table.clone(baseAttrs)
	lobbyAttrs.GamePlaceId = gameNum

	return {
		config = cfg,
		split = true,
		targets = {
			{
				place = "game",
				project = "default.project.json",
				placeId = gameStr,
				attributes = gameAttrs,
				output = "version",
				runtime = { "tests/runtime", "tests/runtime/live" },
			},
			{
				place = "lobby",
				project = "lobby.project.json",
				placeId = startStr,
				attributes = lobbyAttrs,
				output = "lobby_version",
				runtime = { "tests/runtime/lobby", "tests/runtime/live" },
			},
		},
		notice = nil,
	}
end

-- The target for one place, or nil when the plan does not publish it.
function Live.target(plan: Plan, place: Place): Target?
	for _, target in plan.targets do
		if target.place == place then
			return target
		end
	end
	return nil
end

local function trimTrailingSlash(dir: string): string
	if #dir > 1 and string.sub(dir, -1) == "/" then
		return string.sub(dir, 1, -2)
	end
	return dir
end

local function absolute(dir: string, path: string): string
	if string.sub(path, 1, 1) == "/" then
		return path
	end
	return `{trimTrailingSlash(dir)}/{path}`
end

local function rewrite(node: any, dir: string)
	for key, value in node do
		if key == "$path" and type(value) == "string" then
			node[key] = absolute(dir, value)
		elseif key == "$path" and type(value) == "table" and type(value.optional) == "string" then
			value.optional = absolute(dir, value.optional)
		elseif type(value) == "table" and string.sub(tostring(key), 1, 1) ~= "$" then
			rewrite(value, dir)
		end
	end
end

-- A copy of a Rojo project (its JSON text) that builds from anywhere: every `$path` made absolute against
-- `dir`, and `attributes` merged onto ServerScriptService.$attributes.
function Live.project(text: string, dir: string, attributes: { [string]: AttrValue }): string
	local project: any = serde.decode("json" :: "json", text)
	if type(project) ~= "table" or type(project.tree) ~= "table" then
		error("live: not a Rojo project (no tree)", 0)
	end
	rewrite(project.tree, dir)
	if next(attributes) ~= nil then
		local sss = project.tree.ServerScriptService
		if sss == nil then
			sss = {}
			project.tree.ServerScriptService = sss
		end
		local attrs = sss["$attributes"]
		if attrs == nil then
			attrs = {}
			sss["$attributes"] = attrs
		end
		for name, value in attributes do
			attrs[name] = value
		end
	end
	return serde.encode("json" :: "json", project, true)
end

-- Builds all targets in a temporary directory before publishing any, cleans up the temp directory in pcall,
-- and writes version outputs to $GITHUB_OUTPUT on success.
function Live.deploy(env: { [string]: string? }, deps: DeployDeps): number
	local okPlan, planned = pcall(Live.plan, env)
	if not okPlan then
		deps.log(tostring(planned))
		return 1
	end
	if planned == nil then
		deps.log(
			`::warning::live publish is not configured ({Live.API_KEY_VAR}, {Live.UNIVERSE_VAR}, {Live.PLACE_VAR}); skipped`
		)
		return 0
	end
	local plan = planned :: Plan
	if plan.notice then
		deps.log(`::warning::{plan.notice}`)
	end

	local root = trimTrailingSlash(deps.root)
	local tmp = deps.mktemp()
	local okRun, resultOrErr = pcall(function(): number
		local builtFiles: { string } = {}
		for _, target in plan.targets do
			local source = `{root}/{target.project}`
			if not deps.isFile(source) then
				deps.log(`rojo build failed ({target.project}): the project file is missing`)
				return 1
			end
			local dir = string.match(source, "^(.*)/[^/]+$") or root
			local okCopy, copy = pcall(Live.project, deps.readFile(source), dir, target.attributes)
			if not okCopy then
				deps.log(`rojo build failed ({target.project}): {copy}`)
				return 1
			end
			local projectCopy = `{tmp}/{target.place}.project.json`
			deps.writeFile(projectCopy, copy :: string)
			local out = `{tmp}/{target.place}.rbxl`
			local okBuild, errBuild = deps.rojoBuild(projectCopy, out)
			if not okBuild then
				deps.log(`rojo build failed ({target.project}):\n{errBuild}`)
				return 1
			end
			table.insert(builtFiles, out)
		end

		local lines: { string } = {}
		for i, target in plan.targets do
			local placeCfg = table.clone(plan.config)
			placeCfg.placeId = target.placeId
			local okPub, result = pcall(deps.publish, placeCfg, deps.readFile(builtFiles[i]))
			if not okPub then
				deps.log(tostring(result))
				if #lines > 0 then
					deps.log(`published before the failure: {table.concat(lines, ", ")}`)
				end
				return 1
			end
			deps.log(`published the live {target.place} place ({target.placeId}): version {result}`)
			table.insert(lines, `{target.output}={result}`)
		end

		for _, line in lines do
			deps.log(line)
		end
		local github = env.GITHUB_OUTPUT
		if github and github ~= "" then
			local existing = if deps.isFile(github) then deps.readFile(github) else ""
			deps.writeFile(github, `{existing}{table.concat(lines, "\n")}\n`)
		end
		return 0
	end)
	pcall(deps.removeDir, tmp)
	if not okRun then
		deps.log(tostring(resultOrErr))
		return 1
	end
	return resultOrErr :: number
end

-- Runs the live runtime verification suite for the game place or --lobby.
function Live.runtime(env: { [string]: string? }, args: { string }, deps: RuntimeDeps): number
	local argv: { string } = {}
	for i, a in args do
		if not (i == 1 and a == "--") then
			table.insert(argv, a)
		end
	end

	local place: Place = "game"
	if argv[1] == "--lobby" then
		place = "lobby"
		table.remove(argv, 1)
	end

	local rawVer = argv[1]
	local verNum = if rawVer then tonumber(rawVer) else nil
	if rawVer == nil or not string.match(rawVer, "^[1-9]%d*$") or verNum == nil or verNum > Live.MAX_ID then
		deps.log("usage: lune run scripts/runtime-test-live -- [--lobby] <version> [script files...]")
		return 2
	end

	local okPlan, planned = pcall(Live.plan, env)
	if not okPlan then
		deps.log(tostring(planned))
		return 1
	end
	if planned == nil then
		deps.log(
			`::warning::live runtime tests are not configured ({Live.API_KEY_VAR}, {Live.UNIVERSE_VAR}, {Live.PLACE_VAR}); skipped`
		)
		return 0
	end
	local plan = planned :: Plan
	local target = Live.target(plan, place)
	if target == nil then
		deps.log(
			`::warning::live runtime tests of the {place} place are not configured ({Live.GAME_PLACE_VAR}); skipped`
		)
		return 0
	end

	local files: { string } = {}
	for i = 2, #argv do
		table.insert(files, argv[i])
	end
	if #files == 0 then
		for _, dir in (target :: Target).runtime do
			if deps.isDir(dir) then
				local dirFiles: { string } = {}
				for _, name in deps.readDir(dir) do
					if string.match(name, "%.luau$") then
						table.insert(dirFiles, `{dir}/{name}`)
					end
				end
				table.sort(dirFiles)
				for _, file in dirFiles do
					table.insert(files, file)
				end
			end
		end
	end
	if #files == 0 then
		deps.log(`live: no runtime scripts found for {place}`)
		return 1
	end

	local cfg = table.clone(plan.config)
	cfg.placeId = (target :: Target).placeId
	local scripts: { OpenCloud.Script } = {}
	for _, file in files do
		table.insert(scripts, { name = file, source = deps.readFile(file) })
	end
	local suite = deps.runSuite(cfg, rawVer, scripts)
	for _, line in suite.lines do
		deps.log(line)
	end
	deps.log(`{suite.passed} passed, {suite.failed} failed, {#scripts} live runtime scripts`)
	return if suite.failed == 0 then 0 else 1
end

return Live
