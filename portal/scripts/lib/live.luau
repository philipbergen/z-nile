--!strict
-- What the live paid-play publish does (f0870), as pure data and injectable deploy/runtime drivers. Reuses
-- Beta.project, Beta.attributes, Beta.mounts, Experience.parse, OpenCloud, and arcade's Catalog without touching Beta
-- publishing (beta.luau, deploy-beta.luau, runtime-test.luau, deploy.yml). Pickman's PlayProductId and
-- ContinueProductId are mapped from ROBLOX_LIVE_PLAY_PRODUCT_ID and ROBLOX_LIVE_CONTINUE_PRODUCT_ID; snake, invaders,
-- and asteroids stay at 0 (closed mode) until their own live product IDs are configured.
local Beta = require("./beta")
local Catalog = require("../../../arcade/src/server/Catalog")
local Experience = require("./experience")
local OpenCloud = require("./opencloud")

export type Value = Beta.Value
export type Target = {
	name: string, -- "Games" | "Portal" (Places.NAMES)
	build: string, -- manifest build key ("games" | "portal")
	project: string, -- Rojo project path relative to portal/
	runtime: string?, -- manifest runtime folder
	placeId: string, -- digits: destination live place id
	variable: string, -- env var name ("ROBLOX_LIVE_GAME_PLACE_ID" | "ROBLOX_LIVE_PLACE_ID")
	attributes: { [string]: Value }, -- ServerScriptService.$attributes for live
	output: string, -- "version" for Games, "lobby_version" for Portal
}
export type Plan = {
	config: OpenCloud.Config,
	targets: { Target }, -- Games first, Portal (start place) last
	skipped: { string },
}
export type DeployDeps = {
	root: string,
	newTmp: () -> string,
	removeTmp: (dir: string) -> (),
	isFile: (path: string) -> boolean,
	readFile: (path: string) -> string,
	writeFile: (path: string, body: string) -> (),
	rojoBuild: (projectPath: string, outPath: string) -> (boolean, string),
	publish: (cfg: OpenCloud.Config, rbxlBytes: string) -> number,
	log: (msg: string) -> (),
}
export type RuntimeDeps = {
	root: string,
	isDir: (path: string) -> boolean,
	isFile: (path: string) -> boolean,
	readDir: (path: string) -> { string },
	readFile: (path: string) -> string,
	runSuite: (cfg: OpenCloud.Config, version: number, scripts: { OpenCloud.Script }) -> OpenCloud.Suite,
	log: (msg: string) -> (),
}

local Live = {}

Live.API_KEY_VAR = "ROBLOX_LIVE_API_KEY"
Live.UNIVERSE_VAR = "ROBLOX_LIVE_UNIVERSE_ID"
Live.BETA_UNIVERSE_VAR = "ROBLOX_BETA_UNIVERSE_ID"
Live.PLACE_VAR = "ROBLOX_LIVE_PLACE_ID"
Live.GAME_PLACE_VAR = "ROBLOX_LIVE_GAME_PLACE_ID"
Live.PLAY_PRODUCT_VAR = "ROBLOX_LIVE_PLAY_PRODUCT_ID"
Live.CONTINUE_PRODUCT_VAR = "ROBLOX_LIVE_CONTINUE_PRODUCT_ID"
Live.PAID_PLAY_MODE = "live"
Live.LIVE_RUNTIME_DIR = "tests/runtime/live"
Live.MAX_ID = Beta.MAX_PLACE_ID -- 2^53 - 1

local USAGE = "usage: lune run scripts/runtime-test-live -- [--place <name>] <version> [script files...]"

local function trimSlash(dir: string): string
	if #dir > 1 and string.sub(dir, -1) == "/" then
		return string.sub(dir, 1, -2)
	end
	return dir
end

local function positiveId(value: string?, name: string): (string, number)
	if value == nil or value == "" or not string.match(value, "^[1-9]%d*$") then
		error(`live: {name} must be a positive integer (1 to 2^53-1)`, 0)
	end
	local n = tonumber(value)
	if n == nil or n < 1 or n > Live.MAX_ID or n ~= math.floor(n) then
		error(`live: {name} must be a positive integer (1 to 2^53-1)`, 0)
	end
	return value, n
