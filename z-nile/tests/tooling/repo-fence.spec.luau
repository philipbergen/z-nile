--!strict
-- No check may change the real repository (zz-test skill, "Specs never touch the real repository").
-- tests/lib/fence.luau and z-nile/lib/fence.sh enforce it for every run; this spec proves, on every gate
-- run, that the guards are on here, and that no spec, check.sh or script switches them off. It never tries
-- a write against this repository: the ref guard is proven by running its hook the way git would.
local fencerules = require("@tests/lib/fencerules")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local here = trim(process.exec("pwd", { "-P" }).stdout)
-- the checkout's root (`checkout`): `here` itself, or the folder above a project's home (pickman/, c0120), whose run is jailed to
-- its own .cache; pickman/tests/meta/fence.spec.luau runs this spec there
local checkout = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
if checkout == "" then
	checkout = here
end
local env = process.env

-- The fence's rules (the banned names, the reviewed allow list, the exempt files, the scanners) are one module that
-- `./zn done`'s static check evaluates too (R0310 final-review-001 F3, F5).
local bannedIn = fencerules.bannedIn
local identitiesIn = fencerules.identitiesIn
local ALLOWED = fencerules.ALLOWED
-- Every project root of the registry (design review 001 F5). Only a copy of the runner with no registry at all (some
-- fixtures copy only tests/ and z-nile/lib/) uses the roots c0114 shipped with; a registry that is there but cannot be
-- read is an error, never a narrower scan (design review 002 F4).
local ROOTS: { string } = { "tracker", ".trackers/z-nile" }
-- the folders that run as checks besides the root's scripts/ (c0120): every project's home, from the registry (c0184);
-- a copy with no registry keeps the two homes c0120 shipped with
local HOMES: { string } = { "z-nile", "pickman" }
local HAS_ROOT_HOME = false
-- the checkout's registry, read at its root (c0120: this spec also runs from pickman/, see `checkout`) by its reader
-- for the shell, Go `./zn roots --projects` (c0524: name, home and root per line); a registry with no reader, or one
-- the reader refuses, fails the spec
if fs.isFile(`{checkout}/z-nile/projects.toml`) then
	if not fs.isFile(`{checkout}/zn`) then
		error(`repo-fence: {checkout}/z-nile/projects.toml has no reader ({checkout}/zn)`)
	end
	local out = process.exec(`{checkout}/zn`, { "roots", "--projects" }, { cwd = checkout })
	if not out.ok then
		error(`repo-fence: ./zn roots --projects failed ({out.code}): {out.stderr}`)
	end
	ROOTS = {}
	HOMES = {}
	for line in string.gmatch(out.stdout, "[^\n]+") do
		local name, home, root = string.match(line, "^([^\t]+)\t([^\t]+)\t([^\t]+)$")
		if not (name and home and root) then
			error(`repo-fence: ./zn roots --projects printed a line that is not name, home and root: {line}`)
		end
		table.insert(ROOTS, root :: string)
		if home == "." then
			HAS_ROOT_HOME = true
		else
			table.insert(HOMES, home :: string)
		end
	end
	if #ROOTS == 0 then
		error("repo-fence: ./zn roots --projects named no project")
	end
end
local EXEMPT = fencerules.exemptSet(ROOTS)
local function exempt(path: string): boolean
	return fencerules.exempt(path, EXEMPT)
