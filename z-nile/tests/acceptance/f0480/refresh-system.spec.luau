--!strict
-- f0480 AC7: `done` and `sync` never write a `zn` owned by root or by another user;
-- when `/usr/local/bin/zn` was built from an older commit than `origin/main`'s latest `z-nile/`
-- change, they leave it as it is and print `sudo zn install`.
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0480 AC7 never write root/foreign system zn; print sudo zn install when stale", function(it)
	it(
		"Go unit tests enforce zero writes to root/foreign /usr/local/bin/zn and print sudo zn install iff older",
		function()
			zn.needGo()
			local base = zn.fresh("f0480-refresh-system")
			zn.runGoTest(
				base,
				"./cmd/zn",
				"^(TestRefreshNeverWritesSystemBinaryOwnedByRootOrOtherUser|TestRefreshSkipsNoticeWhenSystemBinaryMatchesOriginMain|TestPlanRefresh)$",
				{
					"TestRefreshNeverWritesSystemBinaryOwnedByRootOrOtherUser",
					"TestRefreshSkipsNoticeWhenSystemBinaryMatchesOriginMain",
					"TestPlanRefresh",
				}
			)
		end
	)
end)
