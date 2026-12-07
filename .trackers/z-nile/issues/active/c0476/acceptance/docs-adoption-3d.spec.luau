--!strict
-- c0476 AC4: SETUP.md and z-nile/README.md add a standalone repository adoption guide and a 3D
-- <game>/.models.toml override configuration recipe, and the documented TOML recipe resolves via
-- `./zn model` in a fixture repository. Requires only @lune/* and @tests/lib/*.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function read(rel: string): string
	return fs.readFile(`{TOP}/{rel}`)
end

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

local function section(text: string, heading: string): string
	local a, b = string.find(text, `\n## {heading}\n`, 1, true)
	t.assert(a ~= nil, `missing section "## {heading}"`)
	local nxt = string.find(text, "\n## ", (b :: number) + 1, true)
	return string.sub(text, (a :: number) + 1, if nxt then nxt - 1 else #text)
end

local function issueDoc(id: string, risk: string): string
	return `---\nid: {id}\ntype: feature\ntitle: Spatial camera\nslug: spatial-camera\nraft:\n`
		.. `depends_on: []\nemergent: false\ndesign: draft\nrisk: {risk}\ncreated: 2026-12-07\n`
		.. `idea: challenged\nstatus: new-quiet-copper-falcon\n---\n\n# {id}\n`
end

return t.spec("c0476 standalone adoption guide and 3D .models.toml override recipe", function(it)
	it("SETUP.md and z-nile/README.md both provide the standalone repository adoption guide", function()
		local required = {
			"z-nile/projects.toml",
			".trackers/__root__",
			".trackers/next",
			"tributaries.toml",
			".models.toml",
			"zn skills",
			".claude/settings.json",
			".agents/hooks.json",
			"AGENTS.md",
			"CLAUDE.md",
			"z-nile/setup.sh",
			"zn doctor",
			"zn doctor --models",
			"zn audit",
			"z-nile/check.sh --affected",
		}
		for _, path in { "SETUP.md", "z-nile/README.md" } do
			local text = read(path)
			local guide = section(text, "Adding z-nile to another repository")
			for _, needle in required do
				t.assert(has(guide, needle), `{path} adoption guide missing: {needle}`)
			end
		end

		-- z-nile/README.md keeps balanced fences and places new sections after ## Where the work lives
		local readme = read("z-nile/README.md")
		local whereAt = string.find(readme, "\n## Where the work lives\n", 1, true)
		local adoptAt = string.find(readme, "\n## Adding z-nile to another repository\n", 1, true)
		local modelAt =
			string.find(readme, "\n## Per-project 3D model override (`<game>/.models.toml`)\n", 1, true)
		t.assert(whereAt ~= nil and adoptAt ~= nil and modelAt ~= nil, "missing README sections")
		t.expect((whereAt :: number) < (adoptAt :: number)).toBe(true)
		t.expect((adoptAt :: number) < (modelAt :: number)).toBe(true)
		local fences = 0
		for _ in string.gmatch(readme, "\n```") do
			fences += 1
		end
		t.expect(fences % 2).toBe(0)
	end)

	it(
		"SETUP.md and z-nile/README.md document the 3D <game>/.models.toml recipe and it resolves via ./zn model",
		function()
			local extracted: { string } = {}
			for _, path in { "SETUP.md", "z-nile/README.md" } do
				local sec = section(read(path), "Per-project 3D model override (`<game>/.models.toml`)")
				for _, needle in
					{
						"claude-opus-5-5-high",
						".trackers/<game>/.models.toml",
						"origin/main",
						"zn doctor --models",
						"zn model design --for <id>",
					}
				do
					t.assert(has(sec, needle), `{path} 3D override section missing: {needle}`)
				end
				local toml = string.match(sec, "```toml\n(.-)\n```")
				t.assert(toml ~= nil and #(toml :: string) > 0, `{path} missing toml recipe block`)
				table.insert(extracted, toml :: string)
			end
			t.expect(extracted[1]).toBe(extracted[2])

			-- Prove the exact documented TOML snippet resolves cleanly through ./zn model
			local f = trackerfix.new("c0476-3d-override", {
				[".models.toml"] = read(".models.toml"),
				[".trackers/pickman/.models.toml"] = extracted[1] .. "\n",
				[".trackers/pickman/issues/f0010/f0010.md"] = issueDoc("f0010", "normal"),
				[".trackers/pickman/issues/f0020/f0020.md"] = issueDoc("f0020", "risky"),
			})

			local conv = "0c476000-0000-4000-8000-000000000001"
			local appDir = `{f.base}/agy-data`
			local logsDir = `{appDir}/brain/{conv}/.system_generated/logs`
			fs.writeDir(logsDir)
			fs.writeFile(
				`{logsDir}/transcript.jsonl`,
				'{"step_index":1,"type":"PLANNER_RESPONSE","status":"DONE","created_at":"2026-12-07T10:00:00Z","model":"claude-opus-5-5-high","input_tokens":10,"output_tokens":2}\n'
			)
			local agyEnv = { ANTIGRAVITY_CONVERSATION_ID = conv, ANTIGRAVITY_APP_DATA_DIR = appDir }

			local dNorm =
				trackerfix.tr(f, f.main, { "model", "design", "--for", "f0010", "--cli", "agy" }, agyEnv)
			t.assert(dNorm.ok, `model design normal failed: {dNorm.stderr}{dNorm.stdout}`)
			t.expect(has(dNorm.stdout, "model=claude-opus-5-5-high")).toBe(true)

			local rNorm = trackerfix.tr(
				f,
				f.main,
				{ "model", "final-review", "--for", "f0010", "--cli", "agy" },
				agyEnv
			)
			t.assert(rNorm.ok, `model final-review normal failed: {rNorm.stderr}{rNorm.stdout}`)
			t.expect(has(rNorm.stdout, "model=gemini-4-carbon-medium")).toBe(true)

			local rRisk = trackerfix.tr(
				f,
				f.main,
				{ "model", "final-review", "--for", "f0020", "--cli", "agy" },
				agyEnv
			)
			t.assert(rRisk.ok, `model final-review risky failed: {rRisk.stderr}{rRisk.stdout}`)
			t.expect(has(rRisk.stdout, "model=claude-opus-5-5-high")).toBe(true)
		end
	)
end)
