--!strict
-- Contract regression specs for Snake client adapters (R0554 final review F1-F5).
local Look = require("@arcade/Logic/Look")
local Maps = require("@logic/Maps")
local Pad = require("@arcade/Logic/Pad")
local SnakeView = require("@logic/SnakeView")
local Touch = require("@arcade/Logic/Touch")
local luau = require("@lune/luau")
local place = require("@tests/lib/place")
local t = require("@tests/lib/t")

local function makeSignal()
	local fns: { (...any) -> () } = {}
	return {
		Connect = function(_self: any, fn: (...any) -> ())
			table.insert(fns, fn)
			return { Disconnect = function() end }
		end,
		fire = function(...: any)
			for _, fn in table.clone(fns) do
				fn(...)
			end
		end,
	}
end

local function makeEnum(): any
	local cache: { [string]: { [string]: any } } = {}
	return setmetatable({}, {
		__index = function(_self: any, group: string)
			local g = cache[group]
			if g == nil then
				g = setmetatable({}, {
					__index = function(_g: any, name: string)
						local item = { Name = name, Value = 200 }
						rawset(_g :: any, name, item)
						return item
					end,
				}) :: any
				cache[group] = g
			end
			return g
		end,
	})
end

local function makeInstance(className: string): any
	local children: { any } = {}
	local inst: any
	inst = {
		ClassName = className,
		Name = className,
		Enabled = true,
		IgnoreGuiInset = false,
		ScreenInsets = nil,
		ResetOnSpawn = true,
		Position = nil,
		Size = nil,
		BackgroundColor3 = nil,
		BackgroundTransparency = 0,
		BorderSizePixel = 0,
		Text = "",
		TextColor3 = nil,
		ClearAllChildren = function()
			table.clear(children)
		end,
		GetChildren = function()
			return children
		end,
		FindFirstChild = function(_self: any, name: string)
			for _, c in children do
				if c.Name == name then
					return c
				end
			end
			return nil
		end,
	}
	return setmetatable(inst, {
		__newindex = function(self: any, k: string, v: any)
			if k == "Parent" then
				local old = rawget(self, "_parent")
				if old ~= nil and old.GetChildren then
					local oc = old:GetChildren()
					for i, c in oc do
						if c == self then
							table.remove(oc, i)
							break
						end
					end
				end
				rawset(self, "_parent", v)
				if v ~= nil and v.GetChildren then
					table.insert(v:GetChildren(), self)
				end
			else
				rawset(self, k, v)
			end
		end,
	})
end

local function makeMathTypes(): any
	local UDim2 = {
		new = function(xs: number, xo: number, ys: number, yo: number)
			return { X = { Scale = xs, Offset = xo }, Y = { Scale = ys, Offset = yo } }
		end,
		fromOffset = function(x: number, y: number)
			return { X = { Scale = 0, Offset = x }, Y = { Scale = 0, Offset = y } }
		end,
		fromScale = function(x: number, y: number)
			return { X = { Scale = x, Offset = 0 }, Y = { Scale = y, Offset = 0 } }
		end,
	}
	local Color3 = {
		fromRGB = function(r: number, g: number, b: number)
			return { r = r, g = g, b = b }
		end,
	}
	local CFrame = {}
	function CFrame.new(x: number, y: number, z: number): any
		return { x = x, y = y, z = z, rx = 0, ry = 0, rz = 0 }
	end
	function CFrame.Angles(rx: number, ry: number, rz: number): any
		return { x = 0, y = 0, z = 0, rx = rx, ry = ry, rz = rz }
	end
	local cfMt = {
		__mul = function(a: any, b: any)
			return {
				x = a.x + b.x,
				y = a.y + b.y,
				z = a.z + b.z,
				rx = a.rx + b.rx,
				ry = a.ry + b.ry,
				rz = a.rz + b.rz,
			}
		end,
	}
	local origNew = CFrame.new
	local origAng = CFrame.Angles
	CFrame.new = function(x: number, y: number, z: number)
		return setmetatable(origNew(x, y, z), cfMt)
	end
	CFrame.Angles = function(rx: number, ry: number, rz: number)
		return setmetatable(origAng(rx, ry, rz), cfMt)
	end
	return { UDim2 = UDim2, Color3 = Color3, CFrame = CFrame }
end