end

-- Live Open Cloud configuration from environment variables, or nil when unconfigured (key, universe, or start place
-- unset or empty). Refuses non-positive/out-of-range IDs, equality with ROBLOX_BETA_UNIVERSE_ID, and non-loopback
-- OPENCLOUD_BASE overrides, without ever including ROBLOX_LIVE_API_KEY in an error message.
function Live.configFromEnv(env: { [string]: string? }): OpenCloud.Config?
	local key = env[Live.API_KEY_VAR]
	local universe = env[Live.UNIVERSE_VAR]
	local place = env[Live.PLACE_VAR]
	if key == nil or key == "" or universe == nil or universe == "" or place == nil or place == "" then
		return nil
	end
	positiveId(universe, Live.UNIVERSE_VAR)
	positiveId(place, Live.PLACE_VAR)
	local betaUniverse = env[Live.BETA_UNIVERSE_VAR]
	if betaUniverse ~= nil and betaUniverse ~= "" and betaUniverse == universe then
		error(`live: {Live.UNIVERSE_VAR} must not equal {Live.BETA_UNIVERSE_VAR}`, 0)
	end
	local cfg: OpenCloud.Config = { apiKey = key, universeId = universe, placeId = place }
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
	return cfg
end

-- Live ServerScriptService attributes: starts from Beta.attributes(ids, hosted), switches PaidPlay to "live", sets
-- Pickman's play and revive (continue) product IDs, and keeps every other catalog title's product IDs at 0 (closed).
function Live.attributes(
	ids: { [string]: number },
	hosted: { string },
	playProductId: number,
	continueProductId: number
): { [string]: Value }
	local out = Beta.attributes(ids, hosted)
	out[Experience.PAID_PLAY] = Live.PAID_PLAY_MODE
	local sawPickman = false
	for _, entry in Catalog do
		if entry.name == "pickman" then
			sawPickman = true
			out[entry.play] = playProductId
			out[entry.revive] = continueProductId
		else
			out[entry.play] = 0
			out[entry.revive] = 0
		end
	end
	assert(sawPickman, "live: Catalog is missing pickman")
	return out
end

-- Builds the live publish plan from environment variables, the experience manifest, and mounted game lists per place.
-- Returns nil when live publishing is unconfigured; otherwise targets Games first and Portal (start place) last.
function Live.plan(
	env: { [string]: string? },
	manifest: Experience.Manifest,
	mounts: { [string]: { string } }
): Plan?
	local config = Live.configFromEnv(env)
	if config == nil then
		return nil
	end
	local portalDigits, portalId = positiveId(config.placeId, Live.PLACE_VAR)
	local gameDigits, gameId = positiveId(env[Live.GAME_PLACE_VAR], Live.GAME_PLACE_VAR)
	if gameDigits == portalDigits then
		error(`live: {Live.GAME_PLACE_VAR} and {Live.PLACE_VAR} must differ`, 0)
	end
	local _, playProductId = positiveId(env[Live.PLAY_PRODUCT_VAR], Live.PLAY_PRODUCT_VAR)
	local _, continueProductId = positiveId(env[Live.CONTINUE_PRODUCT_VAR], Live.CONTINUE_PRODUCT_VAR)
	if playProductId == continueProductId then
		error(`live: {Live.PLAY_PRODUCT_VAR} and {Live.CONTINUE_PRODUCT_VAR} must be distinct`, 0)
	end

	local mapped: { [string]: { digits: string, id: number, variable: string } } = {
		Portal = { digits = portalDigits, id = portalId, variable = Live.PLACE_VAR },
		Games = { digits = gameDigits, id = gameId, variable = Live.GAME_PLACE_VAR },
	}
	local ids: { [string]: number } = {}
	local skipped: { string } = {}
	for _, place in manifest.places do
		local entry = mapped[place.name]
		if entry ~= nil then
			ids[place.name] = entry.id
		else
			table.insert(skipped, `the {place.name} place has no live variable mapping; skipped`)
		end
	end

	local shared = Live.attributes(ids, Beta.hosted(ids, mounts), playProductId, continueProductId)
	local targets: { Target } = {}
	local start: Target? = nil
	for _, place in manifest.places do
		local entry = mapped[place.name]
		if entry ~= nil then
			local build = manifest.builds[place.build]
			local attrs = table.clone(shared)
			for attribute, refPlace in build.attributes do
				attrs[attribute] = ids[refPlace] or 0
			end
			local target: Target = {
				name = place.name,
				build = place.build,
				project = build.project,
				runtime = build.runtime,
				placeId = entry.digits,
				variable = entry.variable,
				attributes = attrs,
				output = place.output,
			}
			if place.name == "Portal" then
				start = target
			else
				table.insert(targets, target)
			end
		end
	end
	assert(start ~= nil, "live: manifest must list the Portal start place")
	table.insert(targets, start)
	return { config = config, targets = targets, skipped = skipped }
