--!strict
-- Shared tracker CLI helpers (mainguards), split from z-nile/engine/main.luau (c0441).
local boardrefresh = require("./boardrefresh")
local cliLib = require("./cli")
local gitroot = require("./gitroot")
local guardLib = require("./guard")
local sh = require("../lib/sh")

local mainguards = {}

-- The guards of the commands that publish from the main checkout (`ready`, `stop`): it is the main checkout, the repo
-- has an origin, `main` is checked out and clean.
function mainguards.mainCheckoutGuards(name: string)
	if not gitroot.inMainCheckout() then
		cliLib.fail(`{name} runs in the main checkout`)
	end
	if not guardLib.publishing() then
		cliLib.fail(`{name} needs an origin remote`)
	end
	local branch = sh.git({ "branch", "--show-current" })
	if branch ~= "main" then
		cliLib.fail(`the main checkout is on {if branch == "" then "a detached HEAD" else branch}, not main`)
	end
	local dirty = sh.git({ "status", "--porcelain" })
	if dirty ~= "" then
		cliLib.fail(`the main checkout is not clean: {dirty}`)
	end
end

-- Fast-forwards the main checkout to origin/main and sweeps the item folders that fast-forward moved. A string is
-- the failure. It does not rebuild the board (`./zn board`).
function mainguards.pullMain(): string?
	local before = sh.git({ "rev-parse", "HEAD" })
	sh.git({ "fetch", "--quiet", "origin", "main" })
	local r = sh.run("git", { "pull", "--ff-only", "--quiet" })
	if not r.ok then
		return sh.trim(r.stderr .. r.stdout)
	end
	boardrefresh.sweepStale(gitroot.mainRoot(), before, sh.git({ "rev-parse", "HEAD" }))
	return nil
end

return mainguards