local function makeRectUserdata(minX: number, minY: number, maxX: number, maxY: number): any
	local proxy = (newproxy :: any)(true)
	local mt = getmetatable(proxy)
	local data = {
		Min = { X = minX, Y = minY },
		Max = { X = maxX, Y = maxY },
	}
	mt.__index = function(_self: any, k: string)
		return (data :: any)[k]
	end
	return proxy
end

local function loadControls(touchEnabled: boolean, insetRect: any)
	local built = place.load()
	local mod = (built :: any)
		:GetService("ReplicatedStorage")
		:FindFirstChild("Games")
		:FindFirstChild("snake")
		:FindFirstChild("Controls")
	local enum = makeEnum()
	local mathTypes = makeMathTypes()
	local playerGui = makeInstance("PlayerGui")
	local boundFn: any = nil
	local fired: { { kind: string, value: any } } = {}
	local padLookCalls: { { x: number, y: number } } = {}
	local lookCalls: { { dx: number, dy: number } } = {}
	local testOpen = false
	local textBox: any = nil
	local inputBegan = makeSignal()
	local inputChanged = makeSignal()
	local inputEnded = makeSignal()
	local focusLost = makeSignal()
	local viewportChanged = makeSignal()
	local guiService: any = {
		TouchControlsEnabled = true,
		GetInsetArea = function()
			return insetRect
		end,
	}
	local uis: any = {
		TouchEnabled = touchEnabled,
		InputBegan = inputBegan,
		InputChanged = inputChanged,
		InputEnded = inputEnded,
		WindowFocusReleased = focusLost,
		GetFocusedTextBox = function()
			return textBox
		end,
	}
	local env: { [string]: any } = {
		Enum = enum,
		Instance = { new = makeInstance },
		UDim2 = mathTypes.UDim2,
		Color3 = mathTypes.Color3,
		workspace = {
			CurrentCamera = {
				ViewportSize = { X = 800, Y = 440 },
				GetPropertyChangedSignal = function()
					return viewportChanged
				end,
			},
		},
		game = {
			GetService = function(_self: any, name: string): any
				if name == "ContextActionService" then
					return {
						BindActionAtPriority = function(_s: any, _n: string, fn: any)
							boundFn = fn
						end,
					}
				elseif name == "GuiService" then
					return guiService
				elseif name == "UserInputService" then
					return uis
				elseif name == "Players" then
					return {
						LocalPlayer = {
							WaitForChild = function()
								return playerGui
							end,
						},
					}
				end
				return {}
			end,
		},
		require = function(spec: string): any
			if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
				return SnakeView
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Pad" then
				return Pad
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Touch" then
				return Touch
			elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Look" then
				return Look
			elseif spec == "@game/ReplicatedStorage/Arcade/TestPurchase" then
				return {
					isOpen = function()
						return testOpen
					end,
				}
			elseif spec == "@game/ReplicatedStorage/Snake/RemoteNames" then
				return {
					get = function()
						return {
							FireServer = function(_s: any, k: any, v: any)
								table.insert(fired, { kind = k, value = v })
							end,
						}
					end,
				}
			end
			return {}
		end,
	}
	local Controls = luau.load(mod.Source, { debugName = "Controls", environment = env })()
	Controls.start({
		lookBy = function(dx: number, dy: number)
			table.insert(lookCalls, { dx = dx, dy = dy })
		end,
		arrows = function() end,
		padLook = function(x: number, y: number)
			table.insert(padLookCalls, { x = x, y = y })
		end,
	})
	return {
		cb = boundFn,
		enum = enum,
		guiService = guiService,
		uis = uis,
		playerGui = playerGui,
		fired = fired,
		padLookCalls = padLookCalls,
		lookCalls = lookCalls,
		inputBegan = inputBegan,
		inputChanged = inputChanged,
		inputEnded = inputEnded,
		viewportChanged = viewportChanged,
		setTestOpen = function(v: boolean)
			testOpen = v
		end,
		setTextBox = function(v: any)
			textBox = v
		end,
	}
end

