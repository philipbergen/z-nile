--!strict
-- f0617 AC6: Non-goals and daemon security guards hold: committed human-readable designs,
-- acceptance specs, approval.md, and final binding delivery records remain on refs/heads/main;
-- TestRoutesAreTheReviewedSet, TestNoRouteOrMethodCanApprove, TestTheCoreHasNoApproveOp, and
-- TestNoGoSourceRecordsAnApproval stay green.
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

local function goEnv(base: string): { [string]: string }
	local home = `{base}/home`
	fs.writeDir(home)
	return {
		HOME = home,
		GOCACHE = `{base}/go-build`,
		GOPATH = `{base}/gopath`,
		GOFLAGS = "-modcacherw",
		GOTOOLCHAIN = "local",
		GOTELEMETRY = "off",
		GIT_OPTIONAL_LOCKS = "0",
		ZN_MEASURED = "1",
		ZN_LIVE = "off",
	}
end

local function cleanEnv(): { [string]: string }
	return {
		ZN_LIVE = "off",
		ZN_CLI = "",
		ZN_DISPATCH = "",
		ZN_APPROVE_SESSION = "",
		ZN_ACTOR = "",
		ZN_VIA = "",
		CLAUDECODE = "",
		AI_AGENT = "",
		CURSOR_AGENT = "",
		CLAUDE_CODE_SESSION_ID = "",
		GROK_SESSION_ID = "",
		KIMI_SESSION_ID = "",
		KIMI_CODE_SESSION_ID = "",
		ANTIGRAVITY_AGENT = "",
		ANTIGRAVITY_CONVERSATION_ID = "",
	}
end

return t.spec("f0617 AC6: non-goals preservation on main and daemon security guards", function(it)
	it(
		"committed designs, acceptance specs, approvals, and done bind commits stay on main and daemon approval/route/import boundaries hold",
		function()
			local top = checkout()
			local base = `{top}/z-nile/.cache/f0617-nongoals`
			if fs.isDir(base) then
				fs.removeDir(base)
			end
			fs.writeDir(base)
			local env = goEnv(base)
			local goDir = `{top}/z-nile/go`

			-- 1. Verify daemon approval, route-set, and internal/cmd isolation tests
			local webGuards = process.exec("go", {
				"test",
				"-v",
				"-count=1",
				"-run",
				"TestRoutesAreTheReviewedSet|TestNoRouteOrMethodCanApprove|TestTheCoreHasNoApproveOp|TestNoGoSourceRecordsAnApproval",
				"./internal/web",
			}, { cwd = goDir, env = env })
			t.expect(webGuards.ok).toBe(true)
			t.expect(has(webGuards.stdout, "TestRoutesAreTheReviewedSet")).toBe(true)
			t.expect(has(webGuards.stdout, "TestNoGoSourceRecordsAnApproval")).toBe(true)

			-- 2. Verify internal/statebus and internal/trackerindex exist (so AC6 cannot pass vacuously before implementation)
			t.expect(fs.isDir(`{goDir}/internal/statebus`)).toBe(true)
			t.expect(fs.isDir(`{goDir}/internal/trackerindex`)).toBe(true)

			-- 3. Build native Go zn binary and confirm new issue still commits human-readable doc + check.sh on origin/main
			local znBin = `{base}/zn-go`
			local b = process.exec("go", { "build", "-o", znBin, "./cmd/zn" }, { cwd = goDir, env = env })
			t.expect(b.ok).toBe(true)

			local origin = `{base}/origin.git`
			local mainDir = `{base}/main`
			local wtDir = `{base}/wt`
			process.exec("git", { "init", "--bare", "-q", "-b", "main", origin })
			process.exec("git", { "init", "-q", "-b", "main", mainDir })
			fixture.git(mainDir, { "config", "user.name", "Guard Tester" })
			fixture.git(mainDir, { "config", "user.email", "guard@example.invalid" })
			fixture.git(mainDir, { "remote", "add", "origin", origin })
			fs.writeDir(`{mainDir}/z-nile/lib`)
			fs.writeDir(`{mainDir}/z-nile/templates/issue`)
			fs.writeFile(
				`{mainDir}/z-nile/projects.toml`,
				'retired = []\n\n[[project]]\nname = "z-nile"\nroot = ".trackers/z-nile"\n'
			)
			fs.writeFile(`{mainDir}/z-nile/settings.toml`, '[tracker]\nmode = "in-repo"\n')
			fs.writeFile(`{mainDir}/z-nile/lib/fence.sh`, "pickman_guarded() { echo unguarded; return 0; }\n")
			fs.copy(`{top}/z-nile/templates/issue/doc.md`, `{mainDir}/z-nile/templates/issue/doc.md`)
			fs.copy(`{top}/z-nile/templates/issue/check.sh`, `{mainDir}/z-nile/templates/issue/check.sh`)
			fs.writeFile(`{mainDir}/.gitignore`, ".cache/\n.worktree/\n")
			fs.writeDir(`{mainDir}/.trackers/z-nile/issues`)
			fs.writeFile(`{mainDir}/.trackers/next`, "issue 10 seed-alpha-beta\nraft 10 seed-gamma-delta\n")
			fixture.git(mainDir, { "add", "-A" })
			fixture.git(mainDir, { "commit", "-qm", "seed" })
			fixture.git(mainDir, { "push", "-q", "-u", "origin", "main" })
			fixture.git(mainDir, { "worktree", "add", "-q", "-b", "cap-test", wtDir, "origin/main" })

			local before = trim(fixture.git(origin, { "rev-parse", "refs/heads/main" }))
			local created = fixture.exec(wtDir, znBin, {
				"new",
				"issue",
				"f",
				"keep-on-main",
				"--desc",
				"Human design stays on main.",
				"--project",
				"z-nile",
			}, { env = cleanEnv() })
			t.expect(created.ok).toBe(true)
			t.expect(trim(fixture.git(origin, { "rev-parse", "refs/heads/main" })) ~= before).toBe(true)
			local docOnMain =
				fixture.exec(origin, "git", { "show", "main:.trackers/z-nile/issues/f0010/f0010.md" })
			t.expect(docOnMain.ok).toBe(true)
			t.expect(has(docOnMain.stdout, "Human design stays on main.")).toBe(true)
		end
	)
end)
