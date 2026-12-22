--!strict
-- c0210 E8 (prep): f0169 AC2 as c0210 overrides it, against the prototype's plan. Copy it into pickman/tests/acceptance/f0169/
-- of the prototype as e8.spec.luau and run it from pickman/: ./zn run --time 300 -- lune run tests/run -- tests/acceptance/f0169/e8.spec.luau
local Beta = require("@pickman_scripts/lib/beta")
local t = require("@tests/lib/t")
return t.spec("E8 f0169 AC2 after c0210", function(it)
	-- c0210 override: Beta.plan reads the experience's manifest, and Beta's test mode is written out as PaidPlay "test" with
	-- every product id 0 (the owner's two-place plan, 2026-12-08), so the case checks test mode, never live
	it("leaves Beta.plan in test mode, never live", function()
		local fs = require("@lune/fs")
		local Experience = require("@pickman_scripts/lib/experience")
		local manifest = Experience.parse(fs.readFile("../portal/experience.json"))
		t.expect(manifest ~= nil).toBe(true)
		local betaPlan = Beta.plan({
			ROBLOX_API_KEY = "beta-key",
			ROBLOX_BETA_UNIVERSE_ID = "8001",
			ROBLOX_BETA_PLACE_ID = "8002",
			ROBLOX_BETA_GAME_PLACE_ID = "8003",
		}, manifest :: any, {})
		t.expect(betaPlan ~= nil).toBe(true)
		t.expect(#(betaPlan :: Beta.Plan).targets).toBe(2)
		for _, target in (betaPlan :: Beta.Plan).targets do
			t.expect((target.attributes :: any).PaidPlay).toBe("test")
			t.expect((target.attributes :: any).PlayProductId).toBe(0)
			t.expect((target.attributes :: any).ContinueProductId).toBe(0)
		end
	end)
end)
