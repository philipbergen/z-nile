--!strict
local net = require("@lune/net")
local process = require("@lune/process")

local port = 0
local handle: net.ServeHandle? = nil
for _ = 1, 20 do
	local candidate = math.random(35000, 55000)
	local ok, h = pcall(net.serve, candidate, function(req)
		return { status = 200, body = "hello:" .. req.path }
	end)
	if ok then
		handle = h
		port = candidate
		break
	end
end
assert(handle ~= nil and port > 0, "failed to bind loopback port")
local r = process.exec("curl", { "-sS", "--max-time", "3", `http://127.0.0.1:{port}/ping` });
(handle :: net.ServeHandle).stop()
assert(r.ok and r.stdout == "hello:/ping", `curl failed: code={r.code} out={r.stdout} err={r.stderr}`)
print(`E2 PASS: process.exec(curl) hit in-process net.serve on port {port}`)
