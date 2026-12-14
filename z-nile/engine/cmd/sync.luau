--!strict
-- Tracker CLI command `sync`, split from z-nile/engine/main.luau (c0441).
local board = require("../board")
local boardrefresh = require("../boardrefresh")
local cliLib = require("../cli")
local dc = require("../discardedge")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local hb = require("../heartbeatedge")
local originLib = require("../origin")
local reapCmd = require("./reap")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local themewrite = require("../themewrite")

-- Rebuilds `root`'s .cache/board.html, never opening a browser; a failure is one warning.
-- In-process, not a second ./zn (c0070's fallback: a second Lune process per publish cost c0053's commands spec
-- about a third more). The page is built from every project root of root's registry with this tooling's template, as
-- `board -O` writes it.
-- c0276: the page carries the claims' verdicts; `true`: its one caller, the main-checkout sync, has just fetched
-- origin/main. A protected checkout reads no remote, and a checkout with no origin reads none.
local function buildBoard(root: string)
	local ok, err = pcall(function()
		local verdicts, notes = hb.boardVerdicts(true)
		local page, model = board.buildWithModel(nil, root, nil, verdicts, notes)
		fs.writeDir(`{root}/.cache`)
		sh.writeReplacing(`{root}/.cache/board.html`, page)
		-- f0437: the app's themes facts, from the same read, in a pcall of their own: a failure there is not the board's
		local okFacts, errFacts = pcall(function()
			themewrite.refresh(root, model, sh.git({ "-C", root, "rev-parse", "--short", "HEAD" }))
		end)
		if not okFacts then
			stdio.ewrite(
				`warning: theme facts: could not refresh ({string.match(tostring(errFacts), "^[^\n]*") or ""})\n`
			)
		end
	end)
	if not ok then
		stdio.ewrite(`warning: board: could not rebuild ({string.match(tostring(err), "^[^\n]*") or ""})\n`)
	end
end

-- The reaper at the start of `sync` and of the gate (`reap --auto`, defined with the other commands below)
local function reapAuto()
	reapCmd({}, { ["--auto"] = { "true" } }, "")
end

-- `sync` brings origin/main into this checkout (a merge in a worktree, a fast-forward in the main
-- checkout). `sync --fetch` only updates origin/main: reviewers and stream agents use it, because
-- a merge would add a commit and change the diff they judge.
return function(_pos: { string }, opts: cliLib.Opts, _usage: string)
	reapAuto()
	sh.git({ "fetch", "--quiet", "origin", "main" })
	if not opts["--fetch"] then
		if sh.git({ "rev-parse", "--show-toplevel" }) == gitroot.mainRoot() then
			local before = sh.git({ "rev-parse", "HEAD" })
			sh.git({ "pull", "--quiet", "--ff-only" })
			boardrefresh.sweepStale(gitroot.mainRoot(), before, sh.git({ "rev-parse", "HEAD" }))
			buildBoard(gitroot.mainRoot())
			-- c0277: the discarded worktrees whose work ended (a prep that merged) go
			local swept, r = pcall(dc.sweepDiscarded, true)
			if swept then
				dc.sweepSay(r :: any, false)
			end
		else
			originLib.mergeOrigin()
		end
	end
	print(`synced to {sh.git({ "rev-parse", "--short", "origin/main" })}`)
end
