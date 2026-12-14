--!strict
-- Shared tracker CLI helpers (cli), split from z-nile/engine/main.luau (c0441).
local process = require("@lune/process")
local stdio = require("@lune/stdio")

export type Opts = { [string]: { string } }
export type Handler = (pos: { string }, opts: Opts, usage: string) -> ()
export type Space = "issue" | "raft"

local cliLib = {}

-- a space name as the union ids expects: the callers only ever hold "issue" or "raft"
function cliLib.asSpace(s: string): Space
	return if s == "raft" then "raft" else "issue"
end

function cliLib.fail(msg: string): never
	stdio.ewrite(msg .. "\n")
	return process.exit(1)
end

function cliLib.title(slug: string): string
	local s = string.gsub(slug, "%-", " ")
	return (string.upper(string.sub(s, 1, 1)) .. string.sub(s, 2))
end

function cliLib.today(): string
	return os.date("%Y-%m-%d") :: string
end

-- A controlling terminal. Lune's own stdin is not a tty even when `./zn` was started on one (a child
-- cannot inherit it), so this opens /dev/tty. `./zn` also refuses when its own stdin is not a terminal.
function cliLib.stdinIsTerminal(): boolean
	local r = process.exec("perl", {
		"-e",
		"open(my $f, q{<}, q{/dev/tty}) or exit 1; exit(-t $f ? 0 : 1)",
	})
	return r.ok
end

return cliLib
