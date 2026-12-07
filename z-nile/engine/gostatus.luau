--!strict
-- Pure plain-text formatter for `./zn go-status` (c0447).
local goreach = require("./goreach")

local gostatus = {}

function gostatus.format(res: goreach.AnalysisResult): string
	local lines: { string } = {}

	local goCount, luauCount = 0, 0
	for _, c in res.commands do
		if c.form == "Go" then
			goCount += 1
		else
			luauCount += 1
		end
	end
	table.insert(lines, `Commands ({goCount} Go, {luauCount} Luau):`)
	for _, c in res.commands do
		local suffix = if c.note then `  ({c.note})` else ""
		table.insert(lines, `{c.name}  {c.form}{suffix}`)
	end

	table.insert(lines, "")
	table.insert(lines, "Engine Luau lines:")
	local totalFiles, totalLines = 0, 0
	for _, lc in res.lineCounts do
		totalFiles += lc.files
		totalLines += lc.lines
		table.insert(lines, `{lc.dir}  {lc.lines} lines ({lc.files} files)`)
	end
	table.insert(lines, `total  {totalLines} lines ({totalFiles} files)`)

	table.insert(lines, "")
	table.insert(lines, "Specs reaching engine Luau:")
	local sumTotal, sumReaching, sumNaming, sumThrough, sumClean = 0, 0, 0, 0, 0
	for _, tr in res.trees do
		sumTotal += tr.total
		sumReaching += tr.reaching
		sumNaming += tr.naming
		sumThrough += tr.throughHelper
		sumClean += tr.clean
		table.insert(
			lines,
			`{tr.name}  total={tr.total}  reaching={tr.reaching}  naming={tr.naming}  through-helper={tr.throughHelper}  clean={tr.clean}`
		)
	end
	table.insert(
		lines,
		`total  total={sumTotal}  reaching={sumReaching}  naming={sumNaming}  through-helper={sumThrough}  clean={sumClean}`
	)

	table.insert(lines, "")
	table.insert(lines, `Helpers naming engine Luau ({#res.namingHelpers}):`)
	if #res.namingHelpers == 0 then
		table.insert(lines, "(none)")
	else
		for _, h in res.namingHelpers do
			table.insert(lines, `{h.file}: {table.concat(h.modules, ", ")}`)
		end
	end

	if #res.throughHelpers > 0 then
		table.insert(lines, "")
		table.insert(lines, `Helpers reaching engine Luau through another helper ({#res.throughHelpers}):`)
		for _, h in res.throughHelpers do
			table.insert(lines, `{h.file}: {table.concat(h.modules, ", ")}`)
		end
	end

	return table.concat(lines, "\n") .. "\n"
end

return gostatus
