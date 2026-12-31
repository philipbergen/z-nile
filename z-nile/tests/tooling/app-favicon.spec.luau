--!strict
-- f0852: z-nile/app/index.html includes a single inline SVG data-URI favicon link
-- in <head> using the philip-bergen.com gold-e palette with zero purple.
local fixture = require("@tests/lib/fixture")
local fs = require("@lune/fs")
local t = require("@tests/lib/t")

local function percentDecode(s: string): (string?, string?)
	local err: string? = nil
	local decoded = string.gsub(s, "%%(..)", function(hex: string)
		local n = tonumber(hex, 16)
		if n == nil or #hex ~= 2 then
			err = `invalid percent-escape %{hex}`
			return ""
		end
		return string.char(n)
	end)
	if err ~= nil then
		return nil, err
	end
	return decoded, nil
end

local function hasBadPercentEscape(s: string): boolean
	local stripped = string.gsub(s, "%%[0-9a-fA-F][0-9a-fA-F]", "")
	return string.find(stripped, "%", 1, true) ~= nil
end

local function isPurple(hex: string): (boolean, number)
	local r = (tonumber(string.sub(hex, 2, 3), 16) or 0) / 255
	local g = (tonumber(string.sub(hex, 4, 5), 16) or 0) / 255
	local b = (tonumber(string.sub(hex, 6, 7), 16) or 0) / 255
	local mx = math.max(r, g, b)
	local mn = math.min(r, g, b)
	local d = mx - mn
	if d == 0 then
		return false, 0
	end
	local hue: number
	if mx == r then
		hue = ((g - b) / d) % 6
	elseif mx == g then
		hue = (b - r) / d + 2
	else
		hue = (r - g) / d + 4
	end
	hue *= 60
	if hue < 0 then
		hue += 360
	end
	local lum = (mx + mn) / 2
	local sat = (d / (1 - math.abs(2 * lum - 1))) * 100
	return hue >= 235 and hue <= 322 and sat >= 15, hue
end

local function readAttr(tag: string, name: string): string?
	local dq = string.match(tag, `%s{name}%s*=%s*"([^"]*)"`)
	if dq ~= nil then
		return dq
	end
	local sq = string.match(tag, `%s{name}%s*=%s*'([^']*)'`)
	if sq ~= nil then
		return sq
	end
	return nil
end

local function readIconLinks(html: string): { string }
	local out: { string } = {}
	for tag in string.gmatch(html, "<[lL][iI][nN][kK]%s[^>]*>") do
		local rel = readAttr(tag, "rel")
		if rel ~= nil then
			local lower = string.lower(rel)
			if lower == "icon" or string.find(lower, "icon", 1, true) ~= nil then
				table.insert(out, tag)
			end
		end
	end
	return out
end

local function readThemeTokens(html: string): { [string]: boolean }
	local tokens: { [string]: boolean } = {}
	local rootBlock = string.match(html, ":root%b{}")
	local darkBlock = string.match(html, '%[data%-theme="dark"%]%b{}')
	for _, block in { rootBlock, darkBlock } do
		if block ~= nil then
			for hex in string.gmatch(block, "#[0-9a-fA-F]+") do
				if #hex == 7 then
					tokens[string.lower(hex)] = true
				end
			end
		end
	end
	return tokens
end

