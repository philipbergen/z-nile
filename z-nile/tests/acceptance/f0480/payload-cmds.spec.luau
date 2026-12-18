--!strict
-- f0480 AC1: z-nile/lib/znbuild.sh builds a static executable with mode 0755 carrying znlive,
-- z-nile/app/index.html and z-nile/app/live.js, and zn run / zn live / zn app behave the same as
-- ./zn run / ./zn live / ./zn app. c0524: `zn run` is native Go (the Perl bounded runner is gone) and the
-- build embeds only static assets; both cases run with the source checkout deleted.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")
local task = require("@lune/task")
local zn = require("./znlib")

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function trim(s: string): string
	return (string.gsub(s, "%s+$", ""))
end

local function curlGet(url: string): (number, string)
	local r = process.exec("curl", { "-sS", "--max-time", "5", "-i", url })
	if not r.ok then
		error(`curl {url} failed ({r.code}): {r.stderr}`, 2)
	end
	local status = tonumber(string.match(r.stdout, "^HTTP/%S+%s+(%d+)")) or 0
	local body = string.gsub(r.stdout, "^.-\r\n\r\n", "", 1)
	return status, body
end

local function sleeper(): number
	local r = process.exec("sh", { "-c", "sleep 60 </dev/null >/dev/null 2>&1 & echo $!" })
	return tonumber(trim(r.stdout)) :: number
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

return t.spec("f0480 AC1 zn embeds znlive, app assets and bounded.pl", function(it)
	it("znbuild.sh produces a 0755 executable whose zn run bounds and prints cwd", function()
		zn.needGo()
		local base = zn.fresh("f0480-payload")
		local src = `{base}/src`
		local home = `{base}/home`
		fs.writeDir(src)
		fs.writeDir(home)
		zn.copyTooling(src)
		fs.writeFile(
			`{src}/z-nile/app/index.html`,
			'<!doctype html><script src="live.js"></script><p>f0480-html</p>'
		)
		fs.writeFile(`{src}/z-nile/app/live.js`, "var probe = 'f0480-js';\n")
		process.exec("git", { "init", "-q", "-b", "main", src })
		zn.commit(src, "seed payload", "f0480-payload")

		local built = zn.build("payload", {}, src, home)
		if not built.ok then
			error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
		end

		-- mode 0755
		local mode = process.exec("perl", { "-e", 'printf "%04o", (stat($ARGV[0]))[2] & 07777', built.bin })
		t.expect(mode.stdout).toBe("0755")

		-- static check on Linux (ELF) or no non-system dynamic libs on macOS
		local ft = process.exec("file", { built.bin })
		t.expect(ft.ok).toBe(true)
		t.expect(has(ft.stdout, "shell script")).toBe(false)

		-- Remove source checkout so nothing can read files from it
		fs.removeDir(src)

		local work = `{base}/work`
		fs.writeDir(work)
		local okRun = zn.run(built.bin, work, home, { "run", "--time", "20", "--", "pwd", "-P" })
		t.expect(okRun.code).toBe(0)
		t.expect(trim(okRun.stdout)).toBe(fixture.physical(work) :: string)

		local badRun = zn.run(built.bin, work, home, { "run", "--time", "0", "--", "true" })
		t.expect(badRun.code).toBe(2)
		t.expect(has(badRun.stderr, "--time must be 1..129600")).toBe(true)
		t.expect(has(badRun.stderr, "usage:")).toBe(true)
	end)

	it("zn live and zn app run the embedded daemon and serve carried index.html and live.js", function()
		zn.needGo()
		local base = zn.fresh("f0480-payload-live")
		local src = `{base}/src`
		local home = `{base}/home`
		local state = `{base}/state`
		fs.writeDir(src)
		fs.writeDir(home)
		fs.writeDir(state)
		zn.copyTooling(src)
		fs.writeFile(
			`{src}/z-nile/app/index.html`,
			'<!doctype html><script src="live.js"></script><p>f0480-html</p>'
		)
		fs.writeFile(`{src}/z-nile/app/live.js`, "var probe = 'f0480-js';\n")
		process.exec("git", { "init", "-q", "-b", "main", src })
		zn.commit(src, "seed live", "f0480-payload")

		local built = zn.build("payload-live", {}, src, home)
		if not built.ok then
			error(`znbuild.sh failed ({built.code}): {built.stderr}`, 2)
		end
		fs.removeDir(src) -- prove assets come from zn's own payload

		local sockDir = process.env.TMPDIR or "/tmp"
		local env = { ZN_LIVE_SOCKDIR = sockDir }
		local workerPid = sleeper()

		local ok, err = pcall(function()
			local st0 = zn.run(built.bin, "/", home, { "live", "status", "--dir", state }, env)
			t.expect(st0.code).toBe(3)

			local reg = zn.run(built.bin, "/", home, {
				"live",
				"register",
				"--dir",
				state,
				"--worker",
				"W1",
				"--cli",
				"fake",
				"--pid",
				tostring(workerPid),
				"--idle-exit",
				"20",
				"--tick-every",
				"0.3",
			}, env)
			t.expect(reg.code).toBe(0)

			local wks = zn.run(built.bin, "/", home, { "live", "workers", "--dir", state }, env)
			t.expect(wks.code).toBe(0)
			local decoded = serde.decode("json" :: "json", trim(wks.stdout))
			t.expect(#(decoded.workers :: { any })).toBe(1)
			t.expect(decoded.workers[1].id).toBe("W1")

			local fakeBin = `{base}/fakebin`
			fs.writeDir(fakeBin)
			for _, name in { "open", "xdg-open" } do
				fs.writeFile(`{fakeBin}/{name}`, `#!/bin/sh\necho "$1" > "{base}/opened.txt"\n`)
				process.exec("chmod", { "+x", `{fakeBin}/{name}` })
			end
			local openEnv = { ZN_LIVE_SOCKDIR = sockDir, PATH = `{fakeBin}:{zn.path()}` }

			local plainApp = zn.run(built.bin, "/", home, { "app", "--dir", state }, openEnv)
			t.expect(plainApp.code).toBe(0)
			t.expect(fs.isFile(`{base}/opened.txt`)).toBe(false)

			local app = zn.run(built.bin, "/", home, { "app", "--dir", state, "--open" }, openEnv)
			t.expect(app.code).toBe(0)
			local url = string.match(app.stdout, "^(http://127%.0%.0%.1:%d+/)\n$")
			t.expect(url ~= nil).toBe(true)
			t.expect(fs.isFile(`{base}/opened.txt`)).toBe(true)
			t.expect(has(fs.readFile(`{base}/opened.txt`), url :: string)).toBe(true)

			local hc, hb = curlGet(url :: string)
			t.expect(hc).toBe(200)
			t.expect(has(hb, "f0480-html")).toBe(true)

			local jc, jb = curlGet((url :: string) .. "live.js")
			t.expect(jc).toBe(200)
			t.expect(has(jb, "f0480-js")).toBe(true)
		end)

		pcall(zn.run, built.bin, "/", home, { "live", "shutdown", "--dir", state }, env)
		for _ = 1, 100 do
			if #daemonsOf(state) == 0 then
				break
			end
			task.wait(0.05)
		end
		for _, pid in daemonsOf(state) do
			process.exec("kill", { "-9", tostring(pid) })
		end
		process.exec("kill", { tostring(workerPid) })
		if not ok then
			error(err, 0)
		end
	end)
end)
