--!strict
-- c0650 AC4, run by check.sh only (never by a suite: it builds a repository and runs a spec suite in it): the narrowed
-- specs pass on f0568's namespaced layout. Usage: `lune run <this> -- <checkout top>`.
-- When the checkout already maps Pickman in its game project (f0568 has landed), the specs run in place. Otherwise the
-- script clones the checkout into its own fixture under <top>/.cache/c0650-namespaced-*, at the checkout's HEAD with
-- its uncommitted changes laid over it, applies f0568's two experiment patches there (experiments/
-- z-nile-shared-place.patch and experiments/prototype.patch, found with `zn find f0568`), commits them as
-- c0650@example.invalid, runs the specs in the fixture's pickman home, and removes the fixture. Nothing it runs writes
-- outside the fixture: git runs with `-C <fixture>` (the clone and the reads of the checkout aside), and the fixture's
-- path is checked before every removal. A patch that no longer applies fails the check: the narrowing can then not be
-- shown against f0568's layout, and f0568's prototype needs refreshing first.
local fs = require("@lune/fs")
local process = require("@lune/process")

-- from pickman's home: the 29 narrowed specs, the narrowed place spec, the two specs that guard f0024's and f0026's
-- cases, the fake engine's own place specs, and this ticket's helper spec (added below, from where this script is)
local SPECS = {
	"tests/acceptance/c0128/golden.spec.luau",
	"tests/acceptance/c0128/guards.spec.luau",
	"tests/acceptance/c0128/titles.spec.luau",
	"tests/acceptance/c0129/submits.spec.luau",
	"tests/acceptance/c0164/walls.spec.luau",
	"tests/acceptance/c0200/adapters.spec.luau",
	"tests/acceptance/c0200/narrowed.spec.luau",
	"tests/acceptance/c0200/place.spec.luau",
	"tests/acceptance/c0202/arrival.spec.luau",
	"tests/acceptance/c0202/clients.spec.luau",
	"tests/acceptance/c0202/lobby.spec.luau",
	"tests/acceptance/c0202/offer.spec.luau",
	"tests/acceptance/c0202/place.spec.luau",
	"tests/acceptance/c0202/records.spec.luau",
	"tests/acceptance/c0202/status.spec.luau",
	"tests/acceptance/c0380/narrowed.spec.luau",
	"tests/acceptance/d0124/adapters.spec.luau",
	"tests/acceptance/f0024/adapter.spec.luau",
	"tests/acceptance/f0025/sessions.spec.luau",
	"tests/acceptance/f0026/adapters.spec.luau",
	"tests/acceptance/f0061/lobby-place.spec.luau",
	"tests/acceptance/f0065/client.spec.luau",
	"tests/acceptance/f0065/place.spec.luau",
	"tests/acceptance/f0065/returns.spec.luau",
	"tests/acceptance/f0065/run.spec.luau",
	"tests/acceptance/f0065/sessions.spec.luau",
	"tests/acceptance/f0126/views.spec.luau",
	"tests/acceptance/f0145/clients.spec.luau",
	"tests/acceptance/f0145/place.spec.luau",
	"tests/acceptance/f0145/runs.spec.luau",
	"tests/acceptance/f0148/adapters.spec.luau",
	"tests/place/main-walls.spec.luau",
	"tests/place/fakeengine-paths.spec.luau",
	"tests/place/fakeengine-attributes.spec.luau",
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function run(program: string, args: { string }, cwd: string?): string
	local r = process.exec(program, args, { cwd = cwd })
	if not r.ok then
		error(`{program} {table.concat(args, " ")} failed: {r.stderr}`, 0)
	end
	return r.stdout
end

local function lines(text: string): { string }
	local out: { string } = {}
	for line in string.gmatch(text, "[^\n]+") do
		table.insert(out, line)
	end
	return out
end

local function dirname(path: string): string
	return string.match(path, "^(.*)/[^/]*$") or "."
end

local args = table.clone(process.args)
if args[1] == "--" then
	table.remove(args, 1)
end
local given = assert(args[1], "usage: lune run namespaced.luau -- <checkout top>")
local TOP = trim(run("git", { "-C", given, "rev-parse", "--show-toplevel" }))
assert(
	trim(run("pwd", { "-P" }, given)) == trim(run("pwd", { "-P" }, TOP)),
	`{given} is not a checkout's top`
)

-- this ticket's own spec, at the same place relative to the top in the checkout and in the fixture
local here = trim(run("pwd", { "-P" }, dirname(debug.info(1, "s"))))
local topReal = trim(run("pwd", { "-P" }, TOP))
assert(string.sub(here, 1, #topReal + 1) == topReal .. "/", `{here} is not inside {topReal}`)
local ownSpec = string.sub(here, #topReal + 2) .. "/helpers.spec.luau"

local function specsFrom(top: string): { string }
	local out = table.clone(SPECS)
	table.insert(out, `{top}/{ownSpec}`)
	return out
end

local function runSpecs(top: string): number
	local home = `{top}/pickman`
	local env: { [string]: string } = {}
	for name, value in process.env do
		if value ~= nil then
			env[name] = value
		end
	end
	env.ZN_SPEC_CACHE = "off"
	local r = process.exec("lune", { "run", "tests/run", "--", table.unpack(specsFrom(top)) }, {
		cwd = home,
		env = env,
		stdio = "inherit",
	})
	return r.code
end

local project = fs.readFile(`{TOP}/pickman/default.project.json`)
if string.find(project, '"Pickman"%s*:') then
	print("c0650: the checkout maps Pickman already (f0568 has landed): the specs run in place")
	process.exit(runSpecs(TOP))
end

local f568 = trim(run(`{TOP}/zn`, { "find", "f0568" }, TOP))
local patches = {
	`{TOP}/{f568}/experiments/z-nile-shared-place.patch`,
	`{TOP}/{f568}/experiments/prototype.patch`,
}
for _, p in patches do
	assert(fs.isFile(p), `no {p}`)
end

local cache = `{TOP}/.cache`
fs.writeDir(cache)
local fixture = `{cache}/c0650-namespaced-{os.time()}-{math.random(1, 1e9)}`
assert(not fs.isDir(fixture), `{fixture} exists`)
local function remove()
	local prefix = `{cache}/c0650-namespaced-`
	if string.sub(fixture, 1, #prefix) == prefix and fs.isDir(fixture) then
		fs.removeDir(fixture)
	end
end

local ok, result = pcall(function(): number
	fs.writeDir(fixture)
	local repo = `{fixture}/repo`
	run("git", { "clone", "-q", "--shared", TOP, repo }, fixture)
	local head = trim(run("git", { "-C", TOP, "rev-parse", "HEAD" }))
	run("git", { "-C", repo, "checkout", "-q", "--detach", head })
	-- the checkout's uncommitted state: changed and untracked files copied over, deleted ones removed
	local changed = lines(run("git", { "-C", TOP, "diff", "--no-renames", "--name-only", "HEAD" }))
	for _, path in lines(run("git", { "-C", TOP, "ls-files", "--others", "--exclude-standard" })) do
		table.insert(changed, path)
	end
	for _, path in changed do
		local from, to = `{TOP}/{path}`, `{repo}/{path}`
		if fs.isFile(from) then
			fs.writeDir(dirname(to))
			fs.writeFile(to, fs.readFile(from))
		elseif fs.isFile(to) then
			fs.removeFile(to)
		end
	end
	for _, p in patches do
		run("git", { "-C", repo, "apply", p })
	end
	run("git", { "-C", repo, "add", "-A" })
	run("git", {
		"-C",
		repo,
		"-c",
		"user.email=c0650@example.invalid",
		"-c",
		"user.name=c0650",
		"commit",
		"-q",
		"--no-verify",
		"-m",
		"c0650: f0568's namespaced layout",
	})
	return runSpecs(repo)
end)
remove()
if not ok then
	error(result, 0)
end
process.exit(result :: number)
