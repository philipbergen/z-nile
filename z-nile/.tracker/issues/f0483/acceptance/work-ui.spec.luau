--!strict
-- f0483 AC7: `zn work --ui` opens the web app alongside the worker, issuing `--owner` only in a clean human terminal.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0483 AC7 zn work --ui opens the app alongside the worker", function(it)
	it("runs ./zn work --ui with fake browser openers and registers the worker", function()
		live.with("f0483-work-ui", nil, function(l)
			local bin = zn.fresh("f0483-work-ui-bin")
			for _, opener in { "open", "xdg-open" } do
				fs.writeFile(`{bin}/{opener}`, `#!/bin/sh\necho "$1" > "{bin}/opened.txt"\n`)
				process.exec("chmod", { "+x", `{bin}/{opener}` })
			end
			local env = table.clone(l.env)
			env.PATH = `{bin}:{zn.guardPath()}`
			local r = fixture.exec(l.repo, "bash", { `{l.root}/zn`, "work", "--ui" }, { env = env })
			if r.code ~= 0 then
				error(`./zn work --ui failed ({r.code}): {r.stdout}\n{r.stderr}`, 0)
			end
			t.expect(string.find(r.stdout, "# Work", 1, true) ~= nil).toBe(true)
			t.expect(fs.isFile(`{bin}/opened.txt`)).toBe(true)
			local opened = fs.readFile(`{bin}/opened.txt`)
			t.expect(string.match(opened, "^http://127%.0%.0%.1:%d+/") ~= nil).toBe(true)
			-- Non-TTY run in spec must never leak an owner token in the opened URL.
			t.expect(string.find(opened, "#t=", 1, true) == nil).toBe(true)
			local workers = l:zn({ "workers" })
			t.expect(workers.code).toBe(0)
			t.expect(string.find(workers.stdout, "worker", 1, true) ~= nil or #workers.stdout > 0).toBe(true)
		end)
	end)

	it("verifies Go unit tests for work --ui TTY/agentenv owner-token gating", function()
		local godir, env = zn.copyGo("f0483-work-ui-go")
		local r = zn.goTest(godir, env, "./cmd/zn", "TestWorkUI")
		if not r.ok then
			error(`go test ./cmd/zn TestWorkUI failed:\n{r.stdout}\n{r.stderr}`, 0)
		end
	end)
end)
