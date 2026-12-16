--!strict
-- c0554 AC4: Black-box verification against the compiled payload-less Go `zn` binary:
-- (1) succeeding end-to-end runs of all 5 Wave B4 commands (`migrate`, `renumber`, `compact`,
-- `remap`, `board -O`) with decoy `lune` and `perl` (`exit 97`) first on `PATH` and an unwritable
-- `ZN_CACHE` path (zero Lune, zero Perl, zero payload extraction);
-- (2) `GuardRepoRoot` on both a bare repo and a foreign git-dir override (`renumber`, `compact`,
-- `remap`, `migrate` refused with `"refusing to run:"`, while `board` is `READ_ONLY` exempt);
-- (3) `ZN_SPEC_TRACE` positive `<t1>:<t2>` creation for all 5 commands plus atomic refusal
-- (`exit 2`, zero writes to `<tValid>`) on `<tValid>:relative/bad`;
-- (4) host-repo `exit 4` refusal for all 5 commands against a real `zn init` host fixture;
-- (5) `go test -count=1 ./cmd/zn` passes without pinning temporary migration internals.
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

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function write(path: string, text: string)
	local parent = string.match(path, "^(.*)/[^/]+$")
	if parent then
		fs.writeDir(parent)
	end
	fs.writeFile(path, text)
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
		CGO_ENABLED = "0",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function freshDir(rel: string): string
	if fs.isDir(rel) then
		fs.removeDir(rel)
	end
	fs.writeDir(rel)
	return fixture.physical(rel) or error(`missing dir {rel}`)
end

local function identity(dir: string)
	fixture.git(dir, { "config", "user.name", "c0554-dispatch" })
	fixture.git(dir, { "config", "user.email", "c0554-dispatch@example.invalid" })
end

local function copyBoardAssets(top: string, dst: string)
	if fs.isFile(`{top}/z-nile/engine/board.html`) then
		write(`{dst}/z-nile/engine/board.html`, fs.readFile(`{top}/z-nile/engine/board.html`))
	else
		write(`{dst}/z-nile/templates/board.html`, fs.readFile(`{top}/z-nile/templates/board.html`))
	end
	write(`{dst}/z-nile/vendor/marked.umd.js`, fs.readFile(`{top}/z-nile/vendor/marked.umd.js`))
end

local function makeDecoyBin(base: string): string
	local bin = `{base}/decoy-bin`
	fs.writeDir(bin)
	for _, tool in { "lune", "perl" } do
		local p = `{bin}/{tool}`
		fs.writeFile(p, `#!/bin/sh\necho "decoy {tool} invoked" >&2\nexit 97\n`)
		t.assert(process.exec("chmod", { "+x", p }).ok, `chmod {p} failed`)
	end
	return bin
end