return t.spec("f0852 z-nile app inline SVG favicon", function(it)
	local home = fixture.physical(".") :: string
	local htmlPath = `{home}/app/index.html`

	it("declares exactly one icon link inside <head> with no /favicon.ico reference", function()
		local html = fs.readFile(htmlPath)
		local head = string.match(html, "<[hH][eE][aA][dD]%s*>(.-)</[hH][eE][aA][dD]>")
		t.assert(head ~= nil, "index.html is missing a <head>...</head> block")
		local headIcons = readIconLinks(head :: string)
		local allIcons = readIconLinks(html)
		t.expect(#allIcons).toBe(1)
		t.expect(#headIcons).toBe(1)
		t.expect((string.find(string.lower(html), "/favicon.ico", 1, true))).toBe(nil)
		t.expect(readAttr(headIcons[1], "rel")).toBe("icon")
		t.expect(readAttr(headIcons[1], "type")).toBe("image/svg+xml")
	end)

	it("uses a properly encoded, self-contained inline SVG data URI", function()
		local html = fs.readFile(htmlPath)
		local icons = readIconLinks(html)
		t.expect(#icons).toBe(1)
		local href = readAttr(icons[1], "href")
		t.assert(href ~= nil, "icon <link> is missing href attribute")
		local prefix = "data:image/svg+xml,"
		t.assert(
			string.sub(href :: string, 1, #prefix) == prefix,
			"favicon href must start with data:image/svg+xml,"
		)
		local payload = string.sub(href :: string, #prefix + 1)
		t.expect((string.find(payload, "#", 1, true))).toBe(nil)
		t.expect(hasBadPercentEscape(payload)).toBe(false)
		local svg, err = percentDecode(payload)
		t.expect(err).toBe(nil)
		t.assert(svg ~= nil, "decoded SVG must not be nil")
		local text = svg :: string
		t.assert(string.sub(text, 1, 4) == "<svg", "decoded payload must start with <svg")
		t.assert(string.sub(text, -6) == "</svg>", "decoded payload must end with </svg>")
		t.assert(
			string.find(text, "http://www.w3.org/2000/svg", 1, true) ~= nil,
			"SVG must declare the SVG namespace"
		)
		t.assert(string.find(text, "viewBox=", 1, true) ~= nil, "SVG must declare a viewBox")
		local lower = string.lower(text)
		t.expect((string.find(lower, "<script", 1, true))).toBe(nil)
		t.expect((string.find(lower, "<image", 1, true))).toBe(nil)
		t.expect((string.find(lower, "base64", 1, true))).toBe(nil)
		t.expect((string.find(lower, "data:", 1, true))).toBe(nil)
		t.expect((string.find(lower, "https://", 1, true))).toBe(nil)
		t.expect((string.find(lower, "url(http", 1, true))).toBe(nil)
		t.expect(string.match(lower, "%son[a-z]+=")).toBe(nil)
		t.assert(string.find(text, "<rect", 1, true) ~= nil, "logo SVG must draw the rounded badge")
		t.assert(string.find(text, "<path", 1, true) ~= nil, "logo SVG must draw the z-river path")
	end)

	it("uses only six-digit gold-e palette hex colors with zero purple", function()
		local html = fs.readFile(htmlPath)
		local icons = readIconLinks(html)
		t.expect(#icons).toBe(1)
		local href = readAttr(icons[1], "href") :: string
		t.assert(href ~= nil, "icon <link> is missing href attribute")
		local payload = string.sub(href, #"data:image/svg+xml," + 1)
		local svg = percentDecode(payload) :: string
		t.assert(svg ~= nil, "decoded SVG must not be nil")
		local tokens = readThemeTokens(html)
		local count = 0
		local hasGold = false
		local hasDark = false
		for hex in string.gmatch(svg, "#[0-9a-fA-F]+") do
			count += 1
			t.assert(#hex == 7, `color {hex} must be six-digit hex`)
			local low = string.lower(hex)
			t.assert(tokens[low] == true, `color {low} is not in index.html gold-e palette tokens`)
			local purple, hue = isPurple(low)
			t.assert(not purple, `color {low} is purple (hue {math.floor(hue)})`)
			if low == "#f4d98e" or low == "#d4a550" then
				hasGold = true
			end
			if low == "#2c2723" or low == "#241f1b" then
				hasDark = true
			end
		end
		t.assert(count >= 4, "favicon SVG must use at least four gold-e palette colors")
		t.assert(hasGold, "favicon SVG must include a gold accent color (#f4d98e or #d4a550)")
		t.assert(hasDark, "favicon SVG must include a dark brown badge color (#2c2723 or #241f1b)")
	end)
end)
