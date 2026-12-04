--!strict
local net = require("@lune/net")
local serde = require("@lune/serde")

local parsed =
	serde.decode("toml", '[linear]\nenabled = true\nlabel = "zn"\n[docs]\nenabled = true\nfolder = "fld_1"\n')
assert(parsed.linear.enabled == true and parsed.linear.label == "zn", "linear toml mismatch")
assert(parsed.docs.enabled == true and parsed.docs.folder == "fld_1", "docs toml mismatch")

local handle: net.ServeHandle? = nil
local port = 0
for _ = 1, 20 do
	local candidate = math.random(35000, 55000)
	local ok, h = pcall(net.serve, candidate, function(req)
		return {
			status = 200,
			headers = { ["Content-Type"] = "application/json" },
			body = serde.encode("json", { method = req.method, path = req.path }),
		}
	end)
	if ok then
		handle = h
		port = candidate
		break
	end
end
assert(handle ~= nil and port > 0, "failed to bind loopback port")

local res = net.request({
	url = `http://127.0.0.1:{port}/v1/pages/abc`,
	method = "GET",
})
assert(res.ok and res.statusCode == 200, `request failed: {res.statusCode}`)
local decoded = serde.decode("json", res.body)
assert(decoded.method == "GET" and decoded.path == "/v1/pages/abc", "unexpected echo response");
(handle :: net.ServeHandle).stop()
print(`E1 PASS: toml + net.serve + net.request ok on port {port}`)
