--!strict
-- f0481 AC3: on approvals/themes pokes, znlive reads facts without rebuilding them, never blocks poke or stream,
-- logs missing notify.toml or non-https webhook_url once without posting, and ignores units pokes and other events.
local fs = require("@lune/fs")
local live = require("@tests/lib/live")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local task = require("@lune/task")

local APPROVALS =
	'{"version":2,"at":10,"run":"20261129T010203Z-a1b2","scope":"","themes":[{"id":"alpha","project":".trackers/z-nile","title":"alpha","purpose":"","rafts":[{"id":"c0001","title":"First","single":true,"themes":["alpha"],"tickets":[{"id":"c0001","title":"First","hash":"abc123","why":"no approval (1 guesses)","place":"origin/main","idea":{"problem":"P","solution":"S"},"design":[],"extra":[],"comments":0,"fenced":[],"guesses":[],"reviews":[],"links":{}}]}]}]}'
local THEMES =
	'{"version":1,"at":10,"live":true,"approvalsScope":"","commit":"abc1234","themes":[{"id":"alpha","project":".trackers/z-nile","title":"alpha","purpose":"","counts":{"done":0,"flight":0,"approval":1,"owner":1,"open":0},"workers":[],"units":[{"id":"c0002","title":"Needs answer","stage":"idea","phase":"owner","holder":"","ids":["c0002"]}]}]}'

local function countSubstr(text: string, pat: string): number
	local n = 0
	local pos = 1
	while true do
		local i = string.find(text, pat, pos, true)
		if not i then
			break
		end
		n += 1
		pos = i + #pat
	end
	return n
end

local function waitLog(path: string, pat: string): string
	for _ = 1, 80 do
		if fs.isFile(path) then
			local txt = fs.readFile(path)
			if string.find(txt, pat, 1, true) then
				return txt
			end
		end
		task.wait(0.05)
	end
	return if fs.isFile(path) then fs.readFile(path) else ""
end

return t.spec("f0481 znlive notifier guards, non-blocking pokes, and single log messages", function(it)
	it("logs missing notify.toml once, logs non-https once, and never rebuilds facts", function()
		live.with("f0481-live-notify", nil, function(l)
			fs.writeDir(l.state)
			fs.writeFile(`{l.state}/approvals.json`, APPROVALS)
			fs.writeFile(`{l.state}/themes.json`, THEMES)
			local start = l:zn({ "emit", "poke-setup" })
			t.expect(start.code).toBe(0)

			-- Missing notify.toml: multiple approvals/themes pokes log why once and never write notified.tsv
			t.expect(l:zn({ "poke", "--reason", "approvals" }).code).toBe(0)
			t.expect(l:zn({ "poke", "--reason", "themes" }).code).toBe(0)
			t.expect(l:zn({ "poke", "--reason", "approvals" }).code).toBe(0)
			local log1 = waitLog(`{l.state}/daemon.log`, "notify.toml")
			t.expect(countSubstr(log1, "notify.toml")).toBe(1)
			t.expect(fs.isFile(`{l.state}/notified.tsv`)).toBe(false)
			t.expect(fs.readFile(`{l.state}/approvals.json`)).toBe(APPROVALS)
			t.expect(fs.readFile(`{l.state}/themes.json`)).toBe(THEMES)

			-- Non-https webhook_url: multiple pokes log why once and never post
			fs.writeFile(`{l.state}/notify.toml`, 'webhook_url = "http://127.0.0.1:18080/hook"\n')
			t.expect(l:zn({ "poke", "--reason", "approvals" }).code).toBe(0)
			t.expect(l:zn({ "poke", "--reason", "themes" }).code).toBe(0)
			local log2 = waitLog(`{l.state}/daemon.log`, "https://")
			t.expect(countSubstr(log2, "https://")).toBe(1)
			t.expect(fs.isFile(`{l.state}/notified.tsv`)).toBe(false)
		end)
	end)

	it("ignores units pokes and non-poke events without touching notify config", function()
		live.with("f0481-live-notify-quiet", nil, function(l)
			fs.writeDir(l.state)
			fs.writeFile(`{l.state}/approvals.json`, APPROVALS)
			fs.writeFile(`{l.state}/themes.json`, THEMES)
			local pidRes = process.exec("sh", { "-c", "sleep 30 </dev/null >/dev/null 2>&1 & echo $!" })
			local pid = tonumber((string.gsub(pidRes.stdout, "%s+", ""))) :: number
			t.expect(l:zn({ "register", "--worker", "w1", "--cli", "fake", "--pid", tostring(pid) }).code)
				.toBe(0)
			t.expect(l:zn({ "claim", "--worker", "w1", "--unit", "c0001", "--activity", "code" }).code)
				.toBe(0)
			t.expect(l:zn({ "release", "--worker", "w1", "--unit", "c0001", "--outcome", "done" }).code)
				.toBe(0)
			t.expect(l:zn({ "emit", "review-filed" }).code).toBe(0)
			t.expect(l:zn({ "poke", "--reason", "units" }).code).toBe(0)
			task.wait(0.2)
			local log = if fs.isFile(`{l.state}/daemon.log`) then fs.readFile(`{l.state}/daemon.log`) else ""
			t.expect((string.find(log, "notify.toml", 1, true))).toBe(nil)
			t.expect(fs.isFile(`{l.state}/notified.tsv`)).toBe(false)
			process.exec("kill", { tostring(pid) })
		end)
	end)
end)
