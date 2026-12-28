--!strict
-- c0829 AC1: .github/workflows/deploy.yml allows push to refs/heads/main, workflow_dispatch, and ready same-repo
-- pull_request events while rejecting draft PRs, fork PRs, non-main pushes, and pull_request_target, and keeps the
-- PR comment step gated on pull_request with a non-empty version output and all existing workflow invariants intact.
local fs = require("@lune/fs")
local serde = require("@lune/serde")
local t = require("@tests/lib/t")

type Token = { kind: string, val: any }

local function tokenize(expr: string): { Token }
	local tokens: { Token } = {}
	local i, n = 1, #expr
	while i <= n do
		local c = string.sub(expr, i, i)
		if string.match(c, "%s") then
			i += 1
		elseif c == "(" or c == ")" then
			local tok: Token = { kind = c, val = c }
			table.insert(tokens, tok)
			i += 1
		elseif string.sub(expr, i, i + 1) == "&&" then
			local tok: Token = { kind = "&&", val = "&&" }
			table.insert(tokens, tok)
			i += 2
		elseif string.sub(expr, i, i + 1) == "||" then
			local tok: Token = { kind = "||", val = "||" }
			table.insert(tokens, tok)
			i += 2
		elseif string.sub(expr, i, i + 1) == "==" then
			local tok: Token = { kind = "==", val = "==" }
			table.insert(tokens, tok)
			i += 2
		elseif string.sub(expr, i, i + 1) == "!=" then
			local tok: Token = { kind = "!=", val = "!=" }
			table.insert(tokens, tok)
			i += 2
		elseif c == "!" then
			local tok: Token = { kind = "!", val = "!" }
			table.insert(tokens, tok)
			i += 1
		elseif c == "'" then
			local j = i + 1
			local buf = ""
			while j <= n do
				local ch = string.sub(expr, j, j)
				if ch == "'" then
					if string.sub(expr, j + 1, j + 1) == "'" then
						buf ..= "'"
						j += 2
					else
						j += 1
						break
					end
				else
					buf ..= ch
					j += 1
				end
			end
			local tok: Token = { kind = "lit", val = buf }
			table.insert(tokens, tok)
			i = j
		elseif string.match(c, "[%a_]") then
			local j = i
			while j <= n and string.match(string.sub(expr, j, j), "[%w_%.%-]") do
				j += 1
			end
			local word = string.sub(expr, i, j - 1)
			if word == "true" then
				local tok: Token = { kind = "lit", val = true }
				table.insert(tokens, tok)
			elseif word == "false" then
				local tok: Token = { kind = "lit", val = false }
				table.insert(tokens, tok)
			elseif word == "null" then
				local tok: Token = { kind = "lit", val = "" }
				table.insert(tokens, tok)
			else
				local tok: Token = { kind = "id", val = word }
				table.insert(tokens, tok)
			end
			i = j
		else
			error(`unexpected character in GitHub Actions expression at {i}: {c} in {expr}`)
		end
	end
	return tokens
end

local function lookup(ctx: { [string]: any }, path: string): any
	local cur: any = ctx
	for part in string.gmatch(path, "[^%.]+") do
		if type(cur) ~= "table" then
			return nil
		end
		cur = cur[part]
	end
	return cur
end

local function evalExpr(expr: string, ctx: { [string]: any }): any
	local tokens = tokenize(expr)
	local pos = 1

	local function peek(): Token?
		return tokens[pos]
	end

	local function consume(): Token
		local tok = tokens[pos]
		pos += 1
		return tok
	end

	local parseOr: () -> any

	local function parsePrimary(): any
		local tok = consume()
		if not tok then
			error(`unexpected end of expression: {expr}`)
		end
		if tok.kind == "(" then
			local v = parseOr()
			local close = consume()
			if not close or close.kind ~= ")" then
				error(`missing ')' in expression: {expr}`)
			end
			return v
		elseif tok.kind == "lit" then
			return tok.val
		elseif tok.kind == "id" then
			return lookup(ctx, tok.val :: string)
		end
		error(`unexpected token {tok.kind} in expression: {expr}`)
	end

	local function parseUnary(): any
		local tok = peek()
		if tok and tok.kind == "!" then
			consume()
			return not parseUnary()
		end
		return parsePrimary()
	end

	local function ghaEqual(a: any, b: any): boolean
		if type(a) == "string" and type(b) == "string" then
			return string.lower(a) == string.lower(b)
		end
		return a == b
	end

	local function parseEq(): any
		local left = parseUnary()
		while true do
			local tok = peek()
			if tok and (tok.kind == "==" or tok.kind == "!=") then
				consume()
				local right = parseUnary()
				if tok.kind == "==" then
					left = ghaEqual(left, right)
				else
					left = not ghaEqual(left, right)
				end
			else
				break
			end
		end
		return left
	end

	local function parseAnd(): any
		local left = parseEq()
		while true do
			local tok = peek()
			if tok and tok.kind == "&&" then
				consume()
				local right = parseEq()
				left = (left and right) and true or false
			else
				break
			end
		end
		return left
	end

	parseOr = function(): any
		local left = parseAnd()
		while true do
			local tok = peek()
			if tok and tok.kind == "||" then
				consume()
				local right = parseAnd()
				left = (left or right) and true or false
			else
				break
			end
		end
		return left
	end

	local result = parseOr()
	if pos <= #tokens then
		error(`trailing tokens in expression: {expr}`)
	end
	return result
