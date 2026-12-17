--!strict
-- c0610 AC2: .metadata_never_index and com.apple.metadata:com_apple_backup_excludeItem xattr
-- are stamped symlink-safely (without sudo or tmutil) on .worktree by zn worktree (Luau and Go)
-- and on .cache by z-nile/check.sh and z-nile/lib/fence.sh.
local engine = require("@tests/lib/engine")
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
local HERE = fixture.physical(".") :: string
local BASE = `{HERE}/.cache/c0610-stamp`
local BACKUP_ATTR = "com.apple.metadata:com_apple_backup_excludeItem"

local function writeExec(path: string, body: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, body)
	t.assert(process.exec("chmod", { "+x", path }).ok, `chmod +x {path} failed`)
end

local function assertStamped(dir: string, label: string)
	local marker = `{dir}/.metadata_never_index`
	t.assert(fs.isFile(marker), `{label}: missing {marker}`)
	t.assert(not process.exec("test", { "-L", marker }).ok, `{label}: {marker} must not be a symlink`)
	if process.os == "macos" then
		local r = process.exec("xattr", { "-s", "-px", BACKUP_ATTR, dir })
		t.assert(r.ok, `{label}: missing {BACKUP_ATTR} on {dir}: {r.stderr}`)
		local hex = string.lower((string.gsub(r.stdout, "%s+", "")))
		-- Binary plist encoding of "com.apple.backupd" begins with bplist00 and embeds the ASCII string.
		t.assert(
			string.sub(hex, 1, 16) == "62706c6973743030"
				and string.find(hex, "636f6d2e6170706c652e6261636b757064", 1, true) ~= nil,
			`{label}: unexpected backup exclude xattr hex: {hex}`
		)
	end
end

-- c0524 override: `withGo` copies z-nile/go too, the Luau engine's Go form, which is what tells the Go zn a fixture is a
-- z-nile checkout (an in-repo tracker), as engine/ did; the gate's fixture goes without it, as it went without Go before
local function copyTooling(top: string, dst: string, withGo: boolean?)
	t.assert(process.exec("cp", { `{top}/zn`, `{dst}/zn` }).ok, "cp zn")
	if fs.isFile(`{top}/.luaurc`) then
		t.assert(process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` }).ok, "cp .luaurc")
	end
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in
		{
			".luaurc",
			"check.sh",
			"affected.luau",
			"roots.luau",
			"settings.luau",
			"settings.toml",
			"lib",
			if withGo then "go" else "",
		}
	do
		if sub == "" then
			continue
		end
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			t.assert(process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` }).ok, `cp {sub}`)
		end
	end
end

local function seedRepo(name: string, withGo: boolean?): string
	local bare = `{BASE}/{name}.git`
	local repo = `{BASE}/{name}`
	fs.writeDir(bare)
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok, "init bare")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "init repo")
	fixture.git(repo, { "config", "user.name", "c0610" })
	fixture.git(repo, { "config", "user.email", "c0610@example.invalid" })
	copyTooling(TOP, repo, withGo)
	engine.registry(repo)
	engine.roots(repo)
	fs.writeFile(`{repo}/.gitignore`, ".cache/\n.worktree/\n")
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-qm", "seed" })
	fixture.git(repo, { "remote", "add", "origin", bare })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	return repo
end

