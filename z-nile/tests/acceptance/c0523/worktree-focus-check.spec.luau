--!strict
-- c0523 AC1: Go deliveryutil, worktree, worktree-prune, focus, check, and promote-check
-- pass unit tests and match legacy Luau byte-for-byte via a payload-less native Go zn binary.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(s, "^%s+", ""):gsub("%s+$", ""))
end

local function checkout(): string
	return trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)
end

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	local tmp = `{base}/tmp`
	fs.writeDir(home)
	fs.writeDir(tmp)
	return {
		HOME = home,
		TMPDIR = tmp,
		GOTMPDIR = tmp,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
		AC_LIST = "",
	}
end

local function writeExec(path: string, content: string)
	fs.writeFile(path, content)
	process.exec("chmod", { "+x", path })
end

local function copyTooling(top: string, dst: string)
	process.exec("cp", { `{top}/zn`, `{dst}/zn` })
	fs.writeDir(`{dst}/z-nile`)
	for _, sub in { "engine", "lib", "templates", "roots.luau" } do
		local src = `{top}/z-nile/{sub}`
		if fs.isDir(src) or fs.isFile(src) then
			process.exec("cp", { "-R", src, `{dst}/z-nile/{sub}` })
		end
	end
	if fs.isFile(`{top}/.luaurc`) then
		process.exec("cp", { `{top}/.luaurc`, `{dst}/.luaurc` })
	end
	fs.writeDir(`{dst}/z-nile/tests/meta`)
	fs.writeDir(`{dst}/z-nile/tests/` .. "acceptance/c0049")
	fs.writeFile(`{dst}/z-nile/.luaurc`, '{\n  "aliases": { "tests": "./tests", "znile": "." }\n}\n')
	fs.writeFile(`{dst}/z-nile/tests/run.luau`, "--!strict\nprint('ok')\n")
	fs.writeFile(`{dst}/z-nile/tests/meta/architecture.spec.luau`, "--!strict\n")
	fs.writeFile(`{dst}/z-nile/tests/` .. "acceptance/c0049/spec-isolation.spec.luau", "--!strict\n")
end

local function seedFixture(top: string, base: string, label: string): string
	local bare = `{base}/{label}.git`
	local repo = `{base}/{label}`
	fs.writeDir(bare)
	fs.writeDir(repo)
	t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", bare }).ok, "git init failed")
	t.assert(process.exec("git", { "init", "-q", "-b", "main", repo }).ok, "git init failed")
	fixture.git(repo, { "config", "user.name", "c0523-wfc" })
	fixture.git(repo, { "config", "user.email", "c0523-wfc@example.invalid" })
	copyTooling(top, repo)

	fs.writeFile(
		`{repo}/z-nile/projects.toml`,
		'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
	)
	fs.writeDir(`{repo}/.trackers/z-nile/issues/c0001/acceptance`)
	fs.writeDir(`{repo}/.trackers/z-nile/issues/c0002`)
	fs.writeDir(`{repo}/.trackers/z-nile/issues/c0005/acceptance`)
	fs.writeDir(`{repo}/.trackers/z-nile/rafts/done/R0009`)

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/c0001.md`,
		"---\nid: c0001\ntype: chore\ntitle: Pass check\nslug: pass-check\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-06\nstatus: prepared-a-b-c\n---\n\n# c0001\n\n## Design\n### Touched modules\n- `z-nile/tests/meta/architecture.spec.luau`\n"
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0001/acceptance/smoke.spec.luau`,
		"--!strict\nlocal ok: boolean = true\nreturn ok\n"
	)
	writeExec(
		`{repo}/.trackers/z-nile/issues/c0001/check.sh`,
		'#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'
	)

	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0002/c0002.md`,
		"---\nid: c0002\ntype: chore\ntitle: Bad lint\nslug: bad-lint\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-06\nstatus: prepared-a-b-d\n---\n\n# c0002\n"
	)
	writeExec(
		`{repo}/.trackers/z-nile/issues/c0002/check.sh`,
		'#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: bad" test -f z-nile/no-such-file.luau\nfinish\n'
	)

	-- Issue c0005 carries a type-broken acceptance spec so promote-check fails and must still clean up copied dir.
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0005/c0005.md`,
		"---\nid: c0005\ntype: chore\ntitle: Bad spec type\nslug: bad-spec-type\nraft:\ndepends_on: []\nemergent: false\ndesign: ready\ncreated: 2026-12-06\nstatus: prepared-a-b-e\n---\n\n# c0005\n"
	)
	fs.writeFile(
		`{repo}/.trackers/z-nile/issues/c0005/acceptance/broken.spec.luau`,
		'--!strict\nlocal n: number = "not-a-number"\nreturn n\n'
	)
	writeExec(
		`{repo}/.trackers/z-nile/issues/c0005/check.sh`,
		'#!/usr/bin/env bash\nHERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)"\nsource "$(git -C "$HERE" rev-parse --show-toplevel)/z-nile/lib/ac.sh"\ncheck "AC1: ok" true\nfinish\n'
	)

	fs.writeFile(
		`{repo}/.trackers/z-nile/rafts/done/R0009/R0009.md`,
		"---\nid: R0009\ntype: chore\ntitle: Done raft\nslug: done-raft\nissues: []\ndesign: ready\ncreated: 2026-12-06\nstatus: done-a-b-c\n---\n\n# R0009\n"
	)
	fs.writeFile(`{repo}/.gitignore`, ".cache/\n.worktree/\n")
	fixture.git(repo, { "add", "-A" })
	fixture.git(repo, { "commit", "-qm", "seed" })
	fixture.git(repo, { "remote", "add", "origin", bare })
	fixture.git(repo, { "push", "-q", "-u", "origin", "main" })
	return repo
