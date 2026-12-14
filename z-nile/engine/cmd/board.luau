--!strict
-- Tracker CLI command `board`, split from z-nile/engine/main.luau (c0441).
local board = require("../board")
local cliLib = require("../cli")
local fs = require("@lune/fs")
local gitroot = require("../gitroot")
local hb = require("../heartbeatedge")
local process = require("@lune/process")
local sh = require("../../lib/sh")
local stdio = require("@lune/stdio")
local themewrite = require("../themewrite")

return function(pos: { string }, opts: cliLib.Opts, _usage: string)
	local given = opts["--out"] and opts["--out"][1]
	if #pos > 0 or (given and (given == "" or string.sub(given, 1, 1) == "-")) then
		cliLib.fail(
			"usage: board [--out PATH] [-O]  (an --out path can't start with -; write ./-x for such a file)"
		)
	end
	if opts["--open"] and opts["-O"] then
		cliLib.fail(
			"board: --open and -O contradict each other (the page opens by default; -O only writes it)"
		)
	end
	local out = given or ".cache/board.html"
	local dir = string.match(out, "^(.*)/[^/]*$")
	if dir and dir ~= "" then
		fs.writeDir(dir)
	end
	local verdicts, notes = hb.boardVerdicts(false)
	local page, model = board.buildWithModel(nil, nil, nil, verdicts, notes)
	sh.writeReplacing(out, page)
	-- f0437: the app's themes facts, from the same read, only when this is the main checkout: a worktree's tracker is a branch's,
	-- never the app's. A stand-in checkout with no git has no main root, and that is no failure.
	pcall(function()
		if gitroot.inMainCheckout() then
			themewrite.refresh(gitroot.mainRoot(), model, sh.git({ "rev-parse", "--short", "HEAD" }))
		end
	end)
	-- ./zn runs from the repo root, so say where a relative path really is
	if string.sub(out, 1, 1) ~= "/" then
		out = process.cwd .. out
	end
	print(out)
	if not opts["-O"] then
		local opener = if process.os == "macos" then "open" else "xdg-open"
		local ok, r = pcall(sh.run, opener, { out })
		if not ok or not r.ok then
			stdio.ewrite(`warning: could not open {out} with {opener}; the page is written\n`)
		end
	end
end