end

function Live.target(plan: Plan, name: string): Target?
	for _, target in plan.targets do
		if target.name == name then
			return target
		end
	end
	return nil
end

function Live.project(text: string, dir: string, attributes: { [string]: Value }): string
	return Beta.project(text, dir, attributes)
end

local function loadManifest(
	root: string,
	isFile: (string) -> boolean,
	readFile: (string) -> string
): (Experience.Manifest?, string?)
	local manifestPath = `{root}/{Experience.FILE}`
	if not isFile(manifestPath) then
		return nil, `{Experience.FILE} is missing in {root}: run this from the portal's home`
	end
	return Experience.parse(readFile(manifestPath), root)
end

-- Builds every live target before publishing any, removes the temp directory on every exit path after creation,
-- logs `{output}={version}`, and appends those lines to env.GITHUB_OUTPUT only after every publish succeeds.
function Live.deploy(env: { [string]: string? }, deps: DeployDeps): number
	local okCfg, configured = pcall(Live.configFromEnv, env)
	if not okCfg then
		deps.log(tostring(configured))
		return 1
	end
	if configured == nil then
		deps.log(
			`::warning::live publish is not configured ({Live.API_KEY_VAR}, {Live.UNIVERSE_VAR}, {Live.PLACE_VAR}); skipped`
		)
		return 0
	end
	local root = trimSlash(deps.root)
	local manifest, manifestErr = loadManifest(root, deps.isFile, deps.readFile)
	if manifest == nil then
		deps.log(manifestErr or "live: failed to parse manifest")
		return 1
	end
	local mounts = Beta.mounts(manifest, function(project: string): string?
		local path = `{root}/{project}`
		return if deps.isFile(path) then deps.readFile(path) else nil
	end)
	local okPlan, planned = pcall(Live.plan, env, manifest, mounts)
	if not okPlan then
		deps.log(tostring(planned))
		return 1
	end
	local plan = planned :: Plan
	for _, line in plan.skipped do
		deps.log(line)
	end

	local tmp = deps.newTmp()
	local okRun, codeOrErr = pcall(function(): number
		local files: { string } = {}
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
			local projectCopy = `{tmp}/{target.build}.project.json`
			deps.writeFile(projectCopy, copy)
			local out = `{tmp}/{target.build}.rbxl`
			local okBuild, detail = deps.rojoBuild(projectCopy, out)
			if not okBuild then
				deps.log(`rojo build failed ({target.project}):\n{detail}`)
				return 1
			end
			table.insert(files, out)
		end

		local lines: { string } = {}
		for i, target in plan.targets do
			local placeCfg = table.clone(plan.config)
			placeCfg.placeId = target.placeId
			local okPub, result = pcall(deps.publish, placeCfg, deps.readFile(files[i]))
			if not okPub then
				deps.log(tostring(result))
				if #lines > 0 then
					deps.log(`published before the failure: {table.concat(lines, ", ")}`)
				end
				return 1
			end
			deps.log(`published the {target.name} place ({target.placeId}): version {result}`)
			table.insert(lines, `{target.output}={result}`)
		end
		for _, line in lines do
			deps.log(line)
		end
		local github = env.GITHUB_OUTPUT
		if github ~= nil and github ~= "" then
			local existing = if deps.isFile(github) then deps.readFile(github) else ""
			deps.writeFile(github, `{existing}{table.concat(lines, "\n")}\n`)
		end
		return 0
	end)
	pcall(deps.removeTmp, tmp)
	if not okRun then
		deps.log(tostring(codeOrErr))
		return 1
	end
	return codeOrErr