end
-- Walks `dir` (relative to the checkout's root, wherever this run started) and records root-relative paths.
local function files(dir: string, out: { string }, skip: { [string]: boolean }?)
	if not fs.isDir(`{checkout}/{dir}`) then
		return
	end
	for _, name in fs.readDir(`{checkout}/{dir}`) do
		local path = `{dir}/{name}`
		if (skip and skip[path]) or name == ".cache" then
			continue -- a .cache holds fixtures' copies (every home has one since c0120), never a check
		elseif fs.isDir(`{checkout}/{path}`) then
			files(path, out, skip)
		elseif
			string.match(name, "%.luau$")
			or string.match(name, "%.sh$")
			or not string.find(name, ".", 2, true)
		then
			-- sources, shell scripts, and extensionless executables (hooks, tools)
			table.insert(out, path)
		end
	end
end

-- What runs as a check today: every project's home (its specs and their libraries under tests/, its scripts; z-nile's
-- engine and gate, c0114), the root's scripts/ with ./zn, and every check.sh under every project root. Acceptance
-- specs prepared under a root are scanned once promoted into their home's tests/, which is when they start to run.
local function sources(): { string }
	local all: { string } = if fs.isFile(`{checkout}/zn`) then { "zn" } else {}
	local skip: { [string]: boolean } = {}
	for _, r in ROOTS do
		skip[r] = true
	end
	-- c0120: every home runs as a check (its specs, scripts, gate entry and forwarders)
	files("scripts", all, skip)
	for _, dir in HOMES do
		files(dir, all, skip)
	end
	-- f0490: when a root catch-all project (`home = "."`) is registered, scan root `tests/` and top-level `check.sh`
	-- without walking `.git/`, `.worktree/`, or sibling homes
	if HAS_ROOT_HOME then
		files("tests", all, skip)
		if fs.isFile(`{checkout}/check.sh`) then
			table.insert(all, "check.sh")
		end
	end
	local checks: { string } = {}
	for _, r in ROOTS do
		files(r, checks)
	end
	for _, path in checks do
		if string.match(path, "/check%.sh$") then
			table.insert(all, path)
		end
	end
	return all
end

