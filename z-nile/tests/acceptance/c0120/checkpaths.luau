--!strict
-- Thin re-export of @znile/engine/checkpaths so existing c0120/c0371/tooling specs keep their require path (c0463).
local checkpaths = require("@znile/engine/checkpaths")

export type Item = checkpaths.Item
export type Scan = checkpaths.Scan

return checkpaths
