--!strict
-- Thin client adapter for the shared N-player Snake arena HUD (f0212).
-- Renders WinnerBanner and Top3/{Row1,Row2,Row3} with zero load-time side effects.
export type TopEntry = { id: number, name: string, length: number }
export type HudData = { winnerBanner: string, top3: { TopEntry } }

export type Handle = {
	banner: TextLabel,
	rows: { TextLabel },
}

local ArenaHud = {}

function ArenaHud.mount(parent: Instance): Handle
	local banner = Instance.new("TextLabel")
	banner.Name = "WinnerBanner"
	banner.Position = UDim2.fromScale(0.2, 0.12)
	banner.Size = UDim2.fromScale(0.6, 0.1)
	banner.BackgroundTransparency = 1
	banner.Font = Enum.Font.GothamBold
	banner.TextColor3 = Color3.fromRGB(255, 215, 70)
	banner.TextXAlignment = Enum.TextXAlignment.Center
	banner.Text = ""
	banner.Visible = false
	banner.Parent = parent

	local board = Instance.new("Frame")
	board.Name = "Top3"
	board.Position = UDim2.fromOffset(16, 200)
	board.Size = UDim2.fromOffset(220, 90)
	board.BackgroundTransparency = 1
	board.Parent = parent

	local rows: { TextLabel } = table.create(3)
	for i = 1, 3 do
		local row = Instance.new("TextLabel")
		row.Name = `Row{i}`
		row.Position = UDim2.fromOffset(0, (i - 1) * 28)
		row.Size = UDim2.fromOffset(220, 24)
		row.BackgroundTransparency = 1
		row.Font = Enum.Font.Gotham
		row.TextColor3 = Color3.fromRGB(245, 248, 252)
		row.TextXAlignment = Enum.TextXAlignment.Left
		row.Text = ""
		row.Visible = false
		row.Parent = board
		rows[i] = row
	end

	return {
		banner = banner,
		rows = rows,
	}
end

function ArenaHud.update(handle: Handle, hud: HudData)
	if hud.winnerBanner ~= "" then
		handle.banner.Text = hud.winnerBanner
		handle.banner.Visible = true
	else
		handle.banner.Text = ""
		handle.banner.Visible = false
	end

	for i = 1, 3 do
		local entry = hud.top3[i]
		local row = handle.rows[i]
		if entry ~= nil then
			row.Text = `{i}. {entry.name} - {entry.length}`
			row.Visible = true
		else
			row.Text = ""
			row.Visible = false
		end
	end
end

return ArenaHud
