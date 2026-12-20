--!strict
-- E6 load experiment for f0212: measure step cost and snapshot bytes for N = 8, 16, 24, 32 players.
-- Reproduces the numbers recorded in E6-load.log against f0211's Maps and World.
local Maps = require("@logic/Maps")
local World = require("@logic/World")
local serde = require("@lune/serde")

local function makeRng(seed: number): (n: number) -> number
	local s = seed
	return function(n: number): number
		s = (s * 48271) % 2147483647
		return (s % n) + 1
	end
end

local function naiveSnapshot(w: any, seq: number, names: { [number]: string }, winner: string?): any
	local snakes = table.create(#w.snakes)
	for i, s in w.snakes do
		snakes[i] = {
			id = s.id,
			name = names[s.id],
			body = s.body,
			heading = s.heading,
			lives = s.lives,
			score = s.score,
			state = s.state,
			boosting = false,
		}
	end
	return {
		seq = seq,
		map = w.map,
		side = w.layout.side,
		goal = Maps.goal(w.map),
		phase = w.phase,
		timer = math.floor(w.timer * 100) / 100,
		walls = w.layout.walls,
		apples = w.apples,
		golden = nil,
		crumbs = {},
		snakes = snakes,
		winner = winner,
		top3 = {
			{ id = 1, name = names[1], length = #w.snakes[1].body },
			{ id = 2, name = names[2], length = #w.snakes[2].body },
			{ id = 3, name = names[3], length = #w.snakes[3].body },
		},
	}
end

local function compactSnapshot(w: any, seq: number, includeStatic: boolean, winner: string?): any
	local snakes = table.create(#w.snakes)
	for i, s in w.snakes do
		local b = table.create(#s.body * 2)
		for j, seg in s.body do
			b[j * 2 - 1] = seg.x
			b[j * 2] = seg.y
		end
		snakes[i] = {
			s.id,
			b,
			s.heading,
			s.lives,
			s.score,
			if s.state == "ready"
				then 0
				elseif s.state == "alive" then 1
				elseif s.state == "dying" then 2
				else 3,
			0,
		}
	end
	local apples = table.create(#w.apples * 2)
	for i, a in w.apples do
		apples[i * 2 - 1] = a.x
		apples[i * 2] = a.y
	end
	local snap: any = {
		q = seq,
		m = w.map,
		p = w.phase,
		t = math.floor(w.timer * 100) / 100,
		a = apples,
		s = snakes,
		w = winner,
	}
	if includeStatic then
		local walls = table.create(#w.layout.walls * 4)
		for i, wl in w.layout.walls do
			local o = (i - 1) * 4
			walls[o + 1] = wl.x
			walls[o + 2] = wl.y
			walls[o + 3] = if wl.dir == "H" then 0 else 1
			walls[o + 4] = wl.length
		end
		snap.d = w.layout.side
		snap.g = Maps.goal(w.map)
		snap.wl = walls
	end
	return snap
end

local function runCase(n: number, mapNum: number, ticks: number)
	local draw = makeRng(12345 + n * 97)
	local w = World.new(n, draw)
	local layout = Maps.roll(mapNum, n, draw)
	World.start(w, layout, draw)
	local names: { [number]: string } = {}
	for i = 1, n do
		names[i] = `Player{i}`
		w.snakes[i].grow = 10
		w.snakes[i].lives = 999
	end

	for _ = 1, 100 do
		for i = 1, n do
			if draw(8) == 1 then
				World.turn(w, i, if draw(2) == 1 then "Left" else "Right")
			end
		end
		World.advance(w, 1 / 30, draw)
		if w.phase == "clear" then
			layout = Maps.roll(mapNum, n, draw)
			World.start(w, layout, draw)
			for i = 1, n do
				w.snakes[i].grow = 10
				w.snakes[i].lives = 999
			end
		end
	end

	local times = table.create(ticks)
	local naiveBytesTotal = 0
	local compactBytesTotal = 0
	local staticBytes = 0
	local totalSegs = 0
	for k = 1, ticks do
		for i = 1, n do
			if draw(6) == 1 then
				World.turn(w, i, if draw(2) == 1 then "Left" else "Right")
			end
		end
		local t0 = os.clock()
		World.advance(w, 1 / 30, draw)
		times[k] = (os.clock() - t0) * 1000
		if k % 2 == 0 then
			naiveBytesTotal += #serde.encode("json", naiveSnapshot(w, k, names, nil))
			compactBytesTotal += #serde.encode("json", compactSnapshot(w, k, false, nil))
			if staticBytes == 0 then
				staticBytes = #serde.encode("json", compactSnapshot(w, k, true, nil))
			end
		end
		for _, s in w.snakes do
			totalSegs += #s.body
		end
	end

	table.sort(times)
	local sum = 0
	for _, tm in times do
		sum += tm
	end
	local avg = sum / #times
	local p95 = times[math.ceil(#times * 0.95)]
	local mx = times[#times]
	local samples = math.floor(ticks / 2)
	local avgNaive = naiveBytesTotal / samples
	local avgCompact = compactBytesTotal / samples
	print(
		string.format(
			"N=%2d side=%2d map=%2d avgSegs=%5.1f | step avg=%.3fms p95=%.3fms max=%.3fms | naive=%5.0fB (%.1fKB/s/cli) | compact=%4.0fB (%.1fKB/s/cli) | static=%4.0fB",
			n,
			w.layout.side,
			mapNum,
			totalSegs / ticks,
			avg,
			p95,
			mx,
			avgNaive,
			avgNaive * 15 / 1024,
			avgCompact,
			avgCompact * 15 / 1024,
			staticBytes
		)
	)
end

for _, n in { 8, 16, 24, 32 } do
	runCase(n, 1, 600)
	runCase(n, 10, 600)
end