return t.spec("Snake client adapters contract", function(it)
	it("accepts Rect userdata in insetArea and aligns SnakeTouch with CoreUISafeInsets", function()
		local rect = makeRectUserdata(0, 40, 800, 440)
		t.expect(type(rect)).toBe("userdata")
		local h = loadControls(true, rect)
		local touchGui = h.playerGui:FindFirstChild("SnakeTouch")
		t.expect(touchGui ~= nil).toBe(true)
		t.expect(touchGui.ScreenInsets).toBe(h.enum.ScreenInsets.CoreUISafeInsets)
		t.expect(touchGui.IgnoreGuiInset).toBe(false)

		-- Button LEFT sits at CoreUISafeInsets height = 400 (not full 440)
		local leftBtn = touchGui:FindFirstChild("LEFT")
		t.expect(leftBtn ~= nil).toBe(true)
		local expectedY = 400 - SnakeView.TOUCH_BUTTON_SIZE - SnakeView.TOUCH_MARGIN
		t.expect(leftBtn.Position.Y.Offset).toBe(expectedY)

		-- Touch at raw screen Y = expectedY + 40 + 10 maps inside LEFT (y = expectedY + 10)
		local pre = #h.fired
		h.inputBegan.fire({
			UserInputType = h.enum.UserInputType.Touch,
			Position = { X = SnakeView.TOUCH_MARGIN + 10, Y = expectedY + 40 + 10 },
		}, false)
		t.expect(#h.fired).toBe(pre + 1)
		t.expect(h.fired[#h.fired].kind).toBe("turn")
		t.expect(h.fired[#h.fired].value).toBe("Left")
	end)

	it(
		"disables GuiService.TouchControlsEnabled and gates SnakeTouch on UserInputService.TouchEnabled",
		function()
			local desktop = loadControls(false, makeRectUserdata(0, 0, 800, 440))
			t.expect(desktop.guiService.TouchControlsEnabled).toBe(false)
			t.expect(desktop.playerGui:FindFirstChild("SnakeTouch")).toBe(nil)

			local phone = loadControls(true, makeRectUserdata(0, 0, 800, 440))
			t.expect(phone.guiService.TouchControlsEnabled).toBe(false)
			local gui = phone.playerGui:FindFirstChild("SnakeTouch")
			t.expect(gui ~= nil and gui.Enabled).toBe(true)

			-- Hides mounted touchGui if TouchEnabled later flips false and viewport resizes
			phone.uis.TouchEnabled = false
			phone.viewportChanged.fire()
			t.expect(gui.Enabled).toBe(false)
		end
	)

	it(
		"blocks inactive gamepad drift, ignores button End takeover, and gates stick Change while blocked",
		function()
			local h = loadControls(false, makeRectUserdata(0, 0, 800, 440))
			local cb = h.cb
			local enum = h.enum

			-- Activate Gamepad1 and hold boost
			cb("SnakeControls", enum.UserInputState.Begin, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.ButtonR2,
			})
			t.expect(h.fired[#h.fired].kind).toBe("boost")
			t.expect(h.fired[#h.fired].value).toBe(true)

			-- Inactive Gamepad2 button End must NOT steal activePad or release boost
			local preEnd = #h.fired
			local resEnd = cb("SnakeControls", enum.UserInputState.End, {
				UserInputType = enum.UserInputType.Gamepad2,
				KeyCode = enum.KeyCode.ButtonR2,
			})
			t.expect(resEnd).toBe(enum.ContextActionResult.Pass)
			t.expect(#h.fired).toBe(preEnd)

			-- Inactive Gamepad2 stick drift (0.25) must NOT drive padLook or steer
			local preLook = #h.padLookCalls
			local preSteer = #h.fired
			local resDrift = cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad2,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0.25, Y = 0 },
			})
			t.expect(resDrift).toBe(enum.ContextActionResult.Pass)
			t.expect(#h.padLookCalls).toBe(preLook)
			local resSteer = cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad2,
				KeyCode = enum.KeyCode.Thumbstick1,
				Position = { X = 0.3, Y = 0 },
			})
			t.expect(resSteer).toBe(enum.ContextActionResult.Pass)
			t.expect(#h.fired).toBe(preSteer)

			-- TestPurchase open blocks stick Change events on active Gamepad1
			h.setTestOpen(true)
			local resBlockedLook = cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0.9, Y = 0 },
			})
			t.expect(resBlockedLook).toBe(enum.ContextActionResult.Pass)
			t.expect(#h.padLookCalls).toBe(preLook)
			local resBlockedSteer = cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick1,
				Position = { X = -0.9, Y = 0 },
			})
			t.expect(resBlockedSteer).toBe(enum.ContextActionResult.Pass)
			t.expect(#h.fired).toBe(preSteer)

			-- Focused TextBox also blocks stick Change, while End still releases held boost
			h.setTestOpen(false)
			h.setTextBox({})
			local resBox = cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0.9, Y = 0 },
			})
			t.expect(resBox).toBe(enum.ContextActionResult.Pass)
			cb("SnakeControls", enum.UserInputState.End, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.ButtonR2,
			})
			t.expect(h.fired[#h.fired].kind).toBe("boost")
			t.expect(h.fired[#h.fired].value).toBe(false)
		end
	)

	it(
		"clears active gamepad look and latched steering when blocked by TestPurchase or focused TextBox",
		function()
			local h = loadControls(false, makeRectUserdata(0, 0, 800, 440))
			local cb = h.cb
			local enum = h.enum

			-- Activate Gamepad1 and tilt both sticks
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0.8, Y = 0 },
			})
			t.expect(h.padLookCalls[#h.padLookCalls].x).toBeNear(0.8, 1e-6)
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick1,
				Position = { X = -0.9, Y = 0 },
			})
			t.expect(h.fired[#h.fired].kind).toBe("turn")
			t.expect(h.fired[#h.fired].value).toBe("Left")

			-- Open TestPurchase and center Thumbstick2: must stop camera spin once and stay quiet on later blocked moves
			h.setTestOpen(true)
			local preClear = #h.padLookCalls
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0, Y = 0 },
			})
			t.expect(#h.padLookCalls).toBe(preClear + 1)
			t.expect(h.padLookCalls[#h.padLookCalls].x).toBe(0)
			t.expect(h.padLookCalls[#h.padLookCalls].y).toBe(0)

			local afterClear = #h.padLookCalls
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0.9, Y = 0 },
			})
			t.expect(#h.padLookCalls).toBe(afterClear)

			-- Close TestPurchase: fresh Thumbstick1 push left must emit "Left" (steerState was cleared)
			h.setTestOpen(false)
			local preTurn = #h.fired
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick1,
				Position = { X = -0.9, Y = 0 },
			})
			t.expect(#h.fired).toBe(preTurn + 1)
			t.expect(h.fired[#h.fired].kind).toBe("turn")
			t.expect(h.fired[#h.fired].value).toBe("Left")

			-- Same release check under a focused TextBox
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = -0.7, Y = 0.2 },
			})
			h.setTextBox({})
			local preBoxClear = #h.padLookCalls
			cb("SnakeControls", enum.UserInputState.Change, {
				UserInputType = enum.UserInputType.Gamepad1,
				KeyCode = enum.KeyCode.Thumbstick2,
				Position = { X = 0, Y = 0 },
			})
			t.expect(#h.padLookCalls).toBe(preBoxClear + 1)
			t.expect(h.padLookCalls[#h.padLookCalls].x).toBe(0)
			t.expect(h.padLookCalls[#h.padLookCalls].y).toBe(0)
		end
	)

	it(
		"renders Minimap SelfHeading pip oriented along self snake heading and hides it for remote/over snakes",
		function()
			local built = place.load()
			local mod = (built :: any)
				:GetService("ReplicatedStorage")
				:FindFirstChild("Games")
				:FindFirstChild("snake")
				:FindFirstChild("Minimap")
			local mathTypes = makeMathTypes()
			local Minimap = luau.load(mod.Source, {
				debugName = "Minimap",
				environment = {
					Instance = { new = makeInstance },
					UDim2 = mathTypes.UDim2,
					Color3 = mathTypes.Color3,
					require = function()
						return SnakeView
					end,
				},
			})()
			local gui = makeInstance("PlayerGui")
			local handle = Minimap.mount(gui)

			local dirs = {
				{ h = "N", dx = 0, dy = -0.03 },
				{ h = "S", dx = 0, dy = 0.03 },
				{ h = "E", dx = 0.03, dy = 0 },
				{ h = "W", dx = -0.03, dy = 0 },
			}
			for _, d in dirs do
				Minimap.update(handle, {
					walls = {},
					apples = {},
					golden = nil,
					crumbs = {},
					snakes = {
						{
							id = 1,
							isSelf = true,
							color = SnakeView.color(1),
							heading = d.h,
							state = "alive",
							body = { { x = 0.5, y = 0.5 } },
						},
						{
							id = 2,
							isSelf = false,
							color = SnakeView.color(2),
							heading = "E",
							state = "alive",
							body = { { x = 0.2, y = 0.2 } },
						},
					},
				})
				local pip = handle.content:FindFirstChild("SelfHeading")
				t.expect(pip ~= nil).toBe(true)
				t.expect(pip.Position.X.Scale).toBeNear(0.5 + d.dx - 0.0125, 1e-6)
				t.expect(pip.Position.Y.Scale).toBeNear(0.5 + d.dy - 0.0125, 1e-6)
				t.expect(pip.BackgroundTransparency).toBe(0)
			end

			Minimap.update(handle, {
				walls = {},
				apples = {},
				golden = nil,
				crumbs = {},
				snakes = {
					{
						id = 1,
						isSelf = true,
						color = SnakeView.color(1),
						heading = "E",
						state = "dying",
						body = { { x = 0.5, y = 0.5 } },
					},
				},
			})
			t.expect(handle.content:FindFirstChild("SelfHeading").BackgroundTransparency).toBe(0.5)

			Minimap.update(handle, {
				walls = {},
				apples = {},
				golden = nil,
				crumbs = {},
				snakes = {
					{
						id = 1,
						isSelf = true,
						color = SnakeView.color(1),
						heading = "E",
						state = "over",
						body = { { x = 0.5, y = 0.5 } },
					},
				},
			})
			t.expect(handle.content:FindFirstChild("SelfHeading")).toBe(nil)
		end
	)

	it(
		"resets Camera easedYaw on map change, ready respawn, and >2 tile jump and binds after Camera priority",
		function()
			local built = place.load()
			local mod = (built :: any)
				:GetService("ReplicatedStorage")
				:FindFirstChild("Games")
				:FindFirstChild("snake")
				:FindFirstChild("Camera")
			local mathTypes = makeMathTypes()
			local enum = makeEnum()
			local renderFn: ((number) -> ())? = nil
			local boundPrio: number? = nil
			local clock = 0
			local camInst: any = { FieldOfView = 70, CFrame = nil, CameraType = nil }
			local Camera = luau.load(mod.Source, {
				debugName = "Camera",
				environment = {
					CFrame = mathTypes.CFrame,
					Enum = enum,
					os = {
						clock = function()
							return clock
						end,
					},
					workspace = { CurrentCamera = camInst },
					game = {
						GetService = function()
							return {
								BindToRenderStep = function(_s: any, _n: string, prio: number, fn: any)
									boundPrio = prio
									renderFn = fn
								end,
							}
						end,
					},
					require = function(spec: string): any
						if spec == "@game/ReplicatedStorage/Snake/Logic/SnakeView" then
							return SnakeView
						elseif spec == "@game/ReplicatedStorage/Snake/Logic/Maps" then
							return Maps
						elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Look" then
							return Look
						elseif spec == "@game/ReplicatedStorage/Arcade/Logic/Pad" then
							return Pad
						end
						return {}
					end,
				},
			})()
			Camera.start()
			t.expect(boundPrio).toBe(enum.RenderPriority.Camera.Value + 1)
			local step = renderFn :: (number) -> ()
			local function snap(map: number, state: string, x: number, y: number, heading: string): any
				return {
					seq = 1,
					map = map,
					side = 20,
					goal = 12,
					phase = "play",
					timer = 0,
					walls = {},
					apples = {},
					golden = nil,
					crumbs = {},
					snakes = {
						{
							id = 1,
							name = "Alice",
							body = { { x = x, y = y } },
							heading = heading,
							lives = 3,
							score = 0,
							state = state,
							timer = 0,
							boosting = false,
						},
					},
					selfId = 1,
					mapChanged = true,
				}
			end

			-- Start facing W (+pi/2)
			Camera.push(snap(1, "alive", 5, 5, "W"))
			step(0.016)
			t.expect(camInst.CFrame.ry).toBeNear(math.pi / 2, 1e-6)

			-- Map change to map 2 facing E (-pi/2) must snap immediately (no swing)
			Camera.push(snap(2, "alive", 5, 5, "E"))
			step(0.016)
			t.expect(camInst.CFrame.ry).toBeNear(-math.pi / 2, 1e-6)

			-- Respawn in ready facing N (0) must snap immediately
			Camera.push(snap(2, "ready", 5, 5, "N"))
			step(0.016)
			t.expect(camInst.CFrame.ry).toBeNear(0, 1e-6)

			-- >2 tile jump facing S (pi) must snap immediately
			Camera.push(snap(2, "alive", 15, 15, "S"))
			step(0.016)
			t.expect(camInst.CFrame.ry).toBeNear(math.pi, 1e-6)
		end
	)
end)