end

-- Runs live runtime scripts (`tests/runtime/live/*.luau` by default, never Beta-only `tests/runtime/games/`)
-- against a published live place version.
function Live.runtime(env: { [string]: string? }, args: { string }, deps: RuntimeDeps): number
	local argv: { string } = {}
	for i, a in args do
		if not (i == 1 and a == "--") then
			table.insert(argv, a)
		end
	end
	local place = "Games"
	if argv[1] == "--place" then
		if argv[2] == nil then
			deps.log(USAGE)
			return 2
		end
		place = argv[2]
		table.remove(argv, 1)
		table.remove(argv, 1)
	end
	local versionStr = argv[1]
	local version = if versionStr ~= nil and string.match(versionStr, "^[1-9]%d*$")
		then tonumber(versionStr)
		else nil
	if version == nil or version < 1 or version > Live.MAX_ID or version ~= math.floor(version) then
		deps.log(USAGE)
		return 2
	end
	local okCfg, configured = pcall(Live.configFromEnv, env)
	if not okCfg then
		deps.log(tostring(configured))
		return 1
	end
	if configured == nil then
		deps.log(
			`::warning::live runtime tests are not configured ({Live.API_KEY_VAR}, {Live.UNIVERSE_VAR}, {Live.PLACE_VAR}); skipped`
		)
		return 0
	end
	local root = trimSlash(deps.root)
	local manifest, manifestErr = loadManifest(root, deps.isFile, deps.readFile)
	if manifest == nil then
		deps.log(manifestErr or "live: failed to parse manifest")
		return 1
	end
	local known = false
	for _, p in manifest.places do
		if p.name == place then
			known = true
		end
	end
	if not known then
		deps.log(`runtime-test-live: {place} is not a place of {Experience.FILE}`)
		deps.log(USAGE)
		return 2
	end
	local mounts = Beta.mounts(manifest, function(project: string): string?
		local path = `{root}/{project}`
		return if deps.isFile(path) then deps.readFile(path) else nil
	end)
	local okPlan, planned = pcall(Live.plan, env, manifest, mounts)
	if not okPlan then
		deps.log(tostring(planned))
		return 1
	end
	local target = Live.target(planned :: Plan, place)
	if target == nil then
		deps.log(`::warning::live runtime tests of the {place} place are not configured; skipped`)
		return 0
	end

	local files: { string } = {}
	for i = 2, #argv do
		table.insert(files, argv[i])
	end
	if #files == 0 then
		local dir = `{root}/{Live.LIVE_RUNTIME_DIR}`
		if not deps.isDir(dir) then
			deps.log(`runtime-test-live: missing live runtime script folder: {Live.LIVE_RUNTIME_DIR}`)
			return 1
		end
		for _, name in deps.readDir(dir) do
			if string.match(name, "%.luau$") and deps.isFile(`{dir}/{name}`) then
				table.insert(files, `{Live.LIVE_RUNTIME_DIR}/{name}`)
			end
		end
		table.sort(files)
		if #files == 0 then
			deps.log(`runtime-test-live: no live runtime scripts found in {Live.LIVE_RUNTIME_DIR}`)
			return 1
		end
	end

	local scripts: { OpenCloud.Script } = {}
	for _, file in files do
		local path = if string.sub(file, 1, 1) == "/" then file else `{root}/{file}`
		if not deps.isFile(path) then
			deps.log(`runtime-test-live: script file not found: {file}`)
			return 1
		end
		table.insert(scripts, { name = file, source = deps.readFile(path) })
	end
	local placeCfg = table.clone((planned :: Plan).config)
	placeCfg.placeId = target.placeId
	local suite = deps.runSuite(placeCfg, version, scripts)
	for _, line in suite.lines do
		deps.log(line)
	end
	deps.log(`{suite.passed} passed, {suite.failed} failed, {#scripts} runtime scripts`)
	return if suite.failed == 0 then 0 else 1
end

return Live