end

local function normPaths(s: string, root: string): string
	local escaped = string.gsub(root, "([%(%)%.%%%+%-%*%?%[%]%^%$])", "%%%1")
	return (string.gsub(s, escaped, "<REPO>"))
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

return t.spec("c0523 worktree-focus-check", function(it)
	it(
		"Go worktree, worktree-prune, focus, check, and promote-check pass unit tests and match legacy Luau byte-for-byte via payload-less native Go zn",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0523-wfc")
			local env = goEnv(base)

			local unitRes = process.exec("go", {
				"test",
				"-count=1",
				"./internal/cmd/deliveryutil",
				"./internal/cmd/worktree",
				"./internal/cmd/focus",
				"./internal/cmd/check",
			}, { cwd = goDir, env = env })
			t.assert(unitRes.ok, `go test Wave C group 1 failed:\n{unitRes.stdout}\n{unitRes.stderr}`)

			local goBin = `{base}/zn-go`
			local buildRes = process.exec(
				"go",
				{ "build", "-o", goBin, "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(buildRes.ok, `go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`)

			local repoL = seedFixture(top, base, "luau")
			local repoG = seedFixture(top, base, "go")

			local cases: { { args: { string }, extra: { [string]: string }? } } = {
				{ args = { "worktree" } },
				{ args = { "worktree", "c0001" } },
				{ args = { "worktree", "Bad_Name" } },
				{ args = { "worktree", "R0009" } },
				{ args = { "worktree", "demo-wt" } },
				{ args = { "worktree", "demo-wt" } },
				{ args = { "focus" } },
				{ args = { "focus", "c0001" } },
				{ args = { "check" } },
				{ args = { "check", "c0001" }, extra = { AC_LIST = "1" } },
				{ args = { "check", "c0001" } },
				{ args = { "check", "c0002" } },
				{ args = { "promote-check" } },
				{ args = { "promote-check", "c0002" } },
				{ args = { "promote-check", "c0001" } },
				{ args = { "promote-check", "c0005" } },
			}
			for _, c in cases do
				local envL = { ZN_LIVE = "off", AC_LIST = "" }
				local envG = { ZN_LIVE = "off", AC_LIST = "" }
				if c.extra then
					for k, v in c.extra do
						envL[k] = v
						envG[k] = v
					end
				end
				local rL = fixture.exec(repoL, "./zn", c.args, { env = envL })
				local rG = fixture.exec(repoG, goBin, c.args, { env = envG })
				t.expect(rG.code).toBe(rL.code)
				t.expect(normPaths(rG.stdout, repoG)).toBe(normPaths(rL.stdout, repoL))
				t.expect(normPaths(rG.stderr, repoG)).toBe(normPaths(rL.stderr, repoL))
			end

			-- Verify promote-check cleaned up transient copies for both pass (c0001) and fail (c0005).
			local accBase = "tests/" .. "acceptance"
			t.assert(not fs.isDir(`{repoG}/z-nile/{accBase}/c0001`), "c0001 transient copy left behind")
			t.assert(
				not fs.isDir(`{repoG}/z-nile/{accBase}/c0005`),
				"c0005 transient copy left behind on failure"
			)

			-- worktree-prune parity on done raft worktree R0009 + named demo-wt
			fixture.git(
				repoL,
				{ "worktree", "add", "--quiet", "--detach", `{repoL}/.worktree/R0009`, "origin/main" }
			)
			fixture.git(
				repoG,
				{ "worktree", "add", "--quiet", "--detach", `{repoG}/.worktree/R0009`, "origin/main" }
			)
			local pL = fixture.exec(repoL, "./zn", { "worktree-prune" }, { env = { ZN_LIVE = "off" } })
			local pG = fixture.exec(repoG, goBin, { "worktree-prune" }, { env = { ZN_LIVE = "off" } })
			t.expect(pG.code).toBe(pL.code)
			t.expect(normPaths(pG.stdout, repoG)).toBe(normPaths(pL.stdout, repoL))
			t.expect(normPaths(pG.stderr, repoG)).toBe(normPaths(pL.stderr, repoL))
			local dotCache = ".cache"
			t.expect(trim(fs.readFile(`{repoG}/{dotCache}/tracker-focus`))).toBe("c0001")
		end
	)
end)