end

local function eventCtx(eventName: string, ref: string, draft: boolean?, headRepo: string?): { [string]: any }
	return {
		github = {
			event_name = eventName,
			ref = ref,
			repository = "owner/pickman",
			event = {
				pull_request = {
					draft = draft,
					head = { repo = { full_name = headRepo } },
				},
			},
		},
	}
end

return t.spec("c0829 deploy.yml event gating", function(it)
	it(
		"allows push to main, workflow_dispatch, and ready same-repo PRs while blocking drafts, forks, non-main pushes, and preserving invariants",
		function()
			local text = fs.readFile("../.github/workflows/deploy.yml")
			local wf: any = serde.decode("yaml" :: "yaml", text)
			local on: any = wf["on"] or wf[true]
			local deploy: any = wf.jobs.deploy

			t.expect(deploy ~= nil).toBe(true)
			t.expect(on.pull_request_target).toBe(nil)
			t.expect(on.push.branches).toEqual({ "main" })
			t.expect(on.workflow_dispatch ~= nil).toBe(true)

			local jobIf = deploy["if"]
			t.expect(type(jobIf)).toBe("string")
			local cases = {
				{
					name = "push on main",
					ctx = eventCtx("push", "refs/heads/main", nil, nil),
					want = true,
				},
				{
					name = "push on feature branch",
					ctx = eventCtx("push", "refs/heads/feature", nil, nil),
					want = false,
				},
				{
					name = "push on tag",
					ctx = eventCtx("push", "refs/tags/v1", nil, nil),
					want = false,
				},
				{
					name = "workflow_dispatch on main",
					ctx = eventCtx("workflow_dispatch", "refs/heads/main", nil, nil),
					want = true,
				},
				{
					name = "workflow_dispatch on feature branch",
					ctx = eventCtx("workflow_dispatch", "refs/heads/feature", nil, nil),
					want = true,
				},
				{
					name = "ready same-repo pull_request",
					ctx = eventCtx("pull_request", "refs/pull/1/merge", false, "owner/pickman"),
					want = true,
				},
				{
					name = "draft same-repo pull_request",
					ctx = eventCtx("pull_request", "refs/pull/1/merge", true, "owner/pickman"),
					want = false,
				},
				{
					name = "ready fork pull_request",
					ctx = eventCtx("pull_request", "refs/pull/1/merge", false, "fork/pickman"),
					want = false,
				},
				{
					name = "pull_request_target",
					ctx = eventCtx("pull_request_target", "refs/heads/main", false, "owner/pickman"),
					want = false,
				},
			}
			for _, tc in cases do
				local got = evalExpr(jobIf, tc.ctx)
				t.expect(`{tc.name}: {got}`).toBe(`{tc.name}: {tc.want}`)
			end

			local jobNames: { string } = {}
			for name in wf.jobs do
				table.insert(jobNames, name)
			end
			table.sort(jobNames)
			t.expect(jobNames).toEqual({ "deploy" })
			t.expect(wf.permissions).toEqual({ contents = "read" })
			t.expect(deploy.permissions).toEqual({ contents = "read", ["pull-requests"] = "write" })
			t.expect(deploy.concurrency).toEqual({
				group = "beta-deploy",
				["cancel-in-progress"] = false,
			})
			t.expect(type(deploy["timeout-minutes"])).toBe("number")
			t.expect(deploy["timeout-minutes"] > 0 and deploy["timeout-minutes"] <= 30).toBe(true)

			local commentStep: any = nil
			local publishStep: any = nil
			for _, step in deploy.steps do
				if type(step.run) == "string" and string.find(step.run, "gh pr comment", 1, true) then
					commentStep = step
				end
				if step.id == "deploy" then
					publishStep = step
				end
			end
			t.expect(publishStep ~= nil).toBe(true)
			t.expect(publishStep["working-directory"]).toBe("portal")
			t.expect(publishStep.env.ROBLOX_API_KEY).toBe("${{ secrets.ROBLOX_API_KEY }}")

			t.expect(commentStep ~= nil).toBe(true)
			local commentIf = commentStep["if"]
			t.expect(type(commentIf)).toBe("string")
			local commentCases = {
				{ event = "pull_request", version = "42", want = true },
				{ event = "pull_request", version = "", want = false },
				{ event = "push", version = "42", want = false },
				{ event = "workflow_dispatch", version = "42", want = false },
			}
			for _, cc in commentCases do
				local got = evalExpr(commentIf, {
					github = { event_name = cc.event },
					steps = { deploy = { outputs = { version = cc.version } } },
				})
				t.expect(`comment {cc.event} v={cc.version}: {got}`)
					.toBe(`comment {cc.event} v={cc.version}: {cc.want}`)
			end
		end
	)
end)
