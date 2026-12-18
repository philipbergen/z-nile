--!strict
-- c0494 AC5: usage text, zz-rules, zz-arch, and SETUP.md document `./zn doctor --models` and the
-- live CLI model catalog preflight in `./zn dispatch` and `./zn idea`.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))

local function has(text: string, needle: string, where: string)
	if string.find(text, needle, 1, true) == nil then
		error(`{where} lacks: {needle}`, 2)
	end
end

return t.spec("c0494 docs and restated rules", function(it)
	it(
		"AC5: main usage, zz-rules, zz-arch, and SETUP.md document ./zn doctor --models and live CLI preflight",
		function()
			-- c0524 override: the usage is the Go zn's (z-nile/go/cmd/zn/main.go) and the flag is read by the Go doctor
			-- command (z-nile/engine/main.luau is deleted)
			local main = fs.readFile(`{TOP}/z-nile/go/cmd/zn/main.go`)
			has(main, "doctor [--parity] [--models]", "z-nile/go/cmd/zn/main.go")
			local doctor = fs.readFile(`{TOP}/z-nile/go/internal/cmd/doctor/doctor.go`)
			has(doctor, 'k != "--parity" && k != "--models"', "z-nile/go/internal/cmd/doctor/doctor.go")

			local rules = fs.readFile(`{TOP}/z-nile/skills/zz-rules/SKILL.md`)
			has(rules, "./zn doctor [--parity] [--models]", "z-nile/skills/zz-rules/SKILL.md")
			has(rules, "modelpreflight", "z-nile/skills/zz-rules/SKILL.md")

			local arch = fs.readFile(`{TOP}/z-nile/skills/zz-arch/SKILL.md`)
			has(arch, "modelpreflight", "z-nile/skills/zz-arch/SKILL.md")

			local setup = fs.readFile(`{TOP}/SETUP.md`)
			has(setup, "./zn doctor --models", "SETUP.md")
		end
	)
end)