return t.spec("c0610 metadata_never_index and backup exclude xattr stamping", function(it)
	it(
		"AC2: zn worktree (Luau and Go) stamps .worktree with .metadata_never_index and backup xattr",
		function()
			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			fs.writeDir(BASE)

			-- Luau ./zn worktree
			local repoL = seedRepo("wt-luau", true)
			local rL = fixture.exec(repoL, "./zn", { "worktree", "demo-stamp" }, {
				env = { ZN_LIVE = "off", PICKMAN_PUBLISH = "0" },
			})
			t.assert(rL.ok, `luau worktree failed: {rL.stderr}{rL.stdout}`)
			assertStamped(`{repoL}/.worktree`, "luau worktree")
			-- Reusing an existing worktree succeeds idempotently.
			local rL2 = fixture.exec(repoL, "./zn", { "worktree", "demo-stamp" }, {
				env = { ZN_LIVE = "off", PICKMAN_PUBLISH = "0" },
			})
			t.assert(rL2.ok, `luau worktree reuse failed: {rL2.stderr}`)
			assertStamped(`{repoL}/.worktree`, "luau worktree reuse")

			-- Native Go zn worktree (reuses preserved home .cache/go-build so repeat runs stay fast)
			local goBin = `{BASE}/zn-go`
			local goTmp = `{BASE}/tmp`
			fs.writeDir(goTmp)
			local goEnv = {
				GOCACHE = `{HERE}/.cache/go-build`,
				GOPATH = `{BASE}/gopath`,
				TMPDIR = goTmp,
				GOTMPDIR = goTmp,
				GOFLAGS = "-modcacherw",
				GOTOOLCHAIN = "local",
				GOTELEMETRY = "off",
				ZN_LIVE = "off",
			}
			local build = process.exec("go", { "build", "-o", goBin, "./cmd/zn" }, {
				cwd = `{TOP}/z-nile/go`,
				env = goEnv,
			})
			t.assert(build.ok, `go build ./cmd/zn failed: {build.stderr}{build.stdout}`)

			local repoG = seedRepo("wt-go", true)
			local rG = fixture.exec(repoG, goBin, { "worktree", "demo-stamp" }, {
				env = { ZN_LIVE = "off", PICKMAN_PUBLISH = "0" },
			})
			t.assert(rG.ok, `go worktree failed: {rG.stderr}{rG.stdout}`)
			assertStamped(`{repoG}/.worktree`, "go worktree")
		end
	)

	it(
		"AC2: check.sh and fence.sh stamp .cache directories symlink-safely and refuse symlinked targets",
		function()
			local repo = seedRepo("cache-stamp")
			local cache = ".cache"
			local victim = `{BASE}/symlink-victim.txt`
			fs.writeFile(victim, "untouched")

			-- Plant a symlink at .cache/.metadata_never_index before fencing: must be replaced without writing victim.
			fs.writeDir(`{repo}/{cache}`)
			t.assert(
				process.exec("ln", { "-s", victim, `{repo}/{cache}/.metadata_never_index` }).ok,
				"symlink marker"
			)

			local fRes = process.exec(
				"bash",
				{ "-c", 'source "$1" && pickman_fence "$2"', "_", `{TOP}/z-nile/lib/fence.sh`, repo },
				{ cwd = repo }
			)
			t.assert(fRes.ok, `pickman_fence failed: {fRes.stderr}{fRes.stdout}`)
			assertStamped(`{repo}/{cache}`, "fence.sh .cache")
			t.expect(fs.readFile(victim)).toBe("untouched")

			-- zn_stamp_no_index refuses a symlinked directory and leaves its target untouched.
			local targetDir = `{BASE}/real-dir-target`
			fs.writeDir(targetDir)
			local linkDir = `{BASE}/link-dir`
			t.assert(process.exec("ln", { "-s", targetDir, linkDir }).ok, "symlink dir")
			local sRefuse = process.exec(
				"bash",
				{ "-c", 'source "$1" && zn_stamp_no_index "$2"', "_", `{TOP}/z-nile/lib/scratch.sh`, linkDir },
				{ cwd = BASE }
			)
			t.expect(sRefuse.ok).toBe(false)
			t.expect(fs.isFile(`{targetDir}/.metadata_never_index`)).toBe(false)

			-- Stubbed check.sh stamps root .cache and picked home .cache without sudo or tmutil.
			local gateRepo = seedRepo("gate-stamp")
			fs.writeDir(`{gateRepo}/z-nile/tests/tooling`)
			fs.writeDir(`{gateRepo}/bin`)
			fs.writeDir(`{gateRepo}/home/.lune/.typedefs/0.10.5`)
			local decoyFail = "#!/bin/sh\necho 'must not run' >&2; exit 99\n"
			writeExec(`{gateRepo}/bin/sudo`, decoyFail)
			writeExec(`{gateRepo}/bin/tmutil`, decoyFail)
			for _, tool in { "stylua", "selene", "luau-lsp" } do
				writeExec(`{gateRepo}/bin/{tool}`, "#!/bin/sh\nexit 0\n")
			end
			writeExec(
				`{gateRepo}/bin/curl`,
				'#!/bin/sh\no=; while [ $# -gt 0 ]; do [ "$1" = -o ] && o=$2; shift; done; echo "-- defs" > "$o"\n'
			)
			writeExec(
				`{gateRepo}/bin/lune`,
				'#!/bin/sh\nif [ "$1" = --version ]; then echo "lune 0.10.5"; exit 0; fi\n'
					.. 'if [ "$2" = z-nile/roots ] && [ "$4" = --projects ]; then printf "z-nile\\tz-nile\\t.trackers/z-nile\\n"; exit 0; fi\n'
					.. 'if [ "$2" = z-nile/roots ] && [ "$4" = --luau-dirs ]; then echo "z-nile"; exit 0; fi\n'
					.. 'if [ "$2" = z-nile/affected ]; then echo "no"; exit 0; fi\n'
					.. "exit 0\n"
			)
			local gRes = process.exec("bash", { "z-nile/check.sh", "--project", "z-nile", "--static" }, {
				cwd = gateRepo,
				env = {
					PATH = `{gateRepo}/bin:{process.env.PATH or ""}`,
					HOME = `{gateRepo}/home`,
					ZN_MEASURED = "1",
					ZN_LIVE = "off",
				},
			})
			t.assert(gRes.ok, `stubbed check.sh failed: {gRes.stdout}{gRes.stderr}`)
			assertStamped(`{gateRepo}/{cache}`, "check.sh root .cache")
			assertStamped(`{gateRepo}/z-nile/{cache}`, "check.sh z-nile .cache")

			if fs.isDir(BASE) then
				fs.removeDir(BASE)
			end
			t.expect(fs.isDir(BASE)).toBe(false)
		end
	)
end)
