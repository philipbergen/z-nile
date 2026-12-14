--!strict
-- Shared tracker CLI helpers (render), split from z-nile/engine/main.luau (c0441).
local fs = require("@lune/fs")
local projects = require("./projects")
local raftcheck = require("./raftcheck")

local renderLib = {}

-- the issue, raft and prompt templates: engine files, shared by every project (c0114)
renderLib.TEMPLATES = "z-nile/templates"

-- The name of the project whose root is `root` (the raft template's {{PROJECT}}, c0120: its RC0 runs that project's
-- gate); the working tree's registry decides, and a root no project holds is named as it is.
function renderLib.projectNameOf(root: string): string
	local p = projects.projectOf(projects.load(), root)
	return if p then p.name else root
end

function renderLib.render(path: string, vars: { [string]: string }): string
	return raftcheck.render(fs.readFile(path), vars)
end

return renderLib
