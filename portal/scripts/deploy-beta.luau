--!strict
-- Builds the experience's places with Rojo and publishes them to the Beta experience (c0064, c0210: the plan is
-- scripts/lib/beta, the places are experience.json, read from the current folder). Configured by the environment
-- (ROBLOX_API_KEY, ROBLOX_BETA_UNIVERSE_ID, ROBLOX_BETA_PLACE_ID for the start place, and each place's variable in the
-- manifest); when it isn't configured it says so and succeeds, so a fork or a fresh clone isn't red. A place whose
-- variable is unset is not published. Every place is built before any is published; the shared game place (f0550) is
-- published first, then the start place. Prints `<output>=N` for each place (`version` is the shared game place's,
-- `lobby_version` the start place's), and under GitHub Actions appends them to $GITHUB_OUTPUT, only once every publish
-- succeeded.
local Beta = require("@portal_scripts/lib/beta")
local Experience = require("@portal_scripts/lib/experience")
local OpenCloud = require("@portal_scripts/lib/opencloud")
local fs = require("@lune/fs")
local process = require("@lune/process")

local function znPath(): string
	local src = string.gsub(tostring((debug.info(1, "s"))), "^@", "")
	local dir = string.match(src, "^(.*)/[^/]+$")
	if dir and dir ~= "" then
		local candidate = `{dir}/../../zn`
		if fs.isFile(candidate) then
			return candidate
		end
	end
	return "../zn"
end

local zn = znPath()

local function mustMktemp(): string
	local r = process.exec(zn, { "tmp", "new", "deploy-beta" })
	if not r.ok then
		error(`zn tmp new deploy-beta failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return (string.gsub(r.stdout, "%s+$", ""))
end

local function removeTmp(dir: string)
	pcall(process.exec, zn, { "tmp", "rm", dir })
end

local okCfg, configured = pcall(OpenCloud.configFromEnv, process.env)
if not okCfg then
	print(tostring(configured))
	process.exit(1)
end
if configured == nil then
	print(
		"::warning::beta publish is not configured (ROBLOX_API_KEY, ROBLOX_BETA_UNIVERSE_ID, ROBLOX_BETA_PLACE_ID); skipped"
	)
	process.exit(0)
end
local root = process.cwd
if #root > 1 and string.sub(root, -1) == "/" then
	root = string.sub(root, 1, -2)
end
local manifestPath = `{root}/{Experience.FILE}`
if not fs.isFile(manifestPath) then
	print(`{Experience.FILE} is missing in {root}: run this from the portal's home`)
	process.exit(1)
end
local manifest, manifestErr = Experience.parse(fs.readFile(manifestPath), root)
if manifest == nil then
	print(manifestErr)
	process.exit(1)
end
local function readProject(project: string): string?
	local path = `{root}/{project}`
	return if fs.isFile(path) then fs.readFile(path) else nil
end
local mounts = Beta.mounts(manifest :: Experience.Manifest, readProject)
local okPlan, planned = pcall(Beta.plan, process.env, manifest :: Experience.Manifest, mounts)
if not okPlan then
	print(tostring(planned))
	process.exit(1)
end
local plan = planned :: Beta.Plan
local cfg = configured :: OpenCloud.Config
for _, line in plan.skipped do
	print(line)
end

-- built outside the checkout: rojo writes through a symlink at its output path (R0210 review 006 F1), and the
-- project copies must not be left in the checkout. The folder is removed before every exit after it is made and at
-- the end (c0194 F5).
local tmp = mustMktemp()
local files: { string } = {}
for _, target in plan.targets do
	local source = `{root}/{target.project}`
	if not fs.isFile(source) then
		print(`rojo build failed ({target.project}): the project file is missing`)
		removeTmp(tmp)
		process.exit(1)
	end
	-- a project's "$path"s are relative to the project file's own folder (c0120 F8; c0210: CI runs this from portal/, and the projects are in every home)
	local dir = string.match(source, "^(.*)/[^/]+$") or root
	local okCopy, copy = pcall(Beta.project, fs.readFile(source), dir, target.attributes)
	if not okCopy then
		print(`rojo build failed ({target.project}): {copy}`)
		removeTmp(tmp)
		process.exit(1)
	end
	local projectCopy = `{tmp}/{target.build}.project.json`
	fs.writeFile(projectCopy, copy)
	local out = `{tmp}/{target.build}.rbxl`
	local built = process.exec("rojo", { "build", projectCopy, "-o", out })
	if not built.ok then
		print(`rojo build failed ({target.project}):\n{built.stderr}{built.stdout}`)
		removeTmp(tmp)
		process.exit(1)
	end
	table.insert(files, out)
end

local lines: { string } = {}
for i, target in plan.targets do
	local placeCfg = table.clone(cfg)
	placeCfg.placeId = target.placeId
	local ok, result = pcall(OpenCloud.publish, placeCfg, fs.readFile(files[i]))
	if not ok then
		print(tostring(result))
		if #lines > 0 then
			print(`published before the failure: {table.concat(lines, ", ")}`)
		end
		removeTmp(tmp)
		process.exit(1)
	end
	print(`published the {target.name} place ({target.placeId}): version {result}`)
	table.insert(lines, `{target.output}={result}`)
end
for _, line in lines do
	print(line)
end
local github = process.env.GITHUB_OUTPUT
if github and github ~= "" then
	local existing = if fs.isFile(github) then fs.readFile(github) else ""
	fs.writeFile(github, `{existing}{table.concat(lines, "\n")}\n`)
end
removeTmp(tmp)
