--!strict
-- Shared lookup for Snake's RemoteEvents under ReplicatedStorage.Snake.Remotes.
local Remotes = {}

function Remotes.folder(): Folder
	local rs = game:GetService("ReplicatedStorage")
	return rs:WaitForChild("Snake"):WaitForChild("Remotes") :: Folder
end

function Remotes.get(name: string): RemoteEvent
	return Remotes.folder():WaitForChild(name) :: RemoteEvent
end

return Remotes
