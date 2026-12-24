--!strict
-- c0194: nothing the tooling runs makes a temporary tree outside .cache/.tmp. par.sh keeps its buffers in TMPDIR's
-- tree; the only lines that name mktemp or a system temp folder in the tooling are the reviewed ones; an agent
-- session gets TMPDIR and the mktemp shim from its SessionStart hook; `./zn tmp` reaches the command line.
-- Reworked onto Go (c0524): requires only @lune/* and @tests/lib/* (zero @znile/lib or replace-file.pl).
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local here = trim(process.exec("pwd", { "-P" }).stdout)
local root = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local base = `{here}/.cache/c0194-callers`
local ZN = `{root}/zn`

local function has(text: string, part: string): boolean
	return string.find(text, part, 1, true) ~= nil
end

local function must(r: Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return trim(r.stdout)
end

local function read(rel: string): string
	return fs.readFile(`{root}/{rel}`)
end

-- a stand-in project holding the hook, the shim folder, the dispatcher wrappers (c0117), and a `zn` shim
-- delegating to the checkout's prebuilt Go `zn` (zero Luau/Perl engine files).
local function project(name: string, znScript: string?): string
	local dir = `{base}/{name}`
	process.exec("rm", { "-rf", dir })
	for _, d in { "z-nile/shim", "z-nile/bin", "scripts/hooks", ".cache" } do
		fs.writeDir(`{dir}/{d}`)
	end
	for _, rel in { "z-nile/shim/mktemp", "scripts/hooks/session-tmp.sh" } do
		fs.writeFile(`{dir}/{rel}`, read(rel))
		process.exec("chmod", { "+x", `{dir}/{rel}` })
	end
	if znScript then
		fs.writeFile(`{dir}/zn`, znScript)
	else
		fs.writeFile(`{dir}/zn`, `#!/bin/sh\nexec "{ZN}" "$@"\n`)
	end
	process.exec("chmod", { "+x", `{dir}/zn` })
	-- the dispatcher's wrappers (c0117) sit in z-nile/bin as they do in the real checkout: the hook must not shadow them
	for _, wrapper in fs.readDir(`{root}/z-nile/bin`) do
		fs.writeFile(`{dir}/z-nile/bin/{wrapper}`, read(`z-nile/bin/{wrapper}`))
		process.exec("chmod", { "+x", `{dir}/z-nile/bin/{wrapper}` })
	end
	return dir
end

-- Every line in the tooling that names mktemp, os.tmpname, :-/tmp or "/tmp": allowed when it contains one of its
-- file's reviewed fragments (fragments, not whole lines, so harmless edits around them do not break this spec).
local ALLOWED: { [string]: { [string]: string } } = {
	["z-nile/lib/tmp.sh"] = {
		['mktemp -d "$root/$kind.XXXXXX"'] = "the gate's maker: a fresh name inside the checked folder",
	},
	["z-nile/setup.sh"] = {
		[".cache/.tmp/rokit.XXXXXX"] = "a template under .cache/.tmp: setup runs before Go/zn exists",
	},
	["z-nile/lib/fence.sh"] = {
		[".noindex.XXXXXX"] = "a file beside the marker, renamed in; not a tree",
		[".sentinel.XXXXXX"] = "a file beside the sentinel, renamed in; not a tree",
		["pickman-pool-sf.XXXXXX"] = "f0616: a single status file for the pool call, removed immediately",
	},
	["z-nile/lib/gobuild.sh"] = {
		['mktemp "$out.XXXXXX"'] = "atomic temp file beside output binary, renamed in",
		['mktemp "$out.id.XXXXXX"'] = "atomic build-id file beside output binary, renamed in",
	},
	["z-nile/lib/goenv.sh"] = {
		['mktemp "$shared/.zn-probe.XXXXXX"'] = "writability probe file in shared cache dir, removed immediately",
	},
	["z-nile/lib/znbuild.sh"] = {
		['mktemp -d "${TMPDIR:-/tmp}/znbuild-ref.XXXXXX"'] = "c0524: standalone build script; honours TMPDIR (.cache/.tmp in sessions and gates)",
		['mktemp "$out.XXXXXX"'] = "atomic temp file beside output binary, renamed in",
	},
	["z-nile/check.sh"] = {
		['zn_sweep_tmpdir "${TMPDIR:-/tmp}"'] = "c0610 AC6: EXIT-trap sweep of leaked entries in TMPDIR",
		['mktemp "${TMPDIR:-/tmp}/gate-report.XXXXXX"'] = "single report file removed in EXIT trap",
		['mktemp "${TMPDIR:-/tmp}/zn-goaffected.XXXXXX"'] = "single stderr temp file removed immediately",
		['mktemp -d "${TMPDIR:-/tmp}/zn-sourcemap.XXXXXX"'] = "temporary sourcemap dir removed immediately",
		['mktemp -d "${TMPDIR:-/tmp}/zn-plan.XXXXXX"'] = "c0764: temporary plan build/cache dir for d0724 check.sh --plan, removed in EXIT trap",
	},
}

local function allowedLine(path: string, code: string): boolean
	local fragments: { [string]: string } = ALLOWED[path] or {}
	for fragment in fragments do
		if has(code, fragment) then
			return true
		end
	end
	return false
end

local function scan(): { string }
	local out: { string } = {}
	local function walk(dir: string)
		for _, name in fs.readDir(`{root}/{dir}`) do
			local path = `{dir}/{name}`
			if
				name == ".cache"
				or name == ".tracker"
				or name == ".trackers"
				or name == "skills"
				or path == "z-nile/tests"
				or path == "z-nile/bin"
				or path == "z-nile/shim"
				or path == "z-nile/go"
			then
				continue
			elseif fs.isDir(`{root}/{path}`) then
				walk(path)
			elseif
				string.match(name, "%.luau$")
				or string.match(name, "%.sh$")
				or string.match(name, "%.pl$")
			then
				for line in string.gmatch(fs.readFile(`{root}/{path}`), "[^\n]+") do
					local code = trim(line)
					local comment = string.sub(code, 1, 2) == "--" or string.sub(code, 1, 1) == "#"
					if
						not comment
						and (has(code, "mktemp") or has(code, "os.tmpname") or has(code, ":-/tmp") or has(
							code,
							'"/tmp"'
						))
						and not allowedLine(path, code)
					then
						table.insert(out, `{path}: {code}`)
					end
				end
			end
		end
	end
	-- c0210 override: the deploy scripts moved to portal/scripts
	for _, d in { "z-nile", "scripts", "pickman/scripts", "portal/scripts" } do
		walk(d)
	end
	-- remap.go must route through internal/tmp, never fall back to /tmp directly
	local remapPath = `{root}/z-nile/go/internal/cmd/remap/remap.go`
	if fs.isFile(remapPath) then
		for line in string.gmatch(fs.readFile(remapPath), "[^\n]+") do
			local code = trim(line)
			if string.sub(code, 1, 2) ~= "//" and (has(code, '"/tmp"') or has(code, "os.MkdirTemp")) then
				table.insert(out, `z-nile/go/internal/cmd/remap/remap.go: {code}`)
			end
		end
	end
	table.sort(out)
	return out
end

return t.spec("c0194 callers of the temporary trees", function(it)
	it("par.sh keeps its buffers in the tree under TMPDIR's .cache/.tmp, and removes them", function()
		process.exec("rm", { "-rf", base })
		local run = `{base}/co/.cache/.tmp/pickman-run.X`
		fs.writeDir(run)
		local r = process.exec("/bin/bash", {
			"-c",
			'set -euo pipefail\nsource z-nile/lib/par.sh\npar_start one true\necho "DIR=$PAR_DIR"\npar_wait >/dev/null',
		}, { cwd = root, env = { TMPDIR = run } })
		t.expect(r.ok).toBe(true)
		local dir = string.match(r.stdout, "DIR=([^\n]+)") or ""
		t.expect((string.find(dir, `{run}/par.`, 1, true))).toBe(1)
		t.expect(fs.isDir(dir)).toBe(false)
	end)

	it("no tooling line makes a temporary tree outside internal/tmp but the reviewed ones", function()
		t.expect(table.concat(scan(), "\n")).toBe("")
	end)

	it("the gate sweeps stale trees at its start and builds in trees from the one maker", function()
		local gate = read("z-nile/check.sh")
		t.expect(has(gate, 'pickman_tmp_sweep "$(pwd -P)"')).toBe(true)
		t.expect(has(gate, "pickman_tmp_new check-build")).toBe(true)
		t.expect(has(gate, "pickman_tmp_new globaltypes")).toBe(true)
		t.expect(has(gate, "source z-nile/lib/tmp.sh")).toBe(true)
	end)

	it("the SessionStart hook is registered, and gives a session TMPDIR and the shim on PATH", function()
		local settings = serde.decode("json", read(".claude/settings.json")) :: any
		local command = settings.hooks.SessionStart[1].hooks[1].command :: string
		t.expect(has(command, "scripts/hooks/session-tmp.sh")).toBe(true)
		local proj = project("hook")
		local envFile = `{base}/hook-env`
		fs.writeFile(envFile, "")
		local r = process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, {
			env = {
				CLAUDE_PROJECT_DIR = proj,
				CLAUDE_ENV_FILE = envFile,
				PATH = process.env.PATH or "",
				HOME = process.env.HOME or "",
			},
		})
		t.expect(r.ok).toBe(true)
		t.expect(r.stdout).toBe("")
		local lines = fs.readFile(envFile)
		t.expect(has(lines, `export TMPDIR={proj}/.cache/.tmp\n`)).toBe(true)
		t.expect(has(lines, `{proj}/z-nile/shim`)).toBe(true)
		t.expect(has(lines, `{proj}/z-nile/bin`)).toBe(false)
		local made = trim(
			process.exec(
				"sh",
				{ "-c", `. {envFile}; mktemp -d` },
				{ env = { PATH = process.env.PATH or "" } }
			).stdout
		)
		t.expect((string.find(made, `{proj}/.cache/.tmp/tmp.`, 1, true))).toBe(1)
		t.expect(fs.isDir(made)).toBe(true)
	end)

	it(
		"the folder the hook adds to PATH holds exactly the mktemp wrapper, so git, gh and ./zn still run (R0070 code review 001 F1)",
		function()
			local listed = fs.readDir(`{root}/z-nile/shim`)
			table.sort(listed)
			t.expect(table.concat(listed, ",")).toBe("mktemp")
			local proj = project("hookpath")
			local envFile = `{base}/hookpath-env`
			fs.writeFile(envFile, "")
			local env = {
				CLAUDE_PROJECT_DIR = proj,
				CLAUDE_ENV_FILE = envFile,
				PATH = process.env.PATH or "",
				HOME = process.env.HOME or "",
			}
			t.expect(process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, { env = env }).ok)
				.toBe(true)
			for _, start in { process.env.PATH or "", `{proj}/z-nile/bin:{process.env.PATH or ""}` } do
				local out = must(
					process.exec("sh", {
						"-c",
						`. {envFile}; echo "$PATH"; command -v git; command -v mktemp; if [ -z "$DISPATCHED" ]; then git --version >/dev/null; fi; echo gitok`,
					}, {
						env = {
							PATH = start,
							HOME = process.env.HOME or "",
							DISPATCHED = if start ~= (process.env.PATH or "") then "1" else "",
						},
					}),
					"source the env file"
				)
				local lines: { string } = string.split(out, "\n")
				for _, entry in string.split(lines[1] :: string, ":") do
					if
						string.sub(entry, 1, #proj + 1) == proj .. "/"
						and not has(":" .. start .. ":", ":" .. entry .. ":")
					then
						local names = fs.readDir(entry)
						table.sort(names)
						t.expect(`{entry}: {table.concat(names, ",")}`).toBe(`{entry}: mktemp`)
					end
				end
				t.expect(has(lines[2] :: string, "/z-nile/shim/")).toBe(false)
				t.expect(lines[3]).toBe(`{proj}/z-nile/shim/mktemp`)
				t.expect(lines[4]).toBe("gitok")
				if start ~= (process.env.PATH or "") then
					t.expect(lines[2]).toBe(`{proj}/z-nile/bin/git`)
				else
					t.expect(has(lines[2] :: string, `{proj}/z-nile/bin`)).toBe(false)
				end
			end
		end
	)

	it(
		"the hook is quiet and leaves TMPDIR alone when it cannot make the folder, and does nothing outside a session",
		function()
			local proj = project("hookfail")
			local stand = `{base}/hookfail-target`
			fs.writeDir(stand)
			must(process.exec("rm", { "-rf", `{proj}/.cache` }), "rm")
			must(process.exec("ln", { "-s", stand, `{proj}/.cache` }), "ln")
			local envFile = `{base}/hookfail-env`
			fs.writeFile(envFile, "")
			local env = {
				CLAUDE_PROJECT_DIR = proj,
				CLAUDE_ENV_FILE = envFile,
				PATH = process.env.PATH or "",
				HOME = process.env.HOME or "",
			}
			local r = process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, { env = env })
			t.expect(r.ok).toBe(true)
			t.expect(fs.readFile(envFile)).toBe("")
			t.expect(has(r.stderr, "TMPDIR left as it was")).toBe(true)
			t.expect(#fs.readDir(stand)).toBe(0)
			env.CLAUDE_ENV_FILE = nil :: any
			local none = process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, { env = env })
			t.expect(none.ok and none.stdout == "" and none.stderr == "").toBe(true)
		end
	)

	it(
		"the hook exports one clean line even when zn warns on stderr, and refuses a stranger's answer",
		function()
			local proj = project("hookwarn")
			-- stand-in zn that warns on stderr and prints <proj>/.cache/.tmp for `tmp root --dir <proj>`
			fs.writeFile(
				`{proj}/zn`,
				`#!/bin/sh\nif [ "$1" = tmp ] && [ "$2" = root ]; then echo 'notice: something' >&2; echo '{proj}/.cache/.tmp'; exit 0; fi\nexit 0\n`
			)
			must(process.exec("chmod", { "+x", `{proj}/zn` }), "chmod")
			local envFile = `{base}/hookwarn-env`
			fs.writeFile(envFile, "")
			local env = {
				CLAUDE_PROJECT_DIR = proj,
				CLAUDE_ENV_FILE = envFile,
				PATH = process.env.PATH or "",
				HOME = proj,
			}
			local r = process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, { env = env })
			t.expect(r.ok and r.stdout == "").toBe(true)
			t.expect(has(fs.readFile(envFile), `export TMPDIR={proj}/.cache/.tmp\n`)).toBe(true)
			t.expect(has(fs.readFile(envFile), "notice")).toBe(false)
			-- an answer that is not this project's .cache/.tmp is not exported
			fs.writeFile(envFile, "")
			fs.writeFile(`{proj}/zn`, "#!/bin/sh\necho '/somewhere/else'\n")
			must(process.exec("chmod", { "+x", `{proj}/zn` }), "chmod")
			local bad = process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, { env = env })
			t.expect(bad.ok and fs.readFile(envFile) == "").toBe(true)
			t.expect(has(bad.stderr, "TMPDIR left as it was")).toBe(true)
		end
	)

	it(
		"the shell maker needs no Lune or Go: it uses TMPDIR's tree or the checkout's, writes the marker, and refuses a link",
		function()
			local co = `{base}/shellnew`
			must(process.exec("rm", { "-rf", co }), "rm")
			fs.writeDir(`{co}/.cache`)
			local function make(script: string, tmpdir: string?): Result
				local env: { [string]: string } = { PATH = "/usr/bin:/bin" }
				if tmpdir then
					env.TMPDIR = tmpdir
				end
				return process.exec(
					"/bin/bash",
					{ "-c", `source {root}/z-nile/lib/tmp.sh\n{script}` },
					{ cwd = co, env = env }
				)
			end
			local own = make("pickman_tmp_new gate", "/c0194-no-such-tmpdir")
			t.expect(own.ok).toBe(true)
			t.expect((string.find(trim(own.stdout), `{co}/.cache/.tmp/gate.`, 1, true))).toBe(1)
			t.expect(fs.isFile(`{co}/.cache/.tmp/.metadata_never_index`)).toBe(true)
			local run = `{co}/.cache/.tmp/pickman-run.X`
			fs.writeDir(run)
			local inside = make("pickman_tmp_new par", run)
			t.expect((string.find(trim(inside.stdout), `{run}/par.`, 1, true))).toBe(1)
			local stand = `{base}/shellnew-target`
			must(process.exec("rm", { "-rf", stand }), "rm")
			fs.writeDir(stand)
			must(process.exec("rm", { "-rf", `{co}/.cache/.tmp` }), "rm")
			must(process.exec("ln", { "-s", stand, `{co}/.cache/.tmp` }), "ln")
			local linked = make("pickman_tmp_new gate", "/c0194-no-such-tmpdir")
			t.expect(linked.ok).toBe(false)
			t.expect(has(linked.stderr, "is not a plain folder")).toBe(true)
			t.expect(#fs.readDir(stand)).toBe(0)
		end
	)

	it("the hook sweeps the stale trees of the project's folder as it starts", function()
		local proj = project("hooksweep")
		local r0 = must(process.exec(ZN, { "tmp", "root", "--dir", proj }), "root")
		fs.writeDir(`{r0}/old.A`)
		must(process.exec("touch", { "-t", "202601010000", `{r0}/old.A` }), "touch")
		local stubs = `{base}/hooksweep-stubs`
		must(process.exec("rm", { "-rf", stubs }), "rm")
		fs.writeDir(stubs)
		fs.writeFile(`{stubs}/lsof`, "#!/bin/sh\ntrue\n")
		must(process.exec("chmod", { "+x", `{stubs}/lsof` }), "chmod")
		local envFile = `{base}/hooksweep-env`
		fs.writeFile(envFile, "")
		local env = {
			CLAUDE_PROJECT_DIR = proj,
			CLAUDE_ENV_FILE = envFile,
			PATH = `{stubs}:{process.env.PATH or ""}`,
			HOME = process.env.HOME or "",
		}
		local r = process.exec("bash", { `{proj}/scripts/hooks/session-tmp.sh` }, { env = env })
		t.expect(r.ok and r.stdout == "").toBe(true)
		t.expect(fs.isDir(`{r0}/old.A`)).toBe(false)
	end)

	it("./zn tmp reaches the command line from anywhere in a checkout", function()
		local proj = project("zn")
		local r = process.exec(ZN, { "tmp", "root", "--dir", proj }, {
			cwd = `{proj}/z-nile`,
			env = {
				PATH = process.env.PATH or "",
				HOME = process.env.HOME or "",
				TMPDIR = "/c0194-no-such-tmpdir",
			},
		})
		t.expect(trim(r.stdout)).toBe(`{proj}/.cache/.tmp`)
	end)
end)
