--!strict
-- c0489 behavioral acceptance specs (AC4, AC5, AC6, AC7).
-- Requires only @tests/lib/* and @lune/* (c0460); verifies Go host unification, meta-architecture, historical readers, and docs.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("Go host unification, meta-architecture, history compatibility, and docs", function(it)
	it(
		"AC4: Go host uses .trackers folder and allows tracked in-repo .trackers when projects.toml is tracked",
		function()
			local frontGo = fs.readFile(`{TOP}/z-nile/go/internal/host/front.go`)
			t.expect(has(frontGo, 'trackerFolder = ".trackers"')).toBe(true)
			local initGo = fs.readFile(`{TOP}/z-nile/go/internal/host/init.go`)
			t.expect(has(initGo, '".trackers/"')).toBe(true)
			t.expect(has(initGo, '".trackers/next"')).toBe(true)
			local unusualGo = fs.readFile(`{TOP}/z-nile/go/internal/host/unusual.go`)
			t.expect(has(unusualGo, 'spec+".trackers"')).toBe(true)
			-- Running ./zn audit inside this in-repo .trackers/ checkout must not trip CheckHost tracked-zn-folder refusal
			local znRes = process.exec("bash", { "zn", "audit" }, { cwd = TOP })
			t.expect(znRes.ok).toBe(true)
			t.expect(has(znRes.stdout .. znRes.stderr, "tracked-zn-folder")).toBe(false)
		end
	)

	it(
		"AC5: meta-architecture specs read <home>/architecture.md and check.sh ignores **/.trackers/**",
		function()
			local meta = fs.readFile(`{TOP}/pickman/tests/meta/architecture.spec.luau`)
			t.expect(has(meta, 'fs.readFile("architecture.md")')).toBe(true)
			t.expect(has(meta, 'fs.readFile(".tracker/architecture.md")')).toBe(false)
			local checkSh = fs.readFile(`{TOP}/z-nile/check.sh`)
			t.expect(has(checkSh, "--ignore='**/.trackers/**'")).toBe(true)
			local homeLib = fs.readFile(`{TOP}/z-nile/tests/lib/home.luau`)
			t.expect(has(homeLib, "{p.home}/architecture.md")).toBe(true)
		end
	)

	it(
		"AC6: historical readers stay compatible across tracker/, <project>/.tracker/, and .trackers/<project>/",
		function()
			local metrics = process.exec("bash", { "zn", "metrics" }, { cwd = TOP })
			t.expect(metrics.ok).toBe(true)
			local lessons = process.exec("bash", { "zn", "lessons", "--check" }, { cwd = TOP })
			t.expect(lessons.ok).toBe(true)
		end
	)

	it("AC7: AGENTS.md, README, and skills document .trackers/<project>/ and home docs", function()
		local agents = fs.readFile(`{TOP}/AGENTS.md`)
		t.expect(has(agents, ".trackers/")).toBe(true)
		t.expect(has(agents, "arcade/architecture.md")).toBe(true)
		local readme = fs.readFile(`{TOP}/z-nile/README.md`)
		t.expect(has(readme, ".trackers/")).toBe(true)
		local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
		t.expect(has(rules, ".trackers/")).toBe(true)
		local review = fs.readFile(`{TOP}/z-nile/skills/zz-review/SKILL.md`)
		t.expect(has(review, ".trackers/**/check.sh")).toBe(true)
		local portalArch = fs.readFile(`{TOP}/portal/skills/portal-arch/SKILL.md`)
		t.expect(has(portalArch, "portal/architecture.md")).toBe(true)
		t.expect(has(portalArch, "portal/game-design.md")).toBe(true)
	end)
end)
