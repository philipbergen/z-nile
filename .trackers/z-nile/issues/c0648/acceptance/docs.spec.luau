--!strict
-- c0648 AC10: the docs that restate the home rule, the selector's place rule and where @game resolves say what c0648
-- changes, in the words its Design fixes: z-nile/README.md's "A project's home" bullet on project files, the zz-test
-- skill's **Places** bullet, and pickman-arch's Rule 5 bullet on @game (pickman's lobby files resolve through
-- lobby.project.json once c0648 lands). Read only; the spec runs from z-nile/, the item's home. c0185's pinned sentence stays (its own
-- spec, c0185/docs, still holds it).
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

-- the one line of `path` that starts with `lead`, inside the section headed `heading` ("" when there is none)
local function bullet(path: string, heading: string, lead: string): string
	local inside = false
	for line in string.gmatch(fs.readFile(path), "[^\n]+") do
		if string.sub(line, 1, 3) == "## " then
			inside = line == heading
		elseif inside and string.sub(line, 1, #lead) == lead then
			return line
		end
	end
	return ""
end

return t.spec("c0648 the docs say a place may mount a registered game", function(it)
	it(
		"AC10: README's project-file bullet names the shared game place, its three nodes and the @game owner",
		function()
			local line = bullet(
				"README.md",
				"## A project's home",
				"- `default.project.json`, and any other `*.project.json`:"
			)
			t.expect(line ~= "").toBe(true)
			for _, want in
				{
					"Every `$path` is a folder of the home, but for the library's two (`../arcade/src/shared` and `../arcade/src/server`), which the default place maps as `ReplicatedStorage.Arcade` and `ServerStorage.Arcade` in every home (c0185).",
					"The shared game place is the one other exception (c0648): `portal/games.project.json` may map a registered game's `src/shared`, `src/server` and `src/client`, and only at `ReplicatedStorage.<Game>`, `ServerStorage.Games.<game>` and `ReplicatedStorage.Games.<game>`.",
					"A file's `@game` requires resolve through the project file of its place folder that maps the file, `default.project.json` first, and the gate type-checks the folders only another place maps against that place's own sourcemap.",
				}
			do
				if not string.find(line, want, 1, true) then
					error(`README.md's project-file bullet lacks: {want}`)
				end
			end
		end
	)

	it(
		"AC10: zz-test's Places bullet says a mounted folder counts as a change to the project file that mounts it",
		function()
			local line = bullet("skills/zz-test/SKILL.md", "## Affected selection", "- **Places**:")
			t.expect(line ~= "").toBe(true)
			local want =
				"A folder a place mounts from another home (c0648) counts as a change to the project file that mounts it: a change under it selects the specs that watch that project file, reruns the mounting home's static checks and moves its spec, static and proof cache keys."
			t.expect(string.find(line, want, 1, true) ~= nil).toBe(true)
		end
	)

	it(
		"AC10: pickman-arch says @game resolves through the project file that maps the requiring file",
		function()
			local line = bullet(
				"../pickman/skills/pickman-arch/SKILL.md",
				"## Rules (most are enforced by `tests/meta/architecture.spec.luau`)",
				"   - Logic never uses `@game`:"
			)
			t.expect(line ~= "").toBe(true)
			local want =
				"`tests/place` and `tests/meta` both resolve `@game` through the project file that maps the requiring file, `default.project.json` first (c0648)."
			t.expect(string.find(line, want, 1, true) ~= nil).toBe(true)
			t.expect((string.find(line, "both resolve `@game` through `default.project.json`.", 1, true)))
				.toBe(nil)
		end
	)
end)
