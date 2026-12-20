--!strict
-- c0194: temporary trees live under <checkout>/.cache/.tmp, owned in Go by z-nile/go/internal/tmp and
-- z-nile/go/internal/cmd/tmp (`./zn tmp`). This sequestered spec requires only @lune/* and @tests/lib/*
-- (c0524 Go-only cutover gate) and drives `./zn tmp` against stand-in checkouts under this home's .cache.
-- Pure-rule and injected-probe cases (Neutralizer, RokitLeaks, IsStale, lsof/StartID failures, JailProfile)
-- run in Go unit tests (`go test -count=1 ./internal/tmp ./internal/proc`) inside check.sh AC1.
local fence = require("@tests/lib/fence")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

type Result = { ok: boolean, code: number, stdout: string, stderr: string }

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local here = trim(process.exec("pwd", { "-P" }).stdout)
local base = `{here}/.cache/c0194-tmp`
local root = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local ZN = `{root}/zn`

local function must(r: Result, what: string): string
	if not r.ok then
		error(`{what} failed ({r.code}): {r.stderr}{r.stdout}`, 2)
	end
	return trim(r.stdout)
end

local function has(text: string, part: string): boolean
	return string.find(text, part, 1, true) ~= nil
end

local function znTmp(args: { string }, env: { [string]: string }?, cwd: string?): Result
	local argv = { "tmp" }
	for _, a in args do
		table.insert(argv, a)
	end
	local opts: { env: { [string]: string }?, cwd: string? } = {}
	if env then
		opts.env = env
	end
	if cwd then
		opts.cwd = cwd
	end
	return process.exec(ZN, argv, opts)
end

local function checkout(name: string): string
	local dir = `{base}/{name}`
	if fs.isDir(dir) then
		must(process.exec("rm", { "-rf", dir }), "rm")
	end
	fs.writeDir(`{dir}/.cache`)
	return dir
end

local function age(path: string)
	must(process.exec("touch", { "-t", "202601010000", path }), "touch")
end

local function lsofStub(name: string, body: string): string
	local stubs = `{base}/stubs-{name}`
	must(process.exec("rm", { "-rf", stubs }), "rm")
	fs.writeDir(stubs)
	fs.writeFile(`{stubs}/lsof`, body)
	must(process.exec("chmod", { "+x", `{stubs}/lsof` }), "chmod")
	return stubs
end

return t.spec("c0194 temporary trees (./zn tmp)", function(it)
	it("root makes .cache/.tmp with its marker, sentinel and isolation .luaurc", function()
		local co = checkout("root")
		fs.writeFile(`{co}/.luaurc`, '{"aliases":{"Extra":"./lib"}}')
		local r = znTmp({ "root", "--dir", co })
		t.expect(trim(r.stdout)).toBe(`{co}/.cache/.tmp`)
		t.expect(r.ok).toBe(true)
		t.expect(fs.isFile(`{co}/.cache/.tmp/.metadata_never_index`)).toBe(true)
		t.expect(fs.readFile(`{co}/.cache/.tmp/.git`)).toBe("gitdir: /nonexistent/pickman-fence\n")
		local luaurc = fs.readFile(`{co}/.cache/.tmp/.luaurc`)
		t.expect(has(luaurc, '"extra": "./.isolated-no-such-folder"')).toBe(true)
		t.expect(has(luaurc, '"znile": "./.isolated-no-such-folder"')).toBe(true)
	end)

	it("new makes distinct fresh trees named for their kind, and an owner record only when asked", function()
		local co = checkout("new")
		local a = must(znTmp({ "new", "gate", "--dir", co }), "new gate")
		local b = must(znTmp({ "new", "gate", "--owner", "1", "--dir", co }), "new gate owned")
		t.expect(a ~= b).toBe(true)
		t.expect(
			string.match(a, "^" .. string.gsub(co, "%p", "%%%0") .. "/%.cache/%.tmp/gate%.[%w]+$") ~= nil
		)
			.toBe(true)
		t.expect(fs.isFile(`{a}/.pickman-owner`)).toBe(false)
		t.expect(string.match(fs.readFile(`{b}/.pickman-owner`), "^1\t") ~= nil).toBe(true)
		local bad = znTmp({ "new", "../x", "--dir", co })
		t.expect(bad.ok).toBe(false)
		t.expect(has(bad.stderr, "tmp: ")).toBe(true)
	end)

	it("a .tmp or .cache that is a link or a file is refused, and nothing is written through it", function()
		local co = checkout("links")
		local stand = `{base}/links-target`
		must(process.exec("rm", { "-rf", stand }), "rm")
		fs.writeDir(stand)
		must(process.exec("ln", { "-s", stand, `{co}/.cache/.tmp` }), "ln")
		local r1 = znTmp({ "new", "gate", "--dir", co })
		t.expect(r1.ok).toBe(false)
		t.expect(has(r1.stderr, "is not a plain folder")).toBe(true)
		t.expect(#fs.readDir(stand)).toBe(0)
		must(process.exec("rm", { "-f", `{co}/.cache/.tmp` }), "rm")
		fs.writeFile(`{co}/.cache/.tmp`, "")
		t.expect(znTmp({ "root", "--dir", co }).ok).toBe(false)
		must(process.exec("rm", { "-f", `{co}/.cache/.tmp` }), "rm")
		must(process.exec("rm", { "-rf", `{co}/.cache` }), "rm")
		must(process.exec("ln", { "-s", stand, `{co}/.cache` }), "ln")
		t.expect(znTmp({ "root", "--dir", co }).ok).toBe(false)
		t.expect(#fs.readDir(stand)).toBe(0)
	end)

	it("a tree under .cache/.tmp resolves its own aliases and none of the checkout's above it", function()
		local co = checkout("alias")
		fs.writeDir(`{co}/lib`)
		fs.writeFile(`{co}/lib/m.luau`, "return { v = 'leaked' }\n")
		fs.writeFile(`{co}/.luaurc`, '{"aliases":{"extra":"./lib"}}')
		local tree = must(znTmp({ "new", "probe", "--dir", co }), "new probe")
		fs.writeDir(`{tree}/own`)
		fs.writeFile(`{tree}/own/o.luau`, "return { v = 'own' }\n")
		fs.writeFile(`{tree}/.luaurc`, '{"aliases":{"own":"./own"}}')
		fs.writeFile(
			`{tree}/main.luau`,
			'local a = pcall(require, "@extra/m")\nlocal b, o = pcall(require, "@own/o")\nprint(a, b and o.v)\n'
		)
		t.expect(trim(process.exec("lune", { "run", "main" }, { cwd = tree }).stdout)).toBe("false own")
		must(process.exec("rm", { "-f", `{co}/.cache/.tmp/.luaurc` }), "rm")
		t.expect(trim(process.exec("lune", { "run", "main" }, { cwd = tree }).stdout)).toBe("true own")
	end)

	it("verify says isolated, or why not, from the tree alone", function()
		local co = checkout("verify")
		fs.writeFile(`{co}/.luaurc`, '{"aliases":{"extra":"./lib"}}')
		local tree = must(znTmp({ "new", "gate", "--dir", co }), "new gate")
		local r1 = znTmp({ "verify", tree })
		t.expect(r1.ok).toBe(false)
		t.expect(has(r1.stdout, "not isolated: rokit.toml above names")).toBe(true)
		-- a manifest in .tmp itself is no tree's own
		fs.writeFile(`{co}/.cache/.tmp/rokit.toml`, fs.readFile(`{root}/rokit.toml`))
		local r2 = znTmp({ "verify", tree })
		t.expect(r2.ok).toBe(false)
		t.expect(has(r2.stdout, "not isolated: rokit.toml above names")).toBe(true)
		fs.writeFile(`{tree}/rokit.toml`, fs.readFile(`{root}/rokit.toml`))
		local r3 = znTmp({ "verify", tree })
		t.expect(r3.ok).toBe(true)
		t.expect(trim(r3.stdout)).toBe("isolated")
		fs.writeDir(`{tree}/sub`)
		local r4 = znTmp({ "verify", `{tree}/sub` })
		t.expect(r4.ok).toBe(false)
		t.expect(has(r4.stdout, "is not a direct child of a .cache/.tmp folder")).toBe(true)
		local r5 = znTmp({ "verify", co })
		t.expect(r5.ok).toBe(false)
		t.expect(has(r5.stdout, "is not a direct child of a .cache/.tmp folder")).toBe(true)
		fs.writeFile(`{co}/.luaurc`, '{"aliases":{"extra":"./lib","later":"./l"}}')
		local r6 = znTmp({ "verify", tree })
		t.expect(r6.ok).toBe(false)
		t.expect(has(r6.stdout, ".luaurc is not what the folders above need")).toBe(true)
	end)

	it("an ancestor key the isolation cannot reset leaves the folder usable, and verify says why", function()
		local co = checkout("unreset")
		fs.writeFile(`{co}/.luaurc`, '{"lint":{"*":true}}')
		local tree = must(znTmp({ "new", "gate", "--dir", co }), "new gate")
		t.expect(fs.isDir(tree)).toBe(true)
		t.expect(fs.isFile(`{co}/.cache/.tmp/.luaurc`)).toBe(false)
		local v = znTmp({ "verify", tree })
		t.expect(v.ok).toBe(false)
		t.expect(has(v.stdout, 'sets "lint"')).toBe(true)
	end)

	it("new then verify works with a session TMPDIR in main and ZN_TOP in a worktree", function()
		local a = checkout("seq-main")
		local b = checkout("seq-worktree")
		local sessionTmp = must(znTmp({ "root", "--dir", a }), "root")
		local env = { TMPDIR = sessionTmp, ZN_TOP = b }
		local made = must(znTmp({ "new", "gate" }, env), "new gate")
		t.expect((string.find(made, `{sessionTmp}/gate.`, 1, true))).toBe(1)
		fs.writeFile(`{made}/rokit.toml`, fs.readFile(`{root}/rokit.toml`))
		local v = znTmp({ "verify", made }, env)
		t.expect(trim(v.stdout)).toBe("isolated")
		t.expect(v.ok).toBe(true)
	end)

	it("rm removes one tree made by new, and nothing else", function()
		local co = checkout("rm")
		local tree = must(znTmp({ "new", "gate", "--dir", co }), "new gate")
		fs.writeDir(`{tree}/sub`)
		t.expect(znTmp({ "rm", `{tree}/sub` }).ok).toBe(false)
		t.expect(znTmp({ "rm", co }).ok).toBe(false)
		t.expect(znTmp({ "rm", `{co}/.cache/.tmp` }).ok).toBe(false)
		must(process.exec("ln", { "-s", tree, `{co}/.cache/.tmp/linked.R` }), "ln")
		t.expect(znTmp({ "rm", `{co}/.cache/.tmp/linked.R` }).ok).toBe(false)
		t.expect(fs.isDir(tree)).toBe(true)
		t.expect(znTmp({ "rm", tree }).ok).toBe(true)
		t.expect(fs.isDir(tree)).toBe(false)
	end)

	it("sweep removes stale unowned trees, keeps young/busy/link/dot, and reports on stderr only", function()
		local co = checkout("sweep")
		local r0 = must(znTmp({ "root", "--dir", co }), "root")
		for _, n in { "old.A", "young.B", "busy.C" } do
			fs.writeDir(`{r0}/{n}`)
			fs.writeFile(`{r0}/{n}/f`, "x")
		end
		for _, n in { "old.A/f", "old.A", "busy.C/f", "busy.C" } do
			age(`{r0}/{n}`)
		end
		must(process.exec("ln", { "-s", base, `{r0}/linky` }), "ln")
		local stubs = lsofStub("busy", `#!/bin/sh\nprintf 'p1234\\nn{r0}/busy.C\\n'\n`)
		local env = { PATH = `{stubs}:{process.env.PATH or ""}`, HOME = process.env.HOME or "" }
		local dry = znTmp({ "sweep", "--dry-run", "--dir", co }, env)
		t.expect(dry.ok and dry.stdout == "").toBe(true)
		t.expect(has(dry.stderr, `tmp: would remove {r0}/old.A (idle `)).toBe(true)
		t.expect(fs.isDir(`{r0}/old.A`)).toBe(true)
		local real = znTmp({ "sweep", "--dir", co }, env)
		t.expect(real.ok and real.stdout == "").toBe(true)
		t.expect(has(real.stderr, `tmp: removed {r0}/old.A (idle `)).toBe(true)
		t.expect(fs.isDir(`{r0}/old.A`)).toBe(false)
		for _, keep in { "young.B", "busy.C", "linky", ".luaurc", ".git", ".metadata_never_index" } do
			t.expect(
				fs.isDir(`{r0}/{keep}`)
					or fs.isFile(`{r0}/{keep}`)
					or process.exec("test", { "-L", `{r0}/{keep}` }).ok
			).toBe(true)
		end
		t.expect(fs.isDir(base)).toBe(true)
	end)

	it("sweep that cannot run lsof removes nothing and says nothing swept", function()
		local co = checkout("nolsof")
		local r0 = must(znTmp({ "root", "--dir", co }), "root")
		fs.writeDir(`{r0}/old.A`)
		age(`{r0}/old.A`)
		local stubs = lsofStub("fail", "#!/bin/sh\nexit 1\n")
		local env = { PATH = `{stubs}:{process.env.PATH or ""}`, HOME = process.env.HOME or "" }
		local r = znTmp({ "sweep", "--dir", co }, env)
		t.expect(has(r.stderr, "nothing swept")).toBe(true)
		t.expect(fs.isDir(`{r0}/old.A`)).toBe(true)
	end)

	it("sweep covers project homes' folders and the session's TMPDIR folder", function()
		local main = checkout("sweephome")
		fs.writeDir(`{main}/z-nile/.tracker`)
		local homeRoot = must(znTmp({ "root", "--dir", `{main}/z-nile` }), "root home")
		local sessionCo = checkout("sweepsession")
		local sessionRoot = must(znTmp({ "root", "--dir", sessionCo }), "root session")
		for _, r0 in { homeRoot, sessionRoot } do
			fs.writeDir(`{r0}/old.A`)
			age(`{r0}/old.A`)
		end
		local stubs = lsofStub("homes", "#!/bin/sh\ntrue\n")
		local env = { PATH = `{stubs}:{process.env.PATH or ""}`, TMPDIR = sessionRoot }
		local r = znTmp({ "sweep", "--dir", main }, env)
		t.expect(r.ok).toBe(true)
		t.expect(fs.isDir(`{homeRoot}/old.A`)).toBe(false)
		t.expect(fs.isDir(`{sessionRoot}/old.A`)).toBe(false)
	end)

	it("deep file mtime counts against the window of the rule that judges it", function()
		local co = checkout("deep")
		must(znTmp({ "root", "--dir", co }), "root")
		local function withDeepFile(name: string, record: string?): string
			local tree = must(znTmp({ "new", name, "--dir", co }), "new")
			fs.writeDir(`{tree}/a/b`)
			fs.writeFile(`{tree}/a/b/f`, "x")
			if record then
				fs.writeFile(`{tree}/.pickman-owner`, record)
			end
			local twoHours = os.date("%Y%m%d%H%M", os.time() - 7200)
			must(process.exec("touch", { "-t", twoHours, `{tree}/a/b/f` }), "touch")
			for _, p in { `{tree}/a/b`, `{tree}/a`, `{tree}/.pickman-owner`, tree } do
				if process.exec("test", { "-e", p }).ok then
					age(p)
				end
			end
			return tree
		end
		local dead = withDeepFile("deaddeep", "99998\tAny Start\n")
		local unowned = withDeepFile("unowneddeep", nil)
		local stubs = lsofStub("deep", "#!/bin/sh\ntrue\n")
		local r = znTmp({ "sweep", "--dir", co }, { PATH = `{stubs}:{process.env.PATH or ""}` })
		t.expect(r.ok).toBe(true)
		t.expect(fs.isDir(dead)).toBe(false)
		t.expect(fs.isDir(unowned)).toBe(true)
	end)

	it("an owner record written by ./zn tmp uses the same format and start id as fence.startOf", function()
		local pid = trim(process.exec("sh", { "-c", "echo $PPID" }).stdout)
		local co = checkout("ownerfmt")
		local tree = must(znTmp({ "new", "held", "--owner", pid, "--dir", co }), "new owned")
		t.expect(fs.readFile(`{tree}/.pickman-owner`)).toBe(`{pid}\t{fence.startOf(pid) or ""}\n`)
	end)

	it("without --dir, TMPDIR inside a .cache/.tmp controls where new places the tree", function()
		local co = checkout("place")
		local own = must(znTmp({ "root", "--dir", co }), "root")
		local run = `{own}/pickman-run.X`
		fs.writeDir(run)
		local viaRun = must(znTmp({ "new", "par" }, { TMPDIR = run }, co), "viaRun")
		t.expect((string.find(viaRun, `{run}/par.`, 1, true))).toBe(1)
		local viaTop = must(znTmp({ "new", "par" }, { TMPDIR = own }, co), "viaTop")
		t.expect((string.find(viaTop, `{own}/par.`, 1, true))).toBe(1)
		-- exact .cache/.tmp TMPDIR refreshes its isolation file
		fs.writeFile(`{co}/.luaurc`, '{"aliases":{"later":"./l"}}')
		must(znTmp({ "new", "gate" }, { TMPDIR = own }, co), "refresh")
		t.expect(has(fs.readFile(`{own}/.luaurc`), '"later"')).toBe(true)
		-- a TMPDIR folder that is a link is refused
		must(process.exec("rm", { "-rf", `{base}/place-target` }), "rm")
		fs.writeDir(`{base}/place-target`)
		must(process.exec("ln", { "-s", `{base}/place-target`, `{own}/linked` }), "ln")
		local bad = znTmp({ "new", "par" }, { TMPDIR = `{own}/linked` }, co)
		t.expect(bad.ok).toBe(false)
		t.expect(#fs.readDir(`{base}/place-target`)).toBe(0)
	end)

	it(
		"jail runs in the tree with TMPDIR, ceiling, real git, prepared .cache, and passes flags after -- and exit code",
		function()
			local co = checkout("jailcli")
			local tree = must(znTmp({ "new", "unguarded", "--dir", co }), "new unguarded")
			fs.writeDir(`{tree}/repo/z-nile/.tracker`)
			fs.writeFile(`{tree}/repo/.git`, "gitdir: x")
			fs.writeDir(`{tree}/docs`)
			local stubs = `{co}-stubs`
			must(process.exec("rm", { "-rf", stubs }), "rm")
			fs.writeDir(stubs)
			fs.writeFile(
				`{stubs}/sandbox-exec`,
				`#!/bin/sh\n[ "$1" = -p ] || exit 97\nprintf '%s' "$2" > '{co}-profile'\nshift 2\nexec "$@"\n`
			)
			must(process.exec("chmod", { "+x", `{stubs}/sandbox-exec` }), "chmod")
			local env = {
				PATH = `{stubs}:{process.env.PATH or ""}`,
				GIT_CEILING_DIRECTORIES = "/x/.cache",
				PICKMAN_FENCE_REAL_GIT = "/real/.git",
			}
			local r = znTmp({
				"jail",
				"--time",
				"30",
				tree,
				"--",
				"sh",
				"-c",
				'pwd; echo "$TMPDIR"; test -d "$TMPDIR" && echo tmpdir-exists; echo "$GIT_CEILING_DIRECTORIES|$PICKMAN_FENCE_REAL_GIT"; test -d repo/.cache && test -d repo/z-nile/.cache && test ! -d docs/.cache && echo cache-made; printf "%s" "$1"; exit 3',
				"_",
				"--dry-run",
			}, env)
			t.expect(r.code).toBe(3)
			local lines = string.split(trim(r.stdout), "\n")
			t.expect(lines[1]).toBe(tree)
			t.expect(lines[2]).toBe(`{tree}/.jail-tmp`)
			t.expect(lines[3]).toBe("tmpdir-exists")
			t.expect(
				string.find(
					lines[4] or "",
					"^/x/%.cache:" .. string.gsub(co, "%p", "%%%0") .. "/%.cache|/real/%.git:"
				) ~= nil
			).toBe(true)
			t.expect(lines[5]).toBe("cache-made")
			t.expect(lines[6]).toBe("--dry-run")
			local prof = fs.readFile(`{co}-profile`)
			t.expect(has(prof, '(deny file-write* (subpath "/"))')).toBe(true)
			t.expect(has(prof, `(allow file-write* (subpath "{tree}/repo/.cache"))`)).toBe(true)
			t.expect(has(prof, `(allow file-write* (subpath "{tree}/repo/z-nile/.cache"))`)).toBe(true)
			t.expect(has(prof, `(allow file-write* (subpath "{tree}"))`)).toBe(false)
			t.expect(has(prof, "(allow file-write* (regex")).toBe(false)
			t.expect(has(prof, "(deny signal (with no-log))")).toBe(true)
			t.expect(has(prof, "(allow signal (target same-sandbox))")).toBe(true)
			-- refusals print tmp: and never a stack trace
			for _, bad in { `{co}/.cache/.tmp`, `{tree}/repo`, "" } do
				local refused = znTmp({ "jail", bad, "--", "true" }, env)
				t.expect(refused.ok).toBe(false)
				t.expect((string.find(refused.stderr, "tmp: ", 1, true))).toBe(1)
			end
		end
	)

	it("rm and verify refuse an empty or missing tree with a message", function()
		for _, args in
			{
				{ "rm", "" },
				{ "rm", `{base}/no-such-tree` },
				{ "verify", "" },
				{ "verify", `{base}/no-such-tree` },
			}
		do
			local r = znTmp(args)
			t.expect(r.ok).toBe(false)
			t.expect(has(r.stderr, "tmp: ") or has(r.stdout, "not isolated")).toBe(true)
		end
	end)

	it("leftovers lists old trees and removes only the names it is given", function()
		local dir = `{base}/leftovers`
		must(process.exec("rm", { "-rf", dir }), "rm")
		for _, n in { "tmp.AAA/repo/.git", "tmp.BBB", "pickman-run.CCC", "unrelated" } do
			fs.writeDir(`{dir}/{n}`)
		end
		local stubs = lsofStub("left", "#!/bin/sh\ntrue\n")
		local env = { PATH = `{stubs}:{process.env.PATH or ""}` }
		local listed = must(znTmp({ "leftovers", "--dir", dir }, env), "leftovers")
		t.expect(has(listed, "tmp.AAA")).toBe(true)
		t.expect(has(listed, "tmp.BBB")).toBe(true)
		t.expect(has(listed, "pickman-run.CCC")).toBe(true)
		t.expect(has(listed, "repo")).toBe(true)
		t.expect(has(listed, "REMOVED")).toBe(false)
		local after = znTmp({ "leftovers", "--dir", dir, "--remove", "tmp.BBB", "unrelated" }, env)
		t.expect(after.ok).toBe(true)
		t.expect(fs.isDir(`{dir}/tmp.BBB`)).toBe(false)
		t.expect(
			fs.isDir(`{dir}/tmp.AAA`) and fs.isDir(`{dir}/pickman-run.CCC`) and fs.isDir(`{dir}/unrelated`)
		)
			.toBe(true)
	end)
end)
