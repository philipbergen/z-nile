--!strict
-- c0610 AC1: .vscode/settings.json exists, is tracked in git, parses as valid JSON, and excludes
-- **/.worktree/**, **/.cache/**, and **/sourcemap.json in both files.watcherExclude and search.exclude.
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

local function trim(s: string): string
	return (string.gsub(string.gsub(s, "^%s+", ""), "%s+$", ""))
end

local TOP = trim(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout)

return t.spec("c0610 vscode watcher and search excludes", function(it)
	it(
		"AC1: .vscode/settings.json is tracked and excludes .worktree, .cache, and generated sourcemaps",
		function()
			local path = `{TOP}/.vscode/settings.json`
			t.assert(fs.isFile(path), `missing {path}`)

			local tracked = process.exec(
				"git",
				{ "ls-files", "--error-unmatch", "--", ".vscode/settings.json" },
				{
					cwd = TOP,
				}
			)
			t.assert(tracked.ok, ".vscode/settings.json must be tracked in git")

			local ok, decoded = pcall(serde.decode, "json" :: "json", fs.readFile(path))
			t.assert(ok and type(decoded) == "table", ".vscode/settings.json must be valid JSON object")
			local doc = decoded :: { [string]: any }

			for _, section in { "files.watcherExclude", "search.exclude" } do
				local tbl = doc[section]
				t.assert(type(tbl) == "table", `.vscode/settings.json missing object "{section}"`)
				local map = tbl :: { [string]: any }
				for _, pat in { "**/.worktree/**", "**/.cache/**", "**/sourcemap.json" } do
					t.expect({ section = section, pat = pat, value = map[pat] })
						.toEqual({ section = section, pat = pat, value = true })
				end
			end
		end
	)
end)
