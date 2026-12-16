--!strict
-- Pure helpers and macOS process adapter for dispatching tests/run through znlive's pre-jailed test worker pool (f0616).
-- Lives under z-nile/tests/lib/ with zero Engine Luau imports so partial runner copies stay self-contained.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")

local testpool = {}

export type StatusInfo = {
	ran: boolean,
	exitCode: number,
	workerId: string?,
	workerPid: number?,
	sandboxReused: boolean?,
	scratchMode: string?,
	scratchRemoved: boolean?,
}

export type ExecOpts = {
	bin: string,
	checkoutRoot: string,
	home: string,
	cwd: string,
	toolPin: string,
	cpuLimit: number,
	ceilings: { string },
	realGitDirs: { string }?,
	scratchDir: string?,
	statusDir: string?,
	command: { string },
	env: { [string]: string }?,
}

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local function stripSlash(p: string): string
	if p == "/" then
		return p
	end
	return (string.gsub(p, "/+$", ""))
end

local function normalizePath(path: string): string
	local out: { string } = {}
	for seg in string.gmatch(path, "[^/]+") do
		if seg == ".." and #out > 0 and out[#out] ~= ".." then
			table.remove(out)
		elseif seg ~= "." then
			table.insert(out, seg)
		end
	end
	return (if string.sub(path, 1, 1) == "/" then "/" else "") .. table.concat(out, "/")
end

-- Pure 64-bit-ish two-lane FNV-1a hex digest (16 bytes / 32 hex chars) so toolPin needs zero subprocesses.
local function hashHex(input: string): string
	local h1 = 0x811c9dc5
	local h2 = 0x9e3779b1
	local h3 = 0x517cc1b7
	local h4 = 0x27220a95
	for i = 1, #input do
		local b = string.byte(input, i)
		h1 = bit32.band(bit32.bxor(h1, b) * 16777619, 0xffffffff)
		h2 = bit32.band(bit32.bxor(h2, b + (i % 251)) * 2246822519, 0xffffffff)
		h3 = bit32.band(bit32.bxor(h3, bit32.lrotate(b, i % 7)) * 3266489917, 0xffffffff)
		h4 = bit32.band(bit32.bxor(h4, bit32.bxor(b, 0xa5)) * 668265263, 0xffffffff)
	end
	return string.format("%08x%08x%08x%08x", h1, h2, h3, h4)
end

local function readOptional(path: string): string
	local ok, text = pcall(fs.readFile, path)
	return if ok and type(text) == "string" then text else ""
end

local function resolveMainCheckout(root: string): string?
	local cur = stripSlash(normalizePath(root))
	for _ = 1, 64 do
		if cur == "" then
			return nil
		end
		local dotGit = `{cur}/.git`
		if fs.isDir(dotGit) then
			return cur
		elseif fs.isFile(dotGit) then
			local text = trim(readOptional(dotGit))
			local gd = string.match(text, "^gitdir:%s*(.-)%s*$")
			if gd == nil or gd == "" then
				return nil
			end
			if string.sub(gd, 1, 1) ~= "/" then
				gd = `{cur}/{gd}`
			end
			gd = stripSlash(normalizePath(gd))
			local cd = trim(readOptional(`{gd}/commondir`))
			if cd == "" then
				return nil
			end
			if string.sub(cd, 1, 1) ~= "/" then
				cd = `{gd}/{cd}`
			end
			local common = stripSlash(normalizePath(cd))
			local main = string.match(common, "^(.*)/[^/]+$")
			return if main and main ~= "" then main else nil
		end
		local up = string.match(cur, "^(.*)/[^/]+$")
		if up == nil or up == "" or up == cur then
			return nil
		end
		cur = up
	end
	return nil
end

local function underCache(path: string): boolean
	return string.find(path, "/.cache/", 1, true) ~= nil or string.sub(path, -7) == "/.cache"
end

-- Resolves a pool-capable znlive binary on macOS, or returns nil when pooling is disabled, guarded, or unavailable.
function testpool.findBinary(root: string, env: { [string]: string }, alreadyGuarded: boolean): string?
	if process.os ~= "macos" or alreadyGuarded then
		return nil
	end
	if env.ZN_TEST_POOL == "off" then
		return nil
	end
	if env.ZN_LIVE == "off" and env.ZN_TEST_POOL ~= "on" then
		return nil
	end
	if underCache(root) and (env.ZN_LIVE_DIR == nil or env.ZN_LIVE_DIR == "") then
		return nil
	end
	local explicit = env.ZN_LIVE_BIN
	if explicit ~= nil and explicit ~= "" then
		if fs.isFile(explicit) and process.exec("test", { "-x", explicit }).ok then
			return explicit
		end
		return nil
	end
	local main: string? = nil
	if env.ZN_LIVE_ROOT ~= nil and env.ZN_LIVE_ROOT ~= "" then
		main = stripSlash(normalizePath(env.ZN_LIVE_ROOT))
	else
		main = resolveMainCheckout(root)
	end
	if main == nil or main == "" then
		return nil
	end
	local m = main :: string
	if not fs.isDir(`{m}/z-nile/go/internal/testpool`) then
		return nil
	end
	local bin = `{m}/.cache/bin/znlive`
	if fs.isFile(`{m}/z-nile/lib/gobuild.sh`) and fs.isFile(`{m}/z-nile/go/go.mod`) then
		local needBuild = not fs.isFile(bin)
			or not process.exec("test", { "-x", bin }).ok
			or not fs.isFile(`{bin}.id`)
		if not needBuild then
			local newer = process.exec("find", {
				`{m}/z-nile/go`,
				"(",
				"-name",
				"*.go",
				"-o",
				"-name",
				"go.mod",
				")",
				"!",
				"-name",
				"*_test.go",
				"-newer",
				`{bin}.id`,
				"-print",
				"-quit",
			})
			if newer.ok and trim(newer.stdout) ~= "" then
				needBuild = true
			end
		end
		if needBuild then
			pcall(process.exec, "bash", { `{m}/z-nile/lib/gobuild.sh`, m, bin, "--auto" })
		end
	end
	if fs.isFile(bin) and process.exec("test", { "-x", bin }).ok then
		return bin
	end
	return nil
