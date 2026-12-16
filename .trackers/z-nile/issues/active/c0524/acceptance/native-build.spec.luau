--!strict
-- c0524 AC5: z-nile/lib/znbuild.sh builds a static 0755 Go zn binary without Lune or cmd/znpack,
-- zn version prints z-nile <commit> with zero cache extraction, standalone zn app serves embedded assets
-- from private 0700 dirs after checkout deletion, and Go unit tests pass across cutover packages.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-build`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function guardPath(): string
	local guard = process.env.PICKMAN_OPEN_GUARD
	t.assert(guard ~= nil and guard ~= "" and fs.isFile(`{guard}/open`), "run through tests/run")
	return `{guard}:/usr/bin:/bin`
end

local function curlGet(url: string): (number, string)
	local r = process.exec("curl", { "-sS", "--max-time", "5", "-i", url })
	t.assert(r.ok, `curl {url} failed ({r.code}): {r.stderr}`)
	local status = tonumber(string.match(r.stdout, "^HTTP/%S+%s+(%d+)")) or 0
	local body = string.gsub(r.stdout, "^.-\r\n\r\n", "", 1)
	return status, body
end

local function daemonsOf(stateDir: string): { number }
	local pattern = "live.*serve.*--dir " .. (string.gsub(stateDir, "[^%w/_%-]", "\\%0"))
	local r = process.exec("pgrep", { "-f", pattern })
	local out: { number } = {}
	for line in string.gmatch(r.stdout, "%d+") do
		table.insert(out, tonumber(line) :: number)
	end
	return out
end

local function dirModesNot0700(root: string): { string }
	local r = process.exec("perl", {
		"-MFile::Find",
		"-e",
		'my @bad; find(sub { return unless -d $_; my $m = (lstat($_))[2] & 07777; push @bad, sprintf("%s=%04o", $File::Find::name, $m) if $m != 0700; }, $ARGV[0]); print join("\n", @bad);',
		root,
	})
	t.assert(r.ok, `stat walk failed on {root}: {r.stderr}`)
	if r.stdout == "" then
		return {}
	end
	return string.split(r.stdout, "\n")
end

return t.spec(
	"c0524 AC5 native Go znbuild.sh, version, standalone app assets, and cutover Go tests",
	function(it)
		it(
			"znbuild.sh builds a native 0755 Go binary with zero Lune and zero checkout writes, ./zn install builds origin/main, version prints z-nile commit with zero extraction, and standalone zn app serves embedded assets",
			function()
				local znbuild = fs.readFile(`{TOP}/z-nile/lib/znbuild.sh`)
				t.expect(has(znbuild, "znpack")).toBe(false)
				t.expect(has(znbuild, "lune.sum")).toBe(false)
				t.expect(has(znbuild, "zn_embed")).toBe(false)
				t.expect(has(znbuild, "--lune")).toBe(false)

				if fs.isDir(BASE) then
					fs.removeDir(BASE)
				end
				fs.writeDir(BASE)

				local src = `{BASE}/src`
				local home = `{BASE}/home`
				local state = `{BASE}/state`
				fs.writeDir(`{src}/z-nile/app`)
				fs.writeDir(`{src}/z-nile/lib`)
				fs.writeDir(`{src}/z-nile/templates/issue`)
				fs.writeDir(`{src}/z-nile/vendor`)
				fs.writeDir(home)
				fs.writeDir(state)

				local cpGo = process.exec("cp", { "-R", `{TOP}/z-nile/go`, `{src}/z-nile/go` })
				t.assert(cpGo.ok, `cp z-nile/go failed: {cpGo.stderr}`)
				for _, f in { "znbuild.sh", "goenv.sh" } do
					fs.writeFile(`{src}/z-nile/lib/{f}`, fs.readFile(`{TOP}/z-nile/lib/{f}`))
				end
				fs.writeFile(
					`{src}/z-nile/app/index.html`,
					'<!doctype html><script src="live.js"></script><p>c0524-html</p>'
				)
				fs.writeFile(`{src}/z-nile/app/live.js`, "var c0524 = 'c0524-js';\n")
				fs.writeFile(`{src}/z-nile/templates/issue/doc.md`, "---\nid: {{ID}}\n---\n")
				fs.writeFile(`{src}/z-nile/templates/board.html`, "<!doctype html><title>board</title>\n")
				fs.writeFile(`{src}/z-nile/vendor/marked.umd.js`, "// marked\n")

				t.expect(process.exec("git", { "init", "-q", "-b", "main", src }).ok).toBe(true)
				fixture.git(src, { "config", "user.name", "c0524" })
				fixture.git(src, { "config", "user.email", "c0524@example.invalid" })
				fixture.git(src, { "add", "-A" })
				fixture.git(src, { "commit", "-qm", "seed" })
				local commitSha = trim(fixture.git(src, { "rev-parse", "HEAD" }))

				local outBin = `{BASE}/zn-native`
				local b = process.exec("bash", {
					`{src}/z-nile/lib/znbuild.sh`,
					"--checkout",
					src,
					"--ref",
					"HEAD",
					"--out",
					outBin,
				}, {
					env = {
						HOME = home,
						GOCACHE = `{BASE}/go-build`,
						GOPATH = `{BASE}/gopath`,
						GOTOOLCHAIN = "local",
						GOTELEMETRY = "off",
						GIT_OPTIONAL_LOCKS = "0",
					},
				})
				t.assert(b.ok, `znbuild.sh failed ({b.code}):\n{b.stdout}\n{b.stderr}`)

				local mode =
					process.exec("perl", { "-e", 'printf "%04o", (stat($ARGV[0]))[2] & 07777', outBin })
				t.expect(mode.stdout).toBe("0755")

				-- Working-tree znbuild.sh (without --ref) writes zero bytes into <src>/z-nile/go (even read-only)
				local outWT = `{BASE}/zn-wt`
				t.expect(process.exec("chmod", { "-R", "a-w", `{src}/z-nile/go` }).ok).toBe(true)
				local okWT, errWT = pcall(function()
					local bWT = process.exec("bash", {
						`{src}/z-nile/lib/znbuild.sh`,
						"--checkout",
						src,
						"--out",
						outWT,
					}, {
						env = {
							HOME = home,
							GOCACHE = `{BASE}/go-build`,
							GOPATH = `{BASE}/gopath`,
							GOTOOLCHAIN = "local",
							GOTELEMETRY = "off",
							GIT_OPTIONAL_LOCKS = "0",
						},
					})
					t.assert(
						bWT.ok,
						`working-tree znbuild.sh on ro go/ failed ({bWT.code}):\n{bWT.stdout}\n{bWT.stderr}`
					)
					t.expect(trim(fixture.git(src, { "status", "--porcelain" }))).toBe("")
				end)
				process.exec("chmod", { "-R", "u+w", `{src}/z-nile/go` })
				if not okWT then
					error(errWT, 0)
				end

				-- ./zn install from a dirty working tree with origin/main builds clean origin/main embedded binary (F3)
				local bare = `{BASE}/origin.git`
				t.expect(process.exec("git", { "init", "--bare", "-q", bare }).ok).toBe(true)
				fixture.git(src, { "remote", "add", "origin", bare })
				fixture.git(src, { "push", "-q", "origin", "main" })
				fixture.git(src, { "fetch", "-q", "origin", "main" })
				fs.writeFile(`{src}/zn`, fs.readFile(`{TOP}/zn`))
				t.expect(process.exec("chmod", { "+x", `{src}/zn` }).ok).toBe(true)
				fs.writeFile(`{src}/z-nile/lib/gobuild.sh`, fs.readFile(`{TOP}/z-nile/lib/gobuild.sh`))
				fs.writeFile(`{src}/z-nile/dirty-probe.txt`, "dirty\n")
				local instHome = `{BASE}/install-home`
				fs.writeDir(instHome)
				local inst = fixture.exec(src, "bash", { `{src}/zn`, "install" }, {
					env = {
						HOME = instHome,
						ZN_GO_BIN = "",
						ZN_PREBUILT_ZN = "",
						GOCACHE = `{BASE}/go-build`,
						GOPATH = `{BASE}/gopath`,
						GOTOOLCHAIN = "local",
						GOTELEMETRY = "off",
					},
				})
				t.assert(inst.ok, `./zn install failed ({inst.code}):\n{inst.stdout}\n{inst.stderr}`)
				local installedBin = `{instHome}/.local/bin/zn`
				t.expect(fs.isFile(installedBin)).toBe(true)

				-- Delete source checkout completely before running built and installed binaries
				fs.removeDir(src)

				local instVer = process.exec(installedBin, { "version" }, {
					cwd = BASE,
					env = {
						HOME = instHome,
						XDG_CACHE_HOME = "",
						ZN_CACHE = `{BASE}/inst-cache`,
						PATH = guardPath(),
					},
				})
				t.assert(instVer.ok, `installed zn version failed ({instVer.code}): {instVer.stderr}`)
				t.expect(has(instVer.stdout, `z-nile {commitSha}`)).toBe(true)
				t.expect(has(instVer.stdout, "-dirty")).toBe(false)

				local cacheDir = `{BASE}/cache`
				local ver = process.exec(outBin, { "version" }, {
					cwd = BASE,
					env = {
						HOME = home,
						XDG_CACHE_HOME = "",
						ZN_CACHE = cacheDir,
						PATH = guardPath(),
					},
				})
				t.assert(ver.ok, `zn version failed ({ver.code}): {ver.stderr}`)
				t.expect(has(ver.stdout, `z-nile {commitSha}`)).toBe(true)
				t.expect(has(ver.stdout, "lune")).toBe(false)
				t.expect(has(ver.stdout, "-dirty")).toBe(false)
				t.expect(fs.isDir(`{cacheDir}/zn`)).toBe(false)

				-- Standalone zn app serves embedded index.html and live.js using private 0700 cache dirs
				local sockDir = process.env.TMPDIR or "/tmp"
				local appEnv = {
					HOME = home,
					XDG_CACHE_HOME = "",
					ZN_CACHE = cacheDir,
					ZN_TOP = "",
					ZN_CWD = "",
					ZN_LIVE = "",
					ZN_LIVE_BIN = "",
					ZN_LIVE_DIR = "",
					ZN_LIVE_ROOT = "",
					ZN_LIVE_SOCKDIR = sockDir,
					PATH = guardPath(),
				}
				local ok, err = pcall(function()
					local app = process.exec(outBin, { "app", "--dir", state }, { cwd = "/", env = appEnv })
					t.assert(app.ok, `zn app failed ({app.code}): {app.stderr}`)
					local url = string.match(app.stdout, "^(http://127%.0%.0%.1:%d+/)\n$")
					t.assert(url ~= nil, `unexpected app url: {app.stdout}`)

					local hc, hb = curlGet(url :: string)
					t.expect(hc).toBe(200)
					t.expect(has(hb, "c0524-html")).toBe(true)

					local jc, jb = curlGet((url :: string) .. "live.js")
					t.expect(jc).toBe(200)
					t.expect(has(jb, "c0524-js")).toBe(true)

					t.expect(fs.isDir(`{cacheDir}/zn`)).toBe(true)
					t.expect(dirModesNot0700(`{cacheDir}/zn`)).toEqual({})
				end)
				pcall(
					process.exec,
					outBin,
					{ "live", "shutdown", "--dir", state },
					{ cwd = "/", env = appEnv }
				)
				for _ = 1, 100 do
					if #daemonsOf(state) == 0 then
						break
					end
					task.wait(0.05)
				end
				for _, pid in daemonsOf(state) do
					process.exec("kill", { "-9", tostring(pid) })
				end
				if not ok then
					error(err, 0)
				end
			end
		)

		it(
			"Go unit tests pass for internal/assets, internal/release, internal/wrapper, internal/cmd/wrap, internal/cmd/reachcheck, internal/cmd/replacefile, internal/boundcmd, internal/dispatch, internal/trackerstate, and internal/host",
			function()
				local godir = `{BASE}/go-tests`
				if fs.isDir(godir) then
					fs.removeDir(godir)
				end
				fs.writeDir(BASE)
				local cp = process.exec("cp", { "-R", `{TOP}/z-nile/go`, godir })
				t.assert(cp.ok, `cp z-nile/go failed: {cp.stderr}`)
				local home = `{BASE}/go-home`
				fs.writeDir(home)

				local goEnv = {
					HOME = home,
					GOCACHE = `{BASE}/go-build`,
					GOPATH = `{BASE}/gopath`,
					GOTOOLCHAIN = "local",
					GOTELEMETRY = "off",
					ZN_MEASURED = "1",
				}
				local r = process.exec("perl", {
					"-e",
					'$SIG{HUP} = "DEFAULT"; exec @ARGV',
					"go",
					"test",
					"-count=1",
					"./internal/assets",
					"./internal/release",
					"./internal/wrapper",
					"./internal/cmd/wrap",
					"./internal/cmd/reachcheck",
					"./internal/cmd/replacefile",
					"./internal/boundcmd",
					"./internal/dispatch",
					"./internal/trackerstate",
				}, { cwd = godir, env = goEnv })
				t.assert(r.ok, `go test cutover packages failed ({r.code}):\n{r.stdout}\n{r.stderr}`)
				t.expect(has(r.stdout, "internal/assets")).toBe(true)
				t.expect(has(r.stdout, "internal/wrapper")).toBe(true)
				t.expect(has(r.stdout, "internal/cmd/wrap")).toBe(true)
				t.expect(has(r.stdout, "internal/cmd/reachcheck")).toBe(true)
				t.expect(has(r.stdout, "internal/cmd/replacefile")).toBe(true)

				local rHost = process.exec("perl", {
					"-e",
					'$SIG{HUP} = "DEFAULT"; exec @ARGV',
					"go",
					"test",
					"-count=1",
					"-run",
					"^TestLocate",
					"./internal/host",
				}, { cwd = godir, env = goEnv })
				t.assert(
					rHost.ok,
					`go test ./internal/host -run ^TestLocate failed ({rHost.code}):\n{rHost.stdout}\n{rHost.stderr}`
				)
				t.expect(has(rHost.stdout .. rHost.stderr, "no tests to run")).toBe(false)
			end
		)
	end
)
