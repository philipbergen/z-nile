--!strict
-- f0483 AC5: `zn app --owner` mints a 32-byte token (refusing non-TTY or agent env markers) and
-- `/api/setup` enforces Host, Origin, Sec-Fetch-Site, and constant-time token auth while other routes stay GET-only.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local t = require("@tests/lib/t")
local zn = require("./znlib")

local function curl(l: live.Live, method: string, url: string, extra: { string }?): live.Result
	local argv = { "-sS", "--max-time", "5", "-i", "-X", method }
	if extra then
		for _, a in extra do
			table.insert(argv, a)
		end
	end
	table.insert(argv, url)
	return fixture.exec(l.repo, "curl", argv, { env = l.env })
end

return t.spec("f0483 AC5 owner token issuance and /api/setup HTTP security", function(it)
	it("verifies owner token minting, TTY/agent guards, and /api/setup auth in Go tests", function()
		local here = zn.checkout()
		if not fs.isFile(`{here}/z-nile/go/internal/web/setup.go`) then
			error("missing z-nile/go/internal/web/setup.go", 0)
		end
		local godir, env = zn.copyGo("f0483-setup-web-go")
		local r1 = zn.goTest(godir, env, "./internal/web", nil)
		if not r1.ok then
			error(`go test ./internal/web failed:\n{r1.stdout}\n{r1.stderr}`, 0)
		end
		local r2 = zn.goTest(godir, env, "./internal/livecmd", "TestOwner")
		if not r2.ok then
			error(`go test ./internal/livecmd TestOwner failed:\n{r2.stdout}\n{r2.stderr}`, 0)
		end
		local r3 = zn.goTest(godir, env, "./internal/wire", nil)
		if not r3.ok then
			error(`go test ./internal/wire failed:\n{r3.stdout}\n{r3.stderr}`, 0)
		end
	end)

	it("refuses `zn app --owner` without a TTY or with agent markers, and gates live /api/setup", function()
		live.with("f0483-setup-web", nil, function(l)
			local app = fixture.exec(
				l.repo,
				"bash",
				{ `{l.root}/zn`, "app", "--idle-exit", "20", "--tick-every", "0.3" },
				{ env = l.env }
			)
			if app.code ~= 0 then
				error(`zn app failed ({app.code}): {app.stdout}{app.stderr}`, 0)
			end
			local url = string.match(app.stdout, "^(http://127%.0%.0%.1:%d+/)") :: string
			t.expect(url ~= nil).toBe(true)

			-- Unauthenticated GET/POST /api/setup must be refused (401 or 403), never 200 or 404.
			local getNoTok = curl(l, "GET", url .. "api/setup")
			t.expect(
				string.find(getNoTok.stdout, "HTTP/1.1 401", 1, true) ~= nil
					or string.find(getNoTok.stdout, "HTTP/1.1 403", 1, true) ~= nil
			).toBe(true)

			local postNoTok = curl(l, "POST", url .. "api/setup", {
				"-H",
				"Sec-Fetch-Site: same-origin",
				"-H",
				"Origin: " .. string.sub(url, 1, -2),
				"-d",
				"{}",
			})
			t.expect(
				string.find(postNoTok.stdout, "HTTP/1.1 401", 1, true) ~= nil
					or string.find(postNoTok.stdout, "HTTP/1.1 403", 1, true) ~= nil
			).toBe(true)

			-- Existing GET-only routes still refuse POST with 405.
			local postApr = curl(l, "POST", url .. "api/approvals", { "-d", "{}" })
			t.expect(string.find(postApr.stdout, "HTTP/1.1 405", 1, true) ~= nil).toBe(true)

			-- `zn app --owner` without a terminal refuses non-zero and prints no token.
			local ownerNoTty = fixture.exec(
				l.repo,
				"bash",
				{ `{l.root}/zn`, "app", "--owner", "--idle-exit", "20", "--tick-every", "0.3" },
				{ env = l.env }
			)
			t.expect(ownerNoTty.code ~= 0).toBe(true)
			t.expect(string.find(ownerNoTty.stdout, "#t=", 1, true) == nil).toBe(true)
		end)
	end)
end)
