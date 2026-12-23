--!strict
-- d0632: work next resolves the agent session model without relying on HOME in (*worker).canFor.
local fs = require("@lune/fs")
local process = require("@lune/process")
local t = require("@tests/lib/t")

local TOP = (string.gsub(process.exec("git", { "rev-parse", "--show-toplevel" }).stdout, "%s+$", ""))
local WORKERLIVE = `{TOP}/z-nile/go/internal/cmd/work/workerlive.go`

return t.spec("d0632: agent session home", function(it)
	it("resolves session model without HOME", function()
		local src = fs.readFile(WORKERLIVE)
		local fnStart = string.find(src, "func (w *worker) canFor(", 1, true)
		t.expect(fnStart ~= nil).toBe(true)
		local fnEnd = string.find(src, "\n}\n", fnStart :: number, true)
		t.expect(fnEnd ~= nil).toBe(true)
		local body = string.sub(src, fnStart :: number, (fnEnd :: number) + 2)

		t.expect(string.find(body, 'delete(env, "HOME")', 1, true) ~= nil).toBe(true)
		t.expect(string.find(body, "model.SessionModel(guardutil.EnvMap(w.env.Environ),", 1, true) == nil)
			.toBe(true)
		t.expect(string.find(body, "model.SessionModel(env, layers, cliName)", 1, true) ~= nil).toBe(true)
	end)
end)
