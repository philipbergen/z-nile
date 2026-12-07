--!strict
-- d0537 AC2: Unit tests for dispatch.checkPrMerged (pure fallback from commits/<sha>/pulls to
-- pulls?state=closed&base=main&sort=updated&direction=desc&per_page=20 validated solely through
-- dispatch.prMergedFrom, failing closed on empty sha, errors with valid stdout, unmerged PRs,
-- non-main bases, mismatched SHAs, and malformed JSON).
local dispatch = require("@znile/engine/dispatch")
local t = require("@tests/lib/t")

local SHA = "12c5c2208fcc320ac95e6f9f96ae78fb008187c5"
local OTHER_SHA = "0000000000000000000000000000000000000000"
local PRIMARY = `repos/\{owner\}/\{repo\}/commits/{SHA}/pulls`
local FALLBACK = "repos/{owner}/{repo}/pulls?state=closed&base=main&sort=updated&direction=desc&per_page=20"

local function prList(base: string, mergedAt: string?, commitSha: string?): string
	local merged = if mergedAt then `"{mergedAt}"` else "null"
	return `[\{"number":1081,"merged_at":{merged},"merge_commit_sha":"{commitSha or SHA}","base":\{"ref":"{base}"\}\}]`
end

return t.spec("d0537: dispatch.checkPrMerged fallback and fail-closed rules", function(it)
	it("empty sha returns false without calling fetch", function()
		local calls: { string } = {}
		local ok = dispatch.checkPrMerged("", function(endpoint: string): (boolean, string)
			table.insert(calls, endpoint)
			return true, prList("main", "2026-12-06T18:43:21Z")
		end)
		t.expect(ok).toBe(false)
		t.expect(#calls).toBe(0)
	end)

	it("commits/pulls match skips fallback", function()
		local calls: { string } = {}
		local ok = dispatch.checkPrMerged(SHA, function(endpoint: string): (boolean, string)
			table.insert(calls, endpoint)
			return true, prList("main", "2026-12-06T18:43:21Z")
		end)
		t.expect(ok).toBe(true)
		t.expect(calls).toEqual({ PRIMARY })
		t.expect(dispatch.PR_MERGED_PULLS_ENDPOINT).toBe(FALLBACK)
	end)

	it(
		"empty or error (`(false, validMatchingJson)`) commits/pulls falls back once and validates via prMergedFrom",
		function()
			-- Case 1: primary returns [] (index lag), fallback returns matching merged main PR.
			local calls1: { string } = {}
			local ok1 = dispatch.checkPrMerged(SHA, function(endpoint: string): (boolean, string)
				table.insert(calls1, endpoint)
				if endpoint == PRIMARY then
					return true, "[]"
				end
				return true, prList("main", "2026-12-06T18:43:21Z")
			end)
			t.expect(ok1).toBe(true)
			t.expect(calls1).toEqual({ PRIMARY, FALLBACK })

			-- Case 2: primary returns (false, validMatchingJson) — ok flag must be respected, triggering fallback.
			local calls2: { string } = {}
			local ok2 = dispatch.checkPrMerged(SHA, function(endpoint: string): (boolean, string)
				table.insert(calls2, endpoint)
				if endpoint == PRIMARY then
					return false, prList("main", "2026-12-06T18:43:21Z")
				end
				return true, prList("main", "2026-12-06T18:43:21Z")
			end)
			t.expect(ok2).toBe(true)
			t.expect(calls2).toEqual({ PRIMARY, FALLBACK })
		end
	)

	it(
		"fail-closed on unmerged, non-main, wrong sha, invalid JSON, or fallback error (`(false, validMatchingJson)`)",
		function()
			local badFallbacks: { { name: string, ok: boolean, body: string } } = {
				{ name = "empty", ok = true, body = "[]" },
				{ name = "unmerged", ok = true, body = prList("main", nil, SHA) },
				{ name = "non-main", ok = true, body = prList("side", "2026-12-06T18:43:21Z", SHA) },
				{ name = "wrong-sha", ok = true, body = prList("main", "2026-12-06T18:43:21Z", OTHER_SHA) },
				{ name = "invalid-json", ok = true, body = "not json" },
				{
					name = "fallback-error-with-valid-json",
					ok = false,
					body = prList("main", "2026-12-06T18:43:21Z", SHA),
				},
			}
			for _, tc in badFallbacks do
				local calls: { string } = {}
				local res = dispatch.checkPrMerged(SHA, function(endpoint: string): (boolean, string)
					table.insert(calls, endpoint)
					if endpoint == PRIMARY then
						return true, "[]"
					end
					return tc.ok, tc.body
				end)
				t.assert(res == false, `expected false for {tc.name}`)
				t.expect(calls).toEqual({ PRIMARY, FALLBACK })
			end
		end
	)
end)
