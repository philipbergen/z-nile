--!strict
-- The one reader of a select.Context: each home's watch files. Adapter: reads files. Shared by affected.luau and
-- specs.luau so selection is made from the same facts. A watch file that does not parse, or that names a missing
-- path, fails the whole read (nil and a reason): the gate fails closed.

local fs = require("@lune/fs")
local graph = require("./graph")
local projects = require("../engine/projects")
local select = require("./select")
local suites = require("./suites")
local watch = require("./watch")

local context = {}

local EMPTY: graph.Graph = { files = {}, deps = {}, unresolved = {}, dynamic = {} }

-- `graphOnly` is accepted and ignored: the require graph is no longer an input of selection.
function context.build(reg: projects.Registry, _graphOnly: boolean?): (select.Context?, string?)
	local rules = select.rules(reg)
	local watches: { [string]: { string } } = {}
	local problems: { string } = {}
	local reader: watch.Reader = {
		isDir = function(path: string): boolean
			return fs.isDir(path)
		end,
		isFile = function(path: string): boolean
			return fs.isFile(path)
		end,
		readDir = function(path: string): { string }
			return fs.readDir(path)
		end,
		readFile = function(path: string): string
			return fs.readFile(path)
		end,
	}
	for _, h in rules.homes do
		if h.prefix ~= "" then
			local found, why = watch.collect(reader, h.prefix)
			for spec, paths in found do
				watches[spec] = paths
			end
			for _, p in why do
				table.insert(problems, p)
			end
		end
	end
	-- A spec keeps to its own suite's paths (c0083): a watch file that names the other suite's would run one suite for the
	-- other's change, so the gate refuses it, as it refuses a watch file that names a missing path.
	for spec, paths in watches do
		for _, p in suites.crossings(spec, paths) do
			table.insert(problems, `{spec}: its watch file names {p}, which is not in its suite`)
		end
	end
	if #problems > 0 then
		table.sort(problems)
		return nil, table.concat(problems, "\n")
	end
	return {
		rules = rules,
		graph = EMPTY,
		inputs = {},
		places = {},
		watches = watches,
		current = {},
	},
		nil
end

return context
