--!strict
-- c0524 AC4: Native Go `./zn replace-file <dest> [<src>]` replaces symlinks atomically without touching targets,
-- refuses real directories, writes mode 0644 from file or stdin, leaves zero temp files, and exits 2 on bad usage.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = trim(process.exec("pwd", { "-P" }).stdout)
local BASE = `{HERE}/.cache/c0524-replace`

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function isLink(path: string): boolean
	return process.exec("test", { "-L", path }).ok
end

local function replaceFile(dest: string, src: string?, stdin: string?): process.ExecResult
	local args = { `{TOP}/zn`, "replace-file", dest }
	if src then
		table.insert(args, src)
	end
	return process.exec("bash", args, { cwd = TOP, stdio = { stdin = stdin or "" } })
end

local function fileMode(path: string): string
	local r = process.exec("perl", { "-e", 'printf "%04o", (lstat($ARGV[0]))[2] & 07777', path })
	t.assert(r.ok, `stat {path} failed: {r.stderr}`)
	return r.stdout
end

local function entries(dir: string): { string }
	local out = fs.readDir(dir)
	table.sort(out)
	return out
end

return t.spec("c0524 AC4 native Go ./zn replace-file", function(it)
	it(
		"./zn replace-file handles --help and --, replaces symlinks atomically, refuses real directories, writes 0644 from file or stdin, and leaves zero temp files",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)

			-- 1. --help exits 0 with usage on stdout and writes NO file named --help
			local helpDir = `{BASE}/help-cwd`
			fs.writeDir(helpDir)
			local rHelp = process.exec("bash", { `{TOP}/zn`, "replace-file", "--help" }, { cwd = helpDir })
			t.expect(rHelp.code).toBe(0)
			t.expect(has(rHelp.stdout, "usage:")).toBe(true)
			t.expect(entries(helpDir)).toEqual({})

			-- 1b. Unknown flag before -- exits 2; zero args exits 2
			local rBadFlag = process.exec(
				"bash",
				{ `{TOP}/zn`, "replace-file", "--no-such-flag" },
				{ cwd = helpDir }
			)
			t.expect(rBadFlag.code).toBe(2)
			t.expect(has(rBadFlag.stderr, "usage:")).toBe(true)
			t.expect(entries(helpDir)).toEqual({})

			local rUsage = process.exec("bash", { `{TOP}/zn`, "replace-file" }, { cwd = TOP })
			t.expect(rUsage.code).toBe(2)
			t.expect(has(rUsage.stderr, "usage:")).toBe(true)

			-- 1c. -- allows a dash-prefixed destination filename relative to caller cwd
			local dashDir = `{BASE}/dash-cwd`
			fs.writeDir(dashDir)
			local rDash = process.exec("bash", { `{TOP}/zn`, "replace-file", "--", "-dashfile" }, {
				cwd = dashDir,
				stdio = { stdin = "dash-ok" },
			})
			t.assert(rDash.ok, `replace-file -- -dashfile failed ({rDash.code}): {rDash.stderr}`)
			t.expect(fs.readFile(`{dashDir}/-dashfile`)).toBe("dash-ok")

			-- 2. Symlink to directory replaced by regular file; directory untouched
			local d1 = `{BASE}/dir-link`
			fs.writeDir(`{d1}/victim-dir`)
			fs.writeFile(`{d1}/victim-dir/keep`, "keep")
			t.expect(process.exec("ln", { "-s", `{d1}/victim-dir`, `{d1}/target` }).ok).toBe(true)
			local r1 = replaceFile(`{d1}/target`, nil, "from-stdin")
			t.assert(r1.ok, `replace over dir symlink failed ({r1.code}): {r1.stderr}`)
			t.expect(isLink(`{d1}/target`)).toBe(false)
			t.expect(fs.readFile(`{d1}/target`)).toBe("from-stdin")
			t.expect(fileMode(`{d1}/target`)).toBe("0644")
			t.expect(entries(`{d1}/victim-dir`)).toEqual({ "keep" })
			t.expect(entries(d1)).toEqual({ "target", "victim-dir" })

			-- 3. Symlink to file replaced by regular file; target file untouched
			local d2 = `{BASE}/file-link`
			fs.writeDir(d2)
			fs.writeFile(`{d2}/victim`, "original")
			fs.writeFile(`{d2}/src`, "from-src-file")
			t.expect(process.exec("ln", { "-s", `{d2}/victim`, `{d2}/target` }).ok).toBe(true)
			local r2 = replaceFile(`{d2}/target`, `{d2}/src`, "ignored")
			t.assert(r2.ok, `replace over file symlink failed ({r2.code}): {r2.stderr}`)
			t.expect(isLink(`{d2}/target`)).toBe(false)
			t.expect(fs.readFile(`{d2}/target`)).toBe("from-src-file")
			t.expect(fileMode(`{d2}/target`)).toBe("0644")
			t.expect(fs.readFile(`{d2}/victim`)).toBe("original")
			t.expect(entries(d2)).toEqual({ "src", "target", "victim" })

			-- 4. Real directory refused with zero temp files left
			local d3 = `{BASE}/real-dir`
			fs.writeDir(`{d3}/victim-dir`)
			fs.writeFile(`{d3}/victim-dir/keep`, "keep")
			local r3 = replaceFile(`{d3}/victim-dir`, nil, "nope")
			t.expect(r3.ok).toBe(false)
			t.expect(has(r3.stderr, "directory")).toBe(true)
			t.expect(fs.isDir(`{d3}/victim-dir`)).toBe(true)
			t.expect(entries(d3)).toEqual({ "victim-dir" })

			-- 5. Unreadable source (directory) fails, keeps prior dest, leaves zero temp files
			local d4 = `{BASE}/bad-src`
			fs.writeDir(`{d4}/sub`)
			fs.writeFile(`{d4}/dest`, "keep-old")
			local r4 = replaceFile(`{d4}/dest`, `{d4}/sub`)
			t.expect(r4.ok).toBe(false)
			t.expect(fs.readFile(`{d4}/dest`)).toBe("keep-old")
			t.expect(entries(d4)).toEqual({ "dest", "sub" })

			-- 6. Missing parent directory fails cleanly
			local r5 = replaceFile(`{BASE}/no-parent/dest`, nil, "x")
			t.expect(r5.ok).toBe(false)
		end
	)
end)
