# Harvest: R0554

- final-review-001 F1 (erred zz-execute, upstream z-design): one-off: `insetArea()` checked `type(area) == "table"` instead of accepting Roblox `Rect` userdata and `SnakeTouch` used `IgnoreGuiInset = true` instead of `CoreUISafeInsets`; fixed in `Controls.luau` with a `newproxy(true)` `Rect` contract test.
- final-review-001 F2 (erred zz-execute, upstream z-design): one-off: `renderTouchButtons` checked `GuiService.TouchControlsEnabled` instead of disabling it in `start()` and gating on `UserInputService.TouchEnabled`; fixed in `Controls.luau` with desktop/mobile/toggle contract tests.
- final-review-001 F3 (erred zz-execute, upstream z-design): one-off: `Controls.luau` missed `isChange` in `isBlocked()`, passed `mag = 1` on button `End`, and lacked `inputTypeName ~= activePad` filtering; fixed with inactive-pad and blocked-stick contract tests.
- final-review-001 F4 (erred zz-execute): one-off: `Minimap.luau` omitted the `SelfHeading` directional pip specified in `f0213.md`; added with N/S/E/W, `dying`, and `over` contract tests.
- final-review-001 F5 (erred zz-execute): one-off: `Camera.luau` did not clear `easedYaw` on map change/respawn/`>2` jump and bound at `Camera.Value` instead of `Camera.Value + 1`; fixed with contract test.