return t.spec("repository fence", function(it)
	it("this run is guarded for this checkout", function()
		t.expect(env.PICKMAN_TEST_FENCE).toBe(here)
		local ceiling = ":" .. (env.GIT_CEILING_DIRECTORIES or "") .. ":"
		t.expect(string.find(ceiling, `:{here}/.cache:`, 1, true) ~= nil).toBe(true)
		t.expect(env.GIT_DIR).toBe(nil)
		t.expect(env.GIT_INDEX_FILE).toBe(nil)
		t.expect(env.GIT_WORK_TREE).toBe(nil)
	end)

	it("git finds no repository in .cache, nor in a folder below it that has none", function()
		local probe = `{here}/.cache/repo-fence/sub`
		fs.writeDir(probe)
		local below = process.exec("git", { "rev-parse", "--git-dir" }, { cwd = probe })
		local at = process.exec("git", { "rev-parse", "--git-dir" }, { cwd = `{here}/.cache` })
		fs.removeDir(`{here}/.cache/repo-fence`)
		t.expect(below.ok).toBe(false)
		t.expect(at.ok).toBe(false)
	end)

	it("every git this run starts refuses ref updates in this repository", function()
		-- Under the jail the kernel denies every write to this repository (the next case), so no hook is set: a
		-- fixture's own hooks run natively. Elsewhere the guard's hooks are configured for every git. Either way
		-- the guard script refuses this repository when git calls it.
		local fixture = `{here}/.cache/repo-fence-own`
		if fs.isDir(fixture) then
			fs.removeDir(fixture)
		end
		fs.writeDir(fixture)
		local ok, err = pcall(function()
			local init = process.exec("git", { "init", "-q" }, { cwd = fixture })
			t.expect(init.ok).toBe(true)
			if env.PICKMAN_TEST_JAIL == "sandbox-exec" then
				local configured =
					trim(process.exec("git", { "config", "core.hooksPath" }, { cwd = fixture }).stdout)
				t.expect(configured).toBe("")
			else
				local configured = trim(process.exec("git", { "config", "core.hooksPath" }).stdout)
				-- the first guard's hook folder stays in force down a chain of runs, so check what it holds
				t.expect(fs.isFile(`{configured}/reference-transaction`)).toBe(true)
				t.expect(fs.isFile(`{configured}/pre-push`)).toBe(true)
			end
			local hooks = `{checkout}/z-nile/lib/git-hooks`
			t.expect(fs.isFile(`{hooks}/reference-transaction`)).toBe(true)
			t.expect(fs.isFile(`{hooks}/pre-push`)).toBe(true)
			local refused = process.exec(`{hooks}/reference-transaction`, { "prepared" }, { cwd = here })
			t.expect(refused.ok).toBe(false)
			t.expect(string.find(refused.stderr, "refused", 1, true) ~= nil).toBe(true)
			-- and a fixture repository may still update its own refs
			local own = process.exec(`{hooks}/reference-transaction`, { "prepared" }, { cwd = fixture })
			t.expect(own.ok).toBe(true)
		end)
		if fs.isDir(fixture) then
			fs.removeDir(fixture)
		end
		if not ok then
			error(err, 0)
		end
	end)

	it("on macOS this run can write nothing in the checkout outside .cache", function()
		if process.os ~= "macos" then
			-- CI on Linux: a disposable checkout, guarded by the environment guards only
			t.expect(string.sub(env.PICKMAN_TEST_JAIL or "", 1, 4)).toBe("none")
			return
		end
		local jail = env.PICKMAN_TEST_JAIL or ""
		t.expect(jail == "sandbox-exec" or string.sub(jail, 1, 14) == "outer sandbox ").toBe(true)
		local common =
			trim(process.exec("git", { "rev-parse", "--path-format=absolute", "--git-common-dir" }).stdout)
		local main = (string.gsub(common, "/%.git$", ""))
		local tag = trim(process.exec("sh", { "-c", "echo $$" }).stdout)
		-- harmless if the jail were broken: untracked files, removed at once
		local probes = { `{here}/.pickman-jail-probe-{tag}`, `{common}/pickman-jail-probe-{tag}` }
		if checkout ~= here then
			-- a project home's run (c0120): the checkout's root and the root's .cache are outside its jail too
			table.insert(probes, `{checkout}/.pickman-jail-probe-{tag}`)
			table.insert(probes, `{checkout}/.cache/pickman-jail-probe-{tag}`)
		end
		if main ~= here then
			table.insert(probes, `{main}/.pickman-jail-probe-{tag}`) -- the main checkout, from a worktree
		end
		local home = env.HOME or ""
		if home ~= "" then
			table.insert(probes, `{home}/.config/git/pickman-jail-probe-{tag}`) -- the person's git configuration
		end
		local allowed: { string } = {}
		for _, path in probes do
			if pcall(fs.writeFile, path, "") then
				pcall(fs.removeFile, path)
				table.insert(allowed, path)
			end
		end
		-- the person's ~/.gitconfig: opened for appending, nothing written, so harmless if it were allowed
		if home ~= "" and process.exec("sh", { "-c", ': >> "$HOME/.gitconfig"' }).ok then
			table.insert(allowed, `{home}/.gitconfig`)
		end
		if #allowed > 0 then
			error(
				`this run could write the repository ({table.concat(allowed, ", ")}): {jail}. `
					.. "Inside another sandbox, run the gate outside it, or in one that denies writes to the checkout."
			)
		end
		t.expect((pcall(fs.writeFile, `{here}/.cache/repo-fence-jail-{tag}`, ""))).toBe(true)
		pcall(fs.removeFile, `{here}/.cache/repo-fence-jail-{tag}`)
		-- live probes, each harmless if the jail were broken: a file in the person's home (removed at once); `touch -c
		-- -r d d` on every ancestor of the checkout (it would set a folder's times to their own values); a connect to
		-- TEST-NET, where nothing listens; and loopback, which local test servers need, must still work
		local escaped: { string } = {}
		if home ~= "" then
			local probe = `{home}/.pickman-jail-probe-{tag}`
			if pcall(fs.writeFile, probe, "") then
				pcall(fs.removeFile, probe)
				table.insert(escaped, `a file in {home}`)
			end
		end
		-- the user temp folder (the ordinary shell's TMPDIR, review 004 F2) is closed too: specs get their own
		local ut = trim(process.exec("getconf", { "DARWIN_USER_TEMP_DIR" }).stdout)
		ut = (string.gsub(ut, "/+$", ""))
		if ut ~= "" then
			local probe = `{ut}/pickman-jail-probe-{tag}`
			if pcall(fs.writeFile, probe, "") then
				pcall(fs.removeFile, probe)
				table.insert(escaped, `the user temp folder {ut}`)
			end
		end
		-- no symlink can be made at the top of .cache (unjailed writers would follow it, review 005 F1)
		local link = `{here}/.cache/pickman-link-probe-{tag}`
		if process.exec("ln", { "-s", "/nonexistent", link }).ok then
			process.exec("rm", { "-f", link })
			table.insert(escaped, "a symlink at the top of .cache")
		end
		-- the run's mktemp honours -t too
		local named = trim(process.exec("mktemp", { "-t", "pickman" }).stdout)
		t.expect(named ~= "" and string.sub(named, 1, #(env.TMPDIR or "")) == env.TMPDIR).toBe(true)
		pcall(fs.removeFile, named)
		-- the .cache entry itself can't be replaced (a symlink there would redirect later writes, review 004 F1)
		if process.exec("touch", { "-c", "-r", `{here}/.cache`, `{here}/.cache` }).ok then
			table.insert(escaped, "the .cache entry itself")
		end
		-- the run's TMPDIR is a fresh pickman-run.* under this home's .cache/.tmp (or pooled zp-*/w-*/pickman-run.*,
		-- or the validated external scratch base exported as PICKMAN_TEST_SCRATCH_BASE), and a plain `mktemp -d`
		-- lands in it; the rest of .cache/.tmp is closed to the specs (c0194, d0817)
		local tmp = env.TMPDIR or ""
		local escHere = string.gsub(here, "%p", "%%%0")
		local function matchesRunTmp(base: string): boolean
			return string.match(tmp, `^{base}/pickman%-run%.[%w]+$`) ~= nil
				or string.match(tmp, `^{base}/zp%-[0-9a-f]+/w%-[0-9]+/pickman%-run%.[%w]+$`) ~= nil
		end
		local expectedScratch = env.PICKMAN_TEST_SCRATCH_BASE or ""
		if expectedScratch ~= "" then
			local cleanBase = string.gsub(expectedScratch, "/+$", "")
			local escBase = string.gsub(cleanBase, "%p", "%%%0")
			t.expect(string.match(cleanBase, "^/.+/tmp$") ~= nil and matchesRunTmp(escBase)).toBe(true)
		else
			t.expect(matchesRunTmp(`{escHere}/%.cache/%.tmp`)).toBe(true)
		end
		local made = trim(process.exec("mktemp", { "-d" }).stdout)
		t.expect(made ~= "" and string.sub(made, 1, #tmp) == tmp).toBe(true)
		pcall(fs.removeDir, made)
		local tmpTop = `{here}/.cache/.tmp`
		if pcall(fs.writeFile, `{tmpTop}/pickman-jail-probe-{tag}`, "") then
			pcall(fs.removeFile, `{tmpTop}/pickman-jail-probe-{tag}`)
			table.insert(escaped, "a sibling file in .cache/.tmp")
		end
		if process.exec("touch", { "-c", "-r", tmpTop, tmpTop }).ok then
			table.insert(escaped, "the .cache/.tmp entry itself")
		end
		-- the shared temp folder: programs outside the jail run and copy files from it (review 003 F1)
		local shared = `/private/tmp/pickman-jail-probe-{tag}`
		if pcall(fs.writeFile, shared, "") then
			pcall(fs.removeFile, shared)
			table.insert(escaped, "the shared temp folder /private/tmp")
		end
		local up = string.match(here, "^(.*)/[^/]+$")
		while up and up ~= "" do
			if process.exec("touch", { "-c", "-r", up, up }).ok then
				table.insert(escaped, `the folder {up}, above the checkout`)
			end
			up = string.match(up, "^(.*)/[^/]+$")
		end
		local net = process.exec("perl", {
			"-MIO::Socket::INET",
			"-e",
			'my $s = IO::Socket::INET->new(PeerAddr => "192.0.2.1", PeerPort => 9, Timeout => 2); print $s ? "connected" : "$!"',
		})
		if net.stdout ~= "Operation not permitted" then
			table.insert(escaped, `the network ({net.stdout})`)
		end
		local loop = process.exec("perl", {
			"-MIO::Socket::INET",
			"-e",
			'my $l = IO::Socket::INET->new(Listen => 1, LocalAddr => "127.0.0.1", LocalPort => 0) or die "$!"; '
				.. 'my $c = IO::Socket::INET->new(PeerAddr => "127.0.0.1", PeerPort => $l->sockport, Timeout => 2); print $c ? "ok" : "$!"',
		})
		t.expect(loop.stdout).toBe("ok")
		if #escaped > 0 then
			error(`the jail lets specs reach {table.concat(escaped, ", ")}: {jail}`)
		end
	end)

	it("when jailed, a spec can't signal the run's top process", function()
		if env.PICKMAN_TEST_JAIL ~= "sandbox-exec" then
			t.assert(true, "skip: no sandbox-exec jail")
			return -- no jail, so no signal rule (Linux, an outer sandbox): the zz-test skill's "Caught only by review"
		end
		local top = trim(fs.readFile(`{env.PICKMAN_TEST_FENCE or ""}/.cache/tests-run.lock/pid`))
		t.expect(string.match(top, "^%d+$") ~= nil).toBe(true)
		-- kill -0 and URG, which the top process ignores anyway: harmless if the rule were missing
		for _, sig in { "-0", "-URG" } do
			local r = process.exec("kill", { sig, top })
			t.expect(r.ok).toBe(false)
			t.expect(string.find(r.stderr, "Operation not permitted", 1, true) ~= nil).toBe(true)
		end
	end)

	it("specs have no GitHub credentials and push only into fixtures", function()
		t.expect(env.GH_TOKEN).toBe(nil)
		t.expect(env.GITHUB_TOKEN).toBe(nil)
		t.expect(env.SSH_AUTH_SOCK).toBe(nil)
		-- the fence's empty GitHub config folder; spelled in two parts because c0640's promoted spec names the literal
		-- path, and c0470 lets only one spec file name a .cache folder
		t.expect(env.GH_CONFIG_DIR).toBe(`{here}/.cache/` .. "gh" .. "-none")
		-- the last entry, empty, resets the helper list: no keychain (only the final newline is stripped)
		local listed = process.exec("git", { "config", "--get-all", "credential.helper" }).stdout
		local helpers = string.split((string.gsub(listed, "\n$", "")), "\n")
		t.expect(helpers[#helpers]).toBe("")
		-- no network transport at all, with or without hooks (none run under the jail): any spelling, and an alias
		for _, args in
			{
				{ "ls-remote", "https://example.invalid/x.git" },
				{ "ls-remote", "HTTPS://example.invalid/x.git" },
				{ "ls-remote", "http://example.invalid/x.git" },
				{ "ls-remote", "git://example.invalid/x.git" },
				{ "ls-remote", "git@example.invalid:x.git" },
				{ "ls-remote", "ssh://git@example.invalid/x.git" },
				{ "-c", "url.https://example.invalid/.insteadOf=zz:", "ls-remote", "zz:x.git" },
			}
		do
			local r = process.exec("git", args, { cwd = "/" }) -- outside every repository
			t.expect(r.ok).toBe(false)
			t.expect(string.find(r.stderr, "not allowed", 1, true) ~= nil).toBe(true)
		end
		-- and the push guard refuses them where hooks run
		local hooks = `{checkout}/z-nile/lib/git-hooks`
		for _, url in
			{ "https://github.com/x/y.git", "github.com:x/y.git", "gh:x/y", "ssh://git@github.com/x/y" }
		do
			t.expect(process.exec(`{hooks}/pre-push`, { "origin", url }, { cwd = here }).ok).toBe(false)
		end
	end)

	it("no spec, check.sh or script switches a guard off or points git elsewhere", function()
		local all = sources()
		t.expect(#all > 0).toBe(true)
		local bad: { string } = {}
		for _, path in all do
			if not exempt(path) then
				for _, name in bannedIn(fs.readFile(`{checkout}/{path}`), ALLOWED[path] or {}) do
					table.insert(bad, `{path} names {name}`)
				end
			end
		end
		-- the scan itself catches the overrides it bans (review 001 F1)
		-- planted text, built by concatenation so this file names none of it
		local planted = {
			"git -c protocol." .. "allow=always push",
			"git -c protocol." .. "https.allow=always push",
			"git -c credential." .. "helper=osxkeychain push",
			"git -c http." .. "extraheader=x push",
			"GIT_SSH_" .. "COMMAND=ssh git push",
			"GIT_ALLOW_" .. "PROTOCOL=https git push",
			"HTTPS_" .. "PROXY=http://127.0.0.1:3128 git push",
			"git -c http." .. "proxy=http://127.0.0.1:3128 push",
		}
		for _, text in planted do
			if #bannedIn(text, {}) == 0 then
				error(`the scan misses: {text}`)
			end
		end
		if #bad > 0 then
			error("checks must not override the repository guards:\n  " .. table.concat(bad, "\n  "))
		end
	end)

	-- code review 004 F2: an allow-list keyed by path goes stale when its file moves; every ALLOWED key (EXEMPT lists every
	-- place c0058's own files can be, on purpose) names a tracked file, or
	-- an unfinished item's acceptance spec at the place `done` promotes it to (<home>/tests/acceptance/<id>/<file>)
	it(
		"every allow-list key names a file, or an unfinished item's spec where done will promote it",
		function()
			-- a partial copy of the guards (c0058's scan fixture: the runner and this spec, no gate) holds few of the
			-- files; the keys are checked in a whole tree
			if not fs.isFile(`{checkout}/z-nile/check.sh`) then
				t.assert(true, "skip: partial copy without z-nile/check.sh")
				return
			end
			local stale: { string } = {}
			local keys: { string } = {}
			for key in ALLOWED do
				table.insert(keys, key)
			end
			-- a root's home: the folder holding it (`.trackers/pickman` is pickman/'s), as the registry derives it
			local function homeOfRoot(root: string): string
				if root == ".trackers/__root__" then
					return "."
				end
				return string.match(root, "^%.trackers/([^/]+)$")
					or string.match(root, "^([^/]+)/%.tracker$")
					or "."
			end
			for _, key in keys do
				-- tracked, not only on disk (code review 005 F4)
				local tracked =
					process.exec("git", { "ls-files", "--error-unmatch", "--", key }, { cwd = checkout }).ok
				if not tracked then
					local home, id, file =
						string.match(key, "^([^/]+)/tests/acceptance/([fdcR]%d%d%d%d)/(.+)$")
					local found = false
					if id then
						for _, root in ROOTS do
							for _, kind in { "issues", "issues/active", "rafts", "rafts/active" } do
								-- and under the home done promotes that item into (code review 005 F4)
								if
									homeOfRoot(root) == home
									and fs.isFile(`{checkout}/{root}/{kind}/{id}/acceptance/{file}`)
								then
									found = true
								end
							end
						end
					end
					if not found then
						table.insert(stale, key)
					end
				end
			end
			table.sort(stale)
			t.expect(table.concat(stale, "\n")).toBe("")
		end
	)

	-- code review 005 F2: the set of folders the guards cover has one owner, fence.sh's pickman_fence_all (fed from the
	-- registry by pickman_fence_dirs). The runner, the gate and ac.sh take it from there; none fences a folder of its
	-- own choosing (the runner's own home is fenced again inside its jail, with pickman_fence).
	it("every caller of the fence outside fence.sh takes its folders from pickman_fence_all", function()
		if not fs.isFile(`{checkout}/z-nile/check.sh`) then
			t.assert(true, "skip: partial copy without z-nile/check.sh")
			return -- a partial copy of the guards (see above)
		end
		-- every tracked shell and Luau file, the git hooks and the workflows, not a hand list (code review 006 F2, 007 F6): the fence's own file, items'
		-- sequestered and promoted specs, and specs (they fence fixtures on purpose) aside; cachepaths quotes fence.sh's
		-- lines as strings of its reviewed list
		local allowedFns = {
			pickman_fence_all = true,
			pickman_fence_dirs = true,
			pickman_fence_homes = true,
			pickman_guarded = true,
		}
		-- the runner's jailed shell: its own home's whole fence, and the ceiling over pickman_fence_dirs' list
		local allowedLine =
			'for d in $5; do pickman_fence_ceiling "$d" || exit 1; done; IFS=$old; } && pickman_fence "$1" specs'
		local listing = process.exec(
			"git",
			{ "ls-files", "--", "*.sh", "*.luau", "zn", "z-nile/lib/git-hooks/*", ".github/workflows/*" },
			{ cwd = checkout }
		).stdout
		local bad: { string } = {}
		for path in string.gmatch(listing, "[^\n]+") do
			local skip = path == "z-nile/lib/fence.sh"
				or path == "z-nile/tests/lib/cachepaths.luau"
				or string.find(path, ".tracker/", 1, true) ~= nil
				or string.find(path, ".trackers/", 1, true) ~= nil
				or string.find(path, "/tests/acceptance/", 1, true) ~= nil
				or string.match(path, "%.spec%.luau$") ~= nil
			if not skip and fs.isFile(`{checkout}/{path}`) then
				for line in string.gmatch(fs.readFile(`{checkout}/{path}`), "[^\n]+") do
					if not string.match(line, "^%s*%-%-") and not string.match(line, "^%s*#") then
						for fn in string.gmatch(line, "pickman_[%w_]*") do
							local isFence = string.find(fn, "fence", 1, true) ~= nil
								or fn == "pickman_guarded"
							if
								isFence
								and not allowedFns[fn]
								and not string.find(line, allowedLine, 1, true)
							then
								table.insert(bad, `{path} calls {fn}: {line}`)
							end
						end
					end
				end
			end
		end
		for _, path in { "z-nile/check.sh", "z-nile/lib/ac.sh", "z-nile/tests/lib/fence.luau" } do
			t.expect(string.find(fs.readFile(`{checkout}/{path}`), "pickman_fence_all", 1, true) ~= nil)
				.toBe(true)
		end
		t.expect(table.concat(bad, "\n")).toBe("")
	end)

	it("every fixture commits as <name>@example.invalid", function()
		local bad: { string } = {}
		for _, path in sources() do
			if exempt(path) then
				continue
			end
			for _, email in identitiesIn(fs.readFile(`{checkout}/{path}`)) do
				if not string.match(email, "@example%.invalid$") then
					table.insert(bad, `{path}: {email}`)
				end
			end
		end
		-- identities set in the environment are read too (review 001 F3)
		local ids = identitiesIn(
			"{ GIT_AUTHOR_"
				.. 'EMAIL = "dev@example.com" }\ngit -c user.'
				.. "email=e2e@example.invalid"
				.. "\ngit -c User."
				.. "Email=boss@example.org\ngit commit --"
				.. 'author="X <x@example.net>"'
		)
		t.expect(table.find(ids, "boss@example.org") ~= nil).toBe(true)
		t.expect(table.find(ids, "x@example.net") ~= nil).toBe(true)
		t.expect(table.find(ids, "dev@example.com") ~= nil).toBe(true)
		t.expect(table.find(ids, "e2e@example.invalid") ~= nil).toBe(true)
		if #bad > 0 then
			error(
				"fixture identities must be <name>@example.invalid (the tripwire relies on it):\n  "
					.. table.concat(bad, "\n  ")
			)
		end
	end)
end)
