--!strict
-- Post-push batched GraphQL + concurrent pull request reconciliation for `./zn done` (c0614).
-- Zero while/repeat loops (zz-arch Rule 9).

local serde = require("@lune/serde")
local sh = require("../lib/sh")
local task = require("@lune/task")

local prsync = {}

export type PR = { layer: string, number: string, baseRefName: string }
export type GhResult = { ok: boolean, stdout: string, stderr: string }
export type RunGh = (args: { string }) -> GhResult
export type SyncReport = {
	retargeted: { PR },
	skipped: { PR },
	warnings: { string },
	usedGraphQL: boolean,
}

local function toNumberString(v: any): string?
	if type(v) == "number" then
		if v > 0 and v == math.floor(v) then
			return tostring(math.floor(v))
		end
		return nil
	end
	if type(v) == "string" and string.match(v, "^[1-9]%d*$") then
		return v
	end
	return nil
end

function prsync.parseRepo(url: string): (string?, string?)
	local clean = string.gsub(sh.trim(url), "/+$", "")
	if clean == "" then
		return nil, nil
	end
	local s, _, _, owner, repo = string.find(clean, "github%.com([:/])([^/%s]+)/([^/%s]+)$")
	if not s or not owner or not repo then
		return nil, nil
	end
	if s > 1 then
		local prev = string.sub(clean, s - 1, s - 1)
		if prev ~= "/" and prev ~= "@" and not string.match(prev, "%s") then
			return nil, nil
		end
	end
	local cleanRepo = string.gsub(repo, "%.git$", "")
	if owner == "" or cleanRepo == "" or string.find(owner, "[%?#:]") or string.find(cleanRepo, "[%?#:]") then
		return nil, nil
	end
	return owner, cleanRepo
end

function prsync.buildQueryArgs(owner: string, repo: string, layers: { string }): { string }
	local varDecls: { string } = { "$owner:String!", "$name:String!" }
	local fields: { string } = {}
	local varArgs: { string } = { "-f", `owner={owner}`, "-f", `name={repo}` }
	for i, layer in layers do
		table.insert(varDecls, `$b{i}:String!`)
		table.insert(
			fields,
			`l{i}:pullRequests(headRefName:$b{i},states:[OPEN],first:1)\{nodes\{number baseRefName\}\}`
		)
		table.insert(varArgs, "-f")
		table.insert(varArgs, `b{i}={layer}`)
	end
	local query =
		`query({table.concat(varDecls, ",")}){"{"}repository(owner:$owner,name:$name){"{"}{table.concat(
			fields,
			" "
		)}{"}}"}`
	local args: { string } = { "api", "graphql", "-f", `query={query}` }
	for _, a in varArgs do
		table.insert(args, a)
	end
	return args
end

function prsync.parseGraphQL(stdout: string, layers: { string }): ({ PR }?, string?)
	local ok, decoded = pcall(serde.decode, "json" :: "json", stdout)
	if not ok or type(decoded) ~= "table" then
		return nil, "invalid JSON in GraphQL response"
	end
	local doc = decoded :: { [string]: any }
	if doc.errors ~= nil then
		return nil, "GraphQL returned errors"
	end
	if type(doc.data) ~= "table" or type((doc.data :: { [string]: any }).repository) ~= "table" then
		return nil, "missing data.repository in GraphQL response"
	end
	local repo = (doc.data :: { [string]: any }).repository :: { [string]: any }
	local prs: { PR } = {}
	for i, layer in layers do
		local alias = `l{i}`
		local field = repo[alias]
		if type(field) ~= "table" or type((field :: { [string]: any }).nodes) ~= "table" then
			return nil, `missing {alias}.nodes in GraphQL response`
		end
		local nodes = (field :: { [string]: any }).nodes :: { any }
		if #nodes > 0 then
			local node = nodes[1]
			if type(node) ~= "table" then
				return nil, `invalid PR node in {alias}`
			end
			local n = node :: { [string]: any }
			local num = toNumberString(n.number)
			if num == nil or type(n.baseRefName) ~= "string" then
				return nil, `invalid PR fields in {alias}`
			end
			table.insert(prs, { layer = layer, number = num, baseRefName = n.baseRefName })
		end
	end
	return prs, nil
end

