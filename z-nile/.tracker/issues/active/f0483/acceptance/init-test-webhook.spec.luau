--!strict
-- f0483 AC4: Setup detects the project's test command for confirmation and stores an optional
-- https:// webhook URL in notify.toml without committing secrets.
local fs = require("@lune/fs")
local t = require("@tests/lib/t")
local zn = require("./znlib")

return t.spec("f0483 AC4 test command detection and optional webhook URL", function(it)
	it(
		"detects project test commands, validates https webhooks, and writes notify.toml outside git",
		function()
			local here = zn.checkout()
			if not fs.isDir(`{here}/z-nile/go/internal/setup`) then
				error("missing z-nile/go/internal/setup package", 0)
			end
			local godir, env = zn.copyGo("f0483-init-webhook")
			local r = zn.goTest(
				godir,
				env,
				"./internal/setup",
				"TestInspectTestCommand|TestValidateWebhookURL|TestNotifyTomlSecretIsolation"
			)
			if not r.ok then
				error(`go test ./internal/setup test/webhook failed:\n{r.stdout}\n{r.stderr}`, 0)
			end
		end
	)
end)