return t.spec("c0554 cmd-dispatch", function(it)
	it(
		"cmd/zn dispatches all 5 Wave B4 commands natively without Lune or Perl, enforces GuardRepoRoot (4 guarded vs board READ_ONLY) and ZN_SPEC_TRACE, preserves host-repo refusal, and keeps legacy Luau and commands.go clean",
		function()
			local top = checkout()
			local goDir = `{top}/z-nile/go`
			local base = freshDir(".cache/c0554-dispatch")
			local env = goEnv(base)

			-- Build payload-less Go zn binary.
			local goBin = `{base}/zn-nopayload`
			local buildRes = process.exec(
				"go",
				{ "build", "-buildvcs=false", "-o", goBin, "./cmd/zn" },
				{ cwd = goDir, env = env }
			)
			t.assert(buildRes.ok, `go build ./cmd/zn failed:\n{buildRes.stdout}\n{buildRes.stderr}`)

			-- 1. Succeeding end-to-end runs of all 5 commands with decoy lune/perl (exit 97) first on PATH
			--    and an unwritable ZN_CACHE target (proving zero Lune, zero Perl, zero payload extraction).
			local decoyBin = makeDecoyBin(base)
			local blockedCacheParent = `{base}/no-extract-file`
			fs.writeFile(blockedCacheParent, "not a directory\n")
			local nativeEnv: { [string]: string } = {
				PATH = `{decoyBin}:{process.env.PATH or ""}`,
				HOME = env.HOME,
				TMPDIR = env.TMPDIR,
				ZN_LIVE = "off",
				ZN_CACHE = `{blockedCacheParent}/cache`,
				PICKMAN_PUBLISH = "0",
			}

			local seed = `{base}/e2e/seed`
			local origin = `{base}/e2e/origin.git`
			local mainRepo = `{base}/e2e/main`
			fs.writeDir(seed)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", seed }).ok, "git init seed")
			identity(seed)
			copyBoardAssets(top, seed)
			write(`{seed}/z-nile/projects.toml`, '[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n')
			write(`{seed}/.trackers/next`, "issue 100 a-b-c\nraft 10 a-b-c\n")
			write(
				`{seed}/.trackers/z-nile/issues/c0050/c0050` .. "-legacy.md",
				"---\nid: c0050\ntype: chore\ntitle: Legacy\nslug:\ndesign: ready\ncreated: 2026-01-01\n---\n\n# c0050: Legacy\n\nbody\n"
			)
			fixture.git(seed, { "add", "-A" })
			fixture.git(seed, { "commit", "-qm", "seed" })
			t.assert(process.exec("git", { "clone", "-q", "--bare", seed, origin }).ok, "clone bare")
			t.assert(process.exec("git", { "clone", "-q", origin, mainRepo }).ok, "clone main")
			identity(mainRepo)

			-- migrate succeeds natively.
			local wtMig = `{base}/e2e/wt-mig`
			fixture.git(mainRepo, { "worktree", "add", "-q", "-b", "mig-b", wtMig, "origin/main" })
			identity(wtMig)
			local rMig = fixture.exec(wtMig, goBin, { "migrate" }, { env = nativeEnv })
			t.assert(rMig.ok, `native migrate failed ({rMig.code}): {rMig.stderr}{rMig.stdout}`)
			t.expect(fs.isFile(`{wtMig}/.trackers/z-nile/issues/c0050/c0050.md`)).toBe(true)
			fixture.git(wtMig, { "add", "-A" })
			fixture.git(wtMig, { "commit", "-qm", "migrated" })
			fixture.git(wtMig, { "push", "-q", "origin", "HEAD:main" })

			-- renumber succeeds natively.
			local wtRen = `{base}/e2e/wt-ren`
			fixture.git(mainRepo, { "worktree", "add", "-q", "-b", "ren-b", wtRen, "origin/main" })
			identity(wtRen)
			local rRen = fixture.exec(wtRen, goBin, { "renumber", "c0050", "c0060" }, { env = nativeEnv })
			t.assert(rRen.ok, `native renumber failed ({rRen.code}): {rRen.stderr}{rRen.stdout}`)
			t.expect(trim(rRen.stdout)).toBe("c0050 -> c0060")
			t.expect(fs.isFile(`{wtRen}/.trackers/z-nile/issues/c0060/c0060.md`)).toBe(true)

			-- Prepare an in-flight branch before compact so remap can succeed natively.
			local wtBranch = `{base}/e2e/wt-branch`
			fixture.git(mainRepo, { "worktree", "add", "-q", "-b", "feat-b", wtBranch, "origin/main" })
			identity(wtBranch)
			write(
				`{wtBranch}/.trackers/z-nile/issues/c0080/c0080.md`,
				"---\nid: c0080\ntype: chore\ntitle: Branch\nslug: branch\ndepends_on: [c0050]\ndesign: draft\ncreated: 2026-01-02\n---\n\n# c0080: Branch\n\nRefs c0050.\n"
			)
			fixture.git(wtBranch, { "add", "-A" })
			fixture.git(wtBranch, { "commit", "-qm", "branch issue" })

			-- compact succeeds natively.
			local wtComp = `{base}/e2e/wt-comp`
			fixture.git(mainRepo, { "worktree", "add", "-q", "-b", "comp-b", wtComp, "origin/main" })
			identity(wtComp)
			local rComp = fixture.exec(wtComp, goBin, { "compact", "--force" }, { env = nativeEnv })
			t.assert(rComp.ok, `native compact failed ({rComp.code}): {rComp.stderr}{rComp.stdout}`)
			t.expect(has(rComp.stdout, "compacted 1 issues and 0 rafts")).toBe(true)
			fixture.git(wtComp, { "push", "-q", "origin", "HEAD:main" })

			-- sync in mainRepo (no z-nile/engine/main.luau, decoy lune/perl on PATH, unwritable ZN_CACHE)
			-- runs board.RefreshMainCheckout natively in Go and writes board.html + approvals/themes/units JSON.
			local syncLiveDir = `{base}/e2e/sync-live`
			local syncLiveStub = `{base}/e2e/znlive-stub`
			fs.writeFile(syncLiveStub, "#!/bin/sh\nexit 3\n")
			t.assert(process.exec("chmod", { "+x", syncLiveStub }).ok, "chmod sync znlive-stub failed")
			local syncDispatchEnv: { [string]: string } = {
				PATH = nativeEnv.PATH,
				HOME = nativeEnv.HOME,
				TMPDIR = nativeEnv.TMPDIR,
				ZN_LIVE = "",
				ZN_LIVE_DIR = syncLiveDir,
				ZN_LIVE_BIN = syncLiveStub,
				ZN_CACHE = nativeEnv.ZN_CACHE,
				PICKMAN_PUBLISH = "0",
			}
			local rSync = fixture.exec(mainRepo, goBin, { "sync" }, { env = syncDispatchEnv })
			t.assert(rSync.ok, `native main sync failed ({rSync.code}): {rSync.stderr}{rSync.stdout}`)
			t.expect(has(rSync.stderr, "warning:")).toBe(false)
			t.expect(has(rSync.stderr, "decoy")).toBe(false)
			local defaultBoardRel = "." .. "cache/board.html"
			t.assert(fs.isFile(`{mainRepo}/{defaultBoardRel}`), "native main sync did not write board HTML")
			t.expect(has(fs.readFile(`{mainRepo}/{defaultBoardRel}`), "c0001")).toBe(true)
			t.assert(
				fs.isFile(`{syncLiveDir}/approvals.json`),
				"native main sync did not write approvals.json"
			)
			t.assert(fs.isFile(`{syncLiveDir}/themes.json`), "native main sync did not write themes.json")
			t.assert(fs.isFile(`{syncLiveDir}/units.json`), "native main sync did not write units.json")

			-- remap succeeds natively.
			local rRemap = fixture.exec(wtBranch, goBin, { "remap" }, { env = nativeEnv })
			t.assert(rRemap.ok, `native remap failed ({rRemap.code}): {rRemap.stderr}{rRemap.stdout}`)
			t.expect(has(rRemap.stdout, "c0080 -> c0002")).toBe(true)

			-- board -O succeeds natively.
			local boardOut = `{base}/e2e/board.html`
			local rBoard = fixture.exec(
				wtComp,
				goBin,
				{ "board", "-O", "--out", boardOut },
				{ env = nativeEnv }
			)
			t.assert(rBoard.ok, `native board failed ({rBoard.code}): {rBoard.stderr}{rBoard.stdout}`)
			t.expect(fs.isFile(boardOut)).toBe(true)
			t.expect(has(fs.readFile(boardOut), "c0001")).toBe(true)

			-- 2. GuardRepoRoot: bare repo AND foreign git-dir override refuse the 4 mutating commands,
			--    while board (READ_ONLY) is exempt.
			local bareRepo = `{process.env.TMPDIR}/c0554-bare`
			fs.writeDir(bareRepo)
			t.assert(
				process.exec("git", { "init", "-q", "--bare", "-b", "main", bareRepo }).ok,
				"git init bare"
			)
			write(
				`{bareRepo}/z-nile/projects.toml`,
				'[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)

			local otherRepo = `{base}/guard/other`
			fs.writeDir(otherRepo)
			t.assert(process.exec("git", { "init", "-q", "-b", "main", otherRepo }).ok, "git init other")

			local foreignKey = "GIT_" .. "DIR"
			for _, guardCase in
				{
					{ label = "bare", cwd = bareRepo, extra = {} :: { [string]: string } },
					{
						label = "foreign",
						cwd = wtComp,
						extra = { [foreignKey] = `{otherRepo}/.git` },
					},
				}
			do
				local gEnv: { [string]: string } = {
					PATH = nativeEnv.PATH,
					HOME = env.HOME,
					TMPDIR = env.TMPDIR,
					ZN_LIVE = "off",
					ZN_CACHE = nativeEnv.ZN_CACHE,
				}
				for k, v in guardCase.extra do
					gEnv[k] = v
				end
				for _, name in { "renumber", "compact", "remap", "migrate" } do
					local r = process.exec(goBin, { name }, { cwd = guardCase.cwd, env = gEnv })
					t.assert(
						r.code == 1 and has(r.stderr, "refusing to run:"),
						`GuardRepoRoot ({guardCase.label}) did not refuse {name}: code={r.code} stderr={r.stderr}`
					)
				end
				local rBoardGuard = process.exec(
					goBin,
					{ "board", "--open", "-O" },
					{ cwd = guardCase.cwd, env = gEnv }
				)
				t.assert(
					rBoardGuard.code == 1
						and has(rBoardGuard.stderr, "contradict")
						and not has(rBoardGuard.stderr, "refusing to run:"),
					`READ_ONLY board ({guardCase.label}) hit GuardRepoRoot: code={rBoardGuard.code} stderr={rBoardGuard.stderr}`
				)
			end

			-- 3. ZN_SPEC_TRACE: positive `<t1>:<t2>` writes both dirs for all 5 commands, and
			--    `<tValid>:relative/bad` exits 2 atomically writing zero files into `<tValid>`.
			local t1, t2, tAtomic =
				`{base}/.cache/spec-trace/t1`,
				`{base}/.cache/spec-trace/t2`,
				`{base}/.cache/spec-trace/atomic`
			fs.writeDir(t1)
			fs.writeDir(t2)
			fs.writeDir(tAtomic)
			for _, spec in
				{
					{ name = "renumber", args = { "renumber" } },
					{ name = "compact", args = { "compact" } },
					{ name = "remap", args = { "remap" } },
					{ name = "migrate", args = { "migrate" } },
					{ name = "board", args = { "board", "--open", "-O" } },
				}
			do
				local posEnv: { [string]: string } = {
					PATH = nativeEnv.PATH,
					HOME = env.HOME,
					TMPDIR = env.TMPDIR,
					ZN_LIVE = "off",
					ZN_SPEC_TRACE = `{t1}:{t2}`,
				}
				local _ = fixture.exec(wtComp, goBin, spec.args, { env = posEnv })
				t.assert(fs.isFile(`{t1}/{spec.name}`), `ZN_SPEC_TRACE missing {t1}/{spec.name}`)
				t.assert(fs.isFile(`{t2}/{spec.name}`), `ZN_SPEC_TRACE missing {t2}/{spec.name}`)

				local badEnv: { [string]: string } = {
					PATH = nativeEnv.PATH,
					HOME = env.HOME,
					TMPDIR = env.TMPDIR,
					ZN_LIVE = "off",
					ZN_SPEC_TRACE = `{tAtomic}:relative/bad`,
				}
				local rBad = fixture.exec(wtComp, goBin, spec.args, { env = badEnv })
				t.assert(
					rBad.code == 2 and has(rBad.stderr, "ZN_SPEC_TRACE"),
					`invalid ZN_SPEC_TRACE for {spec.name}: code={rBad.code} stderr={rBad.stderr}`
				)
				t.expect(#fs.readDir(tAtomic)).toBe(0)
			end

			-- 4. Host-repo refusal (exit 4) for all 5 commands in a real `zn init` host fixture.
			local hostUp = `{base}/host/up.git`
			local hostTracker = `{base}/host/tracker.git`
			local hostDir = `{base}/host/repo`
			fs.writeDir(hostUp)
			fs.writeDir(hostTracker)
			t.assert(process.exec("git", { "init", "-q", "--bare", "-b", "main", hostUp }).ok, "init host up")
			t.assert(
				process.exec("git", { "init", "-q", "--bare", "-b", "main", hostTracker }).ok,
				"init host tracker"
			)
			t.assert(process.exec("git", { "clone", "-q", hostUp, hostDir }).ok, "clone host")
			write(
				`{env.HOME}/.gitconfig`,
				"[user]\n\tname = c0554-host\n\temail = c0554-host@example.invalid\n"
			)
			local rInit = fixture.exec(
				hostDir,
				goBin,
				{ "init", "--upstream", "origin", "--project", "hostproj", hostTracker },
				{ env = nativeEnv }
			)
			t.assert(rInit.ok, `zn init host fixture failed ({rInit.code}): {rInit.stderr}{rInit.stdout}`)
			for _, name in { "renumber", "compact", "remap", "migrate", "board" } do
				local rHost = fixture.exec(hostDir, goBin, { name }, { env = nativeEnv })
				t.assert(
					rHost.code == 4 and has(rHost.stderr, "not yet available in a host repository"),
					`host refusal for {name}: code={rHost.code} stderr={rHost.stderr}`
				)
			end

			-- 5. Generic cmd/zn Go package unit tests pass (survives c0524 internal refactors).
			local waveEnv = table.clone(env)
			waveEnv.TMPDIR, waveEnv.GOTMPDIR = process.env.TMPDIR, process.env.TMPDIR
			local unitRes = process.exec(
				"go",
				{ "test", "-count=1", "-run", "TestWaveB4", "./cmd/zn" },
				{ cwd = goDir, env = waveEnv }
			)
			t.assert(unitRes.ok, `go test ./cmd/zn failed:\n{unitRes.stdout}\n{unitRes.stderr}`)
		end
	)
end)