function prsync.parsePrList(stdout: string, layer: string): PR?
	local trimmed = sh.trim(stdout)
	if trimmed == "" or trimmed == "null" or trimmed == "[]" then
		return nil
	end
	if string.sub(trimmed, 1, 1) == "[" then
		local ok, decoded = pcall(serde.decode, "json" :: "json", trimmed)
		if not ok or type(decoded) ~= "table" then
			return nil
		end
		local arr = decoded :: { any }
		if #arr == 0 or type(arr[1]) ~= "table" then
			return nil
		end
		local first = arr[1] :: { [string]: any }
		local num = toNumberString(first.number)
		if num == nil then
			return nil
		end
		local baseRef = if type(first.baseRefName) == "string" then first.baseRefName else ""
		return { layer = layer, number = num, baseRefName = baseRef }
	end
	if string.match(trimmed, "^[1-9]%d*$") then
		return { layer = layer, number = trimmed, baseRefName = "" }
	end
	return nil
end

function prsync.needsRetarget(prs: { PR }): ({ PR }, { PR })
	local toEdit: { PR } = {}
	local skipped: { PR } = {}
	for _, pr in prs do
		if pr.baseRefName == "main" then
			table.insert(skipped, pr)
		else
			table.insert(toEdit, pr)
		end
	end
	return toEdit, skipped
end

local function runConcurrent<T, R>(items: { T }, fn: (T) -> R, onFail: (T) -> R): { R }
	if #items == 0 then
		return {}
	end
	if #items == 1 then
		local ok, res = pcall(fn, items[1])
		return { if ok then res else onFail(items[1]) }
	end
	local results: { [number]: R } = {}
	local done: { [number]: boolean } = {}
	local remaining = #items
	for idx, item in items do
		task.spawn(function()
			local ok, res = pcall(fn, item)
			results[idx] = if ok then res else onFail(item)
			done[idx] = true
			remaining -= 1
		end)
	end
	if remaining > 0 then
		for _ = 1, 6000 do
			if remaining == 0 then
				break
			end
			task.wait(0.01)
		end
	end
	local out: { R } = {}
	for idx, item in items do
		out[idx] = if done[idx] then results[idx] else onFail(item)
	end
	return out
end

function prsync.reconcile(remoteUrl: string, layers: { string }, runGh: RunGh): SyncReport
	local report: SyncReport = {
		retargeted = {},
		skipped = {},
		warnings = {},
		usedGraphQL = false,
	}
	if #layers == 0 then
		return report
	end

	local prs: { PR }? = nil
	local owner, repo = prsync.parseRepo(remoteUrl)
	if owner ~= nil and repo ~= nil then
		local gqlOk, gqlRes = pcall(runGh, prsync.buildQueryArgs(owner, repo, layers))
		if gqlOk and gqlRes.ok then
			local parsed = prsync.parseGraphQL(gqlRes.stdout, layers)
			if parsed ~= nil then
				prs = parsed
				report.usedGraphQL = true
			end
		end
	end

	if prs == nil then
		local listResults = runConcurrent(layers, function(layer: string): GhResult
			return runGh({
				"pr",
				"list",
				"--head",
				layer,
				"--state",
				"open",
				"--json",
				"number,baseRefName",
			})
		end, function(_layer: string): GhResult
			return { ok = false, stdout = "", stderr = "gh pr list failed" }
		end)
		local collected: { PR } = {}
		for i, layer in layers do
			local r = listResults[i]
			if not r.ok then
				table.insert(
					report.warnings,
					`warning: could not reconcile pull request for {layer} after push to main: gh pr list --head {layer} --state open --json number,baseRefName`
				)
			else
				local parsedPr = prsync.parsePrList(r.stdout, layer)
				if parsedPr ~= nil then
					table.insert(collected, parsedPr)
				end
			end
		end
		prs = collected
	end

	local toEdit, skipped = prsync.needsRetarget(prs :: { PR })
	report.skipped = skipped
	if #toEdit == 0 then
		return report
	end

	local editResults = runConcurrent(toEdit, function(pr: PR): GhResult
		return runGh({ "pr", "edit", pr.number, "--base", "main" })
	end, function(_pr: PR): GhResult
		return { ok = false, stdout = "", stderr = "gh pr edit failed" }
	end)
	for i, pr in toEdit do
		if editResults[i].ok then
			table.insert(report.retargeted, pr)
		else
			table.insert(
				report.warnings,
				`warning: could not reconcile pull request for {pr.layer} after push to main: gh pr edit {pr.number} --base main`
			)
		end
	end
	return report
end

return prsync
