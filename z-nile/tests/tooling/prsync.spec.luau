--!strict
-- Unit specs for c0614 prsync (URL parsing, GraphQL query construction + wrapper check, and PR reconciliation).
local fs = require("@lune/fs")
local pin = require("@tests/lib/pin")
local process = require("@lune/process")
local prsync = require("@znile/engine/prsync")
local renamed = require("@tests/lib/renamed")
local t = require("@tests/lib/t")
local wrapper = require("@znile/engine/wrapper")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

return t.spec("prsync unit specs", function(it)
	it(
		"parseRepo extracts owner and repo from GitHub URLs and rejects single-segment or hyphen-prefixed paths",
		function()
			local o1, r1 = prsync.parseRepo("https://github.com/acme/demo.git")
			t.expect(o1).toBe("acme")
			t.expect(r1).toBe("demo")

			local o2, r2 = prsync.parseRepo("git@github.com:org-1/repo.name.git")
			t.expect(o2).toBe("org-1")
			t.expect(r2).toBe("repo.name")

			local o3, r3 = prsync.parseRepo("/tmp/fixture/github.com/acme/demo.git")
			t.expect(o3).toBe("acme")
			t.expect(r3).toBe("demo")

			local oBad1, rBad1 = prsync.parseRepo("/tmp/fixture/github.com/fixture.git")
			t.expect(oBad1).toBe(nil)
			t.expect(rBad1).toBe(nil)

			local oBad2, rBad2 = prsync.parseRepo("/tmp/d0331-done-moved-github.com/acme/demo.git")
			t.expect(oBad2).toBe(nil)
			t.expect(rBad2).toBe(nil)

			local oBad3, rBad3 = prsync.parseRepo("/tmp/plain/origin.git")
			t.expect(oBad3).toBe(nil)
			t.expect(rBad3).toBe(nil)
		end
	)

	it(
		"buildQueryArgs constructs an inline variable-bound GraphQL read query accepted by wrapper.decideGh",
		function()
			local args = prsync.buildQueryArgs("acme", "demo", { "R0010/1/c0010", "R0010/2/c0020" })
			t.expect(args[1]).toBe("api")
			t.expect(args[2]).toBe("graphql")
			local decision = wrapper.decideGh(args, {})
			t.assert(decision.ok, `wrapper.decideGh refused query args: {decision.why}`)
		end
	)

	it(
		"parseGraphQL and parsePrList handle valid JSON, empty nodes, GraphQL errors, and legacy integer stubs",
		function()
			local raw =
				'{"data":{"repository":{"l1":{"nodes":[{"number":101,"baseRefName":"main"}]},"l2":{"nodes":[]},"l3":{"nodes":[{"number":103,"baseRefName":"R0010/2/c0020"}]}}}}'
			local prs, err = prsync.parseGraphQL(raw, { "R0010/1/c0010", "R0010/2/c0020", "R0010/3/c0030" })
			t.assert(prs ~= nil and err == nil, `unexpected parseGraphQL error: {err}`)
			t.expect(#(prs :: { prsync.PR })).toBe(2)
			t.expect((prs :: { prsync.PR })[1]).toEqual({
				layer = "R0010/1/c0010",
				number = "101",
				baseRefName = "main",
			})
			t.expect((prs :: { prsync.PR })[2]).toEqual({
				layer = "R0010/3/c0030",
				number = "103",
				baseRefName = "R0010/2/c0020",
			})

			local errPrs, gErr = prsync.parseGraphQL('{"errors":[{"message":"boom"}]}', { "R0010/1/c0010" })
			t.expect(errPrs).toBe(nil)
			t.assert(gErr ~= nil, "expected error on GraphQL errors")

			local pJson = prsync.parsePrList('[{"number":42,"baseRefName":"R0010/1/c0010"}]', "R0010/2/c0020")
			t.expect(pJson).toEqual({ layer = "R0010/2/c0020", number = "42", baseRefName = "R0010/1/c0010" })

			local pBare = prsync.parsePrList("7\n", "R0010/1/c0010")
			t.expect(pBare).toEqual({ layer = "R0010/1/c0010", number = "7", baseRefName = "" })
			t.expect(prsync.parsePrList("[]", "R0010/1/c0010")).toBe(nil)
		end
	)

	it(
		"reconcile uses batched GraphQL when available, skips main bases, falls back to pr list, and returns non-fatal warnings",
		function()
			local seen: { string } = {}
			local report = prsync.reconcile(
				"https://github.com/acme/demo.git",
				{ "R0010/1/c0010", "R0010/2/c0020" },
				function(args)
					table.insert(seen, table.concat(args, " "))
					if args[1] == "api" then
						return {
							ok = true,
							stdout = '{"data":{"repository":{"l1":{"nodes":[{"number":11,"baseRefName":"main"}]},"l2":{"nodes":[{"number":12,"baseRefName":"R0010/1/c0010"}]}}}}',
							stderr = "",
						}
					end
					return { ok = true, stdout = "", stderr = "" }
				end
			)
			t.expect(report.usedGraphQL).toBe(true)
			t.expect(#report.skipped).toBe(1)
			t.expect(#report.retargeted).toBe(1)
			t.expect(#report.warnings).toBe(0)
			t.expect(#seen).toBe(2)

			-- Fallback when GraphQL fails and pr edit fails for one PR
			local fbSeen: { string } = {}
			local fbReport = prsync.reconcile(
				"https://github.com/acme/demo.git",
				{ "R0010/1/c0010", "R0010/2/c0020" },
				function(args)
					table.insert(fbSeen, table.concat(args, " "))
					if args[1] == "api" then
						return { ok = false, stdout = "", stderr = "gql down" }
					elseif args[1] == "pr" and args[2] == "list" then
						if args[4] == "R0010/1/c0010" then
							return { ok = true, stdout = '[{"number":11,"baseRefName":"main"}]', stderr = "" }
						end
						return {
							ok = true,
							stdout = '[{"number":12,"baseRefName":"R0010/1/c0010"}]',
							stderr = "",
						}
					elseif args[1] == "pr" and args[2] == "edit" then
						return { ok = false, stdout = "", stderr = "edit failed" }
					end
					return { ok = true, stdout = "", stderr = "" }
				end
			)
			t.expect(fbReport.usedGraphQL).toBe(false)
			t.expect(#fbSeen).toBe(4)
			t.expect(#fbReport.skipped).toBe(1)
			t.expect(#fbReport.retargeted).toBe(0)
			t.expect(#fbReport.warnings).toBe(1)
			t.assert(
				string.find(fbReport.warnings[1], "gh pr edit 12 --base main", 1, true) ~= nil,
				"expected edit cmd"
			)
		end
	)

	it("pins the four narrowed promoted specs whole against comment-join and deleted assertions", function()
		local specs = {
			{
				path = `{TOP}/z-nile/tests/` .. `acceptance/{renamed.id("c0008")}/done-order.spec.luau`,
				want = "6f9404d69584325f562fd674b82a19852667b0edfedd4e11695cff5e6309c03b",
				comment = "-- c0120 override: fixtures live under the home's .cache (the jail refuses the checkout top's)",
				piece = 't.expect((string.find(log, "pr ready", 1, true))).toBe(nil)',
			},
			{
				path = `{TOP}/z-nile/tests/` .. `acceptance/{renamed.id("d0331")}/done-push.spec.luau`,
				want = "76ed05a6e5b44582ad51c07f143b14784c100247e18f7da920c3344d17778a66",
				comment = "-- the shim: every git call goes through; the push of the binding commit happens and then reports failure",
				piece = 't.expect(has(out, "reported a failure, and origin\'s main holds it: it landed")).toBe(true)',
			},
			{
				path = `{TOP}/z-nile/tests/` .. `acceptance/{renamed.id("d0331")}/done-moved.spec.luau`,
				want = "baebfb4c21731b69b3d16f738bc892e3ae9542b159f08243cde2b6b97634bb39",
				comment = "-- one binding commit, not one per attempt",
				piece = 't.expect(git(f.main, { "log", "-1", "--format=%s", "origin/main^1" }))\n\t\t\t\t.toBe("elsewhere: during the gate")',
			},
			{
				path = `{TOP}/z-nile/tests/` .. `acceptance/{renamed.id("c0488")}/done-cas-skip.spec.luau`,
				want = "4a2ec25470651b38cd0fe0892e67a9b4795f00220ee4c7280d1a991ed8ae48d2",
				comment = "-- Attempt 1's spend row is carried across Attempt 2 into Attempt 3's single binding commit",
				piece = 't.expect(has(out, "blast-radius tree hash unchanged; skipping gate on attempt 2")).toBe(true)',
			},
		}
		for _, spec in specs do
			local text = fs.readFile(spec.path)
			t.expect(pin.digest(text)).toBe(spec.want)
			t.expect(pin.digest(pin.joined(text, spec.comment)) ~= spec.want).toBe(true)
			t.expect(pin.digest(pin.without(text, spec.piece)) ~= spec.want).toBe(true)
		end
	end)
end)