end

-- Computes a deterministic tool-pin string over build id, lune version, rokit.toml, and scratch base.
function testpool.toolPin(checkoutRoot: string, bin: string, luneVersion: string, scratchBase: string): string
	local buildId = trim(readOptional(`{bin}.id`))
	if buildId == "" then
		buildId = bin
	end
	local rokit = readOptional(`{stripSlash(checkoutRoot)}/rokit.toml`)
	return hashHex(table.concat({ "spec", buildId, luneVersion, rokit, scratchBase }, "\0"))
end

-- Pure parser for the atomic JSON file written by znlive pool-exec --status-file.
function testpool.parseStatusFile(text: string): StatusInfo?
	if text == "" then
		return nil
	end
	local ok, decoded = pcall(serde.decode, "json" :: "json", text)
	if not ok or type(decoded) ~= "table" then
		return nil
	end
	local v = decoded :: { [string]: any }
	if v.ran ~= true or type(v.exit_code) ~= "number" then
		return nil
	end
	return {
		ran = true,
		exitCode = v.exit_code,
		workerId = if type(v.worker_id) == "string" then v.worker_id else nil,
		workerPid = if type(v.worker_pid) == "number" then v.worker_pid else nil,
		sandboxReused = if type(v.sandbox_reused) == "boolean" then v.sandbox_reused else nil,
		scratchMode = if type(v.scratch_mode) == "string" then v.scratch_mode else nil,
		scratchRemoved = if type(v.scratch_removed) == "boolean" then v.scratch_removed else nil,
	}
end

-- Pure argv builder for znlive pool-exec --kind spec.
function testpool.buildArgs(opts: ExecOpts, statusFile: string): { string }
	local argv: { string } = {
		"pool-exec",
		"--kind",
		"spec",
		"--checkout",
		opts.checkoutRoot,
		"--home",
		opts.home,
		"--cwd",
		opts.cwd,
		"--tool-pin",
		opts.toolPin,
		"--cpu",
		tostring(opts.cpuLimit),
		"--status-file",
		statusFile,
	}
	if opts.scratchDir ~= nil and opts.scratchDir ~= "" then
		table.insert(argv, "--scratch-dir")
		table.insert(argv, opts.scratchDir)
	end
	for _, c in opts.ceilings do
		if c ~= "" then
			table.insert(argv, "--ceiling")
			table.insert(argv, c)
		end
	end
	if opts.realGitDirs ~= nil then
		for _, rg in opts.realGitDirs do
			if rg ~= "" then
				table.insert(argv, "--real-git")
				table.insert(argv, rg)
			end
		end
	end
	table.insert(argv, "--")
	for _, a in opts.command do
		table.insert(argv, a)
	end
	return argv
end

-- Queries znlive pool-status --autostart and returns true only when can_sandbox is explicitly true.
function testpool.canSandbox(bin: string, env: { [string]: string }?): boolean
	local ok, r =
		pcall(process.exec, bin, { "pool-status", "--autostart" }, if env then { env = env } else nil)
	if not ok or not r.ok then
		return false
	end
	local decOk, decoded = pcall(serde.decode, "json" :: "json", r.stdout)
	if not decOk or type(decoded) ~= "table" then
		return false
	end
	local v = decoded :: { [string]: any }
	return v.ok == true and v.can_sandbox == true
end

local statusSeq = 0

-- Dispatches one spec run through znlive pool-exec, returning ("ran", exitCode) or ("fallback", code).
function testpool.exec(opts: ExecOpts): (string, number)
	statusSeq += 1
	local baseDir = opts.statusDir
	if baseDir == nil or baseDir == "" then
		baseDir = if opts.env
				and opts.env.TMPDIR
				and opts.env.TMPDIR ~= ""
			then opts.env.TMPDIR
			else (process.env.TMPDIR or "/tmp")
	end
	local dir = stripSlash(baseDir :: string)
	local stamp = tostring(os.time())
		.. "-"
		.. tostring(statusSeq)
		.. "-"
		.. tostring(math.random(100000, 999999))
	local statusFile = `{dir}/znlive-pool-sf-{stamp}.json`
	pcall(fs.removeFile, statusFile)

	local argv = testpool.buildArgs(opts, statusFile)
	local execOpts: any = {
		cwd = opts.cwd,
		stdio = "forward",
	}
	if opts.env ~= nil then
		execOpts.env = opts.env
	end
	local ok, r = pcall(process.exec, opts.bin, argv, execOpts)
	if not ok then
		pcall(fs.removeFile, statusFile)
		return "fallback", 3
	end
	local sfText = if fs.isFile(statusFile) then readOptional(statusFile) else ""
	pcall(fs.removeFile, statusFile)

	local parsed = testpool.parseStatusFile(sfText)
	if parsed ~= nil and parsed.ran then
		return "ran", parsed.exitCode
	end
	if r.code == 2 or r.code == 3 then
		return "fallback", r.code
	end
	return "ran", r.code
end

return testpool
