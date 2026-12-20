--!strict
-- f0715 AC7: `./zn new issue --cohort <slug>` writes validated `cohort: <slug>` frontmatter (refusing invalid
-- or empty slugs without moving origin/main) in both publishing and PICKMAN_PUBLISH=0 local modes, and
-- `z-nile/templates/issue/doc.md` includes `cohort:`.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")
local trackerfix = require("@tests/lib/trackerfix")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string): boolean
	return string.find(text, needle, 1, true) ~= nil
end

return t.spec("f0715 new issue --cohort and template", function(it)
	it(
		"AC7: template includes cohort: and new issue --cohort validates and writes it in publishing and local modes",
		function()
			local tmpl = fs.readFile(`{TOP}/z-nile/templates/issue/doc.md`)
			t.expect(has(tmpl, "\ncohort:\n") or has(tmpl, "\ncohort: \n")).toBe(true)

			local f = trackerfix.new("f0715-cohort-flag", {
				[".gitignore"] = ".cache/\n.worktree/\n.DS_Store\n/.trackers/*/rafts/active/*/prompt.md\n",
				["pickman/architecture.md"] = "# Architecture\n",
			})
			local before = fixture.git(f.origin, { "rev-parse", "main" })
			local bad = trackerfix.tr(
				f,
				f.main,
				{ "new", "issue", "f", "bad-cohort", "--cohort", "BAD_SLUG", "--project", "pickman" }
			)
			t.expect(bad.ok).toBe(false)
			t.expect(has(bad.stderr, "cohort")).toBe(true)
			local empty = trackerfix.tr(
				f,
				f.main,
				{ "new", "issue", "f", "empty-cohort", "--cohort", "", "--project", "pickman" }
			)
			t.expect(empty.ok).toBe(false)
			t.expect(has(empty.stderr, "cohort")).toBe(true)
			t.expect(fixture.git(f.origin, { "rev-parse", "main" })).toBe(before)

			local path = (
				string.gsub(
					trackerfix.trOk(f, f.main, {
						"new",
						"issue",
						"f",
						"good-cohort",
						"--cohort",
						"maze-core",
						"--project",
						"pickman",
					}),
					"%s+$",
					""
				)
			)
			t.expect(has(fs.readFile(`{f.main}/{path}`), "\ncohort: maze-core\n")).toBe(true)

			-- Local PICKMAN_PUBLISH=0 mode in a worktree
			local wt = trackerfix.trOk(f, f.main, { "worktree", "capture-local-cohort" })
			local localRes = trackerfix.tr(
				f,
				wt,
				{ "new", "issue", "f", "local-cohort", "--cohort", "local-core", "--project", "pickman" },
				{ PICKMAN_PUBLISH = "0" }
			)
			t.expect(localRes.ok).toBe(true)
			local localPath = (string.gsub(localRes.stdout, "%s+$", ""))
			t.expect(has(fs.readFile(`{wt}/{localPath}`), "\ncohort: local-core\n")).toBe(true)
		end
	)
end)
