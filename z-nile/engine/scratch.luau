--!strict
-- Thin engine adapter for symlink-safe Spotlight and Time Machine exclusion stamping (c0610).
local fs = require("@lune/fs")
local process = require("@lune/process")
local sh = require("../lib/sh")

local scratch = {}

local BACKUP_ATTR = "com.apple.metadata:com_apple_backup_excludeItem"
local BACKUP_HEX =
	"62706c69737430305f1011636f6d2e6170706c652e6261636b75706408000000000000010100000000000000010000000000000000000000000000001c"

-- Stamps `dir` with .metadata_never_index (atomic replace) and macOS backup-exclusion xattr without following symlinks.
function scratch.stampNoIndex(dir: string): (boolean, string?)
	if dir == "" then
		return false, "stampNoIndex: empty directory path"
	end
	local clean = if dir == "/" then dir else (string.gsub(dir, "/+$", ""))
	if process.exec("test", { "-L", clean }).ok or not fs.isDir(clean) then
		return false, `stampNoIndex: {clean} is not a plain directory (symlink or missing); refusing`
	end
	local marker = `{clean}/.metadata_never_index`
	local isSym = process.exec("test", { "-L", marker }).ok
	if not isSym and fs.isDir(marker) then
		return false, `stampNoIndex: {marker} is a directory; refusing`
	end
	if isSym or not fs.isFile(marker) then
		local ok, err = pcall(function(): boolean
			sh.writeReplacing(marker, "")
			return true
		end)
		if not ok then
			return false, `stampNoIndex: {err}`
		end
	end
	if process.os == "macos" then
		local probe = process.exec("xattr", { "-s", "-p", BACKUP_ATTR, clean })
		if not probe.ok then
			local set = process.exec("xattr", { "-s", "-wx", BACKUP_ATTR, BACKUP_HEX, clean })
			if not set.ok then
				local lower = string.lower(set.stderr)
				if
					string.find(lower, "operation not supported", 1, true)
					or string.find(lower, "not supported", 1, true)
				then
					return true, nil
				end
				return false, `stampNoIndex: xattr failed on {clean}: {sh.trim(set.stderr)}`
			end
		end
	end
	return true, nil
end

return scratch
